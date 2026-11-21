package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

// plansAPI serves the plan lifecycle and task routes (spec §10). Every handler passes
// CounselorFrom(c).ID to the service, which scopes each query by it.
type plansAPI struct {
	logger *slog.Logger
	svc    *plans.Service
}

// listForStudent implements GET /api/v1/students/:id/plans (history, newest first).
func (a *plansAPI) listForStudent(c *gin.Context) {
	sid, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.List(c.Request.Context(), CounselorFrom(c).ID, sid)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"plans": out})
}

// create implements POST /api/v1/students/:id/plans: a new draft.
func (a *plansAPI) create(c *gin.Context) {
	sid, ok := resourceID(c)
	if !ok {
		return
	}
	var in plans.CreateInput
	if !bindJSON(c, &in) {
		return
	}
	p, err := a.svc.Create(c.Request.Context(), CounselorFrom(c).ID, sid, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (a *plansAPI) get(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	d, err := a.svc.Detail(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// patchPlanRequest is the wire form of plans.UpdateInput. Both dates are required columns, so
// plans.UpdateInput models them as *string, where an explicit JSON null and an absent key both decode
// to nil and a null would be silently ignored. Decoding them as domain.Opt lets the handler reject null
// with a "required" field error before the service is called. wire_drift_test.go keeps the JSON names
// of this struct and of plans.UpdateInput equal.
type patchPlanRequest struct {
	StartDate domain.Opt[string] `json:"start_date"`
	EndDate   domain.Opt[string] `json:"end_date"`
}

func (a *plansAPI) patch(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var req patchPlanRequest
	if !bindJSON(c, &req) {
		return
	}
	fields := domain.NewFieldErrors()
	var in plans.UpdateInput
	in.StartDate = requiredStringPtr("start_date", req.StartDate, fields)
	in.EndDate = requiredStringPtr("end_date", req.EndDate, fields)
	if len(fields) > 0 {
		ValidationFailed(c, fields)
		return
	}
	p, err := a.svc.Update(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

type approveRequest struct {
	// ReplaceActive completes the student's current active plan and activates this draft in one
	// transaction; without it an existing active plan is a 409 active_plan_exists. An absent or null
	// value means false.
	ReplaceActive bool `json:"replace_active"`
}

// approve implements POST /api/v1/plans/:id/approve. The body is optional.
func (a *plansAPI) approve(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var req approveRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	p, err := a.svc.Approve(c.Request.Context(), CounselorFrom(c).ID, id, req.ReplaceActive)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (a *plansAPI) cancel(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	p, err := a.svc.Cancel(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// complete implements POST /api/v1/plans/:id/complete: it closes the active plan and stores its analysis.
// The request has no body; a malformed or trailing one is still refused.
func (a *plansAPI) complete(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if !bindOptionalJSON(c, &struct{}{}) {
		return
	}
	out, err := a.svc.Complete(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// generateNext implements POST /api/v1/plans/:id/generate-next: 201 with the new draft, or 200 with
// already_existed true when the student already had a draft (spec §8-6). The request has no body.
func (a *plansAPI) generateNext(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if !bindOptionalJSON(c, &struct{}{}) {
		return
	}
	out, err := a.svc.GenerateNext(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	status := http.StatusCreated
	if out.AlreadyExisted {
		status = http.StatusOK
	}
	c.JSON(status, out)
}

// remove implements DELETE /api/v1/plans/:id (drafts only).
func (a *plansAPI) remove(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := a.svc.Delete(c.Request.Context(), CounselorFrom(c).ID, id); err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}
