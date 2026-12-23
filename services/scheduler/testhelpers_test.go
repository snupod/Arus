package main

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// testSchema mirrors the SQLite migrations for the two schedule tables.
const testSchema = `
CREATE TABLE IF NOT EXISTS "schedule_record" (
    "id" varchar PRIMARY KEY NOT NULL,
    "triggerType" varchar(32) NOT NULL,
    "targetId" varchar NOT NULL,
    "nodeId" text,
    "cronExpression" text NOT NULL,
    "timezone" varchar(64) NOT NULL DEFAULT 'UTC',
    "enabled" boolean NOT NULL DEFAULT 1,
    "scheduleInputMode" varchar(16) NOT NULL,
    "defaultInput" text,
    "defaultForm" text,
    "lastRunAt" datetime,
    "nextRunAt" datetime,
    "endDate" datetime,
    "workspaceId" varchar NOT NULL,
    "createdDate" datetime NOT NULL DEFAULT (datetime('now')),
    "updatedDate" datetime NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS "schedule_trigger_log" (
    "id" varchar PRIMARY KEY NOT NULL,
    "scheduleRecordId" varchar NOT NULL,
    "triggerType" varchar(32) NOT NULL,
    "targetId" varchar NOT NULL,
    "executionId" varchar,
    "status" varchar(32) NOT NULL,
    "error" text,
    "elapsedTimeMs" integer,
    "scheduledAt" datetime NOT NULL,
    "workspaceId" varchar NOT NULL,
    "createdDate" datetime NOT NULL DEFAULT (datetime('now'))
);
`

// newTestSQLite creates a temp SQLite database with the schedule schema.
func newTestSQLite(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "database.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open test sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(testSchema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	return db
}

func insertSchedule(t *testing.T, db *sql.DB, sch Schedule) {
	t.Helper()
	if sch.ID == "" {
		sch.ID = newUUID()
	}
	if sch.TriggerType == "" {
		sch.TriggerType = triggerTypeAgentflow
	}
	if sch.CronExpression == "" {
		sch.CronExpression = "* * * * *"
	}
	if sch.Timezone == "" {
		sch.Timezone = "UTC"
	}
	if sch.ScheduleInputMode == "" {
		sch.ScheduleInputMode = "text"
	}
	if sch.WorkspaceID == "" {
		sch.WorkspaceID = "workspace-1"
	}

	enabled := 0
	if sch.Enabled {
		enabled = 1
	}
	nullable := func(v *time.Time) any {
		if v == nil {
			return nil
		}
		return formatDBTime(*v)
	}
	now := formatDBTime(time.Now())
	_, err := db.Exec(`
INSERT INTO schedule_record
  (id, triggerType, targetId, nodeId, cronExpression, timezone, enabled, scheduleInputMode,
   defaultInput, defaultForm, lastRunAt, nextRunAt, endDate, workspaceId, createdDate, updatedDate)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sch.ID, sch.TriggerType, sch.TargetID, nullString(sch.NodeID), sch.CronExpression, sch.Timezone,
		enabled, sch.ScheduleInputMode, nullString(sch.DefaultInput), nullString(sch.DefaultForm),
		nullable(sch.LastRunAt), nullable(sch.NextRunAt), nullable(sch.EndDate), sch.WorkspaceID, now, now,
	)
	if err != nil {
		t.Fatalf("insert schedule %s: %v", sch.ID, err)
	}
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// readScheduleTimes returns the stored lastRunAt/nextRunAt for a schedule.
func readScheduleTimes(t *testing.T, db *sql.DB, id string) (last, next *time.Time) {
	t.Helper()
	var lastV, nextV any
	if err := db.QueryRow(`SELECT lastRunAt, nextRunAt FROM schedule_record WHERE id = ?`, id).Scan(&lastV, &nextV); err != nil {
		t.Fatalf("read schedule %s: %v", id, err)
	}
	var err error
	if last, err = parseAnyTime(lastV); err != nil {
		t.Fatalf("parse lastRunAt: %v", err)
	}
	if next, err = parseAnyTime(nextV); err != nil {
		t.Fatalf("parse nextRunAt: %v", err)
	}
	return last, next
}

type logRow struct {
	ScheduleRecordID string
	TargetID         string
	Status           string
	Error            string
	ElapsedTimeMs    int64
	ScheduledAt      time.Time
	WorkspaceID      string
}

func readLogs(t *testing.T, db *sql.DB) []logRow {
	t.Helper()
	rows, err := db.Query(`SELECT scheduleRecordId, targetId, status, COALESCE(error, ''), COALESCE(elapsedTimeMs, 0), scheduledAt, workspaceId FROM schedule_trigger_log ORDER BY createdDate, rowid`)
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	defer rows.Close()

	var logs []logRow
	for rows.Next() {
		var row logRow
		var scheduledAt any
		if err := rows.Scan(&row.ScheduleRecordID, &row.TargetID, &row.Status, &row.Error, &row.ElapsedTimeMs, &scheduledAt, &row.WorkspaceID); err != nil {
			t.Fatalf("scan log: %v", err)
		}
		parsed, err := parseAnyTime(scheduledAt)
		if err != nil || parsed == nil {
			t.Fatalf("parse scheduledAt: %v", err)
		}
		row.ScheduledAt = *parsed
		logs = append(logs, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate logs: %v", err)
	}
	return logs
}

type triggerCall struct {
	TargetID string
	Question string
}

type fakeTriggerer struct {
	mu    sync.Mutex
	calls []triggerCall
	err   error
}

func (f *fakeTriggerer) Trigger(ctx context.Context, targetID, question string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, triggerCall{TargetID: targetID, Question: question})
	return f.err
}

func (f *fakeTriggerer) Calls() []triggerCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]triggerCall(nil), f.calls...)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func mustParseTime(t *testing.T, s string) time.Time {
	t.Helper()
	parsed, err := parseTimeString(s)
	if err != nil || parsed == nil {
		t.Fatalf("parse time %q: %v", s, err)
	}
	return *parsed
}
