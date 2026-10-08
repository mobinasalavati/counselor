package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

// studentID parses :id; a malformed or non-positive id is simply a resource that does not exist.
func studentID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		NotFound(c)
		return 0, false
	}
	return id, true
}

type setPinRequest struct {
	Pin string `json:"pin"`
}

// setPin implements POST /api/v1/students/:id/pin: { pin } sets it, {} (or no body) generates one.
// The generated PIN is returned exactly once, in a no-store response. The student is looked up
// by (id, authenticated counselor) inside the service, so another counselor's student is a 404.
func (a *authAPI) setPin(c *gin.Context) {
	id, ok := studentID(c)
	if !ok {
		return
	}
	var req setPinRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return
	}
	generated, err := a.svc.SetStudentPin(c.Request.Context(), CounselorFrom(c).ID, id, req.Pin)
	switch {
	case errors.Is(err, auth.ErrNotFound):
		NotFound(c)
	case errors.Is(err, auth.ErrInvalidInput):
		ValidationFailed(c, map[string]string{"pin": "must_be_4_digits"})
	case err != nil:
		internalError(c, a.logger, err)
	case generated != "":
		c.JSON(http.StatusOK, gin.H{"generated": true, "pin": generated})
	default:
		c.JSON(http.StatusOK, gin.H{"generated": false})
	}
}

// regenerateToken implements POST /api/v1/students/:id/regenerate-token (spec §7-2.4).
func (a *authAPI) regenerateToken(c *gin.Context) {
	id, ok := studentID(c)
	if !ok {
		return
	}
	token, err := a.svc.RegenerateStudentToken(c.Request.Context(), CounselorFrom(c).ID, id)
	switch {
	case errors.Is(err, auth.ErrNotFound):
		NotFound(c)
	case err != nil:
		internalError(c, a.logger, err)
	default:
		c.JSON(http.StatusOK, gin.H{"access_token": token})
	}
}
