package httpapi

import (
	"encoding/json"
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
	// Pin is kept raw so an absent key (generate) can be told apart from null or "" (rejected).
	Pin json.RawMessage `json:"pin"`
}

// setPin implements POST /api/v1/students/:id/pin. An absent "pin" key (empty body or {}) generates
// a PIN; a present "pin" must be a 4-digit string. null, "" and other types are 400, so a client
// bug cannot silently rotate a PIN and revoke the student's sessions. The generated PIN is
// returned exactly once, in a no-store response. The student is looked up by (id, authenticated
// counselor) inside the service, so another counselor's student is a 404.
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
	pin := ""
	if len(req.Pin) > 0 { // key present
		if err := json.Unmarshal(req.Pin, &pin); err != nil || !auth.ValidPin(pin) {
			ValidationFailed(c, map[string]string{"pin": "must_be_4_digits"})
			return
		}
	}
	generated, err := a.svc.SetStudentPin(c.Request.Context(), CounselorFrom(c).ID, id, pin)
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
