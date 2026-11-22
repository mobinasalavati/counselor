package insights

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
	"konkoor/internal/analytics"
	"konkoor/internal/domain"
)

// notesJSON is a valid reply covering the given subjects.
func notesJSON(summary string, notes map[int64]string) string {
	var subs []string
	for id, n := range notes {
		subs = append(subs, fmt.Sprintf(`{"subject_id":%d,"note":%q}`, id, n))
	}
	return fmt.Sprintf(`{"summary":%q,"subjects":[%s]}`, summary, strings.Join(subs, ","))
}

type stored struct {
	status, summary, aiError string
	hasSummary, hasError     bool
	regenerated              int
	notes                    map[int64]string // only subjects with a non-NULL ai_notes
	overall, adherence       string
}

func (e *env) stored(planID int64) stored {
	e.t.Helper()
	var s stored
	var summary, aiError *string
	if err := e.pool.QueryRow(ctx, `SELECT ai_status, ai_summary, ai_error, regenerated_count,
	                                       overall_completion_pct::text, adherence_pct::text
	                                FROM plan_analyses WHERE plan_id = $1`, planID).
		Scan(&s.status, &summary, &aiError, &s.regenerated, &s.overall, &s.adherence); err != nil {
		e.t.Fatal(err)
	}
	if summary != nil {
		s.summary, s.hasSummary = *summary, true
	}
	if aiError != nil {
		s.aiError, s.hasError = *aiError, true
	}
	rows, err := e.pool.Query(ctx, `SELECT subject_id, ai_notes FROM plan_subject_analyses WHERE plan_id = $1 AND ai_notes IS NOT NULL`, planID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	s.notes = map[int64]string{}
	for rows.Next() {
		var id int64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			e.t.Fatal(err)
		}
		s.notes[id] = n
	}
	return s
}

func (e *env) generations(planID int64, purpose, status string) int {
	return e.count(`SELECT count(*) FROM ai_generations WHERE plan_id = $1 AND purpose = $2 AND status = $3`, planID, purpose, status)
}

func fail(err error) func(ai.Request) (ai.Response, error) {
	return func(ai.Request) (ai.Response, error) { return ai.Response{}, err }
}

func TestWriteNotes_StoresSummaryAndSubjectNotes(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	fake := &aitest.Fake{Reply: aitest.Text(notesJSON("عملکرد خوب بود", map[int64]string{w.math: "ریاضی عالی", w.physics: "فیزیک نیاز به کار دارد"}))}

	e.service(fake).WriteNotes(ctx, w.cid, w.plan)

	got := e.stored(w.plan)
	if got.status != "ok" || got.summary != "عملکرد خوب بود" || got.hasError || got.regenerated != 0 ||
		got.notes[w.math] != "ریاضی عالی" || got.notes[w.physics] != "فیزیک نیاز به کار دارد" {
		t.Fatalf("stored = %+v", got)
	}
	if n := e.generations(w.plan, "analysis_notes", "ok"); n != 1 {
		t.Errorf("ai_generations analysis_notes/ok rows = %d, want 1", n)
	}
	if reqs := fake.Requests(); len(reqs) != 1 || reqs[0].Purpose != ai.PurposeAnalysisNotes {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestWriteNotes_FailureStoresTheCodeAndLeavesTheNumbers(t *testing.T) {
	cases := []struct {
		name     string
		reply    func(ai.Request) (ai.Response, error)
		wantCode string
	}{
		{"unavailable", fail(ai.ErrUnavailable), "unavailable"},
		{"rejected", fail(ai.ErrRejected), "rejected"},
		{"not json", aitest.Text("این JSON نیست"), "invalid_output"},
		{"empty summary", aitest.Text(`{"summary":"  ","subjects":[]}`), "invalid_output"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			w := e.world("")
			before := e.stored(w.plan)

			e.service(&aitest.Fake{Reply: c.reply}).WriteNotes(ctx, w.cid, w.plan)

			got := e.stored(w.plan)
			if got.status != "failed" || !got.hasError || got.aiError != c.wantCode || got.hasSummary || len(got.notes) != 0 {
				t.Fatalf("stored = %+v, want failed/%s and no text", got, c.wantCode)
			}
			if got.overall != before.overall || got.adherence != before.adherence || got.regenerated != 0 {
				t.Errorf("numbers changed: before %+v, after %+v", before, got)
			}
			if n := e.count(`SELECT count(*) FROM ai_generations WHERE plan_id = $1 AND status = 'failed' AND error = $2`, w.plan, c.wantCode); n != 1 {
				t.Errorf("failed ai_generations rows with error %s = %d, want 1", c.wantCode, n)
			}
		})
	}
}

// A reply that omits a subject stores NULL for it; one that names an unknown subject drops that note.
func TestWriteNotes_MissingSubjectGetsNull(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	reply := fmt.Sprintf(`{"summary":"ok","subjects":[{"subject_id":%d,"note":"فقط ریاضی"},{"subject_id":999999,"note":"ناشناخته"}]}`, w.math)

	e.service(&aitest.Fake{Reply: aitest.Text(reply)}).WriteNotes(ctx, w.cid, w.plan)

	got := e.stored(w.plan)
	if got.status != "ok" || len(got.notes) != 1 || got.notes[w.math] != "فقط ریاضی" {
		t.Fatalf("stored = %+v", got)
	}
}

// The provider never sees the student's name or token, and no transaction is open while it is called.
func TestWriteNotes_RequestIsAnonymousAndNoTransactionIsOpen(t *testing.T) {
	e := newEnv(t)
	w := e.world("2026-11-07")
	var openTx int
	fake := &aitest.Fake{}
	fake.Reply = func(ai.Request) (ai.Response, error) {
		// Another connection: any session still "idle in transaction" would hold the plan lock.
		openTx = e.count(`SELECT count(*) FROM pg_stat_activity
		                  WHERE datname = current_database() AND state LIKE 'idle in transaction%'`)
		return ai.Response{Content: notesJSON("خلاصه", nil)}, nil
	}

	e.service(fake).WriteNotes(ctx, w.cid, w.plan)

	if openTx != 0 {
		t.Errorf("%d transactions were open while the provider was called", openTx)
	}
	reqs := fake.Requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	all := reqs[0].System + "\n" + reqs[0].User
	for _, banned := range []string{"سارا", "محمدی", token} {
		if strings.Contains(all, banned) {
			t.Errorf("request contains %q", banned)
		}
	}
	if !strings.Contains(reqs[0].User, "امروز خسته بود") {
		t.Errorf("the student's note should still be sent (redacted): %s", reqs[0].User)
	}
}

func TestRegenerateNotes_ReplacesOnSuccessAndKeepsTheOldTextOnFailure(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	fake := &aitest.Fake{Reply: fail(ai.ErrUnavailable)}
	svc := e.service(fake)

	svc.WriteNotes(ctx, w.cid, w.plan) // the post-completion call fails
	if got := e.stored(w.plan); got.status != "failed" || got.regenerated != 0 {
		t.Fatalf("after the first failure: %+v", got)
	}

	fake.Reply = aitest.Text(notesJSON("خلاصه اول", map[int64]string{w.math: "یادداشت ریاضی", w.physics: "یادداشت فیزیک"}))
	a, err := svc.RegenerateNotes(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if a.AIStatus == nil || *a.AIStatus != "ok" || a.AISummary == nil || *a.AISummary != "خلاصه اول" || a.RegeneratedCount != 1 || len(a.Subjects) != 2 {
		t.Fatalf("regenerate after a failure = %+v", a)
	}
	for _, s := range a.Subjects {
		if s.AINotes == nil || !strings.HasPrefix(*s.AINotes, "یادداشت") {
			t.Errorf("subject %d notes = %v", s.SubjectID, s.AINotes)
		}
	}
	if got := e.stored(w.plan); got.status != "ok" || got.hasError || got.regenerated != 1 {
		t.Fatalf("stored after the success: %+v", got)
	}

	// A later failure keeps the text that was there and still counts as an attempt.
	fake.Reply = fail(ai.ErrTimeout)
	a, err = svc.RegenerateNotes(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatalf("a provider failure is not an error of the call: %v", err)
	}
	if a.AIStatus == nil || *a.AIStatus != "failed" || a.RegeneratedCount != 2 || a.AISummary == nil || *a.AISummary != "خلاصه اول" {
		t.Fatalf("regenerate after a success, failing = %+v", a)
	}
	got := e.stored(w.plan)
	if got.status != "failed" || got.aiError != "timeout" || got.summary != "خلاصه اول" || got.notes[w.math] != "یادداشت ریاضی" ||
		got.notes[w.physics] != "یادداشت فیزیک" || got.regenerated != 2 {
		t.Fatalf("stored after the second failure: %+v", got)
	}
	if n := e.generations(w.plan, "analysis_notes", "timeout"); n != 1 {
		t.Errorf("timeout generations = %d, want 1", n)
	}

	// A new success replaces everything: a subject missing from the reply loses its old note.
	fake.Reply = aitest.Text(notesJSON("خلاصه دوم", map[int64]string{w.math: "ریاضی جدید"}))
	if _, err = svc.RegenerateNotes(ctx, w.cid, w.plan); err != nil {
		t.Fatal(err)
	}
	got = e.stored(w.plan)
	if got.status != "ok" || got.hasError || got.summary != "خلاصه دوم" || got.regenerated != 3 ||
		len(got.notes) != 1 || got.notes[w.math] != "ریاضی جدید" {
		t.Fatalf("stored after the replacing success: %+v", got)
	}
}

func TestRegenerateNotes_Refusals(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	fake := &aitest.Fake{Reply: aitest.Text(notesJSON("x", nil))}
	svc := e.service(fake)

	draft := e.plan(w.sid, "draft", "2026-11-01", "2026-11-07")
	active := e.plan(w.sid, "active", "2026-10-01", "2026-10-31")
	for name, pid := range map[string]int64{"draft": draft, "active": active} {
		if _, err := svc.RegenerateNotes(ctx, w.cid, pid); !errors.Is(err, analytics.ErrPlanNotCompleted) {
			t.Errorf("%s plan: err = %v, want ErrPlanNotCompleted", name, err)
		}
	}

	noAnalysis := e.plan(w.sid, "completed", "2026-09-01", "2026-09-05")
	e.task(noAnalysis, w.sid, w.math, "study", "page", 5)
	if _, err := svc.RegenerateNotes(ctx, w.cid, noAnalysis); !errors.Is(err, ErrAnalysisNotStored) {
		t.Errorf("completed plan without a stored analysis: err = %v, want ErrAnalysisNotStored", err)
	}

	if _, err := svc.RegenerateNotes(ctx, e.counselor(), w.plan); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := svc.RegenerateNotes(ctx, w.cid, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown plan: err = %v, want ErrNotFound", err)
	}

	if n := len(fake.Requests()); n != 0 {
		t.Errorf("the provider was called %d times for refused requests", n)
	}
	if n := e.count(`SELECT count(*) FROM ai_generations`); n != 0 {
		t.Errorf("ai_generations rows = %d, want 0", n)
	}
	if got := e.stored(w.plan); got.status != "pending" || got.regenerated != 0 {
		t.Errorf("refused requests changed the analysis: %+v", got)
	}
}

func TestRegenerateNotes_WithoutGeneratorIsNotConfigured(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	svc := e.service(nil)

	if svc.Enabled() {
		t.Fatal("a service without a generator must not be enabled")
	}
	if _, err := svc.RegenerateNotes(ctx, w.cid, w.plan); !errors.Is(err, ai.ErrNotConfigured) {
		t.Fatalf("err = %v, want ai.ErrNotConfigured", err)
	}
	if n := e.count(`SELECT count(*) FROM ai_generations`); n != 0 {
		t.Errorf("ai_generations rows = %d, want 0", n)
	}
	if got := e.stored(w.plan); got.status != "pending" || got.regenerated != 0 {
		t.Errorf("analysis changed: %+v", got)
	}

	if !e.service(&aitest.Fake{}).Enabled() {
		t.Error("a service with a generator must be enabled")
	}
}

func TestNew_PanicsWithoutALocation(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New without a Location must panic")
		}
	}()
	New(nil, Options{})
}
