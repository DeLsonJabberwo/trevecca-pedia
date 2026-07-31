package http

import (
	"auth/internal/auth"
	"auth/internal/logging"
	"auth/internal/store"
	"log/slog"

	"github.com/gin-gonic/gin"
)

// SetupRouter configures all routes
func SetupRouter(store *store.Store, jwtService *auth.JWTService, fingerprinter *auth.EmailFingerprinter, corsOrigins []string, logger *slog.Logger) *gin.Engine {
	r := gin.New()
	r.Use(logging.RequestCompletionLogger(logger), logging.StructuredRecovery(logger))
	r.SetTrustedProxies(nil)

	// CORS middleware
	r.Use(CORSMiddleware(corsOrigins))

	// Health check
	r.GET("/healthz", HealthCheck)

	// Auth handlers
	authHandlers := NewAuthHandlers(store, jwtService, fingerprinter)

	// Auth routes
	r.POST("/auth/register", authHandlers.Register)
	r.POST("/auth/login", authHandlers.Login)
	r.GET("/auth/me", AuthMiddleware(jwtService), authHandlers.Me)
	r.GET("/users/:username", authHandlers.User)

	return r
}
