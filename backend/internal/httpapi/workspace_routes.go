package httpapi

import "github.com/gin-gonic/gin"

// registerWorkspaceRoutes wires the Phase 4 counselor routes (spec §10: students, subjects, plans, tasks).
// It is only reached from registerAuthRoutes, so requireCounselor is always the group middleware, and
// NewRouter refuses to build when these services are set without Deps.Auth. Nothing here may be
// registered outside a group that carries requireCounselor.
func registerWorkspaceRoutes(v1 *gin.RouterGroup, studentsGroup *gin.RouterGroup, d Deps, requireCounselor gin.HandlerFunc) {
	if d.Students != nil {
		sa := &studentsAPI{logger: d.Logger, svc: d.Students}
		studentsGroup.GET("", sa.list)
		studentsGroup.POST("", sa.create)
		studentsGroup.GET("/:id", sa.get)
		studentsGroup.PATCH("/:id", sa.patch)
		studentsGroup.POST("/:id/archive", sa.archive)
		studentsGroup.GET("/:id/subjects", sa.listSubjects)
		studentsGroup.POST("/:id/subjects", sa.createSubjects)

		subjects := v1.Group("/subjects", NoStore(), requireCounselor)
		subjects.PATCH("/:id", sa.patchSubject)
		subjects.POST("/:id/archive", sa.archiveSubject)
	}

	if d.Plans != nil {
		pa := &plansAPI{logger: d.Logger, svc: d.Plans}
		studentsGroup.GET("/:id/plans", pa.listForStudent)
		studentsGroup.POST("/:id/plans", pa.create)

		plansGroup := v1.Group("/plans", NoStore(), requireCounselor)
		plansGroup.GET("/:id", pa.get)
		plansGroup.PATCH("/:id", pa.patch)
		plansGroup.DELETE("/:id", pa.remove)
		plansGroup.POST("/:id/approve", pa.approve)
		plansGroup.POST("/:id/cancel", pa.cancel)
		plansGroup.POST("/:id/tasks", pa.createTasks)

		tasksGroup := v1.Group("/tasks", NoStore(), requireCounselor)
		tasksGroup.PATCH("/:id", pa.patchTask)
		tasksGroup.DELETE("/:id", pa.deleteTask)
	}
}
