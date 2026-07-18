package auth

import (
	"strings"
	"web/templates/auth"
	"web/templates/components"
	"web/utils"

	"github.com/gin-gonic/gin"
)

func GetLoginPage(c *gin.Context) {
	// Get the redirect URL from the query parameter, default to home page
	redirectURL := c.Query("redirect")
	if redirectURL == "" || !strings.HasPrefix(redirectURL, "/") || strings.HasPrefix(redirectURL, "//") {
		redirectURL = "/"
	}

	content := auth.AuthPage(redirectURL)
	page := components.Page("Log In", content)
	if err := page.Render(c.Request.Context(), c.Writer); err != nil {
		utils.Logger(c).Error("login page rendering failed", "operation", "render_login")
	}
}
