package main

import (
	"api-layer/config"
	authHandlers "api-layer/handlers/auth"
	moderationHandlers "api-layer/handlers/moderation"
	"api-layer/handlers/search"
	"api-layer/handlers/wiki"
	"api-layer/middleware"
	"api-layer/utils"
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := utils.NewLogger()

	// Validate required secrets at startup — fail fast before accepting traffic
	_ = config.GetJWTSecret()
	_ = config.GetWikiServiceToken()
	_ = config.GetModerationServiceToken()

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	r := gin.New()
	r.Use(utils.RequestCompletionLogger(logger), utils.StructuredRecovery(logger))
	r.SetTrustedProxies(nil)

	// Public endpoints - no auth required
	r.GET("/v1/wiki/pages", wiki.GetPages)
	r.GET("/v1/wiki/pages/:id", wiki.GetPage)
	r.GET("/v1/wiki/pages/:id/revisions", wiki.GetPageRevisions)
	r.GET("/v1/wiki/pages/:id/revisions/:rev", wiki.GetPageRevision)
	r.GET("/v1/wiki/indexable-pages", wiki.GetIndexablePages)
	r.GET("/v1/wiki/categories", wiki.GetCategories)
	r.GET("/v1/wiki/pages/:id/categories", wiki.GetPageCategories)
	r.GET("/v1/wiki/revisions", wiki.GetRevisionsByAuthor)

	// Protected endpoints - require valid token and contributor role
	protected := r.Group("/v1/wiki")
	protected.Use(middleware.AuthMiddleware(), middleware.RequireRole("contributor"))
	{
		protected.POST("/pages/new", wiki.PostNewPage)
		protected.POST("/pages/:id/revisions", wiki.PostPageRevision)
		protected.POST("/pages/:id/categories", wiki.PostPageCategories)
	}

	// Moderator-only endpoints - require valid token and moderator role
	moderator := r.Group("/v1/wiki")
	moderator.Use(middleware.AuthMiddleware(), middleware.RequireRole("moderator"))
	{
		moderator.POST("/pages/:id/delete", wiki.PostDeletePage)
	}

	dashboardEvents := r.Group("/v1/moderation")
	dashboardEvents.Use(middleware.AuthMiddleware(), middleware.RequireRole("moderator", "admin"))
	dashboardEvents.GET("/events/wiki", moderationHandlers.GetWikiEvents)
	dashboardEvents.GET("/events/wiki/stream", moderationHandlers.StreamWikiEvents)

	adminEvents := r.Group("/v1/moderation")
	adminEvents.Use(middleware.AuthMiddleware(), middleware.RequireRole("admin"))
	adminEvents.GET("/events/auth", moderationHandlers.GetAuthEvents)
	adminEvents.GET("/events/auth/stream", moderationHandlers.StreamAuthEvents)

	r.GET("/v1/search/search", search.SearchRequest)

	// Auth endpoints - proxied to auth service
	r.POST("/v1/auth/login", authHandlers.PostLogin)
	r.POST("/v1/auth/register", authHandlers.PostRegister)
	r.GET("/v1/auth/me", authHandlers.GetMe)
	r.GET("/v1/auth/users/:username", authHandlers.GetUser)

	port := config.GetEnv("API_LAYER_PORT", "2745")
	r.Run(fmt.Sprintf(":%s", port))
}
