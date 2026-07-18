package wiki

import (
	"api-layer/config"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

func proxyGet(c *gin.Context, url string) (*http.Response, error) {
	return proxyRequest(c, http.MethodGet, url, nil)
}

func proxyRequest(c *gin.Context, method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(c.Request.Context(), method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Request-ID", c.Writer.Header().Get("X-Request-ID"))
	return config.ProxyClient.Do(req)
}
