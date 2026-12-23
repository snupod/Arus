package main

import (
	"errors"
	"testing"
	"time"
)

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load location %q: %v", name, err)
	}
	return loc
}

func TestParseCronFields(t *testing.T) {
	cases := []struct {
		expr       string
		hasSeconds bool
		wantExpr   string
	}{
		{"* * * * *", false, "* * * * *"},
		{"  */5   0  * * 1-5 ", false, "*/5 0 * * 1-5"},
		{"*/15 * * * * *", true, "*/15 * * * * *"},
		{"0 0 0 1 1 0", true, "0 0 0 1 1 0"},
	}
	for _, tc := range cases {
		c, err := ParseCron(tc.expr)
		if err != nil {
			t.Fatalf("ParseCron(%q): %v", tc.expr, err)
		}
		if c.HasSeconds() != tc.hasSeconds {
			t.Errorf("ParseCron(%q).HasSeconds() = %v, want %v", tc.expr, c.HasSeconds(), tc.hasSeconds)
		}
		if c.Expression() != tc.wantExpr {
			t.Errorf("ParseCron(%q).Expression() = %q, want %q", tc.expr, c.Expression(), tc.wantExpr)
		}
	}
}

func TestParseCronInvalid(t *testing.T) {
	expressions := []string{
		"",
		"* * * *",
		"* * * * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 0 *",
		"* * * 13 *",
		"* * * * 8",
		"*/0 * * * *",
		"5-1 * * * *",
		"a * * * *",
		"1,,2 * * * *",
		"1/ * * * *",
		"-1 * * * *",
		"1-60 * * * *",
	}
	for _, expr := range expressions {
		if _, err := ParseCron(expr); err == nil {
			t.Errorf("ParseCron(%q) expected error, got nil", expr)
		}
	}
}

func TestCronNext(t *testing.T) {
	utc := time.UTC
	ny := mustLoadLocation(t, "America/New_York")
	tokyo := mustLoadLocation(t, "Asia/Tokyo")
	london := mustLoadLocation(t, "Europe/London")

	cases := []struct {
		name    string
		expr    string
		after   time.Time
		loc     *time.Location
		want    time.Time
		wantErr bool
	}{
		{
			name:  "every minute",
			expr:  "* * * * *",
			after: time.Date(2026, 1, 2, 3, 4, 30, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 2, 3, 5, 0, 0, utc),
		},
		{
			name:  "every 15 minutes",
			expr:  "*/15 * * * *",
			after: time.Date(2026, 1, 2, 3, 4, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 2, 3, 15, 0, 0, utc),
		},
		{
			name:  "strictly after exact match",
			expr:  "0 * * * *",
			after: time.Date(2026, 1, 2, 3, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 2, 4, 0, 0, 0, utc),
		},
		{
			name:  "hour step with range",
			expr:  "0 */6 * * *",
			after: time.Date(2026, 1, 2, 7, 10, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 2, 12, 0, 0, 0, utc),
		},
		{
			name:  "weekdays at 9",
			expr:  "0 9 * * 1-5",
			after: time.Date(2026, 1, 2, 10, 0, 0, 0, utc), // Friday
			loc:   utc,
			want:  time.Date(2026, 1, 5, 9, 0, 0, 0, utc), // Monday
		},
		{
			name:  "sunday as 7",
			expr:  "0 0 * * 7",
			after: time.Date(2026, 1, 1, 12, 0, 0, 0, utc), // Thursday
			loc:   utc,
			want:  time.Date(2026, 1, 4, 0, 0, 0, 0, utc),
		},
		{
			name:  "sunday as 0",
			expr:  "0 0 * * 0",
			after: time.Date(2026, 1, 1, 12, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 4, 0, 0, 0, 0, utc),
		},
		{
			name:  "lists ranges and steps",
			expr:  "5,10-12,*/20 3 * * *",
			after: time.Date(2026, 1, 1, 3, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 1, 3, 5, 0, 0, utc),
		},
		{
			name:  "lists ranges and steps later",
			expr:  "5,10-12,*/20 3 * * *",
			after: time.Date(2026, 1, 1, 3, 20, 30, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 1, 3, 40, 0, 0, utc),
		},
		{
			name:  "month restriction",
			expr:  "0 0 1 6 *",
			after: time.Date(2026, 1, 15, 0, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 6, 1, 0, 0, 0, 0, utc),
		},
		{
			name:  "leap day",
			expr:  "0 0 29 2 *",
			after: time.Date(2025, 3, 1, 0, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2028, 2, 29, 0, 0, 0, 0, utc),
		},
		{
			name:    "impossible date",
			expr:    "0 0 31 2 *",
			after:   time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			loc:     utc,
			wantErr: true,
		},
		{
			name:  "day-of-month and day-of-week both match (Arus semantics)",
			expr:  "0 0 1 * 1",
			after: time.Date(2026, 1, 1, 0, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 6, 1, 0, 0, 0, 0, utc), // Monday June 1
		},
		{
			name:  "six fields every 15 seconds",
			expr:  "*/15 * * * * *",
			after: time.Date(2026, 1, 1, 12, 0, 7, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 1, 12, 0, 15, 0, utc),
		},
		{
			name:  "six fields second and minute",
			expr:  "30 2 * * * *",
			after: time.Date(2026, 1, 1, 12, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 1, 12, 2, 30, 0, utc),
		},
		{
			name:  "six fields daily midnight",
			expr:  "0 0 0 * * *",
			after: time.Date(2026, 1, 1, 12, 0, 0, 0, utc),
			loc:   utc,
			want:  time.Date(2026, 1, 2, 0, 0, 0, 0, utc),
		},
		{
			name:  "spring forward skips nonexistent local time",
			expr:  "30 2 * * *",
			after: time.Date(2026, 3, 8, 1, 0, 0, 0, ny), // DST starts 2026-03-08
			loc:   ny,
			want:  time.Date(2026, 3, 9, 2, 30, 0, 0, ny),
		},
		{
			name:  "tokyo next midnight",
			expr:  "0 0 * * *",
			after: time.Date(2026, 1, 1, 15, 30, 0, 0, utc), // Jan 2 00:30 JST
			loc:   tokyo,
			want:  time.Date(2026, 1, 3, 0, 0, 0, 0, tokyo),
		},
		{
			name:  "london across spring forward",
			expr:  "0 9 * * *",
			after: time.Date(2026, 3, 28, 12, 0, 0, 0, utc), // day before DST starts
			loc:   london,
			want:  time.Date(2026, 3, 29, 9, 0, 0, 0, london), // 08:00 UTC
		},
		{
			name:  "nil location defaults to UTC",
			expr:  "0 12 * * *",
			after: time.Date(2026, 1, 1, 13, 0, 0, 0, utc),
			loc:   nil,
			want:  time.Date(2026, 1, 2, 12, 0, 0, 0, utc),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := ParseCron(tc.expr)
			if err != nil {
				t.Fatalf("ParseCron(%q): %v", tc.expr, err)
			}
			got, err := c.Next(tc.after, tc.loc)
			if tc.wantErr {
				if !errors.Is(err, ErrNoNextOccurrence) {
					t.Fatalf("Next() error = %v, want ErrNoNextOccurrence", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Next() error: %v", err)
			}
			if !got.Equal(tc.want) {
				wantLoc := tc.loc
				if wantLoc == nil {
					wantLoc = time.UTC
				}
				t.Fatalf("Next() = %s (%s), want %s (%s)",
					got.Format(time.RFC3339), got.In(wantLoc).Format("2006-01-02 15:04:05 MST"),
					tc.want.Format(time.RFC3339), tc.want.Format("2006-01-02 15:04:05 MST"))
			}
			if tc.loc != nil && got.Location() != tc.loc {
				t.Errorf("Next() location = %v, want %v", got.Location(), tc.loc)
			}
		})
	}
}

func TestCronNextDSTFallBack(t *testing.T) {
	ny := mustLoadLocation(t, "America/New_York")
	c, err := ParseCron("30 1 * * *")
	if err != nil {
		t.Fatalf("ParseCron: %v", err)
	}

	after := time.Date(2026, 11, 1, 0, 0, 0, 0, ny) // DST ends 2026-11-01
	got, err := c.Next(after, ny)
	if err != nil {
		t.Fatalf("Next() error: %v", err)
	}
	if got.Format("2006-01-02 15:04:05") != "2026-11-01 01:30:00" {
		t.Fatalf("Next() local time = %s, want 2026-11-01 01:30:00", got.Format("2006-01-02 15:04:05"))
	}
	// 01:30 happens twice on that day; either instant is correct.
	first := time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)
	second := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC)
	if !got.Equal(first) && !got.Equal(second) {
		t.Fatalf("Next() = %s, want one of the two 01:30 occurrences", got.UTC().Format(time.RFC3339))
	}

	// Just after the first occurrence the repeated hour is not re-fired;
	// the next match is the following day.
	afterFirst := first.Add(time.Second)
	got, err = c.Next(afterFirst, ny)
	if err != nil {
		t.Fatalf("Next() error: %v", err)
	}
	if got.Format("2006-01-02 15:04") != "2026-11-02 01:30" {
		t.Fatalf("Next() = %s, want 2026-11-02 01:30 local", got.Format("2006-01-02 15:04 MST"))
	}
}
