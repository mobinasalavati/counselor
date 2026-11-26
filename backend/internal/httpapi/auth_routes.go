package httpapi

import "github.com/gin-gonic/gin"

// registerAuthRoutes wires the spec §10 authentication endpoints, plus the routes a student session opens:
// GET /s/me and, through registerStudentWorkRoutes, the student plan and daily report routes (only when
// Deps.Reporting is set) and the stats route (only when Deps.Stats is set). It is only called when Deps.Auth is set, so health-only routers (and their
// tests) need no database.
func registerAuthRoutes(r *gin.Engine, v1 *gin.RouterGroup, d Deps, limits *Limits) {
	api := &authAPI{logger: d.Logger, svc: d.Auth, limits: limits, secure: d.CookieSecure, aiEnabled: d.AIEnabled}
	requireCounselor := RequireCounselor(d.Auth, limits, d.Logger)
	requireStudent := RequireStudent(d.Auth, limits, d.Logger)

	// Counselor session.
	authGroup := v1.Group("/auth", NoStore())
	authGroup.POST("/login", RateLimitBy(limits.LoginIP, clientKey), api.login)
	authGroup.POST("/logout", api.logout)
	authGroup.GET("/me", requireCounselor, api.me)

	// Counselor-managed students (credentials here, the Phase 4 profile and subject routes through
	// registerWorkspaceRoutes). These responses can carry a plaintext PIN or access token, hence
	// NoStore on the whole group.
	students := v1.Group("/students", NoStore(), requireCounselor)
	students.POST("/:id/pin", api.setPin)
	students.POST("/:id/regenerate-token", api.regenerateToken)
	registerWorkspaceRoutes(v1, students, d, limits, requireCounselor)

	// Student session. /s/... stays outside /api/v1 (spec §3-3). The verify-pin limiter is keyed
	// by access token only, never by IP (spec §7-3); see verifyPinLimitKey. AccessLog records
	// the route template, so the token in this path never reaches the logs.
	s := r.Group("/s", NoStore())
	s.POST("/logout", api.studentLogout)
	// The per-client cap runs first so refused requests never consume a student's per-token budget.
	s.POST("/:access_token/verify-pin",
		RateLimitBy(limits.VerifyPinClient, func(c *gin.Context) string { return "pin-client:" + clientKey(c) }),
		RateLimitBy(limits.VerifyPin, verifyPinLimitKey),
		api.verifyPin)
	v1.GET("/s/me", NoStore(), requireStudent, api.studentMe)
	registerStudentWorkRoutes(v1, d, requireStudent)
}
