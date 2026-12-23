package main

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// fallbackNextDelay is used to advance nextRunAt when the cron expression
// unexpectedly cannot produce a next occurrence, so a bad row can never cause
// a hot loop.
const fallbackNextDelay = 24 * time.Hour

// SchedulerOptions configures a Scheduler. Zero values are usable defaults.
type SchedulerOptions struct {
	DryRun      bool
	Concurrency int
	// Now is injectable for tests; defaults to time.Now.
	Now func() time.Time
}

// Stats summarizes one scan.
type Stats struct {
	Scanned   int
	Due       int
	Succeeded int
	Failed    int
	Skipped   int
	Invalid   int
}

// Scheduler polls a Source for due AGENTFLOW schedules and triggers them.
type Scheduler struct {
	source      Source
	triggerer   Triggerer
	logger      *slog.Logger
	dryRun      bool
	concurrency int
	now         func() time.Time

	// invalidLogged deduplicates invalid-configuration errors across scans.
	invalidLogged map[string]bool
}

// NewScheduler builds a Scheduler with sensible defaults.
func NewScheduler(source Source, triggerer Triggerer, logger *slog.Logger, opts SchedulerOptions) *Scheduler {
	if opts.Concurrency < 1 {
		opts.Concurrency = 4
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{
		source:        source,
		triggerer:     triggerer,
		logger:        logger,
		dryRun:        opts.DryRun,
		concurrency:   opts.Concurrency,
		now:           opts.Now,
		invalidLogged: make(map[string]bool),
	}
}

type job struct {
	schedule Schedule
	dueAt    time.Time
	cron     *CronSchedule
	location *time.Location
}

// Scan runs one polling pass: select due schedules, trigger them with bounded
// concurrency, and persist the results.
func (s *Scheduler) Scan(ctx context.Context) (Stats, error) {
	now := s.now()
	schedules, err := s.source.EnabledAgentflowSchedules(ctx)
	if err != nil {
		return Stats{}, err
	}

	stats := Stats{Scanned: len(schedules)}
	var jobs []job

	for _, sch := range schedules {
		expr, err := ParseCron(sch.CronExpression)
		if err != nil {
			s.logInvalid(sch, err)
			stats.Invalid++
			continue
		}
		loc, err := loadLocation(sch.Timezone)
		if err != nil {
			s.logInvalid(sch, err)
			stats.Invalid++
			continue
		}
		if sch.EndDate != nil && !now.Before(*sch.EndDate) {
			stats.Skipped++
			continue
		}

		dueAt := sch.NextRunAt
		if dueAt == nil {
			// No nextRunAt yet: compute it from the last run (or now) and
			// persist it unless it is already due.
			base := now
			if sch.LastRunAt != nil {
				base = *sch.LastRunAt
			}
			next, err := expr.Next(base, loc)
			if err != nil {
				s.logInvalid(sch, err)
				stats.Invalid++
				continue
			}
			if next.After(now) {
				if !s.dryRun {
					if err := s.source.SetNextRunAt(ctx, sch.ID, next); err != nil {
						s.logger.Error("failed to initialize nextRunAt", "schedule_id", sch.ID, "error", err.Error())
					}
				}
				stats.Skipped++
				continue
			}
			dueAt = &next
		}

		if dueAt.After(now) {
			stats.Skipped++
			continue
		}
		jobs = append(jobs, job{schedule: sch, dueAt: *dueAt, cron: expr, location: loc})
	}

	stats.Due = len(jobs)
	if s.dryRun {
		for _, j := range jobs {
			next, err := j.cron.Next(now, j.location)
			nextText := ""
			if err == nil {
				nextText = next.Format(time.RFC3339)
			}
			s.logger.Info("dry-run: schedule due",
				"schedule_id", j.schedule.ID,
				"target_id", j.schedule.TargetID,
				"due_at", j.dueAt.Format(time.RFC3339),
				"next_run_at", nextText,
			)
		}
		return stats, nil
	}

	s.runJobs(ctx, jobs, &stats)
	return stats, nil
}

// runJobs triggers jobs with bounded concurrency. In-flight triggers are
// drained on shutdown (they keep their own client timeout) while no new jobs
// are started.
func (s *Scheduler) runJobs(ctx context.Context, jobs []job, stats *Stats) {
	sem := make(chan struct{}, s.concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	launched := 0

	for _, j := range jobs {
		select {
		case <-ctx.Done():
			mu.Lock()
			stats.Skipped += len(jobs) - launched
			mu.Unlock()
			wg.Wait()
			return
		case sem <- struct{}{}:
		}
		launched++
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			err := s.runJob(context.WithoutCancel(ctx), j)
			mu.Lock()
			if err != nil {
				stats.Failed++
			} else {
				stats.Succeeded++
			}
			mu.Unlock()
		}(j)
	}
	wg.Wait()
}

func (s *Scheduler) runJob(ctx context.Context, j job) error {
	fireTime := s.now()
	question := j.schedule.DefaultInput
	if question == "" {
		question = " "
	}

	start := time.Now()
	triggerErr := s.triggerer.Trigger(ctx, j.schedule.TargetID, question)
	elapsed := time.Since(start)

	status := statusSucceeded
	errText := ""
	if triggerErr != nil {
		status = statusFailed
		errText = triggerErr.Error()
	}

	next, err := j.cron.Next(fireTime, j.location)
	if err != nil {
		next = fireTime.Add(fallbackNextDelay)
		s.logger.Warn("could not compute next occurrence, using fallback",
			"schedule_id", j.schedule.ID,
			"fallback_at", next.Format(time.RFC3339),
			"error", err.Error(),
		)
	}

	var lastRunAt *time.Time
	if triggerErr == nil {
		lastRunAt = &fireTime
	}

	logEntry := TriggerLog{
		ID:               newUUID(),
		ScheduleRecordID: j.schedule.ID,
		TriggerType:      j.schedule.TriggerType,
		TargetID:         j.schedule.TargetID,
		Status:           status,
		Error:            errText,
		ElapsedTimeMs:    elapsed.Milliseconds(),
		ScheduledAt:      fireTime,
		WorkspaceID:      j.schedule.WorkspaceID,
		CreatedDate:      fireTime,
	}
	if err := s.source.RecordRun(ctx, RunResult{
		ScheduleID: j.schedule.ID,
		LastRunAt:  lastRunAt,
		NextRunAt:  next,
		Log:        logEntry,
	}); err != nil {
		s.logger.Error("failed to persist schedule run", "schedule_id", j.schedule.ID, "error", err.Error())
	}

	args := []any{
		"schedule_id", j.schedule.ID,
		"target_id", j.schedule.TargetID,
		"status", status,
		"elapsed_ms", elapsed.Milliseconds(),
		"next_run_at", next.Format(time.RFC3339),
	}
	if errText != "" {
		args = append(args, "error", errText)
	}
	if triggerErr != nil {
		s.logger.Warn("schedule trigger failed", args...)
	} else {
		s.logger.Info("schedule triggered", args...)
	}
	return triggerErr
}

// logInvalid reports a broken schedule once per process run.
func (s *Scheduler) logInvalid(sch Schedule, err error) {
	if s.invalidLogged[sch.ID] {
		return
	}
	s.invalidLogged[sch.ID] = true
	s.logger.Error("skipping schedule with invalid configuration",
		"schedule_id", sch.ID,
		"target_id", sch.TargetID,
		"cron", strings.TrimSpace(sch.CronExpression),
		"timezone", sch.Timezone,
		"error", err.Error(),
	)
}
