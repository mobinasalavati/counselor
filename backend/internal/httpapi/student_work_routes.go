package httpapi

import "github.com/gin-gonic/gin"

// registerStudentWorkRoutes wires the student plan and daily report routes. It is only reached from
// registerAuthRoutes, so requireStudent is always the group middleware, and NewRouter refuses to build
// when Deps.Reporting is set without Deps.Auth. Nothing here may be registered outside a group that
// carries requireStudent.
//
// The group is /s/me; its routes are "/plan", "/plans", "/plans/:id", "/reports" and "/reports/:date". The bare path "" would
// collide with the existing GET /s/me profile route, so each route names its own path.
func registerStudentWorkRoutes(v1 *gin.RouterGroup, d Deps, requireStudent gin.HandlerFunc) {
	if d.Reporting == nil {
		return
	}
	wa := &studentWorkAPI{logger: d.Logger, svc: d.Reporting}
	me := v1.Group("/s/me", NoStore(), requireStudent)
	me.GET("/plan", wa.plan)
	me.GET("/plans", wa.plans)
	me.GET("/plans/:id", wa.planDetail)
	me.GET("/reports", wa.listReports)
	me.PUT("/reports/:date", wa.putReport)
}
