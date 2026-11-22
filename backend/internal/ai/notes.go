package ai

import "fmt"

const (
	notesMaxTokens   = 400
	maxSummaryRunes  = 600
	maxSubjectNoteRn = 300
)

// NotesRequest builds the analysis-notes request: the context JSON, then the student notes
// inside their delimited block.
func NotesRequest(pc PlanContext) Request {
	return Request{
		Purpose:    PurposeAnalysisNotes,
		System:     notesSystem,
		User:       userMessage(pc.finite(), pc.Notes),
		MaxTokens:  notesMaxTokens,
		SchemaName: notesSchemaName,
		Schema:     []byte(notesSchema),
	}
}

// Notes is the validated model output: one summary for the plan and a short note per subject.
type Notes struct {
	Summary   string
	BySubject map[int64]string
}

type notesReply struct {
	Summary  string `json:"summary"`
	Subjects []struct {
		SubjectID int64  `json:"subject_id"`
		Note      string `json:"note"`
	} `json:"subjects"`
}

// ParseNotes validates a notes reply: strict JSON (no unknown fields, one value), a non-empty
// summary, and subject notes only for known subject ids (first note per id wins, empty notes are
// dropped). Every text is cleaned and cut.
func ParseNotes(content string, subjectIDs []int64) (Notes, error) {
	var r notesReply
	if err := decodeStrict(content, &r); err != nil {
		return Notes{}, err
	}
	summary := CleanText(r.Summary, maxSummaryRunes)
	if summary == "" {
		return Notes{}, fmt.Errorf("%w: empty summary", ErrInvalidOutput)
	}
	known := make(map[int64]bool, len(subjectIDs))
	for _, id := range subjectIDs {
		known[id] = true
	}
	out := Notes{Summary: summary, BySubject: map[int64]string{}}
	for _, s := range r.Subjects {
		if !known[s.SubjectID] {
			continue
		}
		if _, dup := out.BySubject[s.SubjectID]; dup {
			continue
		}
		if note := CleanText(s.Note, maxSubjectNoteRn); note != "" {
			out.BySubject[s.SubjectID] = note
		}
	}
	return out, nil
}
