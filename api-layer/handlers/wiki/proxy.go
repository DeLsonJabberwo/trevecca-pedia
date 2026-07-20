package wiki

import (
	"api-layer/config"
	"api-layer/utils"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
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
