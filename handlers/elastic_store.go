package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"framework-api/models"

	"github.com/elastic/go-elasticsearch/v9"
	"go.uber.org/zap"
)

type ElasticSearchStore struct {
	client *elasticsearch.Client
}

func NewElasticSearchStore(client *elasticsearch.Client) *ElasticSearchStore {
	return &ElasticSearchStore{client: client}
}

func (e *ElasticSearchStore) Index(ctx context.Context, id string, body []byte) error {
	res, err := e.client.Index(
		"recipe",
		bytes.NewReader(body),
		e.client.Index.WithDocumentID(id),
		e.client.Index.WithRefresh("true"),
	)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.IsError() {
		zap.L().Error("Elastic index error", zap.String("response", res.String()))
		return errors.New("failed to index recipe in elasticsearch")
	}
	return nil
}

func (e *ElasticSearchStore) Delete(ctx context.Context, id string) error {
	res, err := e.client.Delete(
		"recipe",
		id,
		e.client.Delete.WithRefresh("true"),
	)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.IsError() {
		zap.L().Error("Elastic delete error", zap.String("response", res.String()))
		return errors.New("failed to delete recipe from elasticsearch")
	}
	return nil
}

func (e *ElasticSearchStore) Search(ctx context.Context, query string) ([]models.RecipeSearchResult, error) {
	searchBody := map[string]interface{}{
		"_source": []string{"id", "name", "tags", "imageUrl"},
		"query": map[string]interface{}{
			"bool": map[string]interface{}{
				"should": []interface{}{
					map[string]interface{}{
						"match": map[string]interface{}{
							"name": map[string]interface{}{
								"query":     query,
								"fuzziness": "AUTO",
							},
						},
					},
					map[string]interface{}{
						"match": map[string]interface{}{
							"tags": query,
						},
					},
				},
				"minimum_should_match": 1,
			},
		},
	}

	bodyBytes, err := json.Marshal(searchBody)
	if err != nil {
		return nil, err
	}

	res, err := e.client.Search(
		e.client.Search.WithContext(ctx),
		e.client.Search.WithIndex("recipe"),
		e.client.Search.WithBody(bytes.NewReader(bodyBytes)),
	)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.IsError() {
		return nil, errors.New("elasticsearch search error: " + res.String())
	}

	var searchResp struct {
		Hits struct {
			Hits []struct {
				Source models.RecipeSearchResult `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(res.Body).Decode(&searchResp); err != nil {
		return nil, err
	}

	results := make([]models.RecipeSearchResult, 0, len(searchResp.Hits.Hits))
	for _, hit := range searchResp.Hits.Hits {
		results = append(results, hit.Source)
	}
	return results, nil
}
