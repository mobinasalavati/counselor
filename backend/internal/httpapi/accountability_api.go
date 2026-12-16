package httpapi

import (
	"github.com/gin-gonic/gin"
	"konkoor/internal/accountability"
	"konkoor/internal/reporting"
	"log/slog"
)

type accountabilityAPI struct {
	logger  *slog.Logger
	svc     *accountability.Service
	reports *reporting.Service
}

func (a *accountabilityAPI) status(c *gin.Context) {
	out, err := a.svc.ForStudent(c.Request.Context(), StudentFrom(c).ID)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(200, out)
}
func (a *accountabilityAPI) counselorStatus(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.ForCounselor(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(200, out)
}
func (a *accountabilityAPI) policy(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in accountability.PolicyInput
	if !bindOptionalJSON(c, &in) {
		return
	}
	out, err := a.svc.SetPolicy(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(200, out)
}
func (a *accountabilityAPI) waive(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in struct {
		IDs    []int64 `json:"obligation_ids"`
		Reason string  `json:"reason"`
	}
	if !bindOptionalJSON(c, &in) {
		return
	}
	out, err := a.svc.Waive(c.Request.Context(), CounselorFrom(c).ID, id, in.IDs, in.Reason)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(200, out)
}
func (a *accountabilityAPI) form(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.reports.ObligationForm(c.Request.Context(), StudentFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(200, out)
}
func (a *accountabilityAPI) submit(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in reporting.ObligationInput
	if !bindOptionalJSON(c, &in) {
		return
	}
	out, err := a.reports.SubmitObligation(c.Request.Context(), StudentFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(200, out)
}
