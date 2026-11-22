package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
)

var testSchema = json.RawMessage(`{"type":"object","properties":{"summary":{"type":"string"}},"required":["summary"],"additionalProperties":false}`)

func testRequest() ai.Request {
	return ai.Request{
		Purpose:    ai.PurposeAnalysisNotes,
		System:     "system prompt",
		User:       "user prompt",
		MaxTokens:  700,
		SchemaName: "analysis_notes",
		Schema:     testSchema,
	}
}

func newClient(url string) *ai.Client {
	return ai.NewClient(ai.ClientConfig{BaseURL: url, APIKey: "test-key", Model: "test-model"})
}

func ok(content string) func(aitest.Call) (int, string) {
	return func(aitest.Call) (int, string) {
		return http.StatusOK, aitest.ChatReply(content, "stop", 11, 7)
	}
}

func status(code int, body string) func(aitest.Call) (int, string) {
	return func(aitest.Call) (int, string) { return code, body }
}

// deadURL returns the address of a server that has already been shut down, so dialing it fails.
func deadURL(t *testing.T) string {
	t.Helper()
	srv := aitest.NewServer(t, ok("x"))
	url := srv.URL
	srv.Close()
	return url
}

func TestClient_RequestShape(t *testing.T) {
	for _, suffix := range []string{"", "/"} {
		srv := aitest.NewServer(t, ok(`{"summary":"x"}`))
		req := testRequest()
		if _, err := newClient(srv.URL+"/v1"+suffix).Complete(context.Background(), req); err != nil {
			t.Fatalf("suffix %q: %v", suffix, err)
		}
		calls := srv.Calls()
		if len(calls) != 1 {
			t.Fatalf("suffix %q: %d calls, want 1", suffix, len(calls))
		}
		c := calls[0]
		if c.Path != "/v1/chat/completions" {
			t.Errorf("suffix %q: path = %q", suffix, c.Path)
		}
		if c.Authorization != "Bearer test-key" {
			t.Errorf("Authorization = %q", c.Authorization)
		}
		if c.Body["model"] != "test-model" {
			t.Errorf("model = %v", c.Body["model"])
		}
		if c.Body["max_tokens"] != float64(700) {
			t.Errorf("max_tokens = %v", c.Body["max_tokens"])
		}
		msgs, _ := c.Body["messages"].([]any)
		if len(msgs) != 2 {
			t.Fatalf("messages = %v", c.Body["messages"])
		}
		m0, _ := msgs[0].(map[string]any)
		m1, _ := msgs[1].(map[string]any)
		if m0["role"] != "system" || m0["content"] != "system prompt" || m1["role"] != "user" || m1["content"] != "user prompt" {
			t.Errorf("messages = %v", msgs)
		}
		rf, _ := c.Body["response_format"].(map[string]any)
		js, _ := rf["json_schema"].(map[string]any)
		if rf["type"] != "json_schema" || js["strict"] != true || js["name"] != req.SchemaName {
			t.Errorf("response_format = %v", rf)
		}
		if _, isObj := js["schema"].(map[string]any); !isObj {
			t.Errorf("json_schema.schema missing: %v", js)
		}
	}
}

func TestClient_ParsesContentAndUsage(t *testing.T) {
	srv := aitest.NewServer(t, ok("hello"))
	resp, err := newClient(srv.URL).Complete(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hello" {
		t.Errorf("Content = %q", resp.Content)
	}
	if resp.PromptTokens == nil || *resp.PromptTokens != 11 || resp.CompletionTokens == nil || *resp.CompletionTokens != 7 {
		t.Errorf("tokens = %v / %v", resp.PromptTokens, resp.CompletionTokens)
	}
}

func TestClient_MissingUsageIsNil(t *testing.T) {
	srv := aitest.NewServer(t, status(200, `{"choices":[{"message":{"content":"hi"},"finish_reason":"stop"}]}`))
	resp, err := newClient(srv.URL).Complete(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if resp.PromptTokens != nil || resp.CompletionTokens != nil {
		t.Errorf("tokens must be nil when absent: %v / %v", resp.PromptTokens, resp.CompletionTokens)
	}
}

func TestClient_RejectedIsNotRetried(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 422} {
		srv := aitest.NewServer(t, status(code, `{"error":"nope"}`))
		_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
		if !errors.Is(err, ai.ErrRejected) {
			t.Errorf("%d: err = %v, want ErrRejected", code, err)
		}
		if n := len(srv.Calls()); n != 1 {
			t.Errorf("%d: %d calls, want 1", code, n)
		}
	}
}

func TestClient_RetriesOnceOn503(t *testing.T) {
	n := 0
	srv := aitest.NewServer(t, func(aitest.Call) (int, string) {
		n++
		if n == 1 {
			return 503, "busy"
		}
		return 200, aitest.ChatReply("fine", "stop", 1, 2)
	})
	resp, err := newClient(srv.URL).Complete(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "fine" {
		t.Errorf("Content = %q", resp.Content)
	}
	if got := len(srv.Calls()); got != 2 {
		t.Errorf("%d calls, want 2", got)
	}
}

func TestClient_GivesUpAfterSecond503(t *testing.T) {
	for _, code := range []int{502, 503, 504} {
		srv := aitest.NewServer(t, status(code, "busy"))
		_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
		if !errors.Is(err, ai.ErrUnavailable) {
			t.Errorf("%d: err = %v, want ErrUnavailable", code, err)
		}
		if got := len(srv.Calls()); got != 2 {
			t.Errorf("%d: %d calls, want 2", code, got)
		}
	}
}

func TestClient_429IsUnavailableNotRetried(t *testing.T) {
	for _, code := range []int{408, 429, 500} {
		srv := aitest.NewServer(t, status(code, "slow down"))
		_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
		if !errors.Is(err, ai.ErrUnavailable) {
			t.Errorf("%d: err = %v, want ErrUnavailable", code, err)
		}
		if got := len(srv.Calls()); got != 1 {
			t.Errorf("%d: %d calls, want 1", code, got)
		}
	}
}

func TestClient_TransportErrorIsUnavailable(t *testing.T) {
	_, err := newClient(deadURL(t)).Complete(context.Background(), testRequest())
	if !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestClient_DeadlineIsTimeout(t *testing.T) {
	srv := aitest.NewServer(t, func(aitest.Call) (int, string) {
		time.Sleep(time.Second)
		return 200, aitest.ChatReply("late", "stop", 1, 1)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := newClient(srv.URL).Complete(ctx, testRequest())
	if !errors.Is(err, ai.ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if time.Since(start) > 900*time.Millisecond {
		t.Errorf("Complete did not return at the deadline: %v", time.Since(start))
	}
	if got := len(srv.Calls()); got != 1 {
		t.Errorf("%d calls, want 1 (no retry past the deadline)", got)
	}
}

func TestClient_CancelIsNotATimeout(t *testing.T) {
	srv := aitest.NewServer(t, func(aitest.Call) (int, string) {
		time.Sleep(500 * time.Millisecond)
		return 200, aitest.ChatReply("late", "stop", 1, 1)
	})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err := newClient(srv.URL).Complete(ctx, testRequest())
	if !errors.Is(err, context.Canceled) || errors.Is(err, ai.ErrTimeout) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if got := ai.ErrorCode(err); got != "canceled" {
		t.Errorf("ErrorCode = %q", got)
	}
}

func TestClient_LengthFinishIsInvalid(t *testing.T) {
	srv := aitest.NewServer(t, func(aitest.Call) (int, string) {
		return 200, aitest.ChatReply(`{"summary":"cut`, "length", 5, 700)
	})
	_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
	if !errors.Is(err, ai.ErrInvalidOutput) {
		t.Fatalf("err = %v, want ErrInvalidOutput", err)
	}
}

func TestClient_EmptyChoicesInvalid(t *testing.T) {
	for name, body := range map[string]string{
		"no choices":    `{"choices":[]}`,
		"empty content": aitest.ChatReply("", "stop", 1, 1),
		"not json":      `<html>gateway</html>`,
	} {
		srv := aitest.NewServer(t, status(200, body))
		_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
		if !errors.Is(err, ai.ErrInvalidOutput) {
			t.Errorf("%s: err = %v, want ErrInvalidOutput", name, err)
		}
	}
}

func TestClient_BodyCap(t *testing.T) {
	big := aitest.ChatReply(strings.Repeat("a", 2<<20), "stop", 1, 1)
	srv := aitest.NewServer(t, status(200, big))
	_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
	if !errors.Is(err, ai.ErrInvalidOutput) {
		t.Fatalf("err = %v, want ErrInvalidOutput", err)
	}
}

func TestClient_ErrorsNeverContainKey(t *testing.T) {
	const leak = "SECRET-BODY-TEXT test-key"
	cases := map[string]func(aitest.Call) (int, string){
		"rejected":    status(401, leak),
		"unavailable": status(503, leak),
		"rate limit":  status(429, leak),
		"invalid":     status(200, leak),
		"length":      func(aitest.Call) (int, string) { return 200, aitest.ChatReply(leak, "length", 1, 1) },
		"empty":       status(200, `{"choices":[]}`),
	}
	for name, h := range cases {
		srv := aitest.NewServer(t, h)
		_, err := newClient(srv.URL).Complete(context.Background(), testRequest())
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if strings.Contains(err.Error(), "test-key") || strings.Contains(err.Error(), "SECRET-BODY-TEXT") {
			t.Errorf("%s: error leaks the key or the response body: %q", name, err)
		}
	}

	// A transport failure must not echo the key (or the URL it was sent to) either.
	_, err := newClient(deadURL(t)).Complete(context.Background(), testRequest())
	if err == nil || strings.Contains(err.Error(), "test-key") {
		t.Errorf("transport error = %v", err)
	}
}

func TestErrorCode(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{ai.ErrNotConfigured, "not_configured"},
		{ai.ErrTimeout, "timeout"},
		{ai.ErrUnavailable, "unavailable"},
		{ai.ErrRejected, "rejected"},
		{ai.ErrInvalidOutput, "invalid_output"},
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "timeout"},
		{errors.New("boom"), "internal"},
	}
	for _, tc := range cases {
		if got := ai.ErrorCode(tc.err); got != tc.want {
			t.Errorf("ErrorCode(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
	wrapped := errors.Join(errors.New("ctx"), ai.ErrRejected)
	if got := ai.ErrorCode(wrapped); got != "rejected" {
		t.Errorf("wrapped = %q", got)
	}
}
