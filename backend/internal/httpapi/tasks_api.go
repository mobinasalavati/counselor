package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/plans"
)

// createTasks implements POST /api/v1/plans/:id/tasks; the body is a JSON array, inserted in one transaction.
//
// plans.TaskInput is the whole wire shape: it has no source, plan_id, student_id or id, so a client can
// never set them (unknown keys are ignored, as in the student and subject handlers). Its target_value is
// a plain float64, so a missing or null target_value decodes to 0 and is reported as
// "tasks[i].target_value": "must_be_positive" rather than "required". That is deliberate: the answer is
// still a field-level 400 naming the field and no task is created. A missing weight defaults to 1.
func (a *plansAPI) createTasks(c *gin.Context) {
	pid, ok := resourceID(c)
	if !ok {
		return
	}
	var in []plans.TaskInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.CreateTasks(c.Request.Context(), CounselorFrom(c).ID, pid, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"tasks": out})
}

// patchTask implements PATCH /api/v1/tasks/:id. plans.TaskUpdate already decodes every field as
// domain.Opt and rejects an explicit null as "required", so no HTTP wire struct is needed here.
func (a *plansAPI) patchTask(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in plans.TaskUpdate
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.UpdateTask(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (a *plansAPI) deleteTask(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := a.svc.DeleteTask(c.Request.Context(), CounselorFrom(c).ID, id); err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}
