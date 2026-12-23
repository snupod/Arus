package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// defaultHTTPTimeout is the per-trigger timeout required for long-running
// agentflows.
const defaultHTTPTimeout = 120 * time.Second

// Triggerer fires one scheduled flow.
type Triggerer interface {
	Trigger(ctx context.Context, targetID, question string) error
}

// HTTPTriggerer calls the Arus prediction API.
type HTTPTriggerer struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewHTTPTriggerer builds a triggerer for baseURL. timeout <= 0 falls back to
// defaultHTTPTimeout.
func NewHTTPTriggerer(baseURL, apiKey string, timeout time.Duration) *HTTPTriggerer {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	return &HTTPTriggerer{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		client:  &http.Client{Timeout: timeout},
	}
}

// Trigger posts {"question": ...} to /api/v1/prediction/{targetID} with the
// internal headers. A non-2xx response is an error carrying a body snippet.
func (h *HTTPTriggerer) Trigger(ctx context.Context, targetID, question string) error {
	payload, err := json.Marshal(map[string]string{"question": question})
	if err != nil {
		return fmt.Errorf("encode prediction payload: %w", err)
	}

	endpoint := h.baseURL + "/api/v1/prediction/" + url.PathEscape(targetID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build prediction request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Request-From", "internal")
	if h.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+h.apiKey)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("prediction request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 500 {
			snippet = snippet[:500] + "..."
		}
		if snippet == "" {
			return fmt.Errorf("prediction request failed with HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("prediction request failed with HTTP %d: %s", resp.StatusCode, snippet)
	}
	return nil
}
