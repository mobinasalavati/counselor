package httpapi

import "github.com/gin-gonic/gin"

// registerWorkspaceRoutes wires the counselor routes: the Phase 4 students, subjects, plans and tasks
// (spec §10), and the Phase 6 additions:
//
//	POST /plans/:id/complete                                           (Plans)
//	POST /plans/:id/generate-next                                      (Plans, 10/hour per counselor)
//	POST /plans/:id/analysis/regenerate-notes                          (Insights, 10/hour per counselor)
//	GET  /plans/:id/copy-message                                       (Insights; 30 provider calls/hour per counselor, then the template)
//	GET  /plans/:id/reports                                            (Reporting)
//	GET  /plans/:id/analysis, GET /dashboard,
//	GET  /students/:id/subjects/:sid/history                           (Analytics)
//	GET  /students/:id/stats                                           (Stats)
//
// It is only reached from registerAuthRoutes, so requireCounselor is always the group middleware, and
// NewRouter refuses to build when these services are set without Deps.Auth. Nothing here may be
// registered outside a group that carries requireCounselor.
func registerWorkspaceRoutes(v1 *gin.RouterGroup, studentsGroup *gin.RouterGroup, d Deps, limits *Limits, requireCounselor gin.HandlerFunc) {
	if d.Accountability != nil {
		a := &accountabilityAPI{logger: d.Logger, svc: d.Accountability}
		studentsGroup.GET("/:id/reporting-policy", a.counselorStatus)
		studentsGroup.PUT("/:id/reporting-policy", a.policy)
		studentsGroup.GET("/:id/reporting-status", a.counselorStatus)
		studentsGroup.POST("/:id/reporting-waivers", a.waive)
	}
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

	// The plans group also carries the reports and analysis reads, which exist without Deps.Plans.
	var plansGroup *gin.RouterGroup
	if d.Plans != nil || d.Reporting != nil || d.Analytics != nil || d.Insights != nil || d.Motivation != nil {
		plansGroup = v1.Group("/plans", NoStore(), requireCounselor)
	}
	if d.Motivation != nil {
		a := &motivationAPI{logger: d.Logger, svc: d.Motivation}
		plansGroup.GET("/:id/reports/:date/review", a.review)
		plansGroup.PUT("/:id/reports/:date/review", a.review)
		plansGroup.GET("/:id/explanation", a.explanation)
		plansGroup.PUT("/:id/explanation", a.explanation)
	}

	if d.Plans != nil {
		pa := &plansAPI{logger: d.Logger, svc: d.Plans}
		studentsGroup.GET("/:id/plans", pa.listForStudent)
		studentsGroup.POST("/:id/plans", pa.create)

		plansGroup.GET("/:id", pa.get)
		plansGroup.PATCH("/:id", pa.patch)
		plansGroup.DELETE("/:id", pa.remove)
		plansGroup.POST("/:id/approve", pa.approve)
		plansGroup.POST("/:id/cancel", pa.cancel)
		plansGroup.POST("/:id/complete", pa.complete)
		plansGroup.POST("/:id/generate-next", RateLimitBy(limits.GenerateNext, counselorKey), pa.generateNext)
		plansGroup.POST("/:id/tasks", pa.createTasks)

		tasksGroup := v1.Group("/tasks", NoStore(), requireCounselor)
		tasksGroup.PATCH("/:id", pa.patchTask)
		tasksGroup.DELETE("/:id", pa.deleteTask)
	}

	if d.Reporting != nil {
		ra := &planReportsAPI{logger: d.Logger, svc: d.Reporting}
		plansGroup.GET("/:id/reports", ra.list)
	}

	if d.Analytics != nil {
		aa := &analyticsAPI{logger: d.Logger, svc: d.Analytics}
		plansGroup.GET("/:id/analysis", aa.analysis)
		studentsGroup.GET("/:id/subjects/:sid/history", aa.subjectHistory)
		v1.Group("/dashboard", NoStore(), requireCounselor).GET("", aa.dashboard)
	}

	if d.Stats != nil {
		st := &statsAPI{logger: d.Logger, svc: d.Stats}
		studentsGroup.GET("/:id/stats", st.student)
	}

	if d.Insights != nil {
		ia := &insightsAPI{logger: d.Logger, svc: d.Insights}
		plansGroup.POST("/:id/analysis/regenerate-notes", RateLimitBy(limits.RegenerateNotes, counselorKey), ia.regenerateNotes)
		plansGroup.GET("/:id/copy-message", ia.copyMessage)
	}
}
