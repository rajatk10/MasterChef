//go:build integration

package handlers

import (
	"context"
	"encoding/json"
	"testing"

	es "github.com/elastic/go-elasticsearch/v9"
	"github.com/stretchr/testify/require"
	tcelastic "github.com/testcontainers/testcontainers-go/modules/elasticsearch"
)

const esVersion = "elasticsearch:8.15.3"

func setupSearchIntegrationStore(ctx context.Context, t *testing.T) *ElasticSearchStore {
	t.Helper()

	container, err := tcelastic.Run(ctx, esVersion, tcelastic.WithPassword("elastic"))
	require.NoError(t, err, "failed to start Elasticsearch container")
	t.Log("Elasticsearch container started")

	client, err := es.NewClient(es.Config{
		Addresses: []string{container.Settings.Address},
		Username:  "elastic",
		Password:  container.Settings.Password,
		CACert:    container.Settings.CACert,
	})
	require.NoError(t, err)

	res, err := client.Info()
	require.NoError(t, err)
	defer res.Body.Close()
	require.False(t, res.IsError(), "elasticsearch info check failed: %s", res.String())
	t.Log("Elasticsearch client connected")

	store := NewElasticSearchStore(client)
	t.Cleanup(func() {
		client.Indices.Delete([]string{"recipe"})
		container.Terminate(ctx)
	})
	return store
}

// ============================================================
// Index + Search
// ============================================================

func TestElasticStore_IndexAndSearch(t *testing.T) {
	ctx := context.Background()
	store := setupSearchIntegrationStore(ctx, t)

	// Index a recipe
	recipe := map[string]interface{}{
		"id":   "abc123",
		"name": "Paneer Tikka",
		"tags": []string{"indian", "veg"},
	}
	body, err := json.Marshal(recipe)
	require.NoError(t, err)

	require.NoError(t, store.Index(ctx, "abc123", body))

	// Search by name
	results, err := store.Search(ctx, "Paneer")
	require.NoError(t, err)
	require.NotEmpty(t, results)
	require.Equal(t, "Paneer Tikka", results[0].Name)
}

// ============================================================
// Index + Delete — search returns empty
// ============================================================

func TestElasticStore_Delete(t *testing.T) {
	ctx := context.Background()
	store := setupSearchIntegrationStore(ctx, t)

	recipe := map[string]interface{}{
		"id":   "abc123",
		"name": "Biryani",
		"tags": []string{"indian"},
	}
	body, err := json.Marshal(recipe)
	require.NoError(t, err)

	require.NoError(t, store.Index(ctx, "abc123", body))
	require.NoError(t, store.Delete(ctx, "abc123"))

	results, err := store.Search(ctx, "Biryani")
	require.NoError(t, err)
	require.Empty(t, results)
}
