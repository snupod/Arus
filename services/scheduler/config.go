package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultAPIURL      = "http://127.0.0.1:3000"
	defaultInterval    = 30 * time.Second
	defaultConcurrency = 4
)

// Config is the resolved command-line + environment configuration.
type Config struct {
	DBPath      string
	APIURL      string
	APIKey      string
	Interval    time.Duration
	Once        bool
	DryRun      bool
	Source      string
	File        string
	Concurrency int
}

// parseConfig resolves flags first, falling back to environment variables and
// then built-in defaults. Precedence: flag > env > default.
func parseConfig(args []string) (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	defaultDB := filepath.Join(home, ".arus", "database.sqlite")

	var cfg Config
	fs := flag.NewFlagSet("arus-scheduler", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	fs.StringVar(&cfg.DBPath, "db", envOr("ARUS_DATABASE_PATH", defaultDB), "path to the Arus SQLite database (env ARUS_DATABASE_PATH)")
	fs.StringVar(&cfg.APIURL, "api-url", envOr("ARUS_API_URL", defaultAPIURL), "base URL of the Arus API (env ARUS_API_URL)")
	fs.StringVar(&cfg.APIKey, "api-key", envOr("ARUS_API_KEY", ""), "bearer token sent to the API (env ARUS_API_KEY)")
	fs.DurationVar(&cfg.Interval, "interval", envDurationOr("ARUS_SCHEDULER_INTERVAL", defaultInterval), "poll interval (env ARUS_SCHEDULER_INTERVAL)")
	fs.BoolVar(&cfg.Once, "once", false, "run a single scan and exit")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "log due schedules without triggering or updating")
	fs.StringVar(&cfg.Source, "source", "sqlite", "schedule source: sqlite or json")
	fs.StringVar(&cfg.File, "file", "schedules.json", "path to the JSON schedule file when --source json")
	fs.IntVar(&cfg.Concurrency, "concurrency", defaultConcurrency, "maximum number of concurrent triggers")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}

	cfg.Source = strings.ToLower(strings.TrimSpace(cfg.Source))
	switch cfg.Source {
	case "sqlite":
	case "json":
		if strings.TrimSpace(cfg.File) == "" {
			return Config{}, fmt.Errorf("--file is required when --source json")
		}
	default:
		return Config{}, fmt.Errorf("unsupported --source %q (expected sqlite or json)", cfg.Source)
	}
	if strings.TrimSpace(cfg.APIURL) == "" {
		return Config{}, fmt.Errorf("--api-url must not be empty")
	}
	if cfg.Interval <= 0 {
		return Config{}, fmt.Errorf("--interval must be positive")
	}
	if cfg.Concurrency < 1 {
		return Config{}, fmt.Errorf("--concurrency must be at least 1")
	}
	return cfg, nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envDurationOr(key string, def time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
