package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"wiki/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	serviceTokenHeader = "X-Trevecca-Service-Token"
	actorIDHeader      = "X-Trevecca-Actor-ID"
	actorEmailHeader   = "X-Trevecca-Actor-Email"
	actorRolesHeader   = "X-Trevecca-Actor-Roles"
	actorGinKey        = "trusted_actor"
)

type actorContextKey struct{}

type Actor struct {
	ID    uuid.UUID
	Email string
	Roles []string
}

func RequireTrustedActor() gin.HandlerFunc {
	expectedToken := utils.GetWikiServiceToken()

	return func(c *gin.Context) {
		providedToken := c.GetHeader(serviceTokenHeader)
		if subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized internal request"})
			return
		}

		actorID, err := uuid.Parse(c.GetHeader(actorIDHeader))
		email := strings.TrimSpace(c.GetHeader(actorEmailHeader))
		roles := splitRoles(c.GetHeader(actorRolesHeader))
		if err != nil || actorID == uuid.Nil || email == "" || strings.ContainsAny(email, "\r\n") || len(roles) == 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized internal request"})
			return
		}

		actor := Actor{ID: actorID, Email: email, Roles: roles}
		c.Set(actorGinKey, actor)
		ctx := context.WithValue(c.Request.Context(), actorContextKey{}, actor)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func ActorFromGinContext(c *gin.Context) (Actor, bool) {
	value, exists := c.Get(actorGinKey)
	if !exists {
		return Actor{}, false
	}
	actor, ok := value.(Actor)
	return actor, ok
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	return actor, ok
}

func splitRoles(value string) []string {
	var roles []string
	for _, role := range strings.Split(value, ",") {
		if role = strings.TrimSpace(role); role != "" {
			roles = append(roles, role)
		}
	}
	return roles
}
