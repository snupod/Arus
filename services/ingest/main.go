// arus-ingest watches a local folder and ingests documents into an Arus
// document store through the server's HTTP API. It is stdlib-only so it builds
// offline.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const version = "0.1.0"

func main() {
	os.Exit(mainRun(os.Args[1:]))
}

func mainRun(args []string) int {
	cfg, err := parseConfig(args, os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "arus-ingest: %v\n", err)
		return 2
	}
	if cfg.ShowVersion {
		fmt.Println("arus-ingest " + version)
		return 0
	}

	logger := newLogger(cfg.Verbose)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runWorker(ctx, cfg, logger); err != nil {
		logger.Error("fatal", "error", err)
		return 1
	}
	return 0
}

func newLogger(verbose bool) *slog.Logger {
	level := slog.LevelInfo
	if verbose {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

// Target is the server-side loader configuration uploads are applied to.
type Target struct {
	DocID         string
	LoaderName    string
	Loader        string
	Splitter      string
	VectorStore   string
	Embedding     string
	RecordManager string
}

func (t Target) request(cfg Config, filePath string) UpsertRequest {
	return UpsertRequest{
		StoreID:         cfg.StoreID,
		FilePath:        filePath,
		DocID:           t.DocID,
		LoaderName:      t.LoaderName,
		Loader:          t.Loader,
		Splitter:        t.Splitter,
		VectorStore:     t.VectorStore,
		Embedding:       t.Embedding,
		RecordManager:   t.RecordManager,
		Metadata:        cfg.Metadata,
		ReplaceExisting: cfg.ReplaceExisting,
	}
}

// resolveTarget decides which loader configuration an upload reuses. With an
// explicit --doc-id nothing else is needed. Otherwise the document store is
// fetched: its first loader (if any) is reused, and for an empty store a new
// configuration is assembled from flags and the store's vector store/embedding
// settings.
func resolveTarget(ctx context.Context, uploader *Uploader, cfg Config, logger *slog.Logger) (Target, error) {
	if cfg.DocID != "" {
		logger.Info("using loader configuration", "source", "flag", "doc_id", cfg.DocID)
		return Target{DocID: cfg.DocID}, nil
	}

	fetchCtx := ctx
	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		fetchCtx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}
	store, err := uploader.GetStore(fetchCtx, cfg.StoreID)
	if err != nil {
		return Target{}, fmt.Errorf("get document store %s: %w", cfg.StoreID, err)
	}
	if len(store.Loaders) > 0 {
		loader := store.Loaders[0]
		logger.Info("reusing existing loader configuration", "doc_id", loader.ID, "loader", loader.LoaderName)
		return Target{DocID: loader.ID}, nil
	}

	vectorStore := cfg.VectorStore
	if vectorStore == "" {
		vectorStore = rawConfig(store.VectorStoreConfig)
	}
	embedding := cfg.Embedding
	if embedding == "" {
		embedding = rawConfig(store.EmbeddingConfig)
	}
	recordManager := cfg.RecordManager
	if recordManager == "" {
		recordManager = rawConfig(store.RecordManagerConfig)
	}
	if vectorStore == "" {
		return Target{}, errors.New("document store has no loaders and no vector store configuration; configure the store first or pass --vector-store")
	}
	if embedding == "" {
		return Target{}, errors.New("document store has no loaders and no embedding configuration; configure the store first or pass --embedding")
	}

	loader, err := json.Marshal(map[string]any{
		"name":   cfg.LoaderName,
		"config": json.RawMessage(cfg.LoaderConfig),
	})
	if err != nil {
		return Target{}, fmt.Errorf("encode loader configuration: %w", err)
	}
	splitter := cfg.Splitter
	if splitter == "" {
		splitter = defaultSplitter
	}
	logger.Info("building new loader configuration", "loader", cfg.LoaderName)
	return Target{
		LoaderName:    cfg.LoaderDisplayName,
		Loader:        string(loader),
		Splitter:      splitter,
		VectorStore:   vectorStore,
		Embedding:     embedding,
		RecordManager: recordManager,
	}, nil
}

func rawConfig(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	return s
}

func runWorker(ctx context.Context, cfg Config, logger *slog.Logger) error {
	info, err := os.Stat(cfg.Dir)
	if err != nil {
		return fmt.Errorf("scan directory %q: %w", cfg.Dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("scan directory %q is not a directory", cfg.Dir)
	}

	state, err := LoadState(cfg.StatePath)
	if err != nil {
		return err
	}

	stateAbs, err := filepath.Abs(cfg.StatePath)
	if err != nil {
		return fmt.Errorf("resolve state file path: %w", err)
	}
	stateBase := filepath.Base(stateAbs)
	skip := func(path string) bool {
		if path == stateAbs {
			return true
		}
		return strings.HasPrefix(filepath.Base(path), stateBase+".tmp-")
	}

	uploader := &Uploader{BaseURL: cfg.APIURL, APIKey: cfg.APIKey, HTTP: &http.Client{}}
	metrics := &Metrics{}
	worker := &Worker{
		cfg:      cfg,
		state:    state,
		uploader: uploader,
		logger:   logger,
		now:      time.Now,
		metrics:  metrics,
	}

	if cfg.MetricsAddr != "" {
		stopMetrics, err := startMetricsServer(cfg.MetricsAddr, metrics, logger)
		if err != nil {
			return err
		}
		defer stopMetrics()
	}

	logger.Info("starting ingest worker",
		"dir", cfg.Dir,
		"api_url", cfg.APIURL,
		"store_id", cfg.StoreID,
		"interval", cfg.Interval,
		"state", cfg.StatePath,
		"metrics_addr", cfg.MetricsAddr,
	)

	resolved := false
	for {
		if !resolved {
			target, err := resolveTarget(ctx, uploader, cfg, logger)
			if err != nil {
				if cfg.Once {
					return err
				}
				logger.Warn("cannot resolve document store, retrying next scan", "error", err)
			} else {
				worker.target = target
				resolved = true
			}
		}

		if resolved {
			stats, err := worker.scan(ctx, skip)
			if err != nil {
				logger.Error("scan failed", "error", err)
			}
			logger.Info("scan complete",
				"files", stats.files,
				"uploaded", stats.uploaded,
				"failed", stats.failed,
				"skipped", stats.skipped,
				"canceled", stats.canceled,
			)
			if cfg.Once {
				return nil
			}
		}

		if ctx.Err() != nil {
			logger.Info("shutting down")
			return nil
		}
		timer := time.NewTimer(cfg.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			logger.Info("shutting down")
			return nil
		case <-timer.C:
		}
	}
}
