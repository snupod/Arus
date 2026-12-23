package main

import (
	"testing"
	"time"
)

func TestParseTimeString(t *testing.T) {
	cases := []struct {
		in      string
		want    string // RFC3339 in UTC, empty means nil
		wantErr bool
	}{
		{"2026-06-01 12:00:00.000", "2026-06-01T12:00:00Z", false}, // TypeORM SQLite format
		{"2026-06-01 12:00:00", "2026-06-01T12:00:00Z", false},
		{"2026-06-01T12:00:00Z", "2026-06-01T12:00:00Z", false},
		{"2026-06-01T12:00:00+02:00", "2026-06-01T10:00:00Z", false},
		{"2026-06-01", "2026-06-01T00:00:00Z", false},
		{"", "", false},
		{"not-a-date", "", true},
	}
	for _, tc := range cases {
		got, err := parseTimeString(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseTimeString(%q) expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseTimeString(%q): %v", tc.in, err)
			continue
		}
		if tc.want == "" {
			if got != nil {
				t.Errorf("parseTimeString(%q) = %v, want nil", tc.in, got)
			}
			continue
		}
		if got == nil || got.Format(time.RFC3339) != tc.want {
			t.Errorf("parseTimeString(%q) = %v, want %s", tc.in, got, tc.want)
		}
		if got != nil && got.Location() != time.UTC {
			t.Errorf("parseTimeString(%q) location = %v, want UTC", tc.in, got.Location())
		}
	}
}

func TestEpochToTime(t *testing.T) {
	seconds := epochToTime(1_700_000_000)
	millis := epochToTime(1_700_000_000_000)
	if !seconds.Equal(*millis) {
		t.Errorf("seconds %s != millis %s", seconds, millis)
	}
	if seconds.UTC().Format(time.RFC3339) != "2023-11-14T22:13:20Z" {
		t.Errorf("epochToTime = %s", seconds.UTC().Format(time.RFC3339))
	}
}

func TestToBool(t *testing.T) {
	truthy := []any{true, int64(1), float64(1), "1", "true", "TRUE", []byte("true")}
	for _, v := range truthy {
		if !toBool(v) {
			t.Errorf("toBool(%v) = false, want true", v)
		}
	}
	falsy := []any{nil, false, int64(0), float64(0), "0", "false", "no", "", []byte("0")}
	for _, v := range falsy {
		if toBool(v) {
			t.Errorf("toBool(%v) = true, want false", v)
		}
	}
}

func TestFormatDBTimeRoundTrip(t *testing.T) {
	original := time.Date(2026, 6, 1, 12, 0, 0, 123_000_000, time.UTC)
	formatted := formatDBTime(original)
	if formatted != "2026-06-01 12:00:00.123" {
		t.Fatalf("formatDBTime = %q", formatted)
	}
	parsed, err := parseTimeString(formatted)
	if err != nil || parsed == nil {
		t.Fatalf("parseTimeString: %v", err)
	}
	if !parsed.Equal(original) {
		t.Errorf("round trip = %s, want %s", parsed, original)
	}
}
