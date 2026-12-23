// Command arus-scheduler polls the shared Arus SQLite database for due
// AGENTFLOW schedules and triggers them through the Arus HTTP API, replacing
// the Node ScheduleBeat for scheduled agentflows.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "time/tzdata" // embed the IANA database so timezones resolve anywhere
)

const version = "0.1.0"

func main() {
	cfg, err := parseConfig(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "arus-scheduler:", err)
		os.Exit(2)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg, logger); err != nil {
		logger.Error("scheduler stopped with error", "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg Config, logger *slog.Logger) error {
	source, err := openSource(cfg)
	if err != nil {
		return err
	}
	defer source.Close()

	scheduler := NewScheduler(
		source,
		NewHTTPTriggerer(cfg.APIURL, cfg.APIKey, defaultHTTPTimeout),
		logger,
		SchedulerOptions{DryRun: cfg.DryRun, Concurrency: cfg.Concurrency},
	)

	logger.Info("arus-scheduler starting",
		"version", version,
		"source", cfg.Source,
		"api_url", cfg.APIURL,
		"interval", cfg.Interval.String(),
		"once", cfg.Once,
		"dry_run", cfg.DryRun,
		"concurrency", cfg.Concurrency,
	)

	scan := func() error {
		stats, err := scheduler.Scan(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			logger.Error("scan failed", "error", err.Error())
			return err
		}
		summary := []any{
			"scanned", stats.Scanned,
			"due", stats.Due,
			"succeeded", stats.Succeeded,
			"failed", stats.Failed,
			"skipped", stats.Skipped,
			"invalid", stats.Invalid,
		}
		if cfg.Once || stats.Due > 0 || stats.Invalid > 0 {
			logger.Info("scan finished", summary...)
		} else {
			logger.Debug("scan finished", summary...)
		}
		return nil
	}

	if err := scan(); err != nil {
		return err
	}
	if cfg.Once {
		return nil
	}

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logger.Info("shutdown complete")
			return nil
		case <-ticker.C:
			// A transient database or network error must not stop the
			// polling loop; scan already logs it.
			_ = scan()
		}
	}
}
