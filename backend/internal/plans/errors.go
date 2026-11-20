package plans

import (
	"fmt"

	"konkoor/internal/domain"
)

// The 409 conflicts of the plan lifecycle (spec §3-3: state conflicts).
var (
	ErrPlanNotDraft        = domain.Conflict("plan_not_draft", "این عملیات فقط روی برنامهٔ پیش‌نویس مجاز است")
	ErrPlanNotCancellable  = domain.Conflict("plan_not_cancellable", "فقط برنامهٔ پیش‌نویس یا فعال قابل لغو است")
	ErrPlanNotEditable     = domain.Conflict("plan_not_editable", "فقط تاریخ برنامهٔ پیش‌نویس یا فعال قابل ویرایش است")
	ErrPlanEmpty           = domain.Conflict("plan_empty", "برنامهٔ بدون تسک قابل تأیید نیست")
	ErrActivePlanExists    = domain.Conflict("active_plan_exists", "این دانش‌آموز هم‌اکنون یک برنامهٔ فعال دارد")
	ErrDraftPlanExists     = domain.Conflict("draft_plan_exists", "این دانش‌آموز هم‌اکنون یک برنامهٔ پیش‌نویس دارد")
	ErrPlanOverlap         = domain.Conflict("plan_overlap", "بازهٔ برنامه با برنامهٔ فعال یا تمام‌شدهٔ دیگری همپوشانی دارد")
	ErrPlanReferenced      = domain.Conflict("plan_referenced", "این برنامه مبنای برنامهٔ دیگری است و حذف نمی‌شود؛ آن را لغو کنید")
	ErrReportsOutsideRange = domain.Conflict("reports_outside_range", "گزارش‌های ثبت‌شده خارج از بازهٔ جدید قرار می‌گیرند")
)

// mapPgError translates the database constraints that guard plan state into conflicts, or returns nil
// when err is not one of them:
//   - 23505 uq_one_active_plan   -> active_plan_exists
//   - 23505 uq_one_draft_plan    -> draft_plan_exists
//   - 23P01 no_plan_overlap      -> plan_overlap
//   - 23503 study_plans_previous_plan_same_student_fkey (deleting a referenced plan) -> plan_referenced
//
// The 23503 mapping is DELETE-only: the same constraint is also raised by an INSERT or UPDATE that sets a
// previous_plan_id pointing at a missing or other-student plan, and that must NOT read as "plan_referenced".
// mapPgError cannot tell the statements apart, so today the mapping is only correct because Delete
// (lifecycle.go) is the one caller that can hit it. A future writer of previous_plan_id (Phase 9
// generate-next) must not pass its errors through wrap/mapPgError unchanged for this constraint.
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
	case code == domain.PgForeignKeyViolation && constraint == "study_plans_previous_plan_same_student_fkey":
		return ErrPlanReferenced
	}
	return nil
}

// wrap returns the mapped conflict when there is one, otherwise err annotated with the operation.
func wrap(op string, err error) error {
	if conflict := mapPgError(err); conflict != nil {
		return conflict
	}
	return fmt.Errorf("%s: %w", op, err)
}
