package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"moderation/config"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RequireRole(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		providedToken := c.GetHeader("X-Trevecca-Service-Token")
		expectedToken := config.GetModerationServiceToken()
		if subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid service credentials"})
			return
		}
		if uuid.Validate(c.GetHeader("X-Trevecca-Actor-ID")) != nil || strings.TrimSpace(c.GetHeader("X-Trevecca-Actor-Email")) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid actor identity"})
			return
		}

		actorRoles := strings.Split(c.GetHeader("X-Trevecca-Actor-Roles"), ",")
		for _, actorRole := range actorRoles {
			for _, allowedRole := range allowedRoles {
				if strings.TrimSpace(actorRole) == allowedRole {
					c.Next()
					return
				}
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
	}
}
