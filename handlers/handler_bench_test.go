//go:build !integration

package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"framework-api/models"
)

/*
Benchmark strategy — analysed from handler.go:

GetRecipes cache hit:
  - Fastest read path: cache.Get → json.Unmarshal → c.JSON
  - No DB call, no allocation beyond JSON decode
  - Expected: very low ns/op, low allocs

GetRecipes cache miss (small list vs large list):
  - cache.Get misses → store.Find → json.Marshal → cache.Set → c.JSON
  - Two JSON operations (marshal + response encode) = more allocs
  - Benchmarked at 1, 10, 100 recipes to show how list size affects cost

GetRecipeById cache hit:
  - Same path as GetRecipes hit but single object — compare marshal overhead

InsertRecipe:
  - ShouldBindJSON → store.InsertOne → cache.Delete → json.Marshal → search.Index → c.JSON
  - Most expensive write path — 3 side effects in sequence

SearchRecipeInElasticStore:
  - search.Search → c.JSON — no cache involved, pure search path

All benchmarks use fakes — no network, no I/O. Measures pure handler logic cost.
Run: go test ./handlers/ -bench=. -benchmem -count=3
*/

// ============================================================
// Shared fixtures
// ============================================================

var singleRecipeJSON = `{"id":"507f1f77bcf86cd799439011","name":"Paneer Tikka","tags":["indian","veg"],"ingredients":["paneer","curd","spices"],"instructions":["marinate","grill"],"publishedAt":"2024-01-01T00:00:00Z","imageUrl":""}`

func makeRecipeList(n int) []models.Recipe {
	recipes := make([]models.Recipe, n)
	for i := 0; i < n; i++ {
		recipes[i] = models.Recipe{
			Name:         "Recipe",
			Tags:         []string{"indian"},
			Ingredients:  []string{"a", "b"},
			Instructions: []string{"cook"},
		}
	}
	return recipes
}

// ============================================================
// BenchmarkGetRecipes — Cache Hit
// Measures: json.Unmarshal of cached string + Gin JSON response
// This is the dominant path under normal read traffic
// ============================================================

func BenchmarkGetRecipes_CacheHit(b *testing.B) {
	cachedList := `[{"id":"000000000000000000000000","name":"Paneer Tikka","tags":["indian"],"ingredients":["paneer"],"instructions":["cook"],"publishedAt":"0001-01-01T00:00:00Z","imageUrl":""}]`
	cache := &fakeCache{store: map[string]string{"recipes": cachedList}}
	r := buildTestRouter(&fakeRecipeStore{}, cache, &fakeSearchStore{})
	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

// ============================================================
// BenchmarkGetRecipes — Cache Miss, varying list sizes
// Measures: store.Find + json.Marshal(list) + cache.Set + response
// List size directly impacts marshal cost and allocation count
// ============================================================

func BenchmarkGetRecipes_CacheMiss_1Recipe(b *testing.B) {
	benchGetRecipesCacheMiss(b, 1)
}

func BenchmarkGetRecipes_CacheMiss_10Recipes(b *testing.B) {
	benchGetRecipesCacheMiss(b, 10)
}

func BenchmarkGetRecipes_CacheMiss_100Recipes(b *testing.B) {
	benchGetRecipesCacheMiss(b, 100)
}

func benchGetRecipesCacheMiss(b *testing.B, n int) {
	b.Helper()
	recipes := makeRecipeList(n)
	req := httptest.NewRequest(http.MethodGet, "/recipes", nil)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		// fresh empty cache each iteration — forces cache miss every time
		store := &fakeRecipeStore{
			findAllFn: func(ctx context.Context) ([]models.Recipe, error) {
				return recipes, nil
			},
		}
		cache := &fakeCache{store: map[string]string{}}
		r := buildTestRouter(store, cache, &fakeSearchStore{})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

// ============================================================
// BenchmarkGetRecipeById — Cache Hit
// Measures: single-object json.Unmarshal + response
// Compare with list hit to see per-object vs list overhead
// ============================================================

func BenchmarkGetRecipeById_CacheHit(b *testing.B) {
	cache := &fakeCache{store: map[string]string{
		"recipe:507f1f77bcf86cd799439011": singleRecipeJSON,
	}}
	r := buildTestRouter(&fakeRecipeStore{}, cache, &fakeSearchStore{})
	req := httptest.NewRequest(http.MethodGet, "/recipe/507f1f77bcf86cd799439011", nil)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

// ============================================================
// BenchmarkGetRecipeById — Cache Miss
// Measures: store.FindOne + json.Marshal(single) + cache.Set + response
// ============================================================

func BenchmarkGetRecipeById_CacheMiss(b *testing.B) {
	store := &fakeRecipeStore{
		findOneFn: func(ctx context.Context, id string) (models.Recipe, error) {
			return models.Recipe{
				Name:         "Paneer Tikka",
				Tags:         []string{"indian"},
				Ingredients:  []string{"paneer", "curd"},
				Instructions: []string{"marinate", "grill"},
			}, nil
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/recipe/507f1f77bcf86cd799439011", nil)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cache := &fakeCache{store: map[string]string{}}
		r := buildTestRouter(store, cache, &fakeSearchStore{})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

// ============================================================
// BenchmarkInsertRecipe
// Measures: ShouldBindJSON + store.InsertOne + cache.Delete +
//           json.Marshal + search.Index + c.JSON
// Most expensive write handler — 3 side effects in sequence
// ============================================================

func BenchmarkInsertRecipe(b *testing.B) {
	store := &fakeRecipeStore{
		insertOneFn: func(ctx context.Context, r models.Recipe) error { return nil },
	}
	search := &fakeSearchStore{
		indexFn: func(ctx context.Context, id string, body []byte) error { return nil },
	}
	body := `{"name":"Aloo Gobi","tags":["veg"],"ingredients":["aloo","gobi"],"instructions":["cook"]}`

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cache := &fakeCache{store: map[string]string{}}
		r := buildTestRouter(store, cache, search)
		req := httptest.NewRequest(http.MethodPost, "/recipe", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

// ============================================================
// BenchmarkSearchRecipe
// Measures: search.Search + c.JSON response encoding
// No cache involved — pure search path cost
// ============================================================

func BenchmarkSearchRecipe(b *testing.B) {
	search := &fakeSearchStore{
		searchFn: func(ctx context.Context, q string) ([]models.RecipeSearchResult, error) {
			return []models.RecipeSearchResult{
				{Name: "Paneer Tikka", Tags: []string{"indian"}},
				{Name: "Paneer Butter Masala", Tags: []string{"indian"}},
			}, nil
		},
	}
	r := buildTestRouter(&fakeRecipeStore{}, &fakeCache{store: map[string]string{}}, search)
	req := httptest.NewRequest(http.MethodGet, "/recipes/search?q=paneer", nil)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

// ============================================================
// BenchmarkGetRecipes — Cache Hit vs Miss comparison helper
// Run with: go test -bench=BenchmarkGetRecipes -benchmem
// Lets you directly compare cache hit speedup ratio
// ============================================================

func BenchmarkGetRecipes_CacheHitVsMiss(b *testing.B) {
	recipes := makeRecipeList(10)
	listJSON := `[{"id":"000000000000000000000000","name":"Recipe","tags":["indian"],"ingredients":["a","b"],"instructions":["cook"],"publishedAt":"0001-01-01T00:00:00Z","imageUrl":""}]`

	b.Run("CacheHit", func(b *testing.B) {
		cache := &fakeCache{store: map[string]string{"recipes": listJSON}}
		r := buildTestRouter(&fakeRecipeStore{}, cache, &fakeSearchStore{})
		req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
		b.ResetTimer()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
		}
	})

	b.Run("CacheMiss", func(b *testing.B) {
		store := &fakeRecipeStore{
			findAllFn: func(ctx context.Context) ([]models.Recipe, error) {
				return recipes, nil
			},
		}
		req := httptest.NewRequest(http.MethodGet, "/recipes", nil)
		b.ResetTimer()
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			cache := &fakeCache{store: map[string]string{}}
			r := buildTestRouter(store, cache, &fakeSearchStore{})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
		}
	})
}
