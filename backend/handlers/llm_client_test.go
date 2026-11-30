package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestLLMRequestsUseSignedURLPayloads(t *testing.T) {
	previousClient := llmHTTPClient
	t.Cleanup(func() { llmHTTPClient = previousClient })
	llmHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode LLM payload: %v", err)
		}
		status := http.StatusOK
		responseBody := ""
		switch r.URL.Path {
		case "/parse":
			if payload["resume_url"] != "https://account.r2.cloudflarestorage.com/private/resume.pdf?sig=x" {
				t.Errorf("unexpected parse payload: %#v", payload)
			}
			responseBody = "parsed resume"
		case "/ingest_kb":
			if payload["kb_url"] != "https://account.r2.cloudflarestorage.com/private/kb.pdf?sig=y" || payload["job_id"] != "job-123" {
				t.Errorf("unexpected ingest payload: %#v", payload)
			}
		default:
			t.Errorf("unexpected LLM path: %s", r.URL.Path)
			status = http.StatusNotFound
		}
		return &http.Response{
			StatusCode: status,
			Status:     http.StatusText(status),
			Body:       io.NopCloser(strings.NewReader(responseBody)),
			Header:     make(http.Header),
		}, nil
	})}
	t.Setenv("LLM_SERVER_URL", "http://llm.internal:5000")

	parsed, err := parseResume(context.Background(), "https://account.r2.cloudflarestorage.com/private/resume.pdf?sig=x")
	if err != nil || parsed != "parsed resume" {
		t.Fatalf("parseResume() = %q, %v", parsed, err)
	}
	if err := ingestKnowledgeBase(context.Background(), "https://account.r2.cloudflarestorage.com/private/kb.pdf?sig=y", "job-123"); err != nil {
		t.Fatalf("ingestKnowledgeBase() error = %v", err)
	}
}
