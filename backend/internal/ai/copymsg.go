package ai

import (
	"fmt"
	"math"
	"strings"
	"unicode"
)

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
// may be empty, each cleaned and cut to 400 runes. The parts sit above and below the Go-built task list, so
// they are one line of words: newlines, tabs and the bullet become spaces (the model cannot forge a task
// line), and a digit of any script (ASCII, Persian, Arabic-Indic) makes the reply invalid, because names and
// numbers never come from the model (the service then uses the template).
func ParseMessageParts(content string) (MessageParts, error) {
	var r messageReply
	if err := decodeStrict(content, &r); err != nil {
		return MessageParts{}, err
	}
	p := MessageParts{Intro: oneLine(r.Intro), Closing: oneLine(r.Closing)}
	if p.Intro == "" {
		return MessageParts{}, fmt.Errorf("%w: empty intro", ErrInvalidOutput)
	}
	if hasDigit(p.Intro) || hasDigit(p.Closing) {
		return MessageParts{}, fmt.Errorf("%w: a number in the message text", ErrInvalidOutput)
	}
	return p, nil
}

// oneLine cleans s, turns every line break, tab and bullet into a space, collapses repeated spaces and cuts
// the result to 400 runes.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', '•':
			return ' '
		}
		return r
	}, CleanText(s, math.MaxInt)) // control and bidi characters go first; the cut comes last
	return CleanText(strings.Join(strings.Fields(s), " "), maxMessagePartRn)
}

func hasDigit(s string) bool {
	return strings.IndexFunc(s, unicode.IsDigit) >= 0
}
