package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// JSONSource is a file-backed schedule store used for tests, local tooling,
// and as a fallback when the SQLite driver cannot be fetched. Schedules are
// read from and rewritten to a JSON array; trigger logs are appended as JSON
// lines to "<file>.trigger-log.jsonl".
type JSONSource struct {
	path string
	mu   sync.Mutex
}

// jsonSchedule is the on-disk shape. Date fields stay as `any` so both strings
// and epoch numbers are accepted on input, and are written back as RFC 3339.
type jsonSchedule struct {
	ID                string `json:"id"`
	TriggerType       string `json:"triggerType,omitempty"`
	TargetID          string `json:"targetId"`
	NodeID            string `json:"nodeId,omitempty"`
	CronExpression    string `json:"cronExpression"`
	Timezone          string `json:"timezone,omitempty"`
	Enabled           any    `json:"enabled,omitempty"`
	ScheduleInputMode string `json:"scheduleInputMode,omitempty"`
	DefaultInput      string `json:"defaultInput,omitempty"`
	DefaultForm       string `json:"defaultForm,omitempty"`
	LastRunAt         any    `json:"lastRunAt,omitempty"`
	NextRunAt         any    `json:"nextRunAt,omitempty"`
	EndDate           any    `json:"endDate,omitempty"`
	WorkspaceID       string `json:"workspaceId,omitempty"`
	CreatedDate       any    `json:"createdDate,omitempty"`
	UpdatedDate       any    `json:"updatedDate,omitempty"`
}

// OpenJSONSource opens (and validates) a JSON schedule file.
func OpenJSONSource(path string) (*JSONSource, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open json schedules %q: %w", path, err)
	}
	s := &JSONSource{path: path}
	if _, err := s.read(); err != nil {
		return nil, err
	}
	return s, nil
}

// read loads and parses the file. Callers must hold s.mu.
func (s *JSONSource) read() ([]Schedule, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, fmt.Errorf("read json schedules %q: %w", s.path, err)
	}
	var raw []jsonSchedule
	if len(data) > 0 {
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("parse json schedules %q: %w", s.path, err)
		}
	}
	schedules := make([]Schedule, 0, len(raw))
	for _, j := range raw {
		sch, err := j.toSchedule()
		if err != nil {
			return nil, err
		}
		schedules = append(schedules, sch)
	}
	return schedules, nil
}

// write atomically replaces the file. Callers must hold s.mu.
func (s *JSONSource) write(schedules []Schedule) error {
	out := make([]jsonSchedule, 0, len(schedules))
	for _, sch := range schedules {
		out = append(out, scheduleToJSON(sch))
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("encode json schedules: %w", err)
	}
	data = append(data, '\n')

	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write json schedules %q: %w", tmp, err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("replace json schedules %q: %w", s.path, err)
	}
	return nil
}

func (s *JSONSource) EnabledAgentflowSchedules(ctx context.Context) ([]Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.read()
	if err != nil {
		return nil, err
	}
	var enabled []Schedule
	for _, sch := range all {
		if sch.Enabled && sch.TriggerType == triggerTypeAgentflow {
			enabled = append(enabled, sch)
		}
	}
	return enabled, nil
}

func (s *JSONSource) SetNextRunAt(ctx context.Context, id string, next time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	schedules, err := s.read()
	if err != nil {
		return err
	}
	for i := range schedules {
		if schedules[i].ID == id {
			nextCopy := next
			schedules[i].NextRunAt = &nextCopy
			return s.write(schedules)
		}
	}
	return fmt.Errorf("schedule %q not found in %s", id, s.path)
}

func (s *JSONSource) RecordRun(ctx context.Context, run RunResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	schedules, err := s.read()
	if err != nil {
		return err
	}
	found := false
	for i := range schedules {
		if schedules[i].ID != run.ScheduleID {
			continue
		}
		found = true
		if run.LastRunAt != nil {
			last := *run.LastRunAt
			schedules[i].LastRunAt = &last
		}
		next := run.NextRunAt
		schedules[i].NextRunAt = &next
		schedules[i].UpdatedDate = run.Log.CreatedDate
		break
	}
	if !found {
		return fmt.Errorf("schedule %q not found in %s", run.ScheduleID, s.path)
	}
	if err := s.write(schedules); err != nil {
		return err
	}

	line, err := json.Marshal(jsonLogFrom(run.Log))
	if err != nil {
		return fmt.Errorf("encode trigger log: %w", err)
	}
	f, err := os.OpenFile(s.path+".trigger-log.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open trigger log: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return fmt.Errorf("append trigger log: %w", err)
	}
	return f.Close()
}

func (s *JSONSource) Close() error { return nil }

func (j jsonSchedule) toSchedule() (Schedule, error) {
	sch := Schedule{
		ID:                j.ID,
		TriggerType:       j.TriggerType,
		TargetID:          j.TargetID,
		NodeID:            j.NodeID,
		CronExpression:    j.CronExpression,
		Timezone:          j.Timezone,
		ScheduleInputMode: j.ScheduleInputMode,
		DefaultInput:      j.DefaultInput,
		DefaultForm:       j.DefaultForm,
		WorkspaceID:       j.WorkspaceID,
	}
	if sch.TriggerType == "" {
		sch.TriggerType = triggerTypeAgentflow
	}
	if sch.Timezone == "" {
		sch.Timezone = "UTC"
	}
	sch.Enabled = true
	if j.Enabled != nil {
		sch.Enabled = toBool(j.Enabled)
	}

	var err error
	if sch.LastRunAt, err = parseAnyTime(j.LastRunAt); err != nil {
		return Schedule{}, fmt.Errorf("schedule %s lastRunAt: %w", j.ID, err)
	}
	if sch.NextRunAt, err = parseAnyTime(j.NextRunAt); err != nil {
		return Schedule{}, fmt.Errorf("schedule %s nextRunAt: %w", j.ID, err)
	}
	if sch.EndDate, err = parseAnyTime(j.EndDate); err != nil {
		return Schedule{}, fmt.Errorf("schedule %s endDate: %w", j.ID, err)
	}
	if t, err := parseAnyTime(j.CreatedDate); err == nil && t != nil {
		sch.CreatedDate = *t
	}
	if t, err := parseAnyTime(j.UpdatedDate); err == nil && t != nil {
		sch.UpdatedDate = *t
	}
	return sch, nil
}

func scheduleToJSON(sch Schedule) jsonSchedule {
	out := jsonSchedule{
		ID:                sch.ID,
		TriggerType:       sch.TriggerType,
		TargetID:          sch.TargetID,
		NodeID:            sch.NodeID,
		CronExpression:    sch.CronExpression,
		Timezone:          sch.Timezone,
		Enabled:           sch.Enabled,
		ScheduleInputMode: sch.ScheduleInputMode,
		DefaultInput:      sch.DefaultInput,
		DefaultForm:       sch.DefaultForm,
		WorkspaceID:       sch.WorkspaceID,
	}
	if sch.LastRunAt != nil {
		out.LastRunAt = formatJSONTime(*sch.LastRunAt)
	}
	if sch.NextRunAt != nil {
		out.NextRunAt = formatJSONTime(*sch.NextRunAt)
	}
	if sch.EndDate != nil {
		out.EndDate = formatJSONTime(*sch.EndDate)
	}
	if !sch.CreatedDate.IsZero() {
		out.CreatedDate = formatJSONTime(sch.CreatedDate)
	}
	if !sch.UpdatedDate.IsZero() {
		out.UpdatedDate = formatJSONTime(sch.UpdatedDate)
	}
	return out
}

type jsonLog struct {
	ID               string `json:"id"`
	ScheduleRecordID string `json:"scheduleRecordId"`
	TriggerType      string `json:"triggerType"`
	TargetID         string `json:"targetId"`
	ExecutionID      string `json:"executionId,omitempty"`
	Status           string `json:"status"`
	Error            string `json:"error,omitempty"`
	ElapsedTimeMs    int64  `json:"elapsedTimeMs"`
	ScheduledAt      string `json:"scheduledAt"`
	WorkspaceID      string `json:"workspaceId"`
	CreatedDate      string `json:"createdDate"`
}

func jsonLogFrom(log TriggerLog) jsonLog {
	return jsonLog{
		ID:               log.ID,
		ScheduleRecordID: log.ScheduleRecordID,
		TriggerType:      log.TriggerType,
		TargetID:         log.TargetID,
		ExecutionID:      log.ExecutionID,
		Status:           log.Status,
		Error:            log.Error,
		ElapsedTimeMs:    log.ElapsedTimeMs,
		ScheduledAt:      formatJSONTime(log.ScheduledAt),
		WorkspaceID:      log.WorkspaceID,
		CreatedDate:      formatJSONTime(log.CreatedDate),
	}
}
