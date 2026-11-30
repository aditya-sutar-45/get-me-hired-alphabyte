package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const signedURLLifetime = 10 * time.Minute

var llmHTTPClient = &http.Client{Timeout: 2 * time.Minute}

func llmServerURL() string {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("LLM_SERVER_URL")), "/")
	if baseURL == "" {
		return "http://localhost:5000"
	}
	return baseURL
}

func postLLM(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	baseURL := llmServerURL()
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("invalid LLM_SERVER_URL")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode LLM request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create LLM request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := llmHTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call LLM service: %w", err)
	}
	defer response.Body.Close()

	const maxLLMResponseBytes = 1 << 20
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxLLMResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read LLM response: %w", err)
	}
	if len(responseBody) > maxLLMResponseBytes {
		return nil, fmt.Errorf("LLM response exceeds the 1 MiB limit")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("LLM service returned %s", response.Status)
	}
	return responseBody, nil
}

func parseResume(ctx context.Context, signedURL string) (string, error) {
	body, err := postLLM(ctx, "/parse", map[string]string{"resume_url": signedURL})
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func ingestKnowledgeBase(ctx context.Context, signedURL string, jobID string) error {
	_, err := postLLM(ctx, "/ingest_kb", map[string]string{
		"kb_url": signedURL,
		"job_id": jobID,
	})
	return err
}
