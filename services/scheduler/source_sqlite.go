package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteSource reads schedules and writes run results into the shared Arus
// SQLite database. It intentionally touches only schedule_record and
// schedule_trigger_log.
type SQLiteSource struct {
	db *sql.DB
	// writeMu serializes read-modify-write style updates; the pool is also
	// capped at one connection so SQLite never sees parallel writers from us.
	writeMu sync.Mutex
}

// OpenSQLiteSource opens the database at path. It refuses to create a new
// database when the file does not exist.
func OpenSQLiteSource(path string) (*SQLiteSource, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open sqlite database %q: %w", path, err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database %q: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure sqlite database %q: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect sqlite database %q: %w", path, err)
	}
	return newSQLiteSource(db), nil
}

func newSQLiteSource(db *sql.DB) *SQLiteSource {
	return &SQLiteSource{db: db}
}

const selectSchedulesSQL = `
SELECT id, triggerType, targetId, COALESCE(nodeId, ''), cronExpression,
       COALESCE(timezone, 'UTC'), enabled, COALESCE(scheduleInputMode, ''),
       COALESCE(defaultInput, ''), COALESCE(defaultForm, ''),
       lastRunAt, nextRunAt, endDate, workspaceId, createdDate, updatedDate
FROM schedule_record
WHERE triggerType = 'AGENTFLOW'
  AND (enabled = 1 OR enabled = '1' OR enabled = 'true' OR enabled = 'TRUE')
ORDER BY createdDate ASC`

func (s *SQLiteSource) EnabledAgentflowSchedules(ctx context.Context) ([]Schedule, error) {
	rows, err := s.db.QueryContext(ctx, selectSchedulesSQL)
	if err != nil {
		return nil, fmt.Errorf("query schedule_record: %w", err)
	}
	defer rows.Close()

	var schedules []Schedule
	for rows.Next() {
		var (
			sch                                             Schedule
			enabled                                         any
			lastRunAt, nextRunAt, endDate, created, updated any
			timezone                                        string
		)
		if err := rows.Scan(
			&sch.ID, &sch.TriggerType, &sch.TargetID, &sch.NodeID, &sch.CronExpression,
			&timezone, &enabled, &sch.ScheduleInputMode, &sch.DefaultInput, &sch.DefaultForm,
			&lastRunAt, &nextRunAt, &endDate, &sch.WorkspaceID, &created, &updated,
		); err != nil {
			return nil, fmt.Errorf("scan schedule_record: %w", err)
		}
		sch.Timezone = timezone
		sch.Enabled = toBool(enabled)
		if sch.LastRunAt, err = parseAnyTime(lastRunAt); err != nil {
			return nil, fmt.Errorf("schedule %s lastRunAt: %w", sch.ID, err)
		}
		if sch.NextRunAt, err = parseAnyTime(nextRunAt); err != nil {
			return nil, fmt.Errorf("schedule %s nextRunAt: %w", sch.ID, err)
		}
		if sch.EndDate, err = parseAnyTime(endDate); err != nil {
			return nil, fmt.Errorf("schedule %s endDate: %w", sch.ID, err)
		}
		if t, err := parseAnyTime(created); err == nil && t != nil {
			sch.CreatedDate = *t
		}
		if t, err := parseAnyTime(updated); err == nil && t != nil {
			sch.UpdatedDate = *t
		}
		schedules = append(schedules, sch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schedule_record: %w", err)
	}
	return schedules, nil
}

func (s *SQLiteSource) SetNextRunAt(ctx context.Context, id string, next time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	_, err := s.db.ExecContext(ctx,
		`UPDATE schedule_record SET nextRunAt = ?, updatedDate = ? WHERE id = ?`,
		formatDBTime(next), formatDBTime(time.Now()), id,
	)
	if err != nil {
		return fmt.Errorf("update nextRunAt for schedule %s: %w", id, err)
	}
	return nil
}

func (s *SQLiteSource) RecordRun(ctx context.Context, run RunResult) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	if run.LastRunAt != nil {
		_, err = tx.ExecContext(ctx,
			`UPDATE schedule_record SET lastRunAt = ?, nextRunAt = ?, updatedDate = ? WHERE id = ?`,
			formatDBTime(*run.LastRunAt), formatDBTime(run.NextRunAt), formatDBTime(*run.LastRunAt), run.ScheduleID,
		)
	} else {
		_, err = tx.ExecContext(ctx,
			`UPDATE schedule_record SET nextRunAt = ?, updatedDate = ? WHERE id = ?`,
			formatDBTime(run.NextRunAt), formatDBTime(time.Now()), run.ScheduleID,
		)
	}
	if err != nil {
		return fmt.Errorf("update schedule %s after run: %w", run.ScheduleID, err)
	}

	logEntry := run.Log
	var executionID any
	if logEntry.ExecutionID != "" {
		executionID = logEntry.ExecutionID
	}
	var errorText any
	if logEntry.Error != "" {
		errorText = logEntry.Error
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO schedule_trigger_log
			(id, scheduleRecordId, triggerType, targetId, executionId, status, error, elapsedTimeMs, scheduledAt, workspaceId, createdDate)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		logEntry.ID, logEntry.ScheduleRecordID, logEntry.TriggerType, logEntry.TargetID,
		executionID, logEntry.Status, errorText, logEntry.ElapsedTimeMs,
		formatDBTime(logEntry.ScheduledAt), logEntry.WorkspaceID, formatDBTime(logEntry.CreatedDate),
	)
	if err != nil {
		return fmt.Errorf("insert schedule_trigger_log for schedule %s: %w", run.ScheduleID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schedule %s run: %w", run.ScheduleID, err)
	}
	return nil
}

func (s *SQLiteSource) Close() error {
	return s.db.Close()
}
