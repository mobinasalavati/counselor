package aitest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Call is one request the test server received.
type Call struct {
	Path          string
	Authorization string
	Body          map[string]any // decoded JSON body; nil when the body was not a JSON object
	Raw           []byte
}

// Server is an httptest server standing in for an OpenAI-compatible provider.
type Server struct {
	URL string

	ts    *httptest.Server
	mu    sync.Mutex
	calls []Call
}

// NewServer starts a server that records every request and answers with whatever h returns.
// It is closed when the test finishes.
func NewServer(t *testing.T, h func(r Call) (status int, body string)) *Server {
	t.Helper()
	s := &Server{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		call := Call{Path: r.URL.Path, Authorization: r.Header.Get("Authorization"), Raw: raw}
		var body map[string]any
		if json.Unmarshal(raw, &body) == nil {
			call.Body = body
		}
		s.mu.Lock()
		s.calls = append(s.calls, call)
		s.mu.Unlock()

		status, reply := h(call)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(ts.Close)
	s.URL = ts.URL
	s.ts = ts
	return s
}

// Close shuts the server down early (for tests that need a refused connection). Closing twice
// is safe: the cleanup registered by NewServer then does nothing.
func (s *Server) Close() { s.ts.Close() }

// Calls returns a copy of the requests received so far, in order.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// ChatReply builds an OpenAI-shaped chat-completions body with one choice and a usage block.
func ChatReply(content, finishReason string, promptTokens, completionTokens int) string {
	b, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{
			"message":       map[string]any{"role": "assistant", "content": content},
			"finish_reason": finishReason,
		}},
		"usage": map[string]any{"prompt_tokens": promptTokens, "completion_tokens": completionTokens},
	})
	if err != nil {
		panic(err)
	}
	return string(b)
}
