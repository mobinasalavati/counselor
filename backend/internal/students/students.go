package students

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

const (
	maxNameRunes  = 100
	maxTrackRunes = 50
	maxGradeRunes = 50
	maxTargetRank = 10_000_000
)

// Student is the counselor-facing profile. updated_at is deliberately absent: every PIN attempt
// bumps it (Phase 3 review), so it is not a meaningful "last modified" time.
type Student struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Track          string     `json:"track"`
	Grade          string     `json:"grade"`
	TargetRank     *int32     `json:"target_rank"`
	ExamDate       *string    `json:"exam_date"`
	IsArchived     bool       `json:"is_archived"`
	PinLockedUntil *time.Time `json:"pin_locked_until"` // non-nil only while the lock is active
	CreatedAt      time.Time  `json:"created_at"`
}

type PlanBrief struct {
	ID          int64      `json:"id"`
	StartDate   string     `json:"start_date"`
	EndDate     string     `json:"end_date"`
	ActivatedAt *time.Time `json:"activated_at"`
}

// ListItem is a row of GET /students (no tokens).
type ListItem struct {
	Student
	ActivePlan *PlanBrief `json:"active_plan"`
}

// Detail is GET /students/:id: profile + subjects + active plan + the re-copyable access link (spec §7-4).
//
// Never log or serialize a Detail with fmt or slog: AccessToken is a secret. As a safety net, fmt
// (%v, %+v, %s, %#v) and slog print a redacted form. JSON marshaling is unaffected (the API response).
type Detail struct {
	Student
	AccessToken string     `json:"access_token"`
	AccessPath  string     `json:"access_path"`
	Subjects    []Subject  `json:"subjects"`
	ActivePlan  *PlanBrief `json:"active_plan"`
}

// Created is the POST /students response. Pin is the only time the plaintext PIN is ever available.
//
// Never log or serialize a Created with fmt or slog: Pin and AccessToken are secrets. As a safety net,
// fmt (%v, %+v, %s, %#v) and slog print a redacted form. JSON marshaling is unaffected (the API response).
type Created struct {
	Student     Student `json:"student"`
	Pin         string  `json:"pin"`
	AccessToken string  `json:"access_token"`
	AccessPath  string  `json:"access_path"`
}

const (
	redactedCreated = "Created{[redacted]}"
	redactedDetail  = "Detail{[redacted]}"
)

// String redacts every field (fmt %v, %+v and %s).
func (Created) String() string { return redactedCreated }

// GoString redacts every field (fmt %#v).
func (Created) GoString() string { return redactedCreated }

// LogValue implements slog.LogValuer so structured logs never carry the secrets.
func (Created) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// String redacts every field (fmt %v, %+v and %s).
func (Detail) String() string { return redactedDetail }

// GoString redacts every field (fmt %#v).
func (Detail) GoString() string { return redactedDetail }

// LogValue implements slog.LogValuer so structured logs never carry the secrets.
func (Detail) LogValue() slog.Value { return slog.StringValue("[redacted]") }

type CreateInput struct {
	Name       string  `json:"name"`
	Track      string  `json:"track"`
	Grade      string  `json:"grade"`
	TargetRank *int    `json:"target_rank"`
	ExamDate   *string `json:"exam_date"`
}

type UpdateInput struct {
	Name       *string            `json:"name"`
	Track      *string            `json:"track"`
	Grade      *string            `json:"grade"`
	TargetRank domain.Opt[int]    `json:"target_rank"`
	ExamDate   domain.Opt[string] `json:"exam_date"`
}

func (in UpdateInput) empty() bool {
	return in.Name == nil && in.Track == nil && in.Grade == nil && !in.TargetRank.Set && !in.ExamDate.Set
}

func newStudent(id int64, name, track, grade string, rank pgtype.Int4, exam pgtype.Date, archived bool,
	created, lockedUntil pgtype.Timestamptz, locked bool) Student {
	st := Student{
		ID: id, Name: name, Track: track, Grade: grade, ExamDate: domain.DatePtr(exam),
		IsArchived: archived, CreatedAt: created.Time,
	}
	if rank.Valid {
		r := rank.Int32
		st.TargetRank = &r
	}
	if locked && lockedUntil.Valid {
		t := lockedUntil.Time
		st.PinLockedUntil = &t
	}
	return st
}

func newPlanBrief(id int64, start, end pgtype.Date, activated pgtype.Timestamptz) *PlanBrief {
	p := &PlanBrief{ID: id, StartDate: domain.DateString(start), EndDate: domain.DateString(end)}
	if activated.Valid {
		t := activated.Time
		p.ActivatedAt = &t
	}
	return p
}

func cleanRequired(field, v string, limit int, fe domain.FieldErrors) string {
	s, code := domain.CleanText(v, limit, true)
	if code != "" {
		fe.Add(field, code)
	}
	return s
}

func cleanRank(v int, fe domain.FieldErrors) pgtype.Int4 {
	if v < 1 || v > maxTargetRank {
		fe.Add("target_rank", "out_of_range")
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(v), Valid: true}
}

func cleanExamDate(v string, fe domain.FieldErrors) pgtype.Date {
	t, ok := domain.ParseDate(v)
	if !ok {
		fe.Add("exam_date", "invalid_date")
		return pgtype.Date{}
	}
	return domain.PgDate(t)
}

// Create registers a student with a fresh access token and PIN (spec §9 step 1). Both credentials come
// from the auth service's helper; only the bcrypt hash of the PIN is stored.
func (s *Service) Create(ctx context.Context, counselorID int64, in CreateInput) (Created, error) {
	fe := domain.FieldErrors{}
	name := cleanRequired("name", in.Name, maxNameRunes, fe)
	track := cleanRequired("track", in.Track, maxTrackRunes, fe)
	grade := cleanRequired("grade", in.Grade, maxGradeRunes, fe)
	var rank pgtype.Int4
	if in.TargetRank != nil {
		rank = cleanRank(*in.TargetRank, fe)
	}
	var exam pgtype.Date
	if in.ExamDate != nil {
		exam = cleanExamDate(*in.ExamDate, fe)
	}
	if err := fe.Err(); err != nil {
		return Created{}, err
	}

	cred, err := s.creds.NewStudentCredentials()
	if err != nil {
		return Created{}, fmt.Errorf("issue student credentials: %w", err)
	}
	row, err := s.q.CreateStudent(ctx, store.CreateStudentParams{
		CounselorID: counselorID, Name: name, Track: track, Grade: grade, TargetRank: rank, ExamDate: exam,
		AccessToken: cred.AccessToken, PinHash: cred.PinHash,
	})
	if err != nil {
		return Created{}, fmt.Errorf("create student: %w", err)
	}
	// The insert's own row is the profile: a brand-new student is never locked, so a second read (which
	// could fail after the PIN exists and invite a duplicate on retry) is unnecessary.
	st := newStudent(row.ID, row.Name, row.Track, row.Grade, row.TargetRank, row.ExamDate, row.IsArchived,
		row.CreatedAt, pgtype.Timestamptz{}, false)
	return Created{Student: st, Pin: cred.Pin, AccessToken: cred.AccessToken, AccessPath: AccessPathPrefix + cred.AccessToken}, nil
}

// List returns the counselor's students (archived or not) with their active plan summary.
func (s *Service) List(ctx context.Context, counselorID int64, archived bool) ([]ListItem, error) {
	rows, err := s.q.ListStudentsForCounselor(ctx, store.ListStudentsForCounselorParams{CounselorID: counselorID, Archived: archived})
	if err != nil {
		return nil, fmt.Errorf("list students: %w", err)
	}
	out := make([]ListItem, 0, len(rows))
	for _, r := range rows {
		item := ListItem{Student: newStudent(r.ID, r.Name, r.Track, r.Grade, r.TargetRank, r.ExamDate, r.IsArchived, r.CreatedAt, r.PinLockedUntil, r.PinLocked)}
		if r.ActivePlanID.Valid {
			item.ActivePlan = newPlanBrief(r.ActivePlanID.Int64, r.ActivePlanStartDate, r.ActivePlanEndDate, r.ActivePlanActivatedAt)
		}
		out = append(out, item)
	}
	return out, nil
}

// Get returns one student the counselor owns; anyone else's is domain.ErrNotFound.
func (s *Service) Get(ctx context.Context, counselorID, id int64) (Detail, error) {
	r, err := s.q.GetStudentForCounselor(ctx, store.GetStudentForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, domain.ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("get student: %w", err)
	}
	subjects, err := s.listSubjects(ctx, counselorID, id, false)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{
		Student:     newStudent(r.ID, r.Name, r.Track, r.Grade, r.TargetRank, r.ExamDate, r.IsArchived, r.CreatedAt, r.PinLockedUntil, r.PinLocked),
		AccessToken: r.AccessToken,
		AccessPath:  AccessPathPrefix + r.AccessToken,
		Subjects:    subjects,
	}
	plan, err := s.q.GetActivePlanForStudent(ctx, store.GetActivePlanForStudentParams{StudentID: id, CounselorID: counselorID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Detail{}, fmt.Errorf("get active plan: %w", err)
	default:
		d.ActivePlan = newPlanBrief(plan.ID, plan.StartDate, plan.EndDate, plan.ActivatedAt)
	}
	return d, nil
}

// Update applies a partial change. Absent keys are untouched; null clears target_rank / exam_date.
func (s *Service) Update(ctx context.Context, counselorID, id int64, in UpdateInput) (Student, error) {
	if in.empty() {
		return Student{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	fe := domain.FieldErrors{}
	p := store.UpdateStudentForCounselorParams{ID: id, CounselorID: counselorID}
	if in.Name != nil {
		p.Name = pgtype.Text{String: cleanRequired("name", *in.Name, maxNameRunes, fe), Valid: true}
	}
	if in.Track != nil {
		p.Track = pgtype.Text{String: cleanRequired("track", *in.Track, maxTrackRunes, fe), Valid: true}
	}
	if in.Grade != nil {
		p.Grade = pgtype.Text{String: cleanRequired("grade", *in.Grade, maxGradeRunes, fe), Valid: true}
	}
	if in.TargetRank.Set {
		p.SetTargetRank = true
		if !in.TargetRank.Null {
			p.TargetRank = cleanRank(in.TargetRank.Value, fe)
		}
	}
	if in.ExamDate.Set {
		p.SetExamDate = true
		if !in.ExamDate.Null {
			p.ExamDate = cleanExamDate(in.ExamDate.Value, fe)
		}
	}
	if err := fe.Err(); err != nil {
		return Student{}, err
	}
	if _, err := s.q.UpdateStudentForCounselor(ctx, p); errors.Is(err, pgx.ErrNoRows) {
		return Student{}, domain.ErrNotFound
	} else if err != nil {
		return Student{}, fmt.Errorf("update student: %w", err)
	}
	d, err := s.Get(ctx, counselorID, id)
	return d.Student, err
}

// Archive hides a student and revokes their sessions in one transaction. Archived students cannot sign in
// (VerifyStudentPin and StudentBySession already refuse them). Idempotent.
func (s *Service) Archive(ctx context.Context, counselorID, id int64) (Student, error) {
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		if _, err := accountability.LockOwnedStudent(ctx, q, counselorID, id, true); err != nil {
			return err
		}
		today := s.now().In(s.loc).Format(domain.DateLayout)
		if err := accountability.CheckStudentSettlement(ctx, q, id, today); err != nil {
			return err
		}
		p, err := q.LockActivePlanForStudentUpdate(ctx, store.LockActivePlanForStudentUpdateParams{StudentID: id, CounselorID: counselorID})
		if err == nil {
			if err := accountability.CancelFuture(ctx, q, p.ID, today); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		n, err := q.ArchiveStudentForCounselor(ctx, store.ArchiveStudentForCounselorParams{ID: id, CounselorID: counselorID})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		_, err = q.DeleteStudentSessionsForCounselor(ctx, store.DeleteStudentSessionsForCounselorParams{StudentID: id, CounselorID: counselorID})
		return err
	})
	if err != nil {
		return Student{}, err
	}
	d, err := s.Get(ctx, counselorID, id)
	return d.Student, err
}
