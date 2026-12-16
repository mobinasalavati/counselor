package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"konkoor/internal/motivation"
)

type motivationAPI struct {
	logger *slog.Logger
	svc    *motivation.Service
}

func (a *motivationAPI) respond(c *gin.Context, out any, err error) {
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
func (a *motivationAPI) status(c *gin.Context) {
	out, err := a.svc.Status(c.Request.Context(), StudentFrom(c).ID)
	a.respond(c, out, err)
}
func (a *motivationAPI) goal(c *gin.Context) {
	var in struct {
		Target int `json:"target"`
	}
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.SetGoal(c.Request.Context(), StudentFrom(c).ID, in.Target)
	a.respond(c, out, err)
}
func (a *motivationAPI) drafts(c *gin.Context) {
	out, err := a.svc.Drafts(c.Request.Context(), StudentFrom(c).ID)
	a.respond(c, gin.H{"drafts": out}, err)
}
func (a *motivationAPI) draft(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	sid := StudentFrom(c).ID
	if c.Request.Method == http.MethodGet {
		out, err := a.svc.GetDraft(c.Request.Context(), sid, id, c.Param("date"))
		a.respond(c, out, err)
		return
	}
	var in motivation.DraftInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.SaveDraft(c.Request.Context(), sid, id, c.Param("date"), in)
	a.respond(c, out, err)
}
func (a *motivationAPI) review(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	cid := CounselorFrom(c).ID
	if c.Request.Method == http.MethodGet {
		out, err := a.svc.CounselorReview(c.Request.Context(), cid, id, c.Param("date"))
		a.respond(c, out, err)
		return
	}
	var in motivation.ReviewInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.SaveReview(c.Request.Context(), cid, id, c.Param("date"), in)
	a.respond(c, out, err)
}
func (a *motivationAPI) studentReview(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.StudentReview(c.Request.Context(), StudentFrom(c).ID, id, c.Param("date"))
	a.respond(c, out, err)
}
func (a *motivationAPI) explanation(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	cid := CounselorFrom(c).ID
	if c.Request.Method == http.MethodGet {
		out, err := a.svc.CounselorExplanation(c.Request.Context(), cid, id)
		a.respond(c, out, err)
		return
	}
	var in motivation.ExplanationInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.SaveExplanation(c.Request.Context(), cid, id, in)
	a.respond(c, out, err)
}
func (a *motivationAPI) studentExplanation(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.StudentExplanation(c.Request.Context(), StudentFrom(c).ID, id)
	a.respond(c, out, err)
}
