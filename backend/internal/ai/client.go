package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// maxResponseBytes caps how much of a reply is read; a larger one is an unusable reply.
	maxResponseBytes = 1 << 20
	// retryDelay is the pause before the single retry of a transient failure.
	retryDelay = 500 * time.Millisecond
	// temperature keeps the wording steady while leaving room for natural Persian phrasing.
	temperature = 0.3
)

// ClientConfig configures a Client. BaseURL is the API root (the client appends
// /chat/completions); HTTPClient may be nil.
type ClientConfig struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

// Client talks to any OpenAI-compatible chat-completions endpoint. It implements Provider.
type Client struct {
	endpoint string
	apiKey   string
	model    string
	http     *http.Client
}

// NewClient returns a Client for cfg.
func NewClient(cfg ClientConfig) *Client {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{} // no client-level timeout: the caller ctx deadline bounds every call
	}
	return &Client{
		endpoint: strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions",
		apiKey:   cfg.APIKey,
		model:    cfg.Model,
		http:     hc,
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string         `json:"model"`
	Messages       []chatMessage  `json:"messages"`
	MaxTokens      int            `json:"max_tokens"`
	Temperature    float64        `json:"temperature"`
	ResponseFormat responseFormat `json:"response_format"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type jsonSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     *int `json:"prompt_tokens"`
		CompletionTokens *int `json:"completion_tokens"`
	} `json:"usage"`
}

// Complete sends req and returns the reply. Transient failures (502/503/504 and transport
// errors) are retried once after retryDelay when the ctx deadline leaves time for it; every
// other failure is final. Returned errors wrap a sentinel and carry at most an HTTP status.
func (c *Client) Complete(ctx context.Context, req Request) (Response, error) {
	body, err := json.Marshal(chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: req.System},
			{Role: "user", Content: req.User},
		},
		MaxTokens:   req.MaxTokens,
		Temperature: temperature,
		ResponseFormat: responseFormat{
			Type:       "json_schema",
			JSONSchema: jsonSchema{Name: req.SchemaName, Strict: true, Schema: req.Schema},
		},
	})
	if err != nil {
		return Response{}, fmt.Errorf("ai: encode request: %w", err)
	}

	resp, retry, err := c.roundTrip(ctx, body)
	if err == nil || !retry {
		return resp, err
	}
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) <= retryDelay {
		return Response{}, err // no time left for a second attempt
	}
	timer := time.NewTimer(retryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return Response{}, ctxError(ctx)
	case <-timer.C:
	}
	resp, _, err = c.roundTrip(ctx, body)
	return resp, err
}

// roundTrip performs one HTTP attempt. retry reports whether the failure is worth one more try.
func (c *Client) roundTrip(ctx context.Context, body []byte) (resp Response, retry bool, err error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return Response{}, false, fmt.Errorf("%w: invalid endpoint", ErrRejected) // never echo the URL
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return Response{}, false, ctxError(ctx)
		}
		// err is a *url.Error that names the URL; drop it and keep only the sentinel.
		return Response{}, true, fmt.Errorf("%w: transport error", ErrUnavailable)
	}
	defer httpResp.Body.Close()

	code := httpResp.StatusCode
	switch {
	case code >= 200 && code < 300:
		resp, err = parseReply(ctx, httpResp.Body)
		return resp, false, err
	case code == 502 || code == 503 || code == 504:
		return Response{}, true, fmt.Errorf("%w: http %d", ErrUnavailable, code)
	case code == 408 || code == 429 || code >= 500:
		return Response{}, false, fmt.Errorf("%w: http %d", ErrUnavailable, code)
	case code >= 400:
		return Response{}, false, fmt.Errorf("%w: http %d", ErrRejected, code)
	default: // an unfollowed redirect or other non-reply
		return Response{}, false, fmt.Errorf("%w: http %d", ErrUnavailable, code)
	}
}

func parseReply(ctx context.Context, r io.Reader) (Response, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return Response{}, ctxError(ctx)
		}
		return Response{}, fmt.Errorf("%w: unreadable body", ErrUnavailable)
	}
	if len(raw) > maxResponseBytes {
		return Response{}, fmt.Errorf("%w: reply exceeds %d bytes", ErrInvalidOutput, maxResponseBytes)
	}
	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return Response{}, fmt.Errorf("%w: reply is not a chat completion", ErrInvalidOutput)
	}
	if len(cr.Choices) == 0 {
		return Response{}, fmt.Errorf("%w: no choices", ErrInvalidOutput)
	}
	choice := cr.Choices[0]
	if choice.FinishReason == "length" {
		return Response{}, fmt.Errorf("%w: reply was cut off at the token limit", ErrInvalidOutput)
	}
	if strings.TrimSpace(choice.Message.Content) == "" {
		return Response{}, fmt.Errorf("%w: empty content", ErrInvalidOutput)
	}
	out := Response{Content: choice.Message.Content}
	if cr.Usage != nil {
		out.PromptTokens = cr.Usage.PromptTokens
		out.CompletionTokens = cr.Usage.CompletionTokens
	}
	return out, nil
}

// ctxError turns a finished ctx into the error callers should see: ErrTimeout for a deadline,
// context.Canceled for a cancellation.
func ctxError(ctx context.Context) error {
	if ctx.Err() == context.DeadlineExceeded {
		return ErrTimeout
	}
	return ctx.Err()
}
