package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/studystats"
)

// statsAPI serves the study statistics (spec 2026-11-23 §6-4) to a student about themselves and to a
// counselor about one of their students. Every number comes from the service; ?scale= is day|week|month
// (default week) and ?date= the anchor (default today).
type statsAPI struct {
	logger *slog.Logger
	svc    *studystats.Service
}

// mine implements GET /api/v1/s/me/stats. The student id comes only from the session.
func (a *statsAPI) mine(c *gin.Context) {
	out, err := a.svc.ForStudent(c.Request.Context(), StudentFrom(c).ID, c.Query("scale"), c.Query("date"))
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// student implements GET /api/v1/students/:id/stats. Another counselor's or a missing student is a 404,
// like a malformed id; an archived student of the counselor is still readable.
func (a *statsAPI) student(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.ForCounselor(c.Request.Context(), CounselorFrom(c).ID, id, c.Query("scale"), c.Query("date"))
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
