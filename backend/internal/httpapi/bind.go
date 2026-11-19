package httpapi

import (
	"errors"
	"io"
	"strconv"

	"github.com/gin-gonic/gin"
)

// bindJSON decodes the request body into dst; a malformed or wrongly typed body is a 400.
func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return false
	}
	return true
}

// bindOptionalJSON is bindJSON for endpoints whose body may be absent.
func bindOptionalJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil && !errors.Is(err, io.EOF) {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return false
	}
	return true
}

// resourceID parses :id; a malformed or non-positive id is simply a resource that does not exist.
func resourceID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		NotFound(c)
		return 0, false
	}
	return id, true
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
