package main

import (
	"os"
	"wiki/handlers"
	"wiki/middleware"
	"wiki/utils"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := utils.NewLogger()
	_ = utils.GetWikiServiceToken()

	// utils import triggers .env loading via init()
	// Ensure database is accessible
	_, err := utils.GetDatabase()
	if err != nil {
		logger.Error("database unavailable")
		panic(err)
	}

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	r := gin.New()
	r.Use(utils.RequestCompletionLogger(logger), utils.StructuredRecovery(logger))
	r.SetTrustedProxies(nil)

	// GET

	// /pages?category={cat}&index={ind}&count={count}
	r.GET("/pages", handlers.PagesHandler)

	r.GET("/pages/:id", handlers.PageHandler)

	r.GET("/revisions", handlers.PageRevisionsHandler)

	r.GET("/pages/:id/revisions", handlers.PageRevisionsHandler)

	r.GET("/pages/:id/revisions/:rev", handlers.PageRevisionHandler)

	r.GET("/indexable-pages", handlers.IndexablePagesHandler)

	r.GET("/categories", handlers.CategoriesHandler)

	r.GET("/pages/:id/categories", handlers.GetPageCategoriesHandler)

	// POST

	mutations := r.Group("/")
	mutations.Use(middleware.RequireTrustedActor())
	{
		mutations.POST("/pages/new", handlers.NewPageHandler)
		mutations.POST("/pages/:id/delete", handlers.DeletePageHandler)
		mutations.POST("/pages/:id/revisions", handlers.NewRevisionHandler)
		mutations.POST("/pages/:id/categories", handlers.SetPageCategoriesHandler)
	}

	// Use port from environment variable, default to 9454
	port := os.Getenv("WIKI_SERVICE_PORT")
	if port == "" {
		port = "9454"
	}
	r.Run(":" + port)
}
