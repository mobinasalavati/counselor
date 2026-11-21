package reporting

import "konkoor/internal/domain"

// ErrPlanNotActive means the student has no active plan, so there is nothing to report against.
var ErrPlanNotActive = domain.Conflict("plan_not_active", "برنامهٔ فعالی برای ثبت گزارش وجود ندارد")
