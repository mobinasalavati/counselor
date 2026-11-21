package reporting

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/numeric"
)

const (
	maxEntries   = 100
	maxNoteRunes = 2000
	maxCount     = 1_000_000
)

// EntryInput is one task's progress for the day. A study task takes amount; a test task takes all three
// counts; the two shapes are exclusive. Unknown JSON keys (such as student_id) are not fields and are
// ignored, so a client cannot choose the student.
type EntryInput struct {
	TaskID  int64    `json:"task_id"`
	Amount  *float64 `json:"amount"`
	Correct *int     `json:"correct"`
	Wrong   *int     `json:"wrong"`
	Blank   *int     `json:"blank"`
}

// UpsertInput is the body of a daily-report write: an optional note and the entries to record.
type UpsertInput struct {
	Note    *string      `json:"note"`
	Entries []EntryInput `json:"entries"`
}

type cleanedEntry struct {
	taskID                int64
	amount                pgtype.Numeric
	hasAmount             bool
	correct, wrong, blank int32
	hasCounts             bool
}

type cleanedReport struct {
	note    pgtype.Text
	entries []cleanedEntry
}

// cleanInput validates in and returns the values ready for the database. It mirrors the table
// constraints chk_progress_shape and chk_progress_nonneg so that the student gets field errors instead
// of a database error. Problems are recorded in fe (the first per key wins); callers must check fe
// before using the result.
func cleanInput(in UpsertInput, fe domain.FieldErrors) cleanedReport {
	var out cleanedReport
	note, code := domain.CleanOptional(in.Note, maxNoteRunes)
	if code != "" {
		fe.Add("note", code)
	}
	out.note = note

	if len(in.Entries) > maxEntries {
		fe.Add("entries", "too_many")
		return out
	}
	seen := make(map[int64]bool, len(in.Entries))
	out.entries = make([]cleanedEntry, 0, len(in.Entries))
	for i, e := range in.Entries {
		out.entries = append(out.entries, cleanEntry(i, e, seen, fe))
	}
	return out
}

func cleanEntry(i int, e EntryInput, seen map[int64]bool, fe domain.FieldErrors) cleanedEntry {
	key := fmt.Sprintf("entries[%d]", i)
	c := cleanedEntry{taskID: e.TaskID}

	switch {
	case e.TaskID <= 0:
		fe.Add(key+".task_id", "required")
	case seen[e.TaskID]:
		fe.Add(key+".task_id", "duplicate")
	default:
		seen[e.TaskID] = true
	}

	anyCount := e.Correct != nil || e.Wrong != nil || e.Blank != nil
	switch {
	case e.Amount != nil && anyCount:
		fe.Add(key, "mixed_shape")
		return c
	case e.Amount == nil && !anyCount:
		fe.Add(key, "empty_entry")
		return c
	}

	if e.Amount != nil {
		n, err := numeric.FromFloat(*e.Amount)
		if err != nil {
			fe.Add(key+".amount", "invalid_number")
			return c
		}
		c.amount, c.hasAmount = n, true
		return c
	}

	c.hasCounts = true
	c.correct = cleanCount(key+".correct", e.Correct, fe)
	c.wrong = cleanCount(key+".wrong", e.Wrong, fe)
	c.blank = cleanCount(key+".blank", e.Blank, fe)
	return c
}

// cleanCount validates one of the three test counts: it must be present and within [0, maxCount].
func cleanCount(field string, v *int, fe domain.FieldErrors) int32 {
	switch {
	case v == nil:
		fe.Add(field, "required")
		return 0
	case *v < 0 || *v > maxCount:
		fe.Add(field, "invalid_count")
		return 0
	}
	return int32(*v)
}
