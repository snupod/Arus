package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrNoNextOccurrence is returned when a cron expression cannot match within
// the search horizon (5 years). A 5-year horizon covers leap-day schedules.
var ErrNoNextOccurrence = errors.New("no matching occurrence within the 5-year search horizon")

// maxSearchYears bounds how far ahead Next looks for a matching time.
const maxSearchYears = 5

// cronField is one parsed cron field: a set of allowed values.
type cronField struct {
	name   string
	values []bool
}

func (f *cronField) matches(v int) bool {
	return v >= 0 && v < len(f.values) && f.values[v]
}

// CronSchedule is a parsed 5-field (min hour dom month dow) or 6-field
// (sec min hour dom month dow) cron expression.
type CronSchedule struct {
	expr       string
	hasSeconds bool
	second     *cronField
	minute     *cronField
	hour       *cronField
	dom        *cronField
	month      *cronField
	dow        *cronField
}

// ParseCron parses a 5-field or 6-field cron expression. Supported syntax per
// field: "*", single values, ranges ("1-5"), lists ("1,3,5") and steps
// ("*/15", "0/10", "1-30/5"). Day-of-week accepts 0-7 where both 0 and 7 mean
// Sunday.
func ParseCron(expr string) (*CronSchedule, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 && len(fields) != 6 {
		return nil, fmt.Errorf("cron expression %q must have 5 or 6 fields, got %d", expr, len(fields))
	}

	c := &CronSchedule{expr: strings.Join(fields, " "), hasSeconds: len(fields) == 6}
	idx := 0
	var err error
	if c.hasSeconds {
		if c.second, err = parseCronField(fields[0], "second", 0, 59); err != nil {
			return nil, err
		}
		idx = 1
	} else if c.second, err = parseCronField("0", "second", 0, 59); err != nil {
		return nil, err
	}
	if c.minute, err = parseCronField(fields[idx], "minute", 0, 59); err != nil {
		return nil, err
	}
	if c.hour, err = parseCronField(fields[idx+1], "hour", 0, 23); err != nil {
		return nil, err
	}
	if c.dom, err = parseCronField(fields[idx+2], "day-of-month", 1, 31); err != nil {
		return nil, err
	}
	if c.month, err = parseCronField(fields[idx+3], "month", 1, 12); err != nil {
		return nil, err
	}
	if c.dow, err = parseCronField(fields[idx+4], "day-of-week", 0, 7); err != nil {
		return nil, err
	}
	return c, nil
}

func parseCronField(raw, name string, min, max int) (*cronField, error) {
	if raw == "" {
		return nil, fmt.Errorf("%s field is empty", name)
	}
	f := &cronField{name: name, values: make([]bool, max+1)}

	for _, part := range strings.Split(raw, ",") {
		if part == "" {
			return nil, fmt.Errorf("%s field %q contains an empty list item", name, raw)
		}

		base := part
		step := 1
		hasStep := false
		if i := strings.Index(part, "/"); i >= 0 {
			base = part[:i]
			stepStr := part[i+1:]
			n, err := strconv.Atoi(stepStr)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%s field %q has invalid step %q", name, raw, stepStr)
			}
			step = n
			hasStep = true
		}

		lo, hi := min, max
		switch {
		case base == "*":
			// full range
		case strings.Contains(base, "-"):
			bounds := strings.SplitN(base, "-", 2)
			a, errA := strconv.Atoi(bounds[0])
			b, errB := strconv.Atoi(bounds[1])
			if errA != nil || errB != nil {
				return nil, fmt.Errorf("%s field %q has invalid range %q", name, raw, base)
			}
			if a < min || b > max || a > b {
				return nil, fmt.Errorf("%s field %q range %q is outside [%d-%d]", name, raw, base, min, max)
			}
			lo, hi = a, b
		default:
			n, err := strconv.Atoi(base)
			if err != nil {
				return nil, fmt.Errorf("%s field %q has invalid value %q", name, raw, base)
			}
			if n < min || n > max {
				return nil, fmt.Errorf("%s field %q value %d is outside [%d-%d]", name, raw, n, min, max)
			}
			lo, hi = n, n
			if hasStep {
				// "a/n" means "a-max/n", mirroring common cron parsers.
				hi = max
			}
		}

		for v := lo; v <= hi; v += step {
			f.values[v] = true
		}
	}
	return f, nil
}

// Expression returns the normalized cron expression.
func (c *CronSchedule) Expression() string { return c.expr }

// HasSeconds reports whether the expression had a leading seconds field.
func (c *CronSchedule) HasSeconds() bool { return c.hasSeconds }

func (c *CronSchedule) dayMatches(t time.Time) bool {
	dow := int(t.Weekday())
	dowOK := c.dow.matches(dow) || (dow == 0 && c.dow.matches(7))
	// Both day-of-month and day-of-week must match, mirroring the Arus
	// server's computeNextRunAt implementation.
	return c.dom.matches(t.Day()) && dowOK
}

// Next returns the first occurrence strictly after the given time, evaluated
// on the wall clock of loc. It returns ErrNoNextOccurrence if nothing matches
// within maxSearchYears.
func (c *CronSchedule) Next(after time.Time, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}

	t := after.In(loc)
	if c.hasSeconds {
		t = t.Truncate(time.Second).Add(time.Second)
	} else {
		t = t.Truncate(time.Minute).Add(time.Minute)
	}
	limit := t.AddDate(maxSearchYears, 0, 0)

	for t.Before(limit) {
		switch {
		case !c.month.matches(int(t.Month())):
			t = ensureAfter(time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc), t, 24*time.Hour)
		case !c.dayMatches(t):
			t = ensureAfter(time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc), t, 24*time.Hour)
		case !c.hour.matches(t.Hour()):
			t = ensureAfter(time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, loc), t, time.Hour)
		case !c.minute.matches(t.Minute()):
			t = ensureAfter(time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()+1, 0, 0, loc), t, time.Minute)
		case !c.second.matches(t.Second()):
			t = t.Add(time.Second)
		default:
			return t, nil
		}
	}
	return time.Time{}, ErrNoNextOccurrence
}

// ensureAfter guards against time.Date normalizing a nonexistent local time
// (DST spring forward) backwards, which would otherwise loop forever.
func ensureAfter(candidate, current time.Time, fallback time.Duration) time.Time {
	if candidate.After(current) {
		return candidate
	}
	return current.Add(fallback)
}
