package auth

import (
	"encoding/json"
	"net/http"
	"strings"
	"web/config"
	"web/templates/components"
	"web/utils"

	"github.com/gin-gonic/gin"
)

// User represents the authenticated user from the auth service
type User struct {
	ID    string   `json:"id"`
	Email string   `json:"email"`
	Roles []string `json:"roles"`
}

func LoadUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet || c.GetHeader("HX-Request") == "true" ||
			!strings.Contains(c.GetHeader("Accept"), "text/html") {
			c.Next()
			return
		}

		user, err := GetUserFromContext(c)
		if err != nil {
			utils.Logger(c).Warn("navigation user lookup failed", "operation", "load_navigation_user")
			c.Next()
			return
		}
		if user != nil {
			setUserContext(c, user)
		}
		c.Next()
	}
}

// GetUserFromContext extracts user info from the auth cookie by calling /auth/me
func GetUserFromContext(c *gin.Context) (*User, error) {
	tokenCookie, err := c.Cookie(authCookieName)
	if err != nil || tokenCookie == "" {
		return nil, nil // Not authenticated
	}

	req, err := utils.NewRequest(c.Request.Context(), http.MethodGet, config.AuthURL+"/me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tokenCookie)

	res, err := proxyClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, nil // Invalid or expired token
	}

	var user User
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		return nil, err
	}

	return &user, nil
}

// HasRole checks if a user has a specific role
func HasRole(user *User, role string) bool {
	if user == nil {
		return false
	}
	for _, r := range user.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// RequireRole middleware ensures the user has at least one of the specified roles.
func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, _ := c.Get("user")
		authenticatedUser, _ := user.(*User)
		if authenticatedUser == nil {
			var err error
			authenticatedUser, err = GetUserFromContext(c)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to check user roles"})
				return
			}
		}

		if authenticatedUser == nil {
			// Not authenticated - redirect to login
			redirectURL := c.Request.URL.RequestURI()
			c.Redirect(http.StatusFound, "/login?redirect="+redirectURL)
			c.Abort()
			return
		}

		hasRole := false
		for _, role := range roles {
			if HasRole(authenticatedUser, role) {
				hasRole = true
				break
			}
		}
		if !hasRole {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
			return
		}

		setUserContext(c, authenticatedUser)
		c.Next()
	}
}

func setUserContext(c *gin.Context, user *User) {
	c.Set("user", user)
	c.Request = c.Request.WithContext(components.WithNavigationRoles(c.Request.Context(), user.Roles))
}
