package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"web/config"
	"web/templates/components"
	searchtemplates "web/templates/search"
	"web/utils"

	"github.com/gin-gonic/gin"
)

type SearchResponse struct {
	Total   int      `json:"total"`
	Results []string `json:"results"`
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func GetSearchPage(c *gin.Context) {
	query := c.Query("q")

	var pages []utils.PageInfoPrev

	if query != "" {
		searchResults, err := searchPages(c.Request.Context(), query)
		if err == nil {
			pages = searchResults
		}
	}

	searchContent := searchtemplates.SearchContent(query, pages)
	component := components.Page("Search", searchContent)
	component.Render(c.Request.Context(), c.Writer)
}

func searchPages(ctx context.Context, query string) ([]utils.PageInfoPrev, error) {
	req, err := utils.NewRequest(ctx, http.MethodGet, fmt.Sprintf("%s/search?q=%s", config.SearchURL, url.QueryEscape(query)), nil)
	if err != nil {
		return nil, err
	}
	searchResp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer searchResp.Body.Close()

	searchBody, err := io.ReadAll(searchResp.Body)
	if err != nil {
		return nil, err
	}

	var searchResponse SearchResponse
	err = json.Unmarshal(searchBody, &searchResponse)
	if err != nil {
		return nil, err
	}

	if len(searchResponse.Results) == 0 {
		return []utils.PageInfoPrev{}, nil
	}

	slugsParam := strings.Join(searchResponse.Results, ",")
	req, err = utils.NewRequest(ctx, http.MethodGet, fmt.Sprintf("%s/pages?slugs=%s", config.WikiURL, url.QueryEscape(slugsParam)), nil)
	if err != nil {
		return nil, err
	}
	wikiResp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer wikiResp.Body.Close()

	wikiBody, err := io.ReadAll(wikiResp.Body)
	if err != nil {
		return nil, err
	}

	var pages []utils.PageInfoPrev
	err = json.Unmarshal(wikiBody, &pages)
	if err != nil {
		return nil, err
	}

	return pages, nil
}
