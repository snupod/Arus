package main

import (
	"io/fs"
	"path/filepath"
	"sort"
	"time"
)

// candidate is one regular file found during a scan.
type candidate struct {
	Path  string
	Size  int64
	Mtime time.Time
	Key   string
}

// scanDir walks root recursively and returns every regular file that is not
// filtered by skip. Walk errors below root are reported through onError and do
// not abort the scan; an unreadable root is returned as an error.
func scanDir(root string, skip func(string) bool, onError func(string, error)) ([]candidate, error) {
	var files []candidate
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			if onError != nil {
				onError(path, walkErr)
			}
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			if onError != nil {
				onError(path, err)
			}
			return nil
		}
		if skip != nil && skip(abs) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			if onError != nil {
				onError(path, err)
			}
			return nil
		}
		files = append(files, candidate{
			Path:  abs,
			Size:  info.Size(),
			Mtime: info.ModTime(),
			Key:   FileKey(abs, info.Size(), info.ModTime()),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}
