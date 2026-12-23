package main

import (
	"context"
	"fmt"
	"time"
)

// Source is the schedule store the scheduler reads from and writes results to.
type Source interface {
	// EnabledAgentflowSchedules returns all enabled AGENTFLOW schedules.
	EnabledAgentflowSchedules(ctx context.Context) ([]Schedule, error)
	// SetNextRunAt persists a computed nextRunAt without firing the schedule.
	SetNextRunAt(ctx context.Context, id string, next time.Time) error
	// RecordRun atomically stores the post-run schedule state and trigger log.
	RecordRun(ctx context.Context, run RunResult) error
	Close() error
}

func openSource(cfg Config) (Source, error) {
	switch cfg.Source {
	case "sqlite":
		return OpenSQLiteSource(cfg.DBPath)
	case "json":
		return OpenJSONSource(cfg.File)
	default:
		return nil, fmt.Errorf("unsupported source %q", cfg.Source)
	}
}
