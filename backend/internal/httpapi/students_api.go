package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/domain"
	"konkoor/internal/students"
)

// studentsAPI serves the counselor's student and subject routes (spec §10). Every handler passes
// CounselorFrom(c).ID to the service, which scopes each query by it.
type studentsAPI struct {
	logger *slog.Logger
	svc    *students.Service
}

// create implements POST /api/v1/students. The response carries the one-time PIN and the access
// token, so the whole /students group is no-store.
func (a *studentsAPI) create(c *gin.Context) {
	var in students.CreateInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.Create(c.Request.Context(), CounselorFrom(c).ID, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (a *studentsAPI) list(c *gin.Context) {
	archived, ok := archivedParam(c)
	if !ok {
		return
	}
	items, err := a.svc.List(c.Request.Context(), CounselorFrom(c).ID, archived)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"students": items})
}

func (a *studentsAPI) get(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	d, err := a.svc.Get(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// patchStudentRequest is the wire form of students.UpdateInput. name, track and grade are required
// columns, so students.UpdateInput models them as *string, where an explicit JSON null and an absent
// key both decode to nil and a null would be silently ignored. Decoding them as domain.Opt lets the
// handler tell the two apart and reject null with a field error before the service is called.
type patchStudentRequest struct {
	Name       domain.Opt[string] `json:"name"`
	Track      domain.Opt[string] `json:"track"`
	Grade      domain.Opt[string] `json:"grade"`
	TargetRank domain.Opt[int]    `json:"target_rank"`
	ExamDate   domain.Opt[string] `json:"exam_date"`
}

// toInput rejects explicit nulls on the required fields (field error "required") and otherwise maps
// the request onto the unchanged students.UpdateInput. fields is empty when the request is acceptable.
func (r patchStudentRequest) toInput() (in students.UpdateInput, fields domain.FieldErrors) {
	fields = domain.NewFieldErrors()
	in.TargetRank, in.ExamDate = r.TargetRank, r.ExamDate
	in.Name = requiredStringPtr("name", r.Name, fields)
	in.Track = requiredStringPtr("track", r.Track, fields)
	in.Grade = requiredStringPtr("grade", r.Grade, fields)
	return in, fields
}

// requiredStringPtr returns nil for an absent key, a pointer to the value for a present one, and
// records "required" for an explicit null.
func requiredStringPtr(field string, o domain.Opt[string], fields domain.FieldErrors) *string {
	switch {
	case !o.Set:
		return nil
	case o.Null:
		fields.Add(field, "required")
		return nil
	}
	v := o.Value
	return &v
}

func (a *studentsAPI) patch(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var req patchStudentRequest
	if !bindJSON(c, &req) {
		return
	}
	in, fields := req.toInput()
	if len(fields) > 0 {
		ValidationFailed(c, fields)
		return
	}
	st, err := a.svc.Update(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

func (a *studentsAPI) archive(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	st, err := a.svc.Archive(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, st)
}
