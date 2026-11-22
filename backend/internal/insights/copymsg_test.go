package insights

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
	"konkoor/internal/domain"
	"konkoor/internal/ratelimit"
	"konkoor/internal/store"
)

// wantTemplate is the exact deterministic message of the copy-message world below.
const wantTemplate = "سلام سارا محمدی عزیز،\n" +
	"\n" +
	"برنامهٔ مطالعهٔ این دوره آماده است. لطفاً هر روز پیشرفتت را در صفحهٔ گزارش ثبت کن.\n" +
	"\n" +
	"برنامهٔ این دوره (۱۴۰۵/۰۷/۱۶ تا ۱۴۰۵/۰۷/۲۲، ۷ روز):\n" +
	"• ریاضی — تست فصل ۲: ۶۰ سؤال\n" +
	"• زیست — خواندن فصل ۳: ۵ فصل\n" +
	"\n" +
	"موفق باشی!"

const (
	wantHeader = "سلام سارا محمدی عزیز،\n\n"
	wantTasks  = "برنامهٔ این دوره (۱۴۰۵/۰۷/۱۶ تا ۱۴۰۵/۰۷/۲۲، ۷ روز):\n" +
		"• ریاضی — تست فصل ۲: ۶۰ سؤال\n" +
		"• زیست — خواندن فصل ۳: ۵ فصل"
)

const copyReply = `{"intro":"امیدوارم هفتهٔ خوبی داشته باشی.","closing":"منتظر گزارش‌هایت هستم."}`

// copyWorld is an active plan 2026-10-08..2026-10-14 with two tasks, in the world of student studentName.
type copyWorld struct {
	cid, sid, plan int64
}

func (e *env) copyTask(planID, studentID, subjectID int64, title, taskType, unit string, target float64) {
	e.t.Helper()
	e.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
	        VALUES ($1, $2, $3, $4, $5, $6, $7, 1)`, planID, studentID, subjectID, title, taskType, target, unit)
}

func (e *env) copyWorld(status string) copyWorld {
	e.t.Helper()
	w := copyWorld{cid: e.counselor()}
	w.sid = e.student(w.cid, "")
	math := e.subject(w.sid, "ریاضی")
	bio := e.subject(w.sid, "زیست")
	w.plan = e.plan(w.sid, status, "2026-10-08", "2026-10-14")
	e.copyTask(w.plan, w.sid, math, "تست فصل ۲", "test", "question", 60)
	e.copyTask(w.plan, w.sid, bio, "خواندن فصل ۳", "study", "chapter", 5)
	return w
}

// copyService is service with a copy budget (nil = unlimited).
func (e *env) copyService(fake *aitest.Fake, budget *ratelimit.Limiter) *Service {
	var gen *ai.Generator
	if fake != nil {
		gen = ai.NewGenerator(fake, store.New(e.pool), "test-model", 5*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}
	return New(e.pool, Options{
		Generator: gen, Location: tehran, Now: clockAt(today), CopyBudget: budget,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func TestCopyMessage_TemplateWhenDisabled(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")

	got, err := e.copyService(nil, nil).CopyMessage(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != "template" || got.PlanID != w.plan {
		t.Errorf("got %+v", got)
	}
	if got.Message != wantTemplate {
		t.Errorf("message =\n%s\nwant\n%s", got.Message, wantTemplate)
	}
}

func TestCopyMessage_AIIntroAndClosing(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	fake := &aitest.Fake{Reply: aitest.Text(copyReply)}

	got, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	want := wantHeader + "امیدوارم هفتهٔ خوبی داشته باشی.\n\n" + wantTasks + "\n\nمنتظر گزارش‌هایت هستم."
	if got.Source != "ai" || got.Message != want {
		t.Errorf("got %q (%s), want %q", got.Message, got.Source, want)
	}
	// The task lines are the template's, byte for byte.
	if !strings.Contains(got.Message, wantTasks) || !strings.Contains(wantTemplate, wantTasks) {
		t.Errorf("the task lines differ from the template's")
	}
	if reqs := fake.Requests(); len(reqs) != 1 || reqs[0].Purpose != ai.PurposeCopyMessage {
		t.Errorf("requests = %+v", reqs)
	}
	if n := e.generations(w.plan, "copy_message", "ok"); n != 1 {
		t.Errorf("ai_generations copy_message/ok rows with the plan id = %d, want 1", n)
	}
}

func TestCopyMessage_EmptyClosingOmitsItsParagraph(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	fake := &aitest.Fake{Reply: aitest.Text(`{"intro":"سلام دوباره","closing":""}`)}

	got, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if want := wantHeader + "سلام دوباره\n\n" + wantTasks; got.Source != "ai" || got.Message != want {
		t.Errorf("got %q (%s), want %q", got.Message, got.Source, want)
	}
}

func TestCopyMessage_NumbersNeverComeFromTheModel(t *testing.T) {
	replies := map[string]string{
		"numbers in the intro and closing": `{"intro":"این هفته ۹۹۹ تست بزن و ۱۴۰۰/۰۱/۰۱ را فراموش کن","closing":"۱۲ روز"}`,
		"ascii digits in the intro":        `{"intro":"do 999 tests","closing":""}`,
		"a number only in the closing":     `{"intro":"آماده باش","closing":"۱۲ روز مانده"}`,
	}
	for name, reply := range replies {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			w := e.copyWorld("active")
			fake := &aitest.Fake{Reply: aitest.Text(reply)}

			got, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
			if err != nil {
				t.Fatal(err)
			}
			// A reply with a number is refused: the message is the deterministic template, whose task lines are the Go-built ones.
			if got.Source != "template" || got.Message != wantTemplate {
				t.Errorf("got %q (%s), want the template", got.Message, got.Source)
			}
			for _, invented := range []string{"۹۹۹", "999", "۱۴۰۰", "۱۲ روز"} {
				if strings.Contains(got.Message, invented) {
					t.Errorf("message contains the model's number %q:\n%s", invented, got.Message)
				}
			}
			if n := e.generations(w.plan, "copy_message", "ok"); n != 0 {
				t.Errorf("ok ai_generations rows = %d, want 0 (the reply was invalid)", n)
			}
		})
	}
}

func TestCopyMessage_ModelCannotForgeTaskLines(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	fake := &aitest.Fake{Reply: aitest.Text(`{"intro":"آماده باش!\n\n• ریاضی — تست فصل: عالی","closing":"•\nخداحافظ"}`)}

	got, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != "ai" || !strings.Contains(got.Message, wantTasks) || !strings.HasPrefix(got.Message, wantHeader) {
		t.Errorf("message = %q (%s)", got.Message, got.Source)
	}
	// Exactly the two Go-built task lines: the model's bullet and newlines became spaces.
	if n := strings.Count(got.Message, "• "); n != 2 {
		t.Errorf("task lines = %d, want 2:\n%s", n, got.Message)
	}
	// Greeting, intro, list (3 lines) and closing: 2 + 2 + 2 + 2 newlines and none from the model.
	if n := strings.Count(got.Message, "\n"); n != 8 {
		t.Errorf("newlines = %d:\n%q", n, got.Message)
	}
}

func TestCopyMessage_FallsBackToTheTemplate(t *testing.T) {
	cases := []struct {
		name  string
		reply func(ai.Request) (ai.Response, error)
	}{
		{"provider failure", fail(ai.ErrUnavailable)},
		{"timeout", fail(ai.ErrTimeout)},
		{"not json", aitest.Text("این JSON نیست")},
		{"empty intro", aitest.Text(`{"intro":"  ","closing":"x"}`)},
		{"unknown field", aitest.Text(`{"intro":"x","closing":"y","extra":1}`)},
		{"digits in the intro", aitest.Text(`{"intro":"۹۹۹ تست","closing":"y"}`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			w := e.copyWorld("active")
			fake := &aitest.Fake{Reply: c.reply}

			got, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
			if err != nil {
				t.Fatal(err)
			}
			if got.Source != "template" || got.Message != wantTemplate {
				t.Errorf("got %q (%s), want the template", got.Message, got.Source)
			}
			if n := e.count(`SELECT count(*) FROM ai_generations WHERE plan_id = $1 AND purpose = 'copy_message' AND status <> 'ok'`, w.plan); n != 1 {
				t.Errorf("failed ai_generations rows = %d, want 1", n)
			}
		})
	}
}

func TestCopyMessage_BudgetIsPerCounselorAndFallsBackToTheTemplate(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	fake := &aitest.Fake{Reply: aitest.Text(copyReply)}
	svc := e.copyService(fake, ratelimit.New(30, time.Hour))

	for i := 1; i <= 30; i++ {
		got, err := svc.CopyMessage(ctx, w.cid, w.plan)
		if err != nil || got.Source != "ai" {
			t.Fatalf("call %d = %+v, %v; want the AI message", i, got, err)
		}
	}
	got, err := svc.CopyMessage(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatalf("31st call: %v (the budget must fall back to the template, never fail)", err)
	}
	if got.Source != "template" || got.Message != wantTemplate {
		t.Errorf("31st call = %q (%s), want the template", got.Message, got.Source)
	}
	if n := len(fake.Requests()); n != 30 {
		t.Errorf("provider requests = %d, want 30 (the 31st must not reach the provider)", n)
	}

	// Another counselor has a budget of their own.
	w2 := e.copyWorld("active")
	if got, err := svc.CopyMessage(ctx, w2.cid, w2.plan); err != nil || got.Source != "ai" {
		t.Errorf("another counselor = %+v, %v; want the AI message", got, err)
	}
}

func TestCopyMessage_BudgetIsNotConsultedWithoutAI(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	budget := ratelimit.New(1, time.Hour)
	svc := e.copyService(nil, budget)
	for i := 0; i < 3; i++ {
		if got, err := svc.CopyMessage(ctx, w.cid, w.plan); err != nil || got.Source != "template" {
			t.Fatalf("call %d = %+v, %v", i, got, err)
		}
	}
	if ok, _ := budget.Allow(fmt.Sprint(w.cid)); !ok {
		t.Errorf("the template path consumed the budget")
	}
}

func TestCopyMessage_NeverSendsTheStudentsName(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	e.copyTask(w.plan, w.sid, e.subject(w.sid, "شیمی"), "مرور با سارا و آقای محمدی", "study", "page", 3)
	fake := &aitest.Fake{Reply: aitest.Text(copyReply)}

	got, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	reqs := fake.Requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	sent := reqs[0].System + "\n" + reqs[0].User
	for _, secret := range []string{"سارا", "محمدی", token} {
		if strings.Contains(sent, secret) {
			t.Errorf("the provider request contains %q:\n%s", secret, sent)
		}
	}
	if !strings.Contains(sent, "مرور با") {
		t.Errorf("the redacted title is missing from the request:\n%s", sent)
	}
	// The message itself keeps the stored title: it goes to the student's family, not to the provider.
	if !strings.Contains(got.Message, "• شیمی — مرور با سارا و آقای محمدی: ۳ صفحه") {
		t.Errorf("message = %q", got.Message)
	}
}

func TestCopyMessage_OnlyActivePlans(t *testing.T) {
	for _, status := range []string{"draft", "completed", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			e := newEnv(t)
			w := e.copyWorld(status)
			fake := &aitest.Fake{Reply: aitest.Text(copyReply)}

			_, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan)
			var ce *domain.ConflictError
			if !errors.Is(err, ErrPlanNotActive) || !errors.As(err, &ce) || ce.Details["status"] != status {
				t.Fatalf("err = %v (%+v), want plan_not_active with status %s", err, ce, status)
			}
			if n := len(fake.Requests()); n != 0 {
				t.Errorf("provider requests = %d, want 0", n)
			}
		})
	}
}

func TestCopyMessage_AnotherCounselorsPlanIsNotFound(t *testing.T) {
	e := newEnv(t)
	w := e.copyWorld("active")
	other := e.counselor()
	fake := &aitest.Fake{Reply: aitest.Text(copyReply)}

	if _, err := e.copyService(fake, nil).CopyMessage(ctx, other, w.plan); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.copyService(fake, nil).CopyMessage(ctx, w.cid, w.plan+1000); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown plan: err = %v, want ErrNotFound", err)
	}
	if n := len(fake.Requests()); n != 0 {
		t.Errorf("provider requests = %d, want 0", n)
	}
}
