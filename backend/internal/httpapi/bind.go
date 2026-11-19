package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// bindJSON decodes the request body into dst; a malformed or wrongly typed body is a 400 and a body
// past the BodyLimit middleware's cap is a 413.
func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		bindFailed(c, err)
		return false
	}
	return true
}

// bindOptionalJSON is bindJSON for endpoints whose body may be absent.
func bindOptionalJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil && !errors.Is(err, io.EOF) {
		bindFailed(c, err)
		return false
	}
	return true
}

// bindFailed answers a body that could not be decoded: 413 when http.MaxBytesReader cut it off,
// otherwise 400 invalid_json.
func bindFailed(c *gin.Context, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "حجم درخواست بیش از حد مجاز است", nil)
		return
	}
	ValidationFailed(c, map[string]string{"body": "invalid_json"})
}

// resourceID parses :id, which must be a canonical positive decimal (digits only, no sign, no leading
// zero); anything else is simply a resource that does not exist.
func resourceID(c *gin.Context) (int64, bool) {
	if id, ok := parseResourceID(c.Param("id")); ok {
		return id, true
	}
	NotFound(c)
	return 0, false
}

func parseResourceID(s string) (int64, bool) {
	if s == "" || s[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil
}

// archivedParam reads ?archived=true|false (default false).
func archivedParam(c *gin.Context) (archived bool, ok bool) {
	switch c.Query("archived") {
	case "", "false":
		return false, true
	case "true":
		return true, true
	}
	ValidationFailed(c, map[string]string{"archived": "must_be_true_or_false"})
	return false, false
}
