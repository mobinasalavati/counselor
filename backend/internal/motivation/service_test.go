package motivation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/reporting"
	"konkoor/internal/testdb"
)

var ctx = context.Background()

type testEnv struct {
	pool               *pgxpool.Pool
	svc                *Service
	report             *reporting.Service
	now                time.Time
	cid, sid, pid, tid int64
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	e := &testEnv{pool: testdb.New(t), now: at("2026-10-08T12:00:00+03:30")}
	insert := func(sql string, args ...any) int64 {
		var id int64
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	e.cid = insert(`INSERT INTO counselors(email,password_hash,name) VALUES('motivation@example.test','hash','مشاور') RETURNING id`)
	e.sid = insert(`INSERT INTO students(counselor_id,name,track,grade,access_token,pin_hash) VALUES($1,'Student','math','12','motivation-token','hash') RETURNING id`, e.cid)
	e.pid = insert(`INSERT INTO study_plans(student_id,start_date,end_date,status,activated_at) VALUES($1,'2026-10-03','2026-10-16','active','2026-10-02') RETURNING id`, e.sid)
	sub := insert(`INSERT INTO subjects(student_id,name,baseline_level) VALUES($1,'ریاضی','medium') RETURNING id`, e.sid)
	e.tid = insert(`INSERT INTO tasks(plan_id,student_id,subject_id,title,task_type,target_value,unit) VALUES($1,$2,$3,'تمرین','study',20,'page') RETURNING id`, e.pid, e.sid, sub)
	e.svc = New(e.pool, Options{Location: testLoc, CutoffHour: 10, Now: func() time.Time { return e.now }})
	e.report = reporting.New(e.pool, reporting.Options{Location: testLoc, CutoffHour: 10, Now: func() time.Time { return e.now }})
	return e
}
func inputDraft(base, revision int64, value string) DraftInput {
	return DraftInput{Revision: revision, BaseReportRevision: base, TaskRevision: "fixture", Data: json.RawMessage(`{"values":{"note":"` + value + `"}}`)}
}
func TestDraftCASOwnershipConsumptionAndEditableReportRestoration(t *testing.T) {
	e := setup(t)
	d, err := e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", inputDraft(0, 0, "first"))
	if err != nil || d.Draft == nil {
		t.Fatalf("save %+v %v", d, err)
	}
	loaded, err := e.svc.GetDraft(ctx, e.sid, e.pid, "2026-10-08")
	if err != nil || string(loaded.Draft.Data) != string(d.Draft.Data) {
		t.Fatalf("reload %+v %v", loaded, err)
	}
	if _, err = e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", inputDraft(0, 0, "other")); !errors.Is(err, ErrDraftConflict) {
		t.Fatalf("stale draft %v", err)
	}
	if _, err = e.svc.GetDraft(ctx, e.sid+1, e.pid, "2026-10-08"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ownership %v", err)
	}
	amount, minutes := 2.0, 30
	in := reporting.UpsertInput{Entries: []reporting.EntryInput{{TaskID: e.tid, Amount: &amount, Minutes: &minutes}}}
	r, err := e.report.Upsert(ctx, e.sid, "2026-10-08", in)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = e.svc.GetDraft(ctx, e.sid, e.pid, "2026-10-08")
	if err != nil || loaded.Draft != nil {
		t.Fatalf("consumed %+v %v", loaded, err)
	}
	if _, err = e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", inputDraft(0, 0, "late response")); !errors.Is(err, accountability.ErrReportRevision) {
		t.Fatalf("resurrection %v", err)
	}
	d, err = e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", inputDraft(r.Revision, 0, "edit accepted report"))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = e.svc.GetDraft(ctx, e.sid, e.pid, "2026-10-08")
	if err != nil || loaded.Draft == nil || loaded.Draft.BaseReportRevision != r.Revision {
		t.Fatalf("editing draft lost %+v %v", loaded, err)
	}
}
func TestLegacyRevisionOnlyChangesWithContentAndReviewTargetsExpectedVersion(t *testing.T) {
	e := setup(t)
	amount, minutes := 2.0, 30
	in := reporting.UpsertInput{Entries: []reporting.EntryInput{{TaskID: e.tid, Amount: &amount, Minutes: &minutes}}}
	first, err := e.report.Upsert(ctx, e.sid, "2026-10-08", in)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := e.report.Upsert(ctx, e.sid, "2026-10-08", in)
	if err != nil || retry.Revision != first.Revision || !retry.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("retry changed receipt %+v %v", retry, err)
	}
	rev, err := e.svc.SaveReview(ctx, e.cid, e.pid, "2026-10-08", ReviewInput{ReportRevision: first.Revision, Reaction: "seen"})
	if err != nil || rev.Review == nil {
		t.Fatalf("review %+v %v", rev, err)
	}
	amount = 3
	edited, err := e.report.Upsert(ctx, e.sid, "2026-10-08", in)
	if err != nil || edited.Revision != first.Revision+1 {
		t.Fatalf("revision %+v %v", edited, err)
	}
	stale, err := e.svc.StudentReview(ctx, e.sid, e.pid, "2026-10-08")
	if err != nil || stale.Current {
		t.Fatalf("stale review %+v %v", stale, err)
	}
	if _, err = e.svc.SaveReview(ctx, e.cid, e.pid, "2026-10-08", ReviewInput{ReportRevision: first.Revision, Reaction: "encourage"}); !errors.Is(err, accountability.ErrReportRevision) {
		t.Fatalf("review overwrote unseen revision %v", err)
	}
	if _, err = e.svc.StudentReview(ctx, e.sid+1, e.pid, "2026-10-08"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("review ownership %v", err)
	}
}
func TestExplanationBindsStoredPlanContentAndDoesNotPublishDraft(t *testing.T) {
	e := setup(t)
	info, err := e.svc.CounselorExplanation(ctx, e.cid, e.pid)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := e.svc.SaveExplanation(ctx, e.cid, e.pid, ExplanationInput{ContentHash: info.ContentHash, Message: "حجم ریاضی با توجه به گزارش‌ها تنظیم شد"})
	if err != nil || !saved.Current {
		t.Fatalf("explanation %+v %v", saved, err)
	}
	if _, err = e.pool.Exec(ctx, `UPDATE tasks SET title='تغییر تازه' WHERE id=$1`, e.tid); err != nil {
		t.Fatal(err)
	}
	viewed, err := e.svc.StudentExplanation(ctx, e.sid, e.pid)
	if err != nil || viewed.Current {
		t.Fatalf("unseen plan change %+v %v", viewed, err)
	}
	if _, err = e.svc.SaveExplanation(ctx, e.cid, e.pid, ExplanationInput{ContentHash: info.ContentHash, Message: "old form"}); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("stale explanation %v", err)
	}
	if _, err = e.pool.Exec(ctx, `UPDATE study_plans SET status='draft',activated_at=NULL WHERE id=$1`, e.pid); err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.StudentExplanation(ctx, e.sid, e.pid); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("draft exposed %v", err)
	}
}
func TestSchemaRejectsCrossStudentDraftAndZeroRevision(t *testing.T) {
	e := setup(t)
	for _, sql := range []string{`INSERT INTO report_drafts(student_id,plan_id,report_date,data,revision) VALUES($1,$2,'2026-10-08','{}',0)`, `INSERT INTO report_drafts(student_id,plan_id,report_date,data,revision) VALUES($1+1,$2,'2026-10-08','{}',1)`} {
		_, err := e.pool.Exec(ctx, sql, e.sid, e.pid)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || (pg.Code != "23514" && pg.Code != "23503") {
			t.Fatalf("constraint missing %v", err)
		}
	}
}

// A draft too big for the 64 KiB request body is a validation error from the service, never
// a bare 413 from the HTTP layer, and the largest allowed draft is still accepted.
func TestSaveDraftRejectsOversizedDataAsValidation(t *testing.T) {
	e := setup(t)
	big := func(n int) DraftInput {
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			parts = append(parts, fmt.Sprintf(`"k%d":"%s"`, i, strings.Repeat("x", 15000)))
		}
		return DraftInput{TaskRevision: "fixture", Data: json.RawMessage(`{"values":{` + strings.Join(parts, ",") + `}}`)}
	}
	if _, err := e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", big(4)); err != nil { // ~60,070 bytes
		t.Fatalf("a draft just under the limit must be accepted: %v", err)
	}
	_, err := e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", big(5)) // ~75,090 bytes
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["data"] != "invalid" {
		t.Fatalf("an oversized draft must be a validation error on data, got %v", err)
	}
}

// A plan that was never activated is not the student's to see: its draft routes answer not found.
func TestDraftOfNeverActivatedPlanIsNotFound(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(ctx, `UPDATE study_plans SET status='draft',activated_at=NULL WHERE id=$1`, e.pid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.GetDraft(ctx, e.sid, e.pid, "2026-10-08"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetDraft = %v, want not found", err)
	}
	if _, err := e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", inputDraft(0, 0, "x")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("SaveDraft = %v, want not found", err)
	}
}

// Expired drafts are hidden on read without a write, and the purge job deletes them.
func TestExpiredDraftIsHiddenOnReadAndRemovedByPurge(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.SaveDraft(ctx, e.sid, e.pid, "2026-10-08", inputDraft(0, 0, "keep")); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM report_drafts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n, err := e.svc.PurgeExpiredDrafts(ctx); err != nil || n != 0 || count() != 1 {
		t.Fatalf("live draft purged: n=%d err=%v rows=%d", n, err, count())
	}
	if _, err := e.pool.Exec(ctx, `UPDATE report_drafts SET expires_at=$1`, e.now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := e.svc.PurgeExpiredDrafts(ctx); err != nil || n != 1 || count() != 0 {
		t.Fatalf("expired draft kept: n=%d err=%v rows=%d", n, err, count())
	}
}
