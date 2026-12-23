package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const stateVersion = 1

// FileRecord is the remembered outcome for one file version. A file version is
// identified by its absolute path, size and modification time, so editing a
// file makes it a new entry that gets ingested again.
type FileRecord struct {
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	MtimeNanos int64     `json:"mtime_nanos"`
	Done       bool      `json:"done"`
	Attempts   int       `json:"attempts,omitempty"`
	DocID      string    `json:"doc_id,omitempty"`
	UploadedAt time.Time `json:"uploaded_at,omitzero"`
	LastError  string    `json:"last_error,omitempty"`
}

// State is the persisted set of processed files, keyed by FileKey.
type State struct {
	Version int                   `json:"version"`
	Files   map[string]FileRecord `json:"files"`

	path string
}

// FileKey identifies one version of a file by absolute path, size and mtime.
func FileKey(absPath string, size int64, mtime time.Time) string {
	return fmt.Sprintf("%s|%d|%d", absPath, size, mtime.UnixNano())
}

// NewState returns an empty in-memory state bound to path.
func NewState(path string) *State {
	return &State{Version: stateVersion, Files: map[string]FileRecord{}, path: path}
}

// LoadState reads the state file, returning an empty state if it does not exist.
func LoadState(path string) (*State, error) {
	s := NewState(path)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("read state file: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parse state file %s: %w", path, err)
	}
	s.path = path
	if s.Files == nil {
		s.Files = map[string]FileRecord{}
	}
	if s.Version == 0 {
		s.Version = stateVersion
	}
	return s, nil
}

// Save writes the state atomically: a temp file in the same directory is
// written, synced and then renamed over the target.
func (s *State) Save() error {
	if s.path == "" {
		return errors.New("state file path is empty")
	}
	s.Version = stateVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(s.path, data)
}

// Prune drops records whose file version no longer exists on disk: files that
// were deleted, or entries superseded because the file changed.
func (s *State) Prune(present []candidate) int {
	keep := make(map[string]struct{}, len(present))
	for _, c := range present {
		keep[c.Key] = struct{}{}
	}
	removed := 0
	for key, rec := range s.Files {
		if _, ok := keep[key]; ok {
			continue
		}
		if _, err := os.Stat(rec.Path); err == nil || errors.Is(err, fs.ErrNotExist) {
			delete(s.Files, key)
			removed++
		}
	}
	return removed
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace state file: %w", err)
	}
	return nil
}
