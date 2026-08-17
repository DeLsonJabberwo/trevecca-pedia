package handlers

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"moderation/database"
	"moderation/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var wikiEventTypes = map[string]bool{
	"wiki.page.created":            true,
	"wiki.page.revised":            true,
	"wiki.page.deleted":            true,
	"wiki.page.categories_changed": true,
}

var authEventTypes = map[string]bool{
	"auth.user.registered":     true,
	"auth.login.succeeded":     true,
	"auth.login.failed":        true,
	"auth.registration.denied": true,
}

func GetWikiEvents(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		eventTypes := c.QueryArray("event_type")
		if !validEventTypes(eventTypes, wikiEventTypes) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid wiki event type"})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		cursor, eventID, ok := eventQuery(c)
		if !ok {
			return
		}
		limit := eventLimit(c.Query("limit"))
		if eventID != "" {
			limit = 1
		}
		events, err := database.GetWikiEvents(ctx, db, eventTypes, eventSince(c.Query("range")), cursor, eventID, limit+1)
		if err != nil {
			utils.Logger(c).Error("wiki audit query failed", "operation", "query_wiki_audit")
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch wiki events"})
			return
		}
		hasMore := len(events) > limit
		if hasMore {
			events = events[:limit]
		}
		c.JSON(http.StatusOK, gin.H{"events": events, "has_more": hasMore})
	}
}

func GetAuthEvents(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		eventTypes := c.QueryArray("event_type")
		if !validEventTypes(eventTypes, authEventTypes) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid auth event type"})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		cursor, eventID, ok := eventQuery(c)
		if !ok {
			return
		}
		limit := eventLimit(c.Query("limit"))
		if eventID != "" {
			limit = 1
		}
		events, err := database.GetAuthEvents(ctx, db, eventTypes, eventSince(c.Query("range")), cursor, eventID, limit+1)
		if err != nil {
			utils.Logger(c).Error("auth audit query failed", "operation", "query_auth_audit")
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch auth events"})
			return
		}
		hasMore := len(events) > limit
		if hasMore {
			events = events[:limit]
		}
		c.JSON(http.StatusOK, gin.H{"events": events, "has_more": hasMore})
	}
}

func validEventTypes(values []string, allowed map[string]bool) bool {
	for _, value := range values {
		if !allowed[value] {
			return false
		}
	}
	return true
}

func eventSince(value string) time.Time {
	now := time.Now().UTC()
	switch value {
	case "24h":
		return now.Add(-24 * time.Hour)
	case "30d":
		return now.Add(-30 * 24 * time.Hour)
	case "all":
		return time.Unix(0, 0).UTC()
	default:
		return now.Add(-7 * 24 * time.Hour)
	}
}

func eventLimit(value string) int {
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 {
		return 25
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func eventQuery(c *gin.Context) (*database.EventCursor, string, bool) {
	eventID := c.Query("event_id")
	if eventID != "" {
		if _, err := uuid.Parse(eventID); err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid event ID"})
			return nil, "", false
		}
		return nil, eventID, true
	}

	beforeTime := c.Query("before_time")
	beforeID := c.Query("before_id")
	if beforeTime == "" && beforeID == "" {
		return nil, "", true
	}
	occurredAt, err := time.Parse(time.RFC3339Nano, beforeTime)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid event cursor"})
		return nil, "", false
	}
	if _, err := uuid.Parse(beforeID); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid event cursor"})
		return nil, "", false
	}
	return &database.EventCursor{OccurredAt: occurredAt, EventID: beforeID}, "", true
}
