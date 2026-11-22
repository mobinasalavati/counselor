package ai

import "fmt"

const (
	copyMaxTokens    = 300
	maxMessagePartRn = 400
)

// CopyMessageRequest builds the Copy Message request. There are no notes in it.
func CopyMessageRequest(mc MessageContext) Request {
	return Request{
		Purpose:    PurposeCopyMessage,
		System:     copyMessageSystem,
		User:       userMessage(mc.finite(), nil),
		MaxTokens:  copyMaxTokens,
		SchemaName: copyMessageSchemaName,
		Schema:     []byte(copyMessageSchema),
	}
}

// MessageParts is the validated model output: the text before and after the task list.
type MessageParts struct {
	Intro, Closing string
}

type messageReply struct {
	Intro   string `json:"intro"`
	Closing string `json:"closing"`
}

// ParseMessageParts validates a Copy Message reply: strict JSON, a non-empty intro, a closing that
// may be empty, each cleaned and cut to 400 runes.
func ParseMessageParts(content string) (MessageParts, error) {
	var r messageReply
	if err := decodeStrict(content, &r); err != nil {
		return MessageParts{}, err
	}
	p := MessageParts{
		Intro:   CleanText(r.Intro, maxMessagePartRn),
		Closing: CleanText(r.Closing, maxMessagePartRn),
	}
	if p.Intro == "" {
		return MessageParts{}, fmt.Errorf("%w: empty intro", ErrInvalidOutput)
	}
	return p, nil
}
