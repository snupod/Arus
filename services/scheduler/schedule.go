package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	triggerTypeAgentflow = "AGENTFLOW"

	statusSucceeded = "SUCCEEDED"
	statusFailed    = "FAILED"
)

// dbTimeLayout is the format TypeORM's SQLite driver writes for datetime
// columns ("YYYY-MM-DD HH:mm:ss.SSS", always UTC).
const dbTimeLayout = "2006-01-02 15:04:05.000"

// Schedule mirrors the subset of the schedule_record table the scheduler uses.
type Schedule struct {
	ID                string
	TriggerType       string
	TargetID          string
	NodeID            string
	CronExpression    string
	Timezone          string
	Enabled           bool
	ScheduleInputMode string
	DefaultInput      string
	DefaultForm       string
	LastRunAt         *time.Time
	NextRunAt         *time.Time
	EndDate           *time.Time
	WorkspaceID       string
	CreatedDate       time.Time
	UpdatedDate       time.Time
}

// TriggerLog mirrors the schedule_trigger_log table.
type TriggerLog struct {
	ID               string
	ScheduleRecordID string
	TriggerType      string
	TargetID         string
	ExecutionID      string
	Status           string
	Error            string
	ElapsedTimeMs    int64
	ScheduledAt      time.Time
	WorkspaceID      string
	CreatedDate      time.Time
}

// RunResult is persisted atomically by a Source after one trigger attempt.
type RunResult struct {
	ScheduleID string
	// LastRunAt is only set for successful runs; on failure the previous
	// value is kept while NextRunAt is still advanced.
	LastRunAt *time.Time
	NextRunAt time.Time
	Log       TriggerLog
}

var timeLayouts = []string{
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

// parseTimeString accepts the timestamp formats found in the Arus SQLite
// database (TypeORM writes naive UTC) and in JSON schedule files (RFC 3339 or
// epoch milliseconds). Naive strings are interpreted as UTC.
func parseTimeString(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			t = t.UTC()
			return &t, nil
		}
	}
	return nil, fmt.Errorf("unrecognized timestamp %q", s)
}

// parseAnyTime converts a database or JSON value into a UTC time.
func parseAnyTime(v any) (*time.Time, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		t := x.UTC()
		return &t, nil
	case string:
		return parseTimeString(x)
	case []byte:
		return parseTimeString(string(x))
	case int64:
		return epochToTime(x), nil
	case float64:
		return epochToTime(int64(x)), nil
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return nil, fmt.Errorf("invalid numeric timestamp %q: %w", x.String(), err)
		}
		return epochToTime(n), nil
	default:
		return nil, fmt.Errorf("unsupported timestamp value of type %T", v)
	}
}

// epochToTime guesses seconds vs milliseconds by magnitude.
func epochToTime(n int64) *time.Time {
	var t time.Time
	if n >= 1e12 || n <= -1e12 {
		t = time.UnixMilli(n)
	} else {
		t = time.Unix(n, 0)
	}
	t = t.UTC()
	return &t
}

// formatDBTime renders a time the way TypeORM expects to read it back.
func formatDBTime(t time.Time) string {
	return t.UTC().Format(dbTimeLayout)
}

// formatJSONTime renders a time for JSON schedule files.
func formatJSONTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// toBool normalizes SQLite booleans (0/1, "0"/"1", "true"/"false") and JSON
// booleans into a Go bool.
func toBool(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case int:
		return x != 0
	case float64:
		return x != 0
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "yes", "on":
			return true
		default:
			if n, err := strconv.ParseFloat(x, 64); err == nil {
				return n != 0
			}
			return false
		}
	case []byte:
		return toBool(string(x))
	default:
		return false
	}
}

// loadLocation resolves an IANA timezone, defaulting to UTC.
func loadLocation(tz string) (*time.Location, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" || strings.EqualFold(tz, "UTC") {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return loc, nil
}

// newUUID returns a random RFC 4122 version 4 UUID.
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand is expected to always work; keep a last-resort unique id.
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
