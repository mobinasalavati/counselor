package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/domain"
	"konkoor/internal/students"
)

// listSubjects implements GET /api/v1/students/:id/subjects?archived=.
func (a *studentsAPI) listSubjects(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	archived, ok := archivedParam(c)
	if !ok {
		return
	}
	out, err := a.svc.ListSubjects(c.Request.Context(), CounselorFrom(c).ID, id, archived)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"subjects": out})
}

// createSubjects implements POST /api/v1/students/:id/subjects; the body is a JSON array (spec §10).
func (a *studentsAPI) createSubjects(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in []students.SubjectInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.CreateSubjects(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"subjects": out})
}

// patchSubjectRequest is the wire form of students.SubjectUpdate; like patchStudentRequest it decodes
// the required name and baseline_level as domain.Opt so an explicit null is a "required" field error
// instead of being silently treated as absent.
type patchSubjectRequest struct {
	Name          domain.Opt[string] `json:"name"`
	BaselineLevel domain.Opt[string] `json:"baseline_level"`
	Resource      domain.Opt[string] `json:"resource"`
	Note          domain.Opt[string] `json:"note"`
}

func (a *studentsAPI) patchSubject(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var req patchSubjectRequest
	if !bindJSON(c, &req) {
		return
	}
	fields := domain.NewFieldErrors()
	in := students.SubjectUpdate{Resource: req.Resource, Note: req.Note}
	in.Name = requiredStringPtr("name", req.Name, fields)
	in.BaselineLevel = requiredStringPtr("baseline_level", req.BaselineLevel, fields)
	if len(fields) > 0 {
		ValidationFailed(c, fields)
		return
	}
	out, err := a.svc.UpdateSubject(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (a *studentsAPI) archiveSubject(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.ArchiveSubject(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
