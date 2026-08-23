package main

import (
	"context"
	"database/sql"
	"log"
	"moderation/config"
	"moderation/database"
	"moderation/handlers"
	"moderation/middleware"
	"moderation/utils"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

func main() {
	logger := utils.NewLogger()
	_ = config.GetModerationServiceToken()

	wikiDatabaseURL := config.GetWikiDatabaseURL()
	authDatabaseURL := config.GetAuthDatabaseURL()
	wikiDB := openDatabase(wikiDatabaseURL)
	defer wikiDB.Close()
	authDB := openDatabase(authDatabaseURL)
	defer authDB.Close()
	wikiEventsHub, err := database.NewEventHub(wikiDatabaseURL, "wiki_audit_events")
	if err != nil {
		log.Fatalf("listen for wiki audit events: %v", err)
	}
	defer wikiEventsHub.Close()
	authEventsHub, err := database.NewEventHub(authDatabaseURL, "auth_audit_events")
	if err != nil {
		log.Fatalf("listen for auth audit events: %v", err)
	}
	defer authEventsHub.Close()

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)

	r := gin.New()
	r.Use(utils.RequestCompletionLogger(logger), utils.StructuredRecovery(logger))
	r.SetTrustedProxies(nil)
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })

	wikiEvents := r.Group("/events/wiki")
	wikiEvents.Use(middleware.RequireRole("moderator", "admin"))
	wikiEvents.GET("", handlers.GetWikiEvents(wikiDB))
	wikiEvents.GET("/stream", handlers.StreamEvents(wikiEventsHub))

	authEvents := r.Group("/events/auth")
	authEvents.Use(middleware.RequireRole("admin"))
	authEvents.GET("", handlers.GetAuthEvents(authDB))
	authEvents.GET("/stream", handlers.StreamEvents(authEventsHub))

	port := config.GetEnv("MOD_SERVICE_PORT", "6633")
	r.Run(":" + port)
}

func openDatabase(databaseURL string) *sql.DB {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		log.Fatalf("connect to database: %v", err)
	}
	return db
}
