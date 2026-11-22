package insights

import (
	"fmt"
	"strings"
	"testing"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
)

func targetsJSON(targets map[int64]float64) string {
	var items []string
	for id, v := range targets {
		items = append(items, fmt.Sprintf(`{"task_id":%d,"target":%v}`, id, v))
	}
	return `{"targets":[` + strings.Join(items, ",") + `]}`
}

// nextWorld is world plus a second math question task, so the previous question total of math is 60+40 = 100.
type nextWorld struct {
	world
	mathTests, mathMore, mathStudy, physicsStudy int64
}

func (e *env) nextWorld() nextWorld {
	w := e.world("")
	nw := nextWorld{world: w}
	rows, err := e.pool.Query(ctx, `SELECT id, subject_id, task_type FROM tasks WHERE plan_id = $1 ORDER BY id`, w.plan)
	if err != nil {
		e.t.Fatal(err)
	}
	for rows.Next() {
		var id, subject int64
		var typ string
		if err := rows.Scan(&id, &subject, &typ); err != nil {
			e.t.Fatal(err)
		}
		switch {
		case subject == w.math && typ == "test":
			nw.mathTests = id
		case subject == w.math:
			nw.mathStudy = id
		default:
			nw.physicsStudy = id
		}
	}
	rows.Close()
	nw.mathMore = e.task(w.plan, w.sid, w.math, "test", "question", 40)
	return nw
}

func TestSuggestTargets_ClampedMapAndIgnoredIDs(t *testing.T) {
	e := newEnv(t)
	w := e.nextWorld()
	fake := &aitest.Fake{Reply: aitest.Text(targetsJSON(map[int64]float64{w.mathTests: 1000, w.physicsStudy: 12, 999999: 50}))}

	got, err := e.service(fake).SuggestTargets(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "ok" {
		t.Fatalf("status = %q", got.Status)
	}
	// 1000 questions is clamped to 1.5 x the previous math question total (60 + 40 = 100); 12 pages is
	// inside physics' bounds; the unknown id is dropped.
	if len(got.Targets) != 2 || got.Targets[w.mathTests] != 150 || got.Targets[w.physicsStudy] != 12 {
		t.Fatalf("targets = %v", got.Targets)
	}
	if n := e.generations(w.plan, "next_plan", "ok"); n != 1 {
		t.Errorf("next_plan/ok rows of the source plan = %d, want 1", n)
	}
	reqs := fake.Requests()
	if len(reqs) != 1 || reqs[0].Purpose != ai.PurposeNextPlan {
		t.Fatalf("requests = %+v", reqs)
	}
	// The plan ran 09-20..09-26 and was not closed early: the next plan has the same 7 days.
	if !strings.Contains(reqs[0].User, `"next_plan_days":7`) {
		t.Errorf("request lacks next_plan_days 7: %s", reqs[0].User)
	}
}

func TestSuggestTargets_ProviderFailureIsAStatusNotAnError(t *testing.T) {
	e := newEnv(t)
	w := e.nextWorld()

	got, err := e.service(&aitest.Fake{Reply: fail(ai.ErrTimeout)}).SuggestTargets(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failed" || len(got.Targets) != 0 {
		t.Fatalf("got %+v, want failed and no targets", got)
	}
	if n := e.generations(w.plan, "next_plan", "timeout"); n != 1 {
		t.Errorf("next_plan/timeout rows of the source plan = %d, want 1", n)
	}

	got, err = e.service(&aitest.Fake{Reply: aitest.Text("not json")}).SuggestTargets(ctx, w.cid, w.plan)
	if err != nil || got.Status != "failed" {
		t.Fatalf("invalid output: got %+v, %v", got, err)
	}
}

func TestSuggestTargets_DisabledIsSkippedWithoutARow(t *testing.T) {
	e := newEnv(t)
	w := e.nextWorld()

	got, err := e.service(nil).SuggestTargets(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "skipped" || len(got.Targets) != 0 {
		t.Fatalf("got %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM ai_generations`); n != 0 {
		t.Errorf("ai_generations rows = %d, want 0", n)
	}
}

func TestSuggestTargets_NothingToSizeIsSkippedWithoutACall(t *testing.T) {
	e := newEnv(t)
	w := e.nextWorld()
	e.exec(`UPDATE subjects SET is_archived = true WHERE student_id = $1`, w.sid)
	fake := &aitest.Fake{Reply: aitest.Text(targetsJSON(nil))}

	got, err := e.service(fake).SuggestTargets(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "skipped" || len(got.Targets) != 0 {
		t.Fatalf("got %+v", got)
	}
	if len(fake.Requests()) != 0 {
		t.Errorf("the provider was called for a plan with no tasks to copy")
	}
}

// An archived subject's task is not sent (it is not copied either), and the other subjects still are.
func TestSuggestTargets_ArchivedSubjectsAreLeftOut(t *testing.T) {
	e := newEnv(t)
	w := e.nextWorld()
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, w.physics)
	fake := &aitest.Fake{Reply: aitest.Text(targetsJSON(map[int64]float64{w.physicsStudy: 12, w.mathStudy: 7}))}

	got, err := e.service(fake).SuggestTargets(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Targets) != 1 || got.Targets[w.mathStudy] != 7 {
		t.Fatalf("targets = %v, want only the math study task", got.Targets)
	}
	if user := fake.Requests()[0].User; strings.Contains(user, fmt.Sprintf(`"task_id":%d`, w.physicsStudy)) {
		t.Errorf("the archived subject's task was sent: %s", user)
	}
}

// The request carries neither the student's name nor any task title, even when a note and a title contain it.
func TestSuggestTargets_RequestIsAnonymous(t *testing.T) {
	e := newEnv(t)
	w := e.nextWorld()
	e.exec(`UPDATE tasks SET title = 'تمرین یکتای سارا محمدی' WHERE id = $1`, w.mathTests)
	e.report(w.plan, w.sid, "2026-09-23", "محمدی امروز کمی خسته بود")
	fake := &aitest.Fake{Reply: aitest.Text(targetsJSON(nil))}

	if _, err := e.service(fake).SuggestTargets(ctx, w.cid, w.plan); err != nil {
		t.Fatal(err)
	}
	reqs := fake.Requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	all := reqs[0].System + "\n" + reqs[0].User
	for _, banned := range []string{"سارا", "محمدی", "یکتا", token} {
		if strings.Contains(all, banned) {
			t.Errorf("request contains %q", banned)
		}
	}
}
