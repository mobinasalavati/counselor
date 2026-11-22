// Package aitest holds the test doubles for package ai: an in-memory Provider and an
// httptest server that speaks the OpenAI-compatible chat-completions wire format. Tests never
// reach a real provider and never need a real key.
package aitest

import (
	"context"
	"sync"

	"konkoor/internal/ai"
)

// Fake is an ai.Provider whose reply is computed by Reply. It records every request it saw.
type Fake struct {
	Reply func(req ai.Request) (ai.Response, error)

	mu   sync.Mutex
	reqs []ai.Request
}

// Complete records req, then answers with Reply (an error-free empty response when Reply is nil).
func (f *Fake) Complete(_ context.Context, req ai.Request) (ai.Response, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	reply := f.Reply
	f.mu.Unlock()
	if reply == nil {
		return ai.Response{}, nil
	}
	return reply(req)
}

// Requests returns a copy of the requests received so far, in order.
func (f *Fake) Requests() []ai.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ai.Request(nil), f.reqs...)
}

// Text builds a Reply that always answers with the content s and no usage figures.
func Text(s string) func(ai.Request) (ai.Response, error) {
	return func(ai.Request) (ai.Response, error) { return ai.Response{Content: s}, nil }
}
