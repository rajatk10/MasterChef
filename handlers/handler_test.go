//go:build !integration

package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"framework-api/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func buildTestRouter(store RecipeStore, cache Cache, search SearchStore) *gin.Engine {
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

func emptyCache() *fakeCache {
	return &fakeCache{store: map[string]string{}}
}

/*
We will format the testcase into 3 parts:
1. Setup
2. Execution
3. Validation

and thereafter GetRecipes, GetRecipeById, InsertRecipe, UpdateRecipeById, DeleteRecipeById, SearchRecipeInElasticStore
*/

func TestGetRecipes_CacheHit(t *testing.T) {
	cache := &fakeCache{store: map[string]string{
		"recipes": `[{"name":"Paneer Tikka","tags":["indian"]}]`,
	}}
	r := buildTestRouter(&fakeRecipeStore{}, cache, &fakeSearchStore{})

	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "Paneer Tikka")
}

func TestGetRecipes_CacheMiss_DBSuccess(t *testing.T) {
	store := &fakeRecipeStore{
		findAllFn: func(ctx context.Context) ([]models.Recipe, error) {
			return []models.Recipe{{Name: "Biryani", Tags: []string{"indian"}}}, nil
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "Biryani")
}

func TestGetRecipes_CacheMiss_EmptyDB(t *testing.T) {
	store := &fakeRecipeStore{
		findAllFn: func(ctx context.Context) ([]models.Recipe, error) {
			return []models.Recipe{}, nil
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetRecipes_DBFailure(t *testing.T) {
	store := &fakeRecipeStore{
		findAllFn: func(ctx context.Context) ([]models.Recipe, error) {
			return nil, errors.New("mongo timeout")
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ============================================================
// InsertRecipe
// ============================================================

func TestInsertRecipe_Success(t *testing.T) {
	// Setup — search must be declared before buildTestRouter so the closure captures indexedID
	store := &fakeRecipeStore{
		insertOneFn: func(ctx context.Context, r models.Recipe) error {
			return nil
		},
	}
	indexedID := ""
	search := &fakeSearchStore{
		indexFn: func(ctx context.Context, id string, body []byte) error {
			indexedID = id // captured here when handler calls search.Index(...)
			return nil
		},
	}
	r := buildTestRouter(store, emptyCache(), search)

	// Execution
	reqBody := `{"name":"Aloo Gobi","tags":["veg"],"ingredients":["aloo","gobi"],"instructions":["cook"]}`
	req := httptest.NewRequest(http.MethodPost, "/recipe", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusCreated, w.Code)
	require.Contains(t, w.Body.String(), "Aloo Gobi")

	// Side effect: search.Index must have been called with a non-empty recipe ID
	require.NotEmpty(t, indexedID, "expected recipe to be indexed in search store")
}

func TestInsertRecipe_InvalidJSON(t *testing.T) {
	r := buildTestRouter(&fakeRecipeStore{}, emptyCache(), &fakeSearchStore{})

	req := httptest.NewRequest(http.MethodPost, "/recipe", strings.NewReader(`{broken`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestInsertRecipe_DBFailure(t *testing.T) {
	store := &fakeRecipeStore{
		insertOneFn: func(ctx context.Context, r models.Recipe) error {
			return errors.New("mongo write failed")
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	body := `{"name":"Dal Makhani","tags":["veg"],"ingredients":["moong dal"],"instructions":["cook"]}`
	req := httptest.NewRequest(http.MethodPost, "/recipe", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestInsertRecipe_SearchIndexFailure(t *testing.T) {
	store := &fakeRecipeStore{
		insertOneFn: func(ctx context.Context, r models.Recipe) error { return nil },
	}
	search := &fakeSearchStore{
		indexFn: func(ctx context.Context, id string, body []byte) error {
			return errors.New("elastic down")
		},
	}
	r := buildTestRouter(store, emptyCache(), search)

	body := `{"name":"Rajma","tags":["veg"],"ingredients":["rajama"],"instructions":["cook","damn","well"]}`
	req := httptest.NewRequest(http.MethodPost, "/recipe", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

// ============================================================
// GetRecipeById
// ============================================================

func TestGetRecipesById_CacheHit(t *testing.T) {
	cache := &fakeCache{store: map[string]string{
		"recipe:1": `{"name":"Paneer Tikka","tags":["indian"]}`,
	}}
	r := buildTestRouter(&fakeRecipeStore{}, cache, &fakeSearchStore{})
	req := httptest.NewRequest(http.MethodGet, "/recipe/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "Paneer Tikka")
}

func TestGetRecipesById_CacheMiss(t *testing.T) {
	cache := emptyCache()
	store := &fakeRecipeStore{
		findOneFn: func(ctx context.Context, id string) (models.Recipe, error) {
			return models.Recipe{Name: "Biryani", Tags: []string{"indian"}}, nil
		},
	}

	r := buildTestRouter(store, cache, &fakeSearchStore{})
	req := httptest.NewRequest(http.MethodGet, "/recipe/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "Biryani")
}

func TestGetRecipeById_CacheMiss_UpdateCache(t *testing.T) {
	cache := emptyCache()
	store := &fakeRecipeStore{
		findOneFn: func(ctx context.Context, id string) (models.Recipe, error) {
			return models.Recipe{Name: "Biryani", Tags: []string{"indian"}}, nil
		},
	}

	r := buildTestRouter(store, cache, &fakeSearchStore{})
	req := httptest.NewRequest(http.MethodGet, "/recipe/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)

	// After a cache miss, GetRecipeById must have called cache.Set("recipe:1", ...)
	// Verify the cache was populated — this is what we're testing
	cached, ok := cache.store["recipe:1"]
	require.True(t, ok, "expected cache to be populated after DB fetch")
	t.Logf("Cached: %s", cached)
	require.Contains(t, cached, "Biryani")
}

func TestDeleteRecipeById_Success(t *testing.T) {
	// Setup
	store := &fakeRecipeStore{
		deleteOneFn: func(ctx context.Context, id string) (int64, error) {
			return 1, nil // 1 document deleted
		},
	}
	cache := &fakeCache{store: map[string]string{
		"recipe:507f1f77bcf86cd799439011": `{"name":"Biryani"}`,
		"recipes":                         `[{"name":"Biryani"}]`,
	}}
	searchDeletedID := ""
	search := &fakeSearchStore{
		deleteFn: func(ctx context.Context, id string) error {
			searchDeletedID = id // capture which ID was deleted from search index
			return nil
		},
	}
	r := buildTestRouter(store, cache, search)

	// Execution
	req := httptest.NewRequest(http.MethodDelete, "/recipe/507f1f77bcf86cd799439011", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "deleted successfully")

	// Side effect 1: both cache keys must be evicted
	_, recipeKeyExists := cache.store["recipe:507f1f77bcf86cd799439011"]
	_, recipesKeyExists := cache.store["recipes"]
	require.False(t, recipeKeyExists, "expected per-recipe cache key to be evicted")
	require.False(t, recipesKeyExists, "expected recipes list cache key to be evicted")

	// Side effect 2: search index Delete must be called with the correct ID
	require.Equal(t, "507f1f77bcf86cd799439011", searchDeletedID, "expected search index to be updated")
}

func TestDeleteRecipeById_NotFound(t *testing.T) {
	// Setup
	store := &fakeRecipeStore{
		deleteOneFn: func(ctx context.Context, id string) (int64, error) {
			return 0, nil // 0 documents deleted → recipe didn't exist
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	// Execution
	req := httptest.NewRequest(http.MethodDelete, "/recipe/507f1f77bcf86cd799439011", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestDeleteRecipeById_DBFailure(t *testing.T) {
	// Setup
	store := &fakeRecipeStore{
		deleteOneFn: func(ctx context.Context, id string) (int64, error) {
			return 0, errors.New("mongo connection lost")
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	// Execution
	req := httptest.NewRequest(http.MethodDelete, "/recipe/507f1f77bcf86cd799439011", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUpdateRecipeById_Success(t *testing.T) {
	// Setup
	// UpdateRecipeById calls store.UpdateOne then store.FindOne (to re-index) — both needed
	store := &fakeRecipeStore{
		updateOneFn: func(ctx context.Context, id string, update interface{}) error {
			return nil
		},
		findOneFn: func(ctx context.Context, id string) (models.Recipe, error) {
			return models.Recipe{Name: "Biryani Updated", Tags: []string{"indian"}}, nil
		},
	}
	cache := &fakeCache{store: map[string]string{
		"recipe:507f1f77bcf86cd799439011": `{"name":"Biryani"}`,
		"recipes":                         `[{"name":"Biryani"}]`,
	}}
	reIndexedID := ""
	search := &fakeSearchStore{
		indexFn: func(ctx context.Context, id string, body []byte) error {
			reIndexedID = id // capture re-index call
			return nil
		},
	}
	r := buildTestRouter(store, cache, search)

	// Execution
	reqBody := `{"name":"Biryani Updated","tags":["indian"]}`
	req := httptest.NewRequest(http.MethodPatch, "/recipe/507f1f77bcf86cd799439011", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusOK, w.Code)

	// Side effect 1: both cache keys must be evicted
	_, recipeKeyExists := cache.store["recipe:507f1f77bcf86cd799439011"]
	_, recipesKeyExists := cache.store["recipes"]
	require.False(t, recipeKeyExists, "expected per-recipe cache key to be evicted")
	require.False(t, recipesKeyExists, "expected recipes list cache key to be evicted")

	// Side effect 2: search must be re-indexed with the correct ID
	require.Equal(t, "507f1f77bcf86cd799439011", reIndexedID, "expected search index to be updated")
}

func TestUpdateRecipeById_InvalidJSON(t *testing.T) {
	// Setup
	r := buildTestRouter(&fakeRecipeStore{}, emptyCache(), &fakeSearchStore{})

	// Execution
	req := httptest.NewRequest(http.MethodPatch, "/recipe/507f1f77bcf86cd799439011", strings.NewReader(`{broken`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateRecipeById_DBFailure(t *testing.T) {
	// Setup
	store := &fakeRecipeStore{
		updateOneFn: func(ctx context.Context, id string, update interface{}) error {
			return errors.New("mongo write failed")
		},
	}
	r := buildTestRouter(store, emptyCache(), &fakeSearchStore{})

	// Execution
	reqBody := `{"name":"Biryani Updated","tags":["indian"]}`
	req := httptest.NewRequest(http.MethodPatch, "/recipe/507f1f77bcf86cd799439011", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// Validation
	t.Logf("Status: %d | Body: %s", w.Code, w.Body.String())
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
