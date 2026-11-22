package insights

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/ai"
	"konkoor/internal/domain"
	"konkoor/internal/jalali"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
)

// ErrPlanNotActive answers 409 when a message is requested for a plan that is not active (details.status is
// its status): the message announces the plan the student is working on now.
var ErrPlanNotActive = domain.Conflict("plan_not_active", "پیام فقط برای برنامهٔ فعال ساخته می‌شود")

// CopyMessage is the message the counselor copies and sends to the student. Source says where the intro and
// closing came from: "ai" or "template". Nothing is stored: it is built on every request.
type CopyMessage struct {
	PlanID  int64  `json:"plan_id"`
	Message string `json:"message"`
	Source  string `json:"source"`
}

const (
	sourceAI       = "ai"
	sourceTemplate = "template"

	templateIntro   = "برنامهٔ مطالعهٔ این دوره آماده است. لطفاً هر روز پیشرفتت را در صفحهٔ گزارش ثبت کن."
	templateClosing = "موفق باشی!"
)

// unitNames are the Persian words of the task units.
var unitNames = map[string]string{
	"question": "سؤال",
	"page":     "صفحه",
	"chapter":  "فصل",
	"session":  "جلسه",
	"item":     "مورد",
}

// CopyMessage builds the message of an active plan of the counselor. Go writes the greeting with the
// student's name and the whole task list (subject, title, target and unit, all from the database); the model
// only writes the intro and the closing, so no name or number ever comes from it. Without a provider, with a
// provider failure or an invalid reply, or with the counselor's budget used up, the intro and closing are the
// fixed template ones (Source "template"). The budget is only consulted when a provider call would be made,
// and running out of it is never an error.
//
// The student's name is used here, in the final text only; the provider request carries the task titles
// after ai.RedactName and no name. No transaction is open during the provider call. Errors: domain.ErrNotFound
// for a plan that is not the counselor's and ErrPlanNotActive.
func (s *Service) CopyMessage(ctx context.Context, counselorID, planID int64) (CopyMessage, error) {
	plan, err := s.q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: planID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return CopyMessage{}, domain.ErrNotFound
	}
	if err != nil {
		return CopyMessage{}, fmt.Errorf("insights: get plan: %w", err)
	}
	if plan.Status != "active" {
		return CopyMessage{}, ErrPlanNotActive.With(map[string]any{"status": plan.Status})
	}
	facts, err := s.q.GetStudentPromptFacts(ctx, store.GetStudentPromptFactsParams{PlanID: planID, CounselorID: counselorID})
	if err != nil {
		return CopyMessage{}, fmt.Errorf("insights: get student facts: %w", err)
	}
	rows, err := s.q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: planID, CounselorID: counselorID})
	if err != nil {
		return CopyMessage{}, fmt.Errorf("insights: list tasks: %w", err)
	}

	start, end := jalali.FormatDate(plan.StartDate.Time), jalali.FormatDate(plan.EndDate.Time)
	days := domain.DaysInclusive(plan.StartDate.Time, plan.EndDate.Time)
	lines := make([]string, len(rows))
	mc := ai.MessageContext{StartJalali: start, EndJalali: end, Days: days, Tasks: make([]ai.MessageTask, len(rows))}
	for i, r := range rows {
		target := numeric.ToFloat(r.TargetValue)
		lines[i] = fmt.Sprintf("• %s — %s: %s %s", r.SubjectName, r.Title, jalali.FormatNumber(target), unitName(r.Unit))
		mc.Tasks[i] = ai.MessageTask{
			SubjectName: ai.RedactName(r.SubjectName, facts.Name),
			Title:       ai.RedactName(r.Title, facts.Name),
			TaskType:    r.TaskType,
			Unit:        r.Unit,
			Target:      target,
		}
	}
	list := fmt.Sprintf("برنامهٔ این دوره (%s تا %s، %s روز):\n%s",
		start, end, jalali.PersianDigits(strconv.Itoa(days)), strings.Join(lines, "\n"))

	parts, source := ai.MessageParts{Intro: templateIntro, Closing: templateClosing}, sourceTemplate
	if s.gen != nil && s.allowCopy(counselorID) {
		var got ai.MessageParts
		_, genErr := s.gen.Generate(ctx, planID, ai.CopyMessageRequest(mc), func(content string) error {
			var perr error
			got, perr = ai.ParseMessageParts(content)
			return perr
		})
		if genErr == nil {
			parts, source = got, sourceAI
		}
	}

	var b strings.Builder
	b.WriteString("سلام " + facts.Name + " عزیز،\n\n")
	b.WriteString(parts.Intro + "\n\n")
	b.WriteString(list)
	if parts.Closing != "" {
		b.WriteString("\n\n" + parts.Closing)
	}
	return CopyMessage{PlanID: planID, Message: b.String(), Source: source}, nil
}

// allowCopy spends one unit of the counselor's copy-message budget (always true without a budget).
func (s *Service) allowCopy(counselorID int64) bool {
	if s.copyBudget == nil {
		return true
	}
	ok, _ := s.copyBudget.Allow(strconv.FormatInt(counselorID, 10))
	return ok
}

func unitName(unit string) string {
	if n, ok := unitNames[unit]; ok {
		return n
	}
	return unit
}
