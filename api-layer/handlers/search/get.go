package search

import (
	"api-layer/config"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

func SearchRequest(c *gin.Context) {
	query := c.Query("q")
	url := fmt.Sprintf("%s/search?q=%s", config.SearchServiceURL, url.QueryEscape(query))
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, url, nil)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to create request"})
		return
	}
	req.Header.Set("X-Request-ID", c.Writer.Header().Get("X-Request-ID"))

	resp, err := config.ProxyClient.Do(req)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error": "search service unavailable",
		})
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"error": "failed to read response",
		})
		return
	}

	c.Data(http.StatusOK, resp.Header.Get("Content-Type"), body)
}
