package main

import (
	"context"
	"net/http"
	"os"
	"search/config"
	"search/handlers"
	"search/logging"
	"search/service"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := logging.NewLogger()

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	r := gin.New()
	r.Use(logging.RequestCompletionLogger(logger), logging.StructuredRecovery(logger))
	r.SetTrustedProxies(nil)

	s, err := service.NewSearchService(config.IndexDir)
	if err != nil {
		logger.Error("search service initialization failed")
		os.Exit(1)
	}

	if err := s.IndexAll(context.Background()); err != nil {
		logger.Warn("startup indexing failed", "operation", "startup_index")
	} else {
		logger.Info("startup indexing completed", "operation", "startup_index")
	}

	handlers.SetSearchService(s)

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})
	r.GET("/search", handlers.SearchHandler)
	r.POST("/reindex", handlers.ReindexHandler)

	if err := r.Run(":7724"); err != nil {
		logger.Error("search server stopped", "operation", "serve")
		os.Exit(1)
	}
}
