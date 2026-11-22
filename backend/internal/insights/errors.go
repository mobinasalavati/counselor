package insights

import "konkoor/internal/domain"

// ErrAnalysisNotStored answers 409 when notes are requested for a completed plan that has no stored
// analysis (it was closed by the replace_active path, which stores none): there is nothing to attach them to.
var ErrAnalysisNotStored = domain.Conflict("analysis_not_stored", "برای این برنامه تحلیل ذخیره‌شده‌ای وجود ندارد")
