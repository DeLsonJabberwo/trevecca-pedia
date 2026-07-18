package auth

import (
	"api-layer/config"
	"bytes"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// PostLogin proxies POST /v1/auth/login → auth service POST /auth/login
func PostLogin(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to read request"})
		return
	}

	res, err := proxyRequest(c, http.MethodPost, config.AuthServiceURL+"/auth/login", bytes.NewReader(body), false)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "auth service unavailable"})
		return
	}
	defer res.Body.Close()

	respBody, err := io.ReadAll(res.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to read response"})
		return
	}

	c.Data(res.StatusCode, res.Header.Get("Content-Type"), respBody)
}

// PostRegister proxies POST /v1/auth/register → auth service POST /auth/register
func PostRegister(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to read request"})
		return
	}

	res, err := proxyRequest(c, http.MethodPost, config.AuthServiceURL+"/auth/register", bytes.NewReader(body), false)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "auth service unavailable"})
		return
	}
	defer res.Body.Close()

	respBody, err := io.ReadAll(res.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to read response"})
		return
	}

	c.Data(res.StatusCode, res.Header.Get("Content-Type"), respBody)
}

// GetMe proxies GET /v1/auth/me → auth service GET /auth/me
// The Authorization header is forwarded so the auth service can validate the JWT.
func GetMe(c *gin.Context) {
	res, err := proxyRequest(c, http.MethodGet, config.AuthServiceURL+"/auth/me", nil, true)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "auth service unavailable"})
		return
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to read response"})
		return
	}

	c.Data(res.StatusCode, res.Header.Get("Content-Type"), body)
}

// GetUser proxies GET /v1/auth/users/:username → auth service GET /users/:username
func GetUser(c *gin.Context) {
	username := c.Param("username")
	res, err := proxyRequest(c, http.MethodGet, config.AuthServiceURL+"/users/"+username, nil, false)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "auth service unavailable"})
		return
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to read response"})
		return
	}

	c.Data(res.StatusCode, res.Header.Get("Content-Type"), body)
}

func proxyRequest(c *gin.Context, method, url string, body io.Reader, forwardAuthorization bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(c.Request.Context(), method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Request-ID", c.Writer.Header().Get("X-Request-ID"))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if forwardAuthorization {
		if authorization := c.GetHeader("Authorization"); authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
	}
	return config.ProxyClient.Do(req)
}
