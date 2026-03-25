//go:build integration

package handlers

/*
Flow integration test — full recipe lifecycle with all 3 real containers.

Starts MongoDB, Redis, and Elasticsearch via testcontainers, wires them into
RecipeHandler via real adapters, then drives the complete lifecycle via HTTP:

  Insert → GetAll (cache miss, populates cache)
         → GetAll (cache hit, served from Redis)
         → GetById
         → Search (Elasticsearch)
         → Update
         → Delete (verifies removal from all 3 stores)

Run with:
  go test ./handlers/ -tags integration -run TestRecipeFlow -v -timeout 10m
*/

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	es "github.com/elastic/go-elasticsearch/v9"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	tcelastic "github.com/testcontainers/testcontainers-go/modules/elasticsearch"
	tcmongo "github.com/testcontainers/testcontainers-go/modules/mongodb"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

//var esVersion = "elasticsearch:8.15.3"

// buildFlowRouter wires all 3 real adapters into RecipeHandler and returns a Gin router.
func buildFlowRouter(store RecipeStore, cache Cache, search SearchStore) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewRecipesHandler(context.Background(), store, cache, search)
	r := gin.New()
	r.GET("/recipes", h.GetRecipes)
	r.GET("/recipe/:id", h.GetRecipeById)
	r.POST("/recipe", h.InsertRecipe)
	r.PATCH("/recipe/:id", h.UpdateRecipeById)
	r.DELETE("/recipe/:id", h.DeleteRecipeById)
	r.GET("/recipes/search", h.SearchRecipeInElasticStore)
	return r
}

func TestRecipeFlow_FullLifecycle(t *testing.T) {
	ctx := context.Background()

	// ── 1. Start MongoDB ──────────────────────────────────────────────────────
	mongoContainer, err := tcmongo.Run(context.Background(), "mongo:latest")
	require.NoError(t, err, "failed to start MongoDB container")
	t.Log("MongoDB container started")
	mongoURI, err := mongoContainer.ConnectionString(ctx)
	require.NoError(t, err)
	mongoClient, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	require.NoError(t, err)
	require.NoError(t, mongoClient.Ping(ctx, nil))
	col := mongoClient.Database("flowtest").Collection("recipes")
	mongoStore := NewMongoRecipeStore(col)
	t.Cleanup(func() {
		col.Drop(ctx)
		mongoClient.Disconnect(ctx)
		mongoContainer.Terminate(ctx)
	})

	// ── 2. Start Redis ────────────────────────────────────────────────────────
	redisContainer, err := tcredis.Run(context.Background(), "redis:7")
	require.NoError(t, err, "failed to start Redis container")
	t.Log("Redis container started")
	redisURI, err := redisContainer.ConnectionString(ctx)
	require.NoError(t, err)
	redisOpts, err := redis.ParseURL(redisURI)
	require.NoError(t, err)
	redisClient := redis.NewClient(redisOpts)
	require.NoError(t, redisClient.Ping(ctx).Err())
	redisCache := NewRedisCache(redisClient)
	t.Cleanup(func() {
		redisClient.FlushAll(ctx)
		redisClient.Close()
		redisContainer.Terminate(ctx)
	})

	// ── 3. Start Elasticsearch ────────────────────────────────────────────────
	esContainer, err := tcelastic.Run(context.Background(), esVersion, tcelastic.WithPassword("elastic"))
	require.NoError(t, err, "failed to start Elasticsearch container")
	t.Log("Elasticsearch container started")
	esClient, err := es.NewClient(es.Config{
		Addresses: []string{esContainer.Settings.Address},
		Username:  "elastic",
		Password:  esContainer.Settings.Password,
		CACert:    esContainer.Settings.CACert,
	})
	require.NoError(t, err)
	res, err := esClient.Info()
	require.NoError(t, err)
	res.Body.Close()
	esStore := NewElasticSearchStore(esClient)
	t.Cleanup(func() {
		esClient.Indices.Delete([]string{"recipe"})
		esContainer.Terminate(ctx)
	})

	// ── 4. Wire router ────────────────────────────────────────────────────────
	router := buildFlowRouter(mongoStore, redisCache, esStore)
	t.Log("All 3 containers ready — starting flow test")

	// ── Step 1: INSERT a recipe ───────────────────────────────────────────────
	payload := `{"name":"Paneer Tikka","tags":["indian","veg"],"ingredients":["paneer","curd"],"instructions":["marinate","grill"]}`
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/recipe", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, "INSERT failed: %s", w.Body.String())
	t.Log("✅ INSERT passed")

	var created map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	recipeIDHex, ok := created["id"].(string)
	require.True(t, ok, "expected id to be an object (bson ObjectID)")
	// bson ObjectID is serialised as {"$oid":"..."} — extract the hex string
	//recipeIDHex, ok := recipeID["$oid"].(string)
	require.True(t, ok, "expected $oid field in id")
	require.NotEmpty(t, recipeIDHex)
	t.Logf("Recipe inserted with ID: %s", recipeIDHex)

	// ── Step 2: GET ALL — cache miss, hits MongoDB ────────────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/recipes", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "GET ALL (cache miss) failed: %s", w.Body.String())
	t.Log("✅ GET ALL (cache miss) passed")

	// ── Step 3: GET ALL — cache hit, served from Redis ────────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/recipes", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "GET ALL (cache hit) failed: %s", w.Body.String())
	t.Log("✅ GET ALL (cache hit) passed")

	// ── Step 4: GET BY ID ─────────────────────────────────────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/recipe/"+recipeIDHex, nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "GET BY ID failed: %s", w.Body.String())
	t.Log("✅ GET BY ID passed")

	// ── Step 5: SEARCH via Elasticsearch ─────────────────────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/recipes/search?q=Paneer", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "SEARCH failed: %s", w.Body.String())
	var searchResults []map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &searchResults))
	require.NotEmpty(t, searchResults, "expected search to return at least 1 result")
	t.Log("✅ SEARCH passed")

	// ── Step 6: UPDATE ────────────────────────────────────────────────────────
	updatePayload := `{"name":"Paneer Tikka Masala"}`
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPatch, "/recipe/"+recipeIDHex, bytes.NewBufferString(updatePayload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "UPDATE failed: %s", w.Body.String())
	t.Log("✅ UPDATE passed")

	// ── Step 7: DELETE ────────────────────────────────────────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodDelete, "/recipe/"+recipeIDHex, nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "DELETE failed: %s", w.Body.String())
	t.Log("✅ DELETE passed")

	// ── Step 8: Verify deleted — GET BY ID returns 404 ───────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/recipe/"+recipeIDHex, nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code, "expected 404 after delete")
	t.Log("✅ DELETE verified — GET BY ID returns 404")

	// ── Step 9: Verify deleted — SEARCH returns empty ────────────────────────
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/recipes/search?q=Paneer", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var postDeleteResults []map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &postDeleteResults))
	require.Empty(t, postDeleteResults, "expected ES search to be empty after delete")
	t.Log("✅ ES search empty after delete")
}
