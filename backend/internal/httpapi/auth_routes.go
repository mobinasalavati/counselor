package httpapi

import "github.com/gin-gonic/gin"

// registerAuthRoutes wires the spec §10 authentication endpoints. It is only called when
// Deps.Auth is set, so health-only routers (and their tests) need no database.
func registerAuthRoutes(v1 *gin.RouterGroup, d Deps, limits *Limits) {
	api := &authAPI{logger: d.Logger, svc: d.Auth, limits: limits, secure: d.CookieSecure}
	requireCounselor := RequireCounselor(d.Auth, limits, d.Logger)

	authGroup := v1.Group("/auth", NoStore())
	authGroup.POST("/login", RateLimitBy(limits.LoginIP, func(c *gin.Context) string { return c.ClientIP() }), api.login)
	authGroup.POST("/logout", api.logout)
	authGroup.GET("/me", requireCounselor, api.me)
}
