package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	upsertPathPrefix = "/api/v1/document-store/upsert/"
	storePathPrefix  = "/api/v1/document-store/store/"

	// maxResponseBody caps how much of a server response is read.
	maxResponseBody = 1 << 20
)

// UpsertRequest describes one document upload. Empty optional fields are not
// sent, so the server keeps the configuration it already has for them.
type UpsertRequest struct {
	StoreID  string
	FilePath string

	DocID         string
	LoaderName    string
	Loader        string
	Splitter      string
	VectorStore   string
	Embedding     string
	RecordManager string
	Metadata      string

	ReplaceExisting bool
}

// UpsertResult is the part of the server response the worker cares about.
type UpsertResult struct {
	DocID string `json:"docId"`
}

// Uploader talks to the Arus HTTP API.
type Uploader struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func (u *Uploader) httpClient() *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	return http.DefaultClient
}

func (u *Uploader) endpoint(prefix, id string) string {
	return strings.TrimRight(u.BaseURL, "/") + prefix + url.PathEscape(id)
}

func (u *Uploader) newRequest(ctx context.Context, method, endpoint string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+u.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "arus-ingest/"+version)
	return req, nil
}

// Upload sends one file to POST /api/v1/document-store/upsert/:storeId as a
// multipart form. The file part is named "files", matching the server's
// multer upload.array('files').
func (u *Uploader) Upload(ctx context.Context, req UpsertRequest) (UpsertResult, error) {
	var result UpsertResult

	fileMIME, err := mimeForFile(req.FilePath)
	if err != nil {
		return result, permanent(err)
	}

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	httpReq, err := u.newRequest(ctx, http.MethodPost, u.endpoint(upsertPathPrefix, req.StoreID), pr)
	if err != nil {
		pr.Close()
		return result, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())

	go func() {
		err := writeUpsertForm(mw, req, fileMIME)
		if closeErr := mw.Close(); err == nil {
			err = closeErr
		}
		pw.CloseWithError(err)
	}()

	resp, err := u.httpClient().Do(httpReq)
	if err != nil {
		pr.CloseWithError(err)
		return result, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return result, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return result, &HTTPError{StatusCode: resp.StatusCode, Status: resp.Status, Body: strings.TrimSpace(string(body))}
	}
	// The response shape is not part of the worker's contract; a missing
	// docId is fine.
	_ = json.Unmarshal(body, &result)
	return result, nil
}

// GetStore fetches GET /api/v1/document-store/store/:id so the worker can
// reuse an existing loader configuration.
func (u *Uploader) GetStore(ctx context.Context, storeID string) (*Store, error) {
	req, err := u.newRequest(ctx, http.MethodGet, u.endpoint(storePathPrefix, storeID), nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &HTTPError{StatusCode: resp.StatusCode, Status: resp.Status, Body: strings.TrimSpace(string(body))}
	}
	var store Store
	if err := json.Unmarshal(body, &store); err != nil {
		return nil, fmt.Errorf("parse document store response: %w", err)
	}
	return &store, nil
}

// Store is the subset of the document store DTO the worker uses.
type Store struct {
	ID                  string          `json:"id"`
	Loaders             []StoreLoader   `json:"loaders"`
	VectorStoreConfig   json.RawMessage `json:"vectorStoreConfig"`
	EmbeddingConfig     json.RawMessage `json:"embeddingConfig"`
	RecordManagerConfig json.RawMessage `json:"recordManagerConfig"`
}

// StoreLoader is one loader configuration saved in a document store.
type StoreLoader struct {
	ID         string `json:"id"`
	LoaderID   string `json:"loaderId"`
	LoaderName string `json:"loaderName"`
}

// HTTPError is a non-2xx response from the Arus server.
type HTTPError struct {
	StatusCode int
	Status     string
	Body       string
}

func (e *HTTPError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("HTTP %s", e.Status)
	}
	return fmt.Sprintf("HTTP %s: %s", e.Status, e.Body)
}

// permanentError marks a failure that retrying cannot fix.
type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

func permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// isPermanent reports whether a failure should not be retried.
func isPermanent(err error) bool {
	var pe *permanentError
	if errors.As(err, &pe) {
		return true
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch he.StatusCode {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge,
			http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
			return true
		}
	}
	return false
}

func writeUpsertForm(mw *multipart.Writer, req UpsertRequest, fileMIME string) error {
	fields := []struct{ name, value string }{
		{"docId", req.DocID},
		{"loaderName", req.LoaderName},
		{"loader", req.Loader},
		{"splitter", req.Splitter},
		{"vectorStore", req.VectorStore},
		{"embedding", req.Embedding},
		{"recordManager", req.RecordManager},
		{"metadata", req.Metadata},
		{"replaceExisting", strconv.FormatBool(req.ReplaceExisting)},
		{"createNewDocStore", "false"},
	}
	for _, f := range fields {
		if f.value == "" {
			continue
		}
		if err := mw.WriteField(f.name, f.value); err != nil {
			return err
		}
	}

	f, err := os.Open(req.FilePath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="files"; filename="%s"`, escapeQuotes(filepath.Base(req.FilePath))))
	h.Set("Content-Type", fileMIME)
	part, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, f); err != nil {
		return fmt.Errorf("write file part: %w", err)
	}
	return nil
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, `\"`)

func escapeQuotes(s string) string { return quoteEscaper.Replace(s) }

// mimeByExt mirrors the MIME type to extension mapping the Arus server uses to
// validate uploads (CVE-2025-61687 fix), so the declared part Content-Type
// always matches the file extension.
var mimeByExt = map[string]string{
	".txt":      "text/plain",
	".text":     "text/plain",
	".log":      "text/plain",
	".html":     "text/html",
	".htm":      "text/html",
	".css":      "text/css",
	".js":       "text/javascript",
	".xml":      "text/xml",
	".md":       "text/markdown",
	".markdown": "text/markdown",
	".pdf":      "application/pdf",
	".json":     "application/json",
	".csv":      "text/csv",
	".jsonl":    "application/jsonl",
	".yaml":     "text/yaml",
	".sql":      "application/sql",
	".doc":      "application/msword",
	".docx":     "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":      "application/vnd.ms-excel",
	".xlsx":     "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":      "application/vnd.ms-powerpoint",
	".pptx":     "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".rtf":      "application/rtf",
	".jpg":      "image/jpeg",
	".jpeg":     "image/jpeg",
	".png":      "image/png",
	".gif":      "image/gif",
	".webp":     "image/webp",
	".svg":      "image/svg+xml",
	".bmp":      "image/bmp",
	".tiff":     "image/tiff",
	".tif":      "image/tiff",
	".ico":      "image/x-icon",
	".avif":     "image/avif",
	".webm":     "video/webm",
	".m4a":      "audio/mp4",
	".mp3":      "audio/mpeg",
	".ogg":      "audio/ogg",
	".oga":      "audio/ogg",
	".wav":      "audio/wav",
	".aac":      "audio/aac",
	".flac":     "audio/flac",
	".mp4":      "video/mp4",
	".mov":      "video/quicktime",
	".avi":      "video/x-msvideo",
}

func mimeForFile(path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		return "", fmt.Errorf("file %q has no extension; the Arus server requires one", filepath.Base(path))
	}
	if m, ok := mimeByExt[ext]; ok {
		return m, nil
	}
	return "", fmt.Errorf("unsupported file extension %q for %q (supported: %s)", ext, filepath.Base(path), supportedExtensions())
}

func supportedExtensions() string {
	exts := make([]string, 0, len(mimeByExt))
	for ext := range mimeByExt {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	return strings.Join(exts, ", ")
}
