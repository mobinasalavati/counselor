package students

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

const (
	maxSubjectNameRunes = 100
	maxResourceRunes    = 200
	maxNoteRunes        = 1000
	maxSubjectBatch     = 50
)

// ErrSubjectNameTaken: subjects.UNIQUE (student_id, name). Details.index names the offending batch item.
var ErrSubjectNameTaken = domain.Conflict("subject_name_taken", "درسی با این نام برای این دانش‌آموز وجود دارد")

type Subject struct {
	ID            int64     `json:"id"`
	StudentID     int64     `json:"student_id"`
	Name          string    `json:"name"`
	BaselineLevel string    `json:"baseline_level"`
	Resource      *string   `json:"resource"`
	Note          *string   `json:"note"`
	IsArchived    bool      `json:"is_archived"`
	CreatedAt     time.Time `json:"created_at"`
}

type SubjectInput struct {
	Name          string  `json:"name"`
	BaselineLevel string  `json:"baseline_level"`
	Resource      *string `json:"resource"`
	Note          *string `json:"note"`
}

type SubjectUpdate struct {
	Name          *string            `json:"name"`
	BaselineLevel *string            `json:"baseline_level"`
	Resource      domain.Opt[string] `json:"resource"`
	Note          domain.Opt[string] `json:"note"`
}

func (u SubjectUpdate) empty() bool {
	return u.Name == nil && u.BaselineLevel == nil && !u.Resource.Set && !u.Note.Set
}

func subjectView(sb store.Subject) Subject {
	return Subject{
		ID: sb.ID, StudentID: sb.StudentID, Name: sb.Name, BaselineLevel: sb.BaselineLevel,
		Resource: domain.TextPtr(sb.Resource), Note: domain.TextPtr(sb.Note),
		IsArchived: sb.IsArchived, CreatedAt: sb.CreatedAt.Time,
	}
}

func validLevel(l string) bool { return l == "weak" || l == "medium" || l == "good" }

func isNameTaken(err error) bool {
	code, constraint, ok := domain.PgError(err)
	return ok && code == domain.PgUniqueViolation && constraint == "subjects_student_id_name_key"
}

type cleanedSubject struct {
	name, level    string
	resource, note pgtype.Text
}

func cleanSubject(prefix string, in SubjectInput, fe domain.FieldErrors) cleanedSubject {
	var out cleanedSubject
	var code string
	if out.name, code = domain.CleanText(domain.NormalizeName(in.Name), maxSubjectNameRunes, true); code != "" {
		fe.Add(prefix+"name", code)
	}
	if validLevel(in.BaselineLevel) {
		out.level = in.BaselineLevel
	} else {
		fe.Add(prefix+"baseline_level", "invalid_choice")
	}
	if out.resource, code = domain.CleanOptional(in.Resource, maxResourceRunes); code != "" {
		fe.Add(prefix+"resource", code)
	}
	if out.note, code = domain.CleanOptional(in.Note, maxNoteRunes); code != "" {
		fe.Add(prefix+"note", code)
	}
	return out
}

// CreateSubjects inserts the whole batch in one transaction (all or nothing).
func (s *Service) CreateSubjects(ctx context.Context, counselorID, studentID int64, in []SubjectInput) ([]Subject, error) {
	if len(in) == 0 {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "empty"}}
	}
	if len(in) > maxSubjectBatch {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "too_many"}}
	}
	fe := domain.FieldErrors{}
	cleaned := make([]cleanedSubject, len(in))
	seen := map[string]bool{}
	for i, sj := range in {
		prefix := fmt.Sprintf("subjects[%d].", i)
		cleaned[i] = cleanSubject(prefix, sj, fe)
		if fe[prefix+"name"] == "" {
			// Compare case-folded, store as normalized: "Math" and "math" are one subject to a counselor.
			key := strings.ToLower(cleaned[i].name)
			if seen[key] {
				fe.Add(prefix+"name", "duplicate")
			}
			seen[key] = true
		}
	}
	if err := fe.Err(); err != nil {
		return nil, err
	}

	out := make([]Subject, 0, len(cleaned))
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		for i, c := range cleaned {
			row, err := q.CreateSubjectForCounselor(ctx, store.CreateSubjectForCounselorParams{
				Name: c.name, BaselineLevel: c.level, Resource: c.resource, Note: c.note,
				StudentID: studentID, CounselorID: counselorID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ClassifyMissingStudent(ctx, q, counselorID, studentID)
			}
			if isNameTaken(err) {
				return ErrSubjectNameTaken.With(map[string]any{"index": i})
			}
			if err != nil {
				return fmt.Errorf("create subject: %w", err)
			}
			out = append(out, subjectView(row))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListSubjects returns the live (or archived) subjects of a student the counselor owns.
func (s *Service) ListSubjects(ctx context.Context, counselorID, studentID int64, archived bool) ([]Subject, error) {
	if _, err := s.q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID}); errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("check student: %w", err)
	}
	return s.listSubjects(ctx, counselorID, studentID, archived)
}

// listSubjects never returns a nil slice, so the JSON is [] and not null.
func (s *Service) listSubjects(ctx context.Context, counselorID, studentID int64, archived bool) ([]Subject, error) {
	rows, err := s.q.ListSubjectsForStudent(ctx, store.ListSubjectsForStudentParams{StudentID: studentID, CounselorID: counselorID, Archived: archived})
	if err != nil {
		return nil, fmt.Errorf("list subjects: %w", err)
	}
	out := make([]Subject, 0, len(rows))
	for _, r := range rows {
		out = append(out, subjectView(r))
	}
	return out, nil
}

// UpdateSubject applies a partial change; null clears resource / note.
func (s *Service) UpdateSubject(ctx context.Context, counselorID, id int64, in SubjectUpdate) (Subject, error) {
	if in.empty() {
		return Subject{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	fe := domain.FieldErrors{}
	p := store.UpdateSubjectForCounselorParams{ID: id, CounselorID: counselorID}
	if in.Name != nil {
		name, code := domain.CleanText(domain.NormalizeName(*in.Name), maxSubjectNameRunes, true)
		if code != "" {
			fe.Add("name", code)
		}
		p.Name = pgtype.Text{String: name, Valid: true}
	}
	if in.BaselineLevel != nil {
		if !validLevel(*in.BaselineLevel) {
			fe.Add("baseline_level", "invalid_choice")
		}
		p.BaselineLevel = pgtype.Text{String: *in.BaselineLevel, Valid: true}
	}
	if in.Resource.Set {
		p.SetResource = true
		if !in.Resource.Null {
			var code string
			if p.Resource, code = domain.CleanOptional(&in.Resource.Value, maxResourceRunes); code != "" {
				fe.Add("resource", code)
			}
		}
	}
	if in.Note.Set {
		p.SetNote = true
		if !in.Note.Null {
			var code string
			if p.Note, code = domain.CleanOptional(&in.Note.Value, maxNoteRunes); code != "" {
				fe.Add("note", code)
			}
		}
	}
	if err := fe.Err(); err != nil {
		return Subject{}, err
	}
	row, err := s.q.UpdateSubjectForCounselor(ctx, p)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Subject{}, domain.ErrNotFound
	case isNameTaken(err):
		return Subject{}, ErrSubjectNameTaken
	case err != nil:
		return Subject{}, fmt.Errorf("update subject: %w", err)
	}
	return subjectView(row), nil
}

// ArchiveSubject hides a subject without deleting it (history and trend need it). Idempotent.
func (s *Service) ArchiveSubject(ctx context.Context, counselorID, id int64) (Subject, error) {
	row, err := s.q.ArchiveSubjectForCounselor(ctx, store.ArchiveSubjectForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Subject{}, domain.ErrNotFound
	}
	if err != nil {
		return Subject{}, fmt.Errorf("archive subject: %w", err)
	}
	return subjectView(row), nil
}
