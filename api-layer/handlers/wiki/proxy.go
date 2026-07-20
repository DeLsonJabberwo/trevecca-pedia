package wiki

import (
	"api-layer/config"
	"api-layer/middleware"
	"api-layer/utils"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	serviceTokenHeader = "X-Trevecca-Service-Token"
	actorIDHeader      = "X-Trevecca-Actor-ID"
	actorEmailHeader   = "X-Trevecca-Actor-Email"
	actorRolesHeader   = "X-Trevecca-Actor-Roles"
)

func proxyGet(c *gin.Context, url string) (*http.Response, error) {
	return proxyRequest(c, http.MethodGet, url, nil)
}

func proxyRequest(c *gin.Context, method, url string, body io.Reader) (*http.Response, error) {
	req, err := utils.NewRequest(c.Request.Context(), method, url, body)
	if err != nil {
		return nil, err
	}
	return config.ProxyClient.Do(req)
}

func setTrustedActorHeaders(c *gin.Context, req *http.Request) error {
	claims, ok := middleware.ClaimsFromContext(c)
	if !ok {
		return fmt.Errorf("authenticated claims unavailable")
	}

	req.Header.Set(serviceTokenHeader, config.GetWikiServiceToken())
	req.Header.Set(actorIDHeader, claims.UserID.String())
	req.Header.Set(actorEmailHeader, claims.Email)
	req.Header.Set(actorRolesHeader, strings.Join(claims.Roles, ","))
	return nil
}
