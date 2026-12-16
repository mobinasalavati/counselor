package plans

import (
	"fmt"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
)

// The 409 conflicts of the plan lifecycle (spec §3-3: state conflicts).
var (
	ErrPlanNotDraft        = domain.Conflict("plan_not_draft", "این عملیات فقط روی برنامهٔ پیش‌نویس مجاز است")
	ErrPlanNotCancellable  = domain.Conflict("plan_not_cancellable", "فقط برنامهٔ پیش‌نویس یا فعال قابل لغو است")
	ErrPlanNotEditable     = domain.Conflict("plan_not_editable", "فقط برنامهٔ پیش‌نویس یا فعال قابل ویرایش است")
	ErrTaskHasReports      = domain.Conflict("task_has_reports", "تسک دارای گزارش را نمی‌توان حذف کرد یا درس، نوع و واحد آن را تغییر داد؛ عنوان، هدف و وزن قابل ویرایش است")
	ErrLastActiveTask      = domain.Conflict("last_active_task", "برنامهٔ فعال باید دست‌کم یک تسک داشته باشد؛ ابتدا تسک جدید اضافه کنید")
	ErrPlanEmpty           = domain.Conflict("plan_empty", "برنامهٔ بدون تسک قابل تأیید نیست")
	ErrActivePlanExists    = domain.Conflict("active_plan_exists", "این دانش‌آموز هم‌اکنون یک برنامهٔ فعال دارد")
	ErrDraftPlanExists     = domain.Conflict("draft_plan_exists", "این دانش‌آموز هم‌اکنون یک برنامهٔ پیش‌نویس دارد")
	ErrPlanOverlap         = domain.Conflict("plan_overlap", "بازهٔ برنامه با برنامهٔ فعال یا تمام‌شدهٔ دیگری همپوشانی دارد")
	ErrPlanReferenced      = domain.Conflict("plan_referenced", "این برنامه مبنای برنامهٔ دیگری است و حذف نمی‌شود؛ آن را لغو کنید")
	ErrReportsOutsideRange = domain.Conflict("reports_outside_range", "گزارش‌های ثبت‌شده خارج از بازهٔ جدید قرار می‌گیرند")
	ErrPlanNotCompletable  = domain.Conflict("plan_not_active", "فقط برنامهٔ فعال قابل بستن است")
	ErrPlanNotStarted      = domain.Conflict("plan_not_started", "این برنامه هنوز شروع نشده است؛ به‌جای بستن، آن را لغو کنید")
	ErrPlanNotLatest       = domain.Conflict("plan_not_latest", "فقط از آخرین برنامهٔ بسته‌شده می‌توان برنامهٔ بعدی ساخت")
	// ErrPlanNotCompleted (plan_not_completed) is shared with the analysis reads; GenerateNext attaches
	// Details {"status": <current status>}.
	ErrPlanNotCompleted = analytics.ErrPlanNotCompleted
)

// mapPgError translates the database constraints that guard plan state into conflicts, or returns nil
// when err is not one of them:
//   - 23505 uq_one_active_plan   -> active_plan_exists
//   - 23505 uq_one_draft_plan    -> draft_plan_exists
//   - 23P01 no_plan_overlap      -> plan_overlap
//
// The 23503 on study_plans_previous_plan_same_student_fkey is deliberately NOT mapped here: the constraint is
// raised both by deleting a referenced plan (-> plan_referenced) and by an INSERT or UPDATE that points
// previous_plan_id at a missing or other-student plan (not a conflict). Only Delete knows which one it is
// and maps it locally (isReferencedPlanViolation).
func mapPgError(err error) error {
	code, constraint, ok := domain.PgError(err)
	if !ok {
		return nil
	}
	switch {
	case code == domain.PgUniqueViolation && constraint == "uq_one_active_plan":
		return ErrActivePlanExists
	case code == domain.PgUniqueViolation && constraint == "uq_one_draft_plan":
		return ErrDraftPlanExists
	case code == domain.PgExclusionViolation && constraint == "no_plan_overlap":
		return ErrPlanOverlap
	}
	return nil
}

// isReferencedPlanViolation reports whether err is the foreign-key violation raised when a plan that another
// plan's previous_plan_id points at is deleted. Only meaningful for a DELETE statement.
func isReferencedPlanViolation(err error) bool {
	code, constraint, ok := domain.PgError(err)
	return ok && code == domain.PgForeignKeyViolation && constraint == "study_plans_previous_plan_same_student_fkey"
}

// wrap returns the mapped conflict when there is one, otherwise err annotated with the operation.
func wrap(op string, err error) error {
	if conflict := mapPgError(err); conflict != nil {
		return conflict
	}
	return fmt.Errorf("%s: %w", op, err)
}
