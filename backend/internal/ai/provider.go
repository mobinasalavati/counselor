// Package ai is the provider-agnostic AI layer: a Provider interface, an OpenAI-compatible
// chat-completions client, and a Generator that bounds a call by one timeout and records it in
// ai_generations. Prompts, replies, request bodies and the API key are never logged and never
// appear in errors.
package ai

import (
	"context"
	"encoding/json"
)

// Purpose says what a generation is for; it is stored in ai_generations.purpose.
type Purpose string

const (
	PurposeAnalysisNotes Purpose = "analysis_notes"
	PurposeNextPlan      Purpose = "next_plan"
	PurposeCopyMessage   Purpose = "copy_message"
)

// Request is one structured-output completion: a system and a user message, an output cap, and
// the JSON schema the reply must follow.
type Request struct {
	Purpose    Purpose
	System     string
	User       string
	MaxTokens  int
	SchemaName string
	Schema     json.RawMessage
}

// Response is the model reply text and, when the provider reports them, its token counts.
type Response struct {
	Content          string
	PromptTokens     *int
	CompletionTokens *int
}

// Provider answers one Request. Implementations must honor ctx (deadline and cancellation).
type Provider interface {
	Complete(ctx context.Context, req Request) (Response, error)
}
