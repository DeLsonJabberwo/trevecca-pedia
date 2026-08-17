package handlers

import (
	"fmt"
	"net/http"
	"time"

	"moderation/database"

	"github.com/gin-gonic/gin"
)

func StreamEvents(hub *database.EventHub) gin.HandlerFunc {
	return func(c *gin.Context) {
		flusher, ok := c.Writer.(http.Flusher)
		if !ok {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "streaming unavailable"})
			return
		}

		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		updates, replay, unsubscribe := hub.Subscribe(c.GetHeader("Last-Event-ID"))
		defer unsubscribe()
		fmt.Fprint(c.Writer, "event: sync\ndata: connected\n\n")
		for _, eventID := range replay {
			fmt.Fprintf(c.Writer, "id: %s\nevent: audit\ndata: %s\n\n", eventID, eventID)
		}
		flusher.Flush()

		heartbeat := time.NewTicker(15 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case eventID := <-updates:
				if eventID == "" {
					fmt.Fprint(c.Writer, "event: sync\ndata: reconnected\n\n")
				} else {
					fmt.Fprintf(c.Writer, "id: %s\nevent: audit\ndata: %s\n\n", eventID, eventID)
				}
				flusher.Flush()
			case <-heartbeat.C:
				fmt.Fprint(c.Writer, ": heartbeat\n\n")
				flusher.Flush()
			case <-c.Request.Context().Done():
				return
			}
		}
	}
}
