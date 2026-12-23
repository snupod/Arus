package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func candidateFor(t *testing.T, path string) candidate {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("abs %s: %v", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		t.Fatalf("stat %s: %v", abs, err)
	}
	return candidate{Path: abs, Size: info.Size(), Mtime: info.ModTime(), Key: FileKey(abs, info.Size(), info.ModTime())}
}

func newTestUploader(srv *httptest.Server) *Uploader {
	return &Uploader{BaseURL: srv.URL, APIKey: "key", HTTP: srv.Client()}
}

func TestParseConfig(t *testing.T) {
	baseEnv := map[string]string{
		"ARUS_INGEST_DIR":        "/env-dir",
		"ARUS_API_KEY":           "env-key",
		"ARUS_DOCUMENT_STORE_ID": "env-store",
	}

	tests := []struct {
		name    string
		args    []string
		env     map[string]string
		want    Config
		wantErr string
	}{
		{
			name: "defaults from env",
			env:  baseEnv,
			want: Config{
				Dir: "/env-dir", APIURL: defaultAPIURL, APIKey: "env-key", StoreID: "env-store",
				Interval: defaultInterval, StatePath: defaultStatePath,
				LoaderName: defaultLoaderName, LoaderConfig: "{}", Splitter: defaultSplitter, Metadata: defaultMetadata,
				MaxAttempts: defaultMaxAttempts, Timeout: defaultTimeout,
			},
		},
		{
			name: "flags override env",
			args: []string{"--dir", "flag-dir", "--interval", "2s", "--max-attempts", "2", "--metrics-addr", ":9091", "--once", "--verbose", "--replace-existing"},
			env: map[string]string{
				"ARUS_INGEST_DIR":          "/ignored",
				"ARUS_API_KEY":             "env-key",
				"ARUS_DOCUMENT_STORE_ID":   "env-store",
				"ARUS_INGEST_INTERVAL":     "30s",
				"ARUS_INGEST_MAX_ATTEMPTS": "9",
				"ARUS_INGEST_METRICS_ADDR": ":9999",
			},
			want: Config{
				Dir: "flag-dir", APIURL: defaultAPIURL, APIKey: "env-key", StoreID: "env-store",
				Interval: 2 * time.Second, StatePath: defaultStatePath, MetricsAddr: ":9091",
				LoaderName: defaultLoaderName, LoaderConfig: "{}", Splitter: defaultSplitter, Metadata: defaultMetadata,
				MaxAttempts: 2, Timeout: defaultTimeout,
				Once: true, Verbose: true, ReplaceExisting: true,
			},
		},
		{
			name:    "missing required flags",
			wantErr: "--dir",
		},
		{
			name: "invalid interval env",
			env: map[string]string{
				"ARUS_INGEST_DIR":        "/env-dir",
				"ARUS_API_KEY":           "env-key",
				"ARUS_DOCUMENT_STORE_ID": "env-store",
				"ARUS_INGEST_INTERVAL":   "abc",
			},
			wantErr: "ARUS_INGEST_INTERVAL",
		},
		{
			name:    "loader config must be an object",
			args:    []string{"--loader-config", "[]"},
			env:     baseEnv,
			wantErr: "JSON object",
		},
		{
			name:    "metadata must be valid JSON",
			args:    []string{"--metadata", "{"},
			env:     baseEnv,
			wantErr: "not valid JSON",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(key string) string { return tc.env[key] }
			cfg, err := parseConfig(tc.args, getenv, io.Discard)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got error %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(cfg, tc.want) {
				t.Errorf("config mismatch:\n got %+v\nwant %+v", cfg, tc.want)
			}
		})
	}
}

func TestParseConfigVersion(t *testing.T) {
	cfg, err := parseConfig([]string{"--version"}, func(string) string { return "" }, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.ShowVersion {
		t.Error("ShowVersion = false, want true")
	}
}

func TestFileKey(t *testing.T) {
	mtime := time.Unix(1_700_000_000, 0)
	base := FileKey("/docs/a.txt", 10, mtime)
	if got := FileKey("/docs/a.txt", 10, mtime); got != base {
		t.Errorf("same file version must produce the same key: %q != %q", got, base)
	}
	if got := FileKey("/docs/a.txt", 11, mtime); got == base {
		t.Error("size change must produce a different key")
	}
	if got := FileKey("/docs/a.txt", 10, mtime.Add(time.Second)); got == base {
		t.Error("mtime change must produce a different key")
	}
	if got := FileKey("/docs/b.txt", 10, mtime); got == base {
		t.Error("path change must produce a different key")
	}
}

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	state := NewState(path)
	state.Files["k1"] = FileRecord{
		Path:       `D:\docs\a.pdf`,
		Size:       10,
		MtimeNanos: 123,
		Done:       true,
		Attempts:   2,
		DocID:      "doc-1",
		UploadedAt: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC),
	}
	state.Files["k2"] = FileRecord{Path: "/tmp/b.txt", Size: 1, MtimeNanos: 2, Attempts: 1, LastError: "boom"}
	if err := state.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Version != stateVersion {
		t.Errorf("version = %d, want %d", loaded.Version, stateVersion)
	}
	if !reflect.DeepEqual(loaded.Files, state.Files) {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", loaded.Files, state.Files)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("leftover temp file %q after atomic save", entry.Name())
		}
	}

	missing, err := LoadState(filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatalf("load missing: %v", err)
	}
	if len(missing.Files) != 0 {
		t.Errorf("missing state file should load empty, got %d records", len(missing.Files))
	}

	bad := writeTestFile(t, dir, "bad.json", "{")
	if _, err := LoadState(bad); err == nil {
		t.Error("corrupt state file should return an error")
	}
}

func TestScanDir(t *testing.T) {
	root := t.TempDir()
	a := writeTestFile(t, root, "a.txt", "a")
	b := writeTestFile(t, root, filepath.Join("nested", "b.pdf"), "b")
	writeTestFile(t, root, ".arus-ingest-state.json", "{}")

	files, err := scanDir(root, func(path string) bool {
		return filepath.Base(path) == ".arus-ingest-state.json"
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	var got []string
	for _, f := range files {
		got = append(got, f.Path)
	}
	if want := []string{a, b}; !reflect.DeepEqual(got, want) {
		t.Errorf("scanned files = %v, want %v", got, want)
	}

	if _, err := scanDir(filepath.Join(root, "does-not-exist"), nil, nil); err == nil {
		t.Error("scanning a missing root should fail")
	}
}

func TestUploadMultipart(t *testing.T) {
	dir := t.TempDir()
	file := writeTestFile(t, dir, "sample.txt", "hello ingest")

	tests := []struct {
		name       string
		req        UpsertRequest
		wantFields map[string]string
	}{
		{
			name: "reuse existing loader",
			req:  UpsertRequest{StoreID: "store-1", FilePath: file, DocID: "loader-1", Metadata: "{}"},
			wantFields: map[string]string{
				"docId":             "loader-1",
				"metadata":          "{}",
				"replaceExisting":   "false",
				"createNewDocStore": "false",
			},
		},
		{
			name: "full loader configuration",
			req: UpsertRequest{
				StoreID:         "store-2",
				FilePath:        file,
				DocID:           "loader-2",
				LoaderName:      "My Loader",
				Loader:          `{"name":"textFile","config":{"x":1}}`,
				Splitter:        `{"name":"recursiveCharacterTextSplitter","config":{"chunkSize":500}}`,
				VectorStore:     `{"name":"memory","config":{}}`,
				Embedding:       `{"name":"openai","config":{}}`,
				RecordManager:   `{"name":"rm","config":{}}`,
				Metadata:        `{"source":"test"}`,
				ReplaceExisting: true,
			},
			wantFields: map[string]string{
				"docId":             "loader-2",
				"loaderName":        "My Loader",
				"loader":            `{"name":"textFile","config":{"x":1}}`,
				"splitter":          `{"name":"recursiveCharacterTextSplitter","config":{"chunkSize":500}}`,
				"vectorStore":       `{"name":"memory","config":{}}`,
				"embedding":         `{"name":"openai","config":{}}`,
				"recordManager":     `{"name":"rm","config":{}}`,
				"metadata":          `{"source":"test"}`,
				"replaceExisting":   "true",
				"createNewDocStore": "false",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			type captured struct {
				method, path, auth, contentType string
				fields                          map[string]string
				filename, fileContent           string
				fileContentType                 string
				err                             string
			}
			var mu sync.Mutex
			var got captured

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c := captured{
					method:      r.Method,
					path:        r.URL.Path,
					auth:        r.Header.Get("Authorization"),
					contentType: r.Header.Get("Content-Type"),
				}
				if err := r.ParseMultipartForm(10 << 20); err != nil {
					c.err = fmt.Sprintf("parse form: %v", err)
				} else {
					c.fields = map[string]string{}
					for k, v := range r.MultipartForm.Value {
						c.fields[k] = strings.Join(v, ",")
					}
					f, hdr, err := r.FormFile("files")
					if err != nil {
						c.err = fmt.Sprintf("file part: %v", err)
					} else {
						defer f.Close()
						content, _ := io.ReadAll(f)
						c.filename = hdr.Filename
						c.fileContentType = hdr.Header.Get("Content-Type")
						c.fileContent = string(content)
					}
				}
				mu.Lock()
				got = c
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"docId":"doc-42"}`)
			}))
			defer srv.Close()

			uploader := newTestUploader(srv)
			res, err := uploader.Upload(context.Background(), tc.req)
			if err != nil {
				t.Fatalf("upload: %v", err)
			}
			if res.DocID != "doc-42" {
				t.Errorf("docId = %q, want %q", res.DocID, "doc-42")
			}

			mu.Lock()
			defer mu.Unlock()
			if got.err != "" {
				t.Fatalf("server side: %s", got.err)
			}
			if got.method != http.MethodPost {
				t.Errorf("method = %q, want POST", got.method)
			}
			if want := "/api/v1/document-store/upsert/" + tc.req.StoreID; got.path != want {
				t.Errorf("path = %q, want %q", got.path, want)
			}
			if got.auth != "Bearer key" {
				t.Errorf("Authorization = %q, want %q", got.auth, "Bearer key")
			}
			if !strings.HasPrefix(got.contentType, "multipart/form-data; boundary=") {
				t.Errorf("Content-Type = %q, want multipart/form-data", got.contentType)
			}
			if !reflect.DeepEqual(got.fields, tc.wantFields) {
				t.Errorf("form fields mismatch:\n got %v\nwant %v", got.fields, tc.wantFields)
			}
			if got.filename != "sample.txt" {
				t.Errorf("file part filename = %q, want sample.txt", got.filename)
			}
			if got.fileContent != "hello ingest" {
				t.Errorf("file part content = %q, want %q", got.fileContent, "hello ingest")
			}
			if got.fileContentType != "text/plain" {
				t.Errorf("file part Content-Type = %q, want text/plain", got.fileContentType)
			}
		})
	}
}

func TestUploadHTTPError(t *testing.T) {
	tests := []struct {
		status   int
		wantPerm bool
	}{
		{status: http.StatusBadRequest, wantPerm: true},
		{status: http.StatusInternalServerError, wantPerm: false},
		{status: http.StatusTooManyRequests, wantPerm: false},
	}

	dir := t.TempDir()
	file := writeTestFile(t, dir, "sample.txt", "hello")

	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				io.WriteString(w, "boom")
			}))
			defer srv.Close()

			uploader := newTestUploader(srv)
			_, err := uploader.Upload(context.Background(), UpsertRequest{StoreID: "store-1", FilePath: file, Metadata: "{}"})
			if err == nil {
				t.Fatal("expected an error")
			}
			var httpErr *HTTPError
			if !errors.As(err, &httpErr) {
				t.Fatalf("error %v is not an *HTTPError", err)
			}
			if httpErr.StatusCode != tc.status {
				t.Errorf("status = %d, want %d", httpErr.StatusCode, tc.status)
			}
			if !strings.Contains(err.Error(), "boom") {
				t.Errorf("error %q should include the server body", err)
			}
			if got := isPermanent(err); got != tc.wantPerm {
				t.Errorf("isPermanent = %v, want %v", got, tc.wantPerm)
			}
		})
	}
}

func TestUploadUnsupportedExtension(t *testing.T) {
	dir := t.TempDir()
	file := writeTestFile(t, dir, "binary.exe", "x")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server must not be called for an unsupported extension")
	}))
	defer srv.Close()

	uploader := newTestUploader(srv)
	_, err := uploader.Upload(context.Background(), UpsertRequest{StoreID: "store-1", FilePath: file, Metadata: "{}"})
	if err == nil || !isPermanent(err) {
		t.Fatalf("expected a permanent error, got %v", err)
	}
}

func TestMimeForFile(t *testing.T) {
	tests := []struct {
		path    string
		want    string
		wantErr bool
	}{
		{path: "a.txt", want: "text/plain"},
		{path: "a.md", want: "text/markdown"},
		{path: "a.PDF", want: "application/pdf"},
		{path: "a.docx", want: "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{path: "a.jsonl", want: "application/jsonl"},
		{path: "a.yml", wantErr: true},
		{path: "no-extension", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			got, err := mimeForFile(tc.path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("mime = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProcess(t *testing.T) {
	tests := []struct {
		name         string
		statuses     []int
		runs         int
		cancel       bool
		wantRequests int
		wantRecord   bool
		wantDone     bool
		wantAttempts int
		wantLast     outcome
	}{
		{
			name:     "success marks the file done",
			statuses: []int{http.StatusOK}, runs: 1,
			wantRequests: 1, wantRecord: true, wantDone: true, wantAttempts: 1, wantLast: outcomeUploaded,
		},
		{
			name:     "already processed file is skipped",
			statuses: []int{http.StatusOK}, runs: 2,
			wantRequests: 1, wantRecord: true, wantDone: true, wantAttempts: 1, wantLast: outcomeSkipped,
		},
		{
			name:     "failed upload is retried and not marked done",
			statuses: []int{http.StatusInternalServerError, http.StatusOK}, runs: 2,
			wantRequests: 2, wantRecord: true, wantDone: true, wantAttempts: 2, wantLast: outcomeUploaded,
		},
		{
			name:     "failure alone leaves the file pending",
			statuses: []int{http.StatusInternalServerError}, runs: 1,
			wantRequests: 1, wantRecord: true, wantDone: false, wantAttempts: 1, wantLast: outcomeFailed,
		},
		{
			name:     "client error gives up immediately",
			statuses: []int{http.StatusBadRequest}, runs: 2,
			wantRequests: 1, wantRecord: true, wantDone: false, wantAttempts: 3, wantLast: outcomeSkipped,
		},
		{
			name:     "attempts are bounded",
			statuses: []int{http.StatusInternalServerError, http.StatusInternalServerError, http.StatusInternalServerError}, runs: 4,
			wantRequests: 3, wantRecord: true, wantDone: false, wantAttempts: 3, wantLast: outcomeSkipped,
		},
		{
			name:   "cancellation does not consume an attempt",
			cancel: true, runs: 1,
			wantRequests: 0, wantRecord: false, wantLast: outcomeCanceled,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := writeTestFile(t, dir, "doc.txt", "hello")
			c := candidateFor(t, file)
			statePath := filepath.Join(dir, "state.json")

			var mu sync.Mutex
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				idx := requests
				requests++
				mu.Unlock()

				status := http.StatusOK
				if idx < len(tc.statuses) {
					status = tc.statuses[idx]
				}
				w.WriteHeader(status)
				if status == http.StatusOK {
					io.WriteString(w, `{"docId":"doc-1"}`)
				} else {
					io.WriteString(w, "boom")
				}
			}))
			defer srv.Close()

			fixedNow := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			worker := &Worker{
				cfg:      Config{MaxAttempts: 3, Timeout: time.Minute, Metadata: "{}"},
				target:   Target{DocID: "loader-1"},
				state:    NewState(statePath),
				uploader: newTestUploader(srv),
				logger:   testLogger(),
				now:      func() time.Time { return fixedNow },
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				cancel()
			}

			last := outcomeSkipped
			for i := 0; i < tc.runs; i++ {
				last = worker.process(ctx, c)
			}
			if last != tc.wantLast {
				t.Errorf("last outcome = %s, want %s", last, tc.wantLast)
			}

			mu.Lock()
			gotRequests := requests
			mu.Unlock()
			if gotRequests != tc.wantRequests {
				t.Errorf("requests = %d, want %d", gotRequests, tc.wantRequests)
			}

			rec, ok := worker.state.Files[c.Key]
			if ok != tc.wantRecord {
				t.Fatalf("state record present = %v, want %v", ok, tc.wantRecord)
			}
			if ok {
				if rec.Done != tc.wantDone {
					t.Errorf("done = %v, want %v", rec.Done, tc.wantDone)
				}
				if rec.Attempts != tc.wantAttempts {
					t.Errorf("attempts = %d, want %d", rec.Attempts, tc.wantAttempts)
				}
				if tc.wantDone {
					if rec.DocID != "doc-1" {
						t.Errorf("doc_id = %q, want doc-1", rec.DocID)
					}
					if !rec.UploadedAt.Equal(fixedNow) {
						t.Errorf("uploaded_at = %v, want %v", rec.UploadedAt, fixedNow)
					}
				}
			}

			// The state must have been persisted, not just kept in memory.
			disk, err := LoadState(statePath)
			if err != nil {
				t.Fatalf("load state: %v", err)
			}
			diskRec, diskOK := disk.Files[c.Key]
			if diskOK != tc.wantRecord {
				t.Fatalf("persisted record present = %v, want %v", diskOK, tc.wantRecord)
			}
			if diskOK && diskRec.Done != tc.wantDone {
				t.Errorf("persisted done = %v, want %v", diskRec.Done, tc.wantDone)
			}
		})
	}
}

func TestResolveTarget(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		storeBody string // empty means the server must not be called
		want      Target
		wantErr   string
	}{
		{
			name: "explicit doc id wins",
			cfg:  Config{DocID: "loader-9"},
			want: Target{DocID: "loader-9"},
		},
		{
			name:      "reuse first store loader",
			cfg:       Config{StoreID: "store-1"},
			storeBody: `{"id":"store-1","loaders":[{"id":"loader-1","loaderName":"Plain Text"},{"id":"loader-2","loaderName":"PDF"}]}`,
			want:      Target{DocID: "loader-1"},
		},
		{
			name:      "assemble configuration for an empty store",
			cfg:       Config{StoreID: "store-1", LoaderName: "textFile", LoaderConfig: "{}", Splitter: defaultSplitter},
			storeBody: `{"id":"store-1","loaders":[],"vectorStoreConfig":{"name":"memory","config":{}},"embeddingConfig":{"name":"openai","config":{}},"recordManagerConfig":{"name":"rm","config":{}}}`,
			want: Target{
				Loader:        `{"config":{},"name":"textFile"}`,
				Splitter:      defaultSplitter,
				VectorStore:   `{"name":"memory","config":{}}`,
				Embedding:     `{"name":"openai","config":{}}`,
				RecordManager: `{"name":"rm","config":{}}`,
			},
		},
		{
			name:      "empty store without vector store fails",
			cfg:       Config{StoreID: "store-1", LoaderName: "textFile", LoaderConfig: "{}", Splitter: defaultSplitter},
			storeBody: `{"id":"store-1","loaders":[],"embeddingConfig":{"name":"openai","config":{}}}`,
			wantErr:   "vector store",
		},
		{
			name:      "invalid store response fails",
			cfg:       Config{StoreID: "store-1"},
			storeBody: "not json",
			wantErr:   "parse document store",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.storeBody == "" {
					t.Errorf("unexpected request to %s", r.URL.Path)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				if want := "/api/v1/document-store/store/" + tc.cfg.StoreID; r.URL.Path != want {
					t.Errorf("path = %q, want %q", r.URL.Path, want)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer key" {
					t.Errorf("Authorization = %q, want %q", got, "Bearer key")
				}
				io.WriteString(w, tc.storeBody)
			}))
			defer srv.Close()

			got, err := resolveTarget(context.Background(), newTestUploader(srv), tc.cfg, testLogger())
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got error %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("target mismatch:\n got %+v\nwant %+v", got, tc.want)
			}
		})
	}
}
