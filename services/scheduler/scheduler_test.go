package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixedNow() time.Time {
	return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) // Monday
}

func TestScanDueSelection(t *testing.T) {
	db := newTestSQLite(t)
	src := newSQLiteSource(db)
	now := fixedNow()
	past := now.Add(-time.Minute)
	future := now.Add(10 * time.Minute)
	oldLast := now.Add(-10 * time.Minute)
	expired := now.Add(-time.Hour)

	insertSchedule(t, db, Schedule{ID: "due", TargetID: "t-due", Enabled: true, CronExpression: "*/5 * * * *", NextRunAt: &past})
	insertSchedule(t, db, Schedule{ID: "future", TargetID: "t-future", Enabled: true, CronExpression: "*/5 * * * *", NextRunAt: &future})
	insertSchedule(t, db, Schedule{ID: "disabled", TargetID: "t-disabled", Enabled: false, NextRunAt: &past})
	insertSchedule(t, db, Schedule{ID: "null-last", TargetID: "t-null-last", Enabled: true, CronExpression: "*/5 * * * *", LastRunAt: &oldLast})
	insertSchedule(t, db, Schedule{ID: "null-none", TargetID: "t-null-none", Enabled: true, CronExpression: "*/5 * * * *"})
	insertSchedule(t, db, Schedule{ID: "other", TargetID: "t-other", Enabled: true, TriggerType: "WEBHOOK", NextRunAt: &past})
	insertSchedule(t, db, Schedule{ID: "expired", TargetID: "t-expired", Enabled: true, NextRunAt: &past, EndDate: &expired})

	fake := &fakeTriggerer{}
	sched := NewScheduler(src, fake, discardLogger(), SchedulerOptions{Now: fixedNow})

	stats, err := sched.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if stats.Scanned != 5 {
		t.Errorf("Scanned = %d, want 5", stats.Scanned)
	}
	if stats.Due != 2 {
		t.Errorf("Due = %d, want 2", stats.Due)
	}
	if stats.Succeeded != 2 || stats.Failed != 0 {
		t.Errorf("Succeeded/Failed = %d/%d, want 2/0", stats.Succeeded, stats.Failed)
	}
	if stats.Skipped != 3 {
		t.Errorf("Skipped = %d, want 3", stats.Skipped)
	}

	calls := fake.Calls()
	targets := make([]string, 0, len(calls))
	for _, c := range calls {
		targets = append(targets, c.TargetID)
	}
	slices.Sort(targets)
	wantTargets := []string{"t-due", "t-null-last"}
	if !slices.Equal(targets, wantTargets) {
		t.Errorf("triggered targets = %v, want %v", targets, wantTargets)
	}

	wantNext := now.Add(5 * time.Minute)
	if last, next := readScheduleTimes(t, db, "due"); last == nil || !last.Equal(now) || next == nil || !next.Equal(wantNext) {
		t.Errorf("due last/next = %v/%v, want %s/%s", last, next, now, wantNext)
	}
	if last, next := readScheduleTimes(t, db, "null-last"); last == nil || !last.Equal(now) || next == nil || !next.Equal(wantNext) {
		t.Errorf("null-last last/next = %v/%v, want %s/%s", last, next, now, wantNext)
	}
	if last, next := readScheduleTimes(t, db, "null-none"); last != nil || next == nil || !next.Equal(wantNext) {
		t.Errorf("null-none last/next = %v/%v, want nil/%s", last, next, wantNext)
	}
	if _, next := readScheduleTimes(t, db, "disabled"); next == nil || !next.Equal(past) {
		t.Errorf("disabled nextRunAt changed")
	}
	if _, next := readScheduleTimes(t, db, "expired"); next == nil || !next.Equal(past) {
		t.Errorf("expired nextRunAt changed")
	}
	if logs := readLogs(t, db); len(logs) != 2 {
		t.Errorf("trigger logs = %d, want 2", len(logs))
	}
}

func TestScanDryRun(t *testing.T) {
	db := newTestSQLite(t)
	src := newSQLiteSource(db)
	now := fixedNow()
	past := now.Add(-time.Minute)
	insertSchedule(t, db, Schedule{ID: "due", TargetID: "t-due", Enabled: true, NextRunAt: &past})

	fake := &fakeTriggerer{}
	sched := NewScheduler(src, fake, discardLogger(), SchedulerOptions{Now: fixedNow, DryRun: true})

	stats, err := sched.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if stats.Due != 1 || stats.Succeeded != 0 {
		t.Errorf("Due/Succeeded = %d/%d, want 1/0", stats.Due, stats.Succeeded)
	}
	if calls := fake.Calls(); len(calls) != 0 {
		t.Errorf("dry run triggered %d schedules, want 0", len(calls))
	}
	if last, next := readScheduleTimes(t, db, "due"); last != nil || next == nil || !next.Equal(past) {
		t.Errorf("dry run modified schedule: last=%v next=%v", last, next)
	}
	if logs := readLogs(t, db); len(logs) != 0 {
		t.Errorf("dry run wrote %d logs, want 0", len(logs))
	}
}

type capturedRequest struct {
	Method        string
	Path          string
	Authorization string
	RequestFrom   string
	Question      string
}

type requestCapture struct {
	mu   sync.Mutex
	reqs []capturedRequest
}

func (c *requestCapture) add(r capturedRequest) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reqs = append(c.reqs, r)
}

func (c *requestCapture) all() []capturedRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]capturedRequest(nil), c.reqs...)
}

func newCaptureServer(t *testing.T, status int, response string) (*httptest.Server, *requestCapture) {
	t.Helper()
	capture := &requestCapture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		capture.add(capturedRequest{
			Method:        r.Method,
			Path:          r.URL.Path,
			Authorization: r.Header.Get("Authorization"),
			RequestFrom:   r.Header.Get("X-Request-From"),
			Question:      body["question"],
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(srv.Close)
	return srv, capture
}

func TestTriggerSuccessUpdatesScheduleAndLogs(t *testing.T) {
	db := newTestSQLite(t)
	src := newSQLiteSource(db)
	now := fixedNow()
	due := now.Add(-time.Minute)
	insertSchedule(t, db, Schedule{
		ID: "s1", TargetID: "target-1", Enabled: true, CronExpression: "*/5 * * * *",
		DefaultInput: "hello world", WorkspaceID: "ws-1", NextRunAt: &due,
	})

	srv, capture := newCaptureServer(t, http.StatusOK, `{"chatId":"chat-1"}`)
	sched := NewScheduler(src, NewHTTPTriggerer(srv.URL, "test-key", 5*time.Second), discardLogger(), SchedulerOptions{Now: fixedNow})

	stats, err := sched.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if stats.Succeeded != 1 || stats.Failed != 0 {
		t.Fatalf("Succeeded/Failed = %d/%d, want 1/0", stats.Succeeded, stats.Failed)
	}

	last, next := readScheduleTimes(t, db, "s1")
	if last == nil || !last.Equal(now) {
		t.Errorf("lastRunAt = %v, want %s", last, now)
	}
	if next == nil || !next.Equal(now.Add(5*time.Minute)) {
		t.Errorf("nextRunAt = %v, want %s", next, now.Add(5*time.Minute))
	}

	logs := readLogs(t, db)
	if len(logs) != 1 {
		t.Fatalf("trigger logs = %d, want 1", len(logs))
	}
	got := logs[0]
	if got.Status != statusSucceeded {
		t.Errorf("log status = %q, want %q", got.Status, statusSucceeded)
	}
	if got.Error != "" {
		t.Errorf("log error = %q, want empty", got.Error)
	}
	if got.ElapsedTimeMs < 0 {
		t.Errorf("elapsedTimeMs = %d, want >= 0", got.ElapsedTimeMs)
	}
	if got.ScheduleRecordID != "s1" || got.TargetID != "target-1" || got.WorkspaceID != "ws-1" {
		t.Errorf("log attribution = %+v", got)
	}
	if !got.ScheduledAt.Equal(now) {
		t.Errorf("log scheduledAt = %s, want %s", got.ScheduledAt, now)
	}

	reqs := capture.all()
	if len(reqs) != 1 {
		t.Fatalf("http requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != http.MethodPost {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/api/v1/prediction/target-1" {
		t.Errorf("path = %q", req.Path)
	}
	if req.Authorization != "Bearer test-key" {
		t.Errorf("Authorization = %q", req.Authorization)
	}
	if req.RequestFrom != "internal" {
		t.Errorf("X-Request-From = %q", req.RequestFrom)
	}
	if req.Question != "hello world" {
		t.Errorf("question = %q, want %q", req.Question, "hello world")
	}
}

func TestTriggerFailureLogsFailedAndAdvances(t *testing.T) {
	db := newTestSQLite(t)
	src := newSQLiteSource(db)
	now := fixedNow()
	due := now.Add(-time.Minute)
	oldLast := now.Add(-time.Hour)
	insertSchedule(t, db, Schedule{
		ID: "s1", TargetID: "target-1", Enabled: true, CronExpression: "*/5 * * * *",
		WorkspaceID: "ws-1", NextRunAt: &due, LastRunAt: &oldLast,
	})

	srv, _ := newCaptureServer(t, http.StatusInternalServerError, `{"error":"boom"}`)
	sched := NewScheduler(src, NewHTTPTriggerer(srv.URL, "", 5*time.Second), discardLogger(), SchedulerOptions{Now: fixedNow})

	stats, err := sched.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if stats.Failed != 1 || stats.Succeeded != 0 {
		t.Fatalf("Succeeded/Failed = %d/%d, want 0/1", stats.Succeeded, stats.Failed)
	}

	last, next := readScheduleTimes(t, db, "s1")
	if last == nil || !last.Equal(oldLast) {
		t.Errorf("lastRunAt = %v, want unchanged %s", last, oldLast)
	}
	if next == nil || !next.Equal(now.Add(5*time.Minute)) {
		t.Errorf("nextRunAt = %v, want advanced to %s", next, now.Add(5*time.Minute))
	}

	logs := readLogs(t, db)
	if len(logs) != 1 {
		t.Fatalf("trigger logs = %d, want 1", len(logs))
	}
	got := logs[0]
	if got.Status != statusFailed {
		t.Errorf("log status = %q, want %q", got.Status, statusFailed)
	}
	if got.Error == "" {
		t.Errorf("log error is empty, want HTTP failure text")
	}
	if !containsAll(got.Error, "500", "boom") {
		t.Errorf("log error = %q, want it to mention 500 and boom", got.Error)
	}
	if got.ElapsedTimeMs < 0 {
		t.Errorf("elapsedTimeMs = %d, want >= 0", got.ElapsedTimeMs)
	}
}

func TestTriggerUsesSpaceWhenNoInput(t *testing.T) {
	db := newTestSQLite(t)
	src := newSQLiteSource(db)
	now := fixedNow()
	due := now.Add(-time.Minute)
	insertSchedule(t, db, Schedule{ID: "s1", TargetID: "target-1", Enabled: true, NextRunAt: &due})

	srv, capture := newCaptureServer(t, http.StatusOK, `{}`)
	sched := NewScheduler(src, NewHTTPTriggerer(srv.URL, "", 5*time.Second), discardLogger(), SchedulerOptions{Now: fixedNow})
	if _, err := sched.Scan(context.Background()); err != nil {
		t.Fatalf("Scan: %v", err)
	}

	reqs := capture.all()
	if len(reqs) != 1 {
		t.Fatalf("http requests = %d, want 1", len(reqs))
	}
	if reqs[0].Question != " " {
		t.Errorf("question = %q, want a single space", reqs[0].Question)
	}
}

type concurrencyTriggerer struct {
	mu          sync.Mutex
	inFlight    int
	maxInFlight int
	calls       int
}

func (c *concurrencyTriggerer) Trigger(ctx context.Context, targetID, question string) error {
	c.mu.Lock()
	c.inFlight++
	c.calls++
	if c.inFlight > c.maxInFlight {
		c.maxInFlight = c.inFlight
	}
	c.mu.Unlock()

	time.Sleep(20 * time.Millisecond)

	c.mu.Lock()
	c.inFlight--
	c.mu.Unlock()
	return nil
}

func TestScanBoundedConcurrency(t *testing.T) {
	db := newTestSQLite(t)
	src := newSQLiteSource(db)
	now := fixedNow()
	due := now.Add(-time.Minute)
	for i := 0; i < 8; i++ {
		dueCopy := due
		insertSchedule(t, db, Schedule{
			ID:        newUUID(),
			TargetID:  "t",
			Enabled:   true,
			NextRunAt: &dueCopy,
		})
	}

	trig := &concurrencyTriggerer{}
	sched := NewScheduler(src, trig, discardLogger(), SchedulerOptions{Now: fixedNow, Concurrency: 4})
	stats, err := sched.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if stats.Succeeded != 8 {
		t.Errorf("Succeeded = %d, want 8", stats.Succeeded)
	}
	if trig.calls != 8 {
		t.Errorf("calls = %d, want 8", trig.calls)
	}
	if trig.maxInFlight > 4 {
		t.Errorf("max in-flight = %d, want <= 4", trig.maxInFlight)
	}
}

func TestJSONSourceScanAndRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schedules.json")
	content := `[
  {"id":"j-due","targetId":"t-j","cronExpression":"*/5 * * * *","timezone":"UTC","enabled":true,"scheduleInputMode":"text","defaultInput":"hi","nextRunAt":"2026-06-01T11:59:00Z","workspaceId":"ws"},
  {"id":"j-future","targetId":"t-f","cronExpression":"*/5 * * * *","timezone":"UTC","enabled":true,"nextRunAt":"2026-06-01T12:10:00Z","workspaceId":"ws"},
  {"id":"j-null","targetId":"t-n","cronExpression":"*/5 * * * *","timezone":"UTC","enabled":true,"workspaceId":"ws"},
  {"id":"j-disabled","targetId":"t-d","cronExpression":"*/5 * * * *","enabled":false,"nextRunAt":"2026-06-01T11:00:00Z","workspaceId":"ws"}
]`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write schedules: %v", err)
	}
	src, err := OpenJSONSource(path)
	if err != nil {
		t.Fatalf("OpenJSONSource: %v", err)
	}

	fake := &fakeTriggerer{}
	sched := NewScheduler(src, fake, discardLogger(), SchedulerOptions{Now: fixedNow})
	stats, err := sched.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if stats.Due != 1 || stats.Succeeded != 1 {
		t.Fatalf("Due/Succeeded = %d/%d, want 1/1", stats.Due, stats.Succeeded)
	}
	if calls := fake.Calls(); len(calls) != 1 || calls[0].TargetID != "t-j" {
		t.Fatalf("trigger calls = %+v, want only t-j", calls)
	}

	// The JSON file is rewritten with the advanced schedule state.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read schedules: %v", err)
	}
	var raw []jsonSchedule
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse schedules: %v", err)
	}
	byID := make(map[string]jsonSchedule, len(raw))
	for _, j := range raw {
		byID[j.ID] = j
	}
	wantNext := fixedNow().Add(5 * time.Minute)
	last, err := parseAnyTime(byID["j-due"].LastRunAt)
	if err != nil || last == nil || !last.Equal(fixedNow()) {
		t.Errorf("j-due lastRunAt = %v, want %s", last, fixedNow())
	}
	next, err := parseAnyTime(byID["j-due"].NextRunAt)
	if err != nil || next == nil || !next.Equal(wantNext) {
		t.Errorf("j-due nextRunAt = %v, want %s", next, wantNext)
	}
	next, err = parseAnyTime(byID["j-null"].NextRunAt)
	if err != nil || next == nil || !next.Equal(wantNext) {
		t.Errorf("j-null nextRunAt = %v, want %s", next, wantNext)
	}

	// Trigger logs are appended as JSON lines.
	logData, err := os.ReadFile(path + ".trigger-log.jsonl")
	if err != nil {
		t.Fatalf("read trigger log: %v", err)
	}
	var entry jsonLog
	if err := json.Unmarshal(logData, &entry); err != nil {
		t.Fatalf("parse trigger log: %v", err)
	}
	if entry.Status != statusSucceeded || entry.TargetID != "t-j" || entry.ScheduleRecordID != "j-due" {
		t.Errorf("trigger log = %+v", entry)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
