package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/analytics"
	"konkoor/internal/insights"
	"konkoor/internal/reporting"
)

// analyticsAPI serves the counselor's dashboard, a completed plan's analysis and a subject's history
// (spec §10). Every handler passes CounselorFrom(c).ID to the service, which scopes each query by it.
type analyticsAPI struct {
	logger *slog.Logger
	svc    *analytics.Service
}

// dashboard implements GET /api/v1/dashboard.
func (a *analyticsAPI) dashboard(c *gin.Context) {
	out, err := a.svc.Dashboard(c.Request.Context(), CounselorFrom(c).ID)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// analysis implements GET /api/v1/plans/:id/analysis.
func (a *analyticsAPI) analysis(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.Analysis(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// subjectHistory implements GET /api/v1/students/:id/subjects/:sid/history. Both ids follow resourceID:
// anything but a canonical positive decimal is a resource that does not exist.
func (a *analyticsAPI) subjectHistory(c *gin.Context) {
	studentID, ok := resourceID(c)
	if !ok {
		return
	}
	subjectID, ok := parseResourceID(c.Param("sid"))
	if !ok {
		NotFound(c)
		return
	}
	out, err := a.svc.SubjectHistory(c.Request.Context(), CounselorFrom(c).ID, studentID, subjectID)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// planReportsAPI serves the counselor's read of a plan's daily reports.
type planReportsAPI struct {
	logger *slog.Logger
	svc    *reporting.Service
}

// list implements GET /api/v1/plans/:id/reports. The list is never null.
func (a *planReportsAPI) list(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.ListForPlan(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"reports": out})
}

// insightsAPI serves the AI notes of a completed plan's analysis and the Copy Message of an active one.
type insightsAPI struct {
	logger *slog.Logger
	svc    *insights.Service
}

// regenerateNotes implements POST /api/v1/plans/:id/analysis/regenerate-notes: it asks the model for new
// notes and answers 200 with the analysis, whose ai_status says whether it worked ('failed' keeps the old
// text). The request has no body; a malformed or trailing one is still refused. The call can take as long as
// the AI timeout; the per-counselor limit sits in front of it.
func (a *insightsAPI) regenerateNotes(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if !bindOptionalJSON(c, &struct{}{}) {
		return
	}
	out, err := a.svc.RegenerateNotes(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// copyMessage implements GET /api/v1/plans/:id/copy-message: the message of an active plan for the counselor
// to send to the student, as {plan_id, message, source}. A provider failure or a used-up budget is not an
// error: the message then comes from the template (source "template"). It is built on every call and never
// stored.
func (a *insightsAPI) copyMessage(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.CopyMessage(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
