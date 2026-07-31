package service

import (
	"context"
	"fmt"
	"sync"

	"github.com/blevesearch/bleve/v2"
)

type SearchService struct {
	index     bleve.Index
	indexLock sync.Mutex
}

func NewSearchService(indexPath string) (*SearchService, error) {
	idx, err := bleve.Open(indexPath)
	if err != nil {
		// Handle both "path doesn't exist" and "metadata missing" cases
		if err == bleve.ErrorIndexPathDoesNotExist || isMetadataMissingError(err) {
			mapping := buildIndexMapping()
			idx, err = bleve.New(indexPath, mapping)
			if err != nil {
				return nil, fmt.Errorf("failed to create index: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to open index: %w", err)
		}
	}

	return &SearchService{index: idx}, nil
}

func isMetadataMissingError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return errStr == "cannot open index, metadata missing" ||
		errStr == "cannot open index, index path is a directory but does not contain an index"
}

type PageDocument struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (s *SearchService) IndexAll(ctx context.Context) error {
	s.indexLock.Lock()
	defer s.indexLock.Unlock()

	batch := s.index.NewBatch()
	batchLen := 10
	currInd := 0

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		indexInfoBatch, err := getIndexInfoBatch(ctx, currInd, batchLen)
		if err != nil {
			return err
		}

		for _, indexInfo := range indexInfoBatch {
			batch.Index(indexInfo.Slug, indexInfo)
		}

		if len(indexInfoBatch) < batchLen {
			break
		}

		currInd += batchLen
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return s.index.Batch(batch)
}

func (s *SearchService) Search(queryString string, from, size int) (*bleve.SearchResult, error) {
	nameQuery := bleve.NewMatchQuery(queryString)
	nameQuery.SetField("name")
	nameQuery.SetBoost(5.0)

	contentQuery := bleve.NewMatchQuery(queryString)
	contentQuery.SetField("content")
	contentQuery.SetBoost(1.0)

	slugQuery := bleve.NewMatchQuery(queryString)
	slugQuery.SetField("slug")
	slugQuery.SetBoost(2.0)

	disjunctionQuery := bleve.NewDisjunctionQuery(nameQuery, contentQuery, slugQuery)

	req := bleve.NewSearchRequest(disjunctionQuery)
	req.From = from
	req.Size = size

	return s.index.Search(req)
}
