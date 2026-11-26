package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/reporting"
)

// studentWorkAPI serves the student's plan and daily report routes (spec §10). Every handler takes the
// student id from StudentFrom(c).ID, set by RequireStudent from the session; nothing a client sends
// (path, query or body) names a student or a plan, and the service scopes every query by that id.
type studentWorkAPI struct {
	logger *slog.Logger
	svc    *reporting.Service
}

// plan implements GET /api/v1/s/me/plan: the active plan with each task's cumulative progress.
func (a *studentWorkAPI) plan(c *gin.Context) {
	p, err := a.svc.ActivePlan(c.Request.Context(), StudentFrom(c).ID)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// plans implements GET /api/v1/s/me/plans: the student's plans that were ever active, newest first.
func (a *studentWorkAPI) plans(c *gin.Context) {
	out, err := a.svc.ListPlans(c.Request.Context(), StudentFrom(c).ID)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"plans": out})
}

// planDetail implements GET /api/v1/s/me/plans/:id: one such plan with its tasks and reports. A foreign,
// missing, draft or never-activated plan is a 404, like a malformed id.
func (a *studentWorkAPI) planDetail(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	d, err := a.svc.PlanDetail(c.Request.Context(), StudentFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// listReports implements GET /api/v1/s/me/reports?from=&to= (both optional; the service applies the
// defaults and the range rules).
func (a *studentWorkAPI) listReports(c *gin.Context) {
	out, err := a.svc.List(c.Request.Context(), StudentFrom(c).ID, c.Query("from"), c.Query("to"))
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"reports": out})
}

// putReport implements PUT /api/v1/s/me/reports/:date: create or fully replace the report of that
// day. An absent body is a legal empty report. Unknown JSON keys, including any id, are ignored.
func (a *studentWorkAPI) putReport(c *gin.Context) {
	var in reporting.UpsertInput
	if !bindOptionalJSON(c, &in) {
		return
	}
	r, err := a.svc.Upsert(c.Request.Context(), StudentFrom(c).ID, c.Param("date"), in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, r)
}
