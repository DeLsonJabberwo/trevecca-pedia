package moderation

import (
	"api-layer/config"
	"api-layer/middleware"
	"api-layer/utils"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func GetWikiEvents(c *gin.Context) {
	proxyEvents(c, "wiki")
}

func GetAuthEvents(c *gin.Context) {
	proxyEvents(c, "auth")
}

func StreamWikiEvents(c *gin.Context) {
	proxyEventStream(c, "wiki")
}

func StreamAuthEvents(c *gin.Context) {
	proxyEventStream(c, "auth")
}

func proxyEvents(c *gin.Context, source string) {
	upstreamURL := fmt.Sprintf("%s/events/%s", config.ModerationServiceURL, source)
	if c.Request.URL.RawQuery != "" {
		upstreamURL += "?" + c.Request.URL.RawQuery
	}
	req, err := utils.NewRequest(c.Request.Context(), http.MethodGet, upstreamURL, nil)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to create moderation request"})
		return
	}

	claims, ok := middleware.ClaimsFromContext(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "authenticated claims unavailable"})
		return
	}
	req.Header.Set("X-Trevecca-Service-Token", config.GetModerationServiceToken())
	req.Header.Set("X-Trevecca-Actor-ID", claims.UserID.String())
	req.Header.Set("X-Trevecca-Actor-Email", claims.Email)
	req.Header.Set("X-Trevecca-Actor-Roles", strings.Join(claims.Roles, ","))

	res, err := config.ProxyClient.Do(req)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "moderation service unavailable"})
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		utils.Logger(c).Warn("moderation upstream rejected request", "operation", "proxy_moderation_events", "source", source, "status", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "failed to read moderation response"})
		return
	}
	c.Data(res.StatusCode, res.Header.Get("Content-Type"), body)
}

func proxyEventStream(c *gin.Context, source string) {
	upstreamURL := fmt.Sprintf("%s/events/%s/stream", config.ModerationServiceURL, source)
	req, err := utils.NewRequest(c.Request.Context(), http.MethodGet, upstreamURL, nil)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to create moderation stream request"})
		return
	}
	claims, ok := middleware.ClaimsFromContext(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "authenticated claims unavailable"})
		return
	}
	if claims.ExpiresAt != nil {
		ctx, cancel := context.WithDeadline(req.Context(), claims.ExpiresAt.Time)
		defer cancel()
		req = req.WithContext(ctx)
	}
	req.Header.Set("Accept", "text/event-stream")
	if lastEventID := c.GetHeader("Last-Event-ID"); lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	req.Header.Set("X-Trevecca-Service-Token", config.GetModerationServiceToken())
	req.Header.Set("X-Trevecca-Actor-ID", claims.UserID.String())
	req.Header.Set("X-Trevecca-Actor-Email", claims.Email)
	req.Header.Set("X-Trevecca-Actor-Roles", strings.Join(claims.Roles, ","))

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "moderation stream unavailable"})
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		c.Data(res.StatusCode, res.Header.Get("Content-Type"), body)
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "streaming unavailable"})
		return
	}
	for _, header := range []string{"Content-Type", "Cache-Control", "Connection", "X-Accel-Buffering"} {
		if value := res.Header.Get(header); value != "" {
			c.Header(header, value)
		}
	}
	c.Status(http.StatusOK)
	buffer := make([]byte, 4096)
	for {
		count, readErr := res.Body.Read(buffer)
		if count > 0 {
			if _, err := c.Writer.Write(buffer[:count]); err != nil {
				return
			}
			flusher.Flush()
		}
		if readErr != nil {
			return
		}
	}
}
