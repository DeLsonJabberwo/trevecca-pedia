package main

import (
	"os"
	"web/auth"
	"web/config"
	"web/dashboard"
	"web/handlers/image"
	"web/handlers/search"
	"web/users"
	"web/utils"
	"web/wiki"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := utils.NewLogger()
	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	r := gin.New()
	r.Use(utils.RequestCompletionLogger(logger), utils.StructuredRecovery(logger))
	r.Use(auth.LoadUser())
	r.SetTrustedProxies(nil)

	r.Static("./static", "static")
	r.GET("/", wiki.GetHome)
	r.GET("/pages", wiki.GetCategoryPages)
	r.GET("/pages/:id", wiki.GetPage)
	r.GET("/pages/:id/history", wiki.GetPageHistory)
	r.GET("/pages/:id/history/:revId", wiki.GetPageHistory)
	r.GET("/pages/:id/history/timeline", wiki.GetTimelinePartial)
	r.GET("/search", search.GetSearchPage)
	r.GET("/login", auth.GetLoginPage)
	r.GET("/users/:username", users.GetUserProfilePage)
	r.GET("/users/:username/revisions", users.GetUserRevisionsPartial)

	// Auth API proxy routes - browser calls these, web service forwards to API layer
	r.POST("/auth/login", auth.PostLogin)
	r.POST("/auth/register", auth.PostRegister)
	r.GET("/auth/me", auth.GetMe)
	r.POST("/auth/logout", auth.PostLogout)

	// Protected editing routes - require authentication
	protected := r.Group("/")
	protected.Use(auth.RequireAuth())
	{
		protected.GET("/pages/new", wiki.GetCreatePage)
		protected.POST("/pages/new", wiki.PostCreatePage)
		protected.GET("/pages/:id/edit", wiki.GetEditPage)
		protected.POST("/pages/:id/edit", wiki.PostEditPage)
		protected.POST("/update-preview", wiki.PostPreview)
	}

	// Moderator-only routes - require moderator role
	moderator := r.Group("/")
	moderator.Use(auth.RequireRole("moderator"))
	{
		moderator.POST("/pages/:id/delete", wiki.PostDeletePage)
	}

	dashboardRoutes := r.Group("/dashboard")
	dashboardRoutes.Use(auth.RequireRole("moderator", "admin"))
	{
		dashboardRoutes.GET("", dashboard.GetDashboard)
		dashboardRoutes.GET("/events/wiki", dashboard.GetWikiEvents)
		dashboardRoutes.GET("/events/wiki/stream", dashboard.StreamWikiEvents)
	}
	adminDashboard := r.Group("/dashboard")
	adminDashboard.Use(auth.RequireRole("admin"))
	adminDashboard.GET("/events/auth", dashboard.GetAuthEvents)
	adminDashboard.GET("/events/auth/stream", dashboard.StreamAuthEvents)

	r.GET("/image/*id", image.GetImage)

	port := config.GetEnv("WEB_SERVICE_PORT", "8080")
	r.Run(":" + port)
}
