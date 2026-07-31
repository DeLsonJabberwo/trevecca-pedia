package search

import (
	"api-layer/config"
	"api-layer/utils"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

func SearchRequest(c *gin.Context) {
	query := c.Query("q")
	url := fmt.Sprintf("%s/search?q=%s", config.SearchServiceURL, url.QueryEscape(query))
	req, err := utils.NewRequest(c.Request.Context(), http.MethodGet, url, nil)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to create request"})
		return
	}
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
