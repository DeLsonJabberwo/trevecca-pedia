package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"search/config"
	"search/logging"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
)

type IndexInfo struct {
	Slug         string    `json:"slug"`
	Name         string    `json:"name"`
	LastModified time.Time `json:"last_modified"`
	ArchiveDate  time.Time `json:"archive_date"`
	Content      string    `json:"content"`
}

var upstreamHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   5,
		IdleConnTimeout:       90 * time.Second,
	},
}

func getIndexInfoBatch(ctx context.Context, index int, count int) ([]IndexInfo, error) {
	url := fmt.Sprintf("%s/indexable-pages?index=%d&count=%d", config.WikiURL, index, count)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create index request: %w", err)
	}
	if requestID := logging.RequestIDFromContext(ctx); requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}

	res, err := upstreamHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch index data: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("fetch index data: upstream returned status %d", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read index data: %w", err)
	}

	var indexInfo []IndexInfo
	err = json.Unmarshal(body, &indexInfo)
	if err != nil {
		return nil, fmt.Errorf("decode index data: %w", err)
	}

	return indexInfo, nil
}

func buildIndexMapping() mapping.IndexMapping {
	docMapping := bleve.NewDocumentMapping()

	nameMapping := bleve.NewTextFieldMapping()
	nameMapping.Analyzer = "en"
	nameMapping.Store = false
	nameMapping.Index = true
	docMapping.AddFieldMappingsAt("name", nameMapping)

	contentMapping := bleve.NewTextFieldMapping()
	contentMapping.Analyzer = "en"
	contentMapping.Store = false
	contentMapping.Index = true
	docMapping.AddFieldMappingsAt("content", contentMapping)

	slugMapping := bleve.NewTextFieldMapping()
	slugMapping.Analyzer = "keyword"
	slugMapping.Store = false
	slugMapping.Index = true
	docMapping.AddFieldMappingsAt("slug", slugMapping)

	dateMapping := bleve.NewDateTimeFieldMapping()
	dateMapping.Store = false
	dateMapping.Index = true
	dateMapping.IncludeInAll = false
	docMapping.AddFieldMappingsAt("last_modified", dateMapping)
	docMapping.AddFieldMappingsAt("archive_date", dateMapping)

	indexMapping := bleve.NewIndexMapping()
	indexMapping.DefaultMapping = docMapping
	indexMapping.DefaultAnalyzer = "en"

	return indexMapping
}
