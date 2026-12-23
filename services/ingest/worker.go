package main

import (
	"context"
	"log/slog"
	"time"
)

// outcome is the result of processing one file.
type outcome int

const (
	outcomeSkipped outcome = iota
	outcomeUploaded
	outcomeFailed
	outcomeCanceled
)

func (o outcome) String() string {
	switch o {
	case outcomeUploaded:
		return "uploaded"
	case outcomeFailed:
		return "failed"
	case outcomeCanceled:
		return "canceled"
	default:
		return "skipped"
	}
}

// Worker uploads scanned files and keeps the state file in sync.
type Worker struct {
	cfg      Config
	target   Target
	state    *State
	uploader *Uploader
	logger   *slog.Logger
	now      func() time.Time
	metrics  *Metrics
}

// process ingests one file unless it is already done or out of attempts.
func (w *Worker) process(ctx context.Context, c candidate) outcome {
	var prev FileRecord
	if rec, ok := w.state.Files[c.Key]; ok {
		if rec.Done {
			w.logger.Debug("already ingested", "file", c.Path)
			w.metrics.fileSkipped()
			return outcomeSkipped
		}
		if rec.Attempts >= w.cfg.MaxAttempts {
			w.logger.Debug("previously gave up, delete the state entry to retry", "file", c.Path, "attempts", rec.Attempts)
			w.metrics.fileSkipped()
			return outcomeSkipped
		}
		prev = rec
	}

	uploadCtx, cancel := context.WithTimeout(ctx, w.cfg.Timeout)
	defer cancel()
	start := w.now()
	res, err := w.uploader.Upload(uploadCtx, w.target.request(w.cfg, c.Path))
	elapsed := w.now().Sub(start)
	if err != nil {
		if ctx.Err() == context.Canceled {
			// Shutdown, not a failure of this file: leave the state untouched
			// so the file is retried on the next run.
			w.logger.Warn("upload canceled", "file", c.Path)
			return outcomeCanceled
		}
		rec := FileRecord{
			Path:       c.Path,
			Size:       c.Size,
			MtimeNanos: c.Mtime.UnixNano(),
			Attempts:   prev.Attempts + 1,
			LastError:  err.Error(),
		}
		if isPermanent(err) {
			rec.Attempts = w.cfg.MaxAttempts
		}
		w.state.Files[c.Key] = rec
		if saveErr := w.state.Save(); saveErr != nil {
			w.logger.Error("saving state", "error", saveErr)
		}
		w.logger.Warn("upload failed", "file", c.Path, "attempts", rec.Attempts, "max_attempts", w.cfg.MaxAttempts, "error", err)
		if rec.Attempts >= w.cfg.MaxAttempts {
			w.logger.Error("giving up on file", "file", c.Path, "hint", "delete the state entry or the file to retry")
		}
		w.metrics.fileFailed()
		return outcomeFailed
	}

	rec := FileRecord{
		Path:       c.Path,
		Size:       c.Size,
		MtimeNanos: c.Mtime.UnixNano(),
		Done:       true,
		Attempts:   prev.Attempts + 1,
		DocID:      res.DocID,
		UploadedAt: w.now().UTC(),
	}
	w.state.Files[c.Key] = rec
	if err := w.state.Save(); err != nil {
		w.logger.Error("saving state", "error", err)
	}
	w.logger.Info("uploaded", "file", c.Path, "size", c.Size, "doc_id", res.DocID, "attempts", rec.Attempts)
	w.metrics.fileUploaded(elapsed)
	return outcomeUploaded
}

type scanStats struct {
	files    int
	uploaded int
	failed   int
	skipped  int
	canceled int
}

// scan walks the watched folder once and processes every file in order.
func (w *Worker) scan(ctx context.Context, skip func(string) bool) (scanStats, error) {
	var stats scanStats
	files, err := scanDir(w.cfg.Dir, skip, func(path string, err error) {
		w.logger.Warn("skipping unreadable entry", "path", path, "error", err)
	})
	if err != nil {
		return stats, err
	}
	stats.files = len(files)

	if removed := w.state.Prune(files); removed > 0 {
		w.logger.Debug("pruned stale state entries", "removed", removed)
		if err := w.state.Save(); err != nil {
			w.logger.Error("saving state", "error", err)
		}
	}

	for _, c := range files {
		if ctx.Err() != nil {
			break
		}
		w.metrics.fileSeen()
		switch w.process(ctx, c) {
		case outcomeUploaded:
			stats.uploaded++
		case outcomeFailed:
			stats.failed++
		case outcomeSkipped:
			stats.skipped++
		case outcomeCanceled:
			stats.canceled++
		}
	}
	return stats, nil
}
