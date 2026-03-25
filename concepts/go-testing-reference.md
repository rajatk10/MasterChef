# Go Testing Reference — Recipe API

---

## 1. Dependency Injection with Interfaces

Concrete types (`*mongo.Collection`) can't be swapped in tests. Interfaces decouple the handler from the implementation.

```
Handler → Interface → Adapter   (production: real Mongo/Redis/ES)
                   ↘ Fake       (tests: in-memory function fields)
```

**Define interfaces (`stores.go`):**
```go
type RecipeStore interface {
    Find(ctx context.Context) ([]models.Recipe, error)
    FindOne(ctx context.Context, id string) (models.Recipe, error)
    InsertOne(ctx context.Context, recipe models.Recipe) error
    UpdateOne(ctx context.Context, id string, update interface{}) error
    DeleteOne(ctx context.Context, id string) (int64, error)
}
type Cache interface {
    Get(ctx context.Context, key string) (string, error)
    Set(ctx context.Context, key string, value string) error
    Delete(ctx context.Context, keys ...string) error
}
type SearchStore interface {
    Index(ctx context.Context, id string, body []byte) error
    Delete(ctx context.Context, id string) error
    Search(ctx context.Context, query string) ([]models.RecipeSearchResult, error)
}
```

**Handler takes interfaces only:**
```go
type RecipeHandler struct {
    store  RecipeStore
    cache  Cache
    search SearchStore
    ctx    context.Context
}
```

**Go interfaces are implicit** — no `implements` keyword. Any struct with matching method signatures satisfies the interface automatically.

---

## 2. Fake Structs for Unit Tests

Use structs with **function fields** — swap behaviour per test case without a new struct type each time.

```go
type fakeStore struct {
    findFn    func(ctx context.Context) ([]models.Recipe, error)
    insertFn  func(ctx context.Context, r models.Recipe) error
    deleteFn  func(ctx context.Context, id string) (int64, error)
}
func (f *fakeStore) Find(ctx context.Context) ([]models.Recipe, error) {
    return f.findFn(ctx)
}
```

**Per-test behaviour:**
```go
store := &fakeStore{
    findFn: func(ctx context.Context) ([]models.Recipe, error) {
        return nil, errors.New("db down")   // simulate failure
    },
}
```

---

## 3. Test Structure — Table-Driven vs Inline

**Inline** (simple cases):
```go
func TestGetRecipes_CacheHit(t *testing.T) {
    cache := &fakeCache{store: map[string]string{"recipes": `[{"name":"Paneer"}]`}}
    router := buildTestRouter(&fakeStore{}, cache, &fakeSearch{})
    w := httptest.NewRecorder()
    req, _ := http.NewRequest(http.MethodGet, "/recipes", nil)
    router.ServeHTTP(w, req)
    require.Equal(t, http.StatusOK, w.Code)
}
```

**Table-driven** (multiple scenarios, same handler):
```go
tests := []struct {
    name       string
    setupStore func() RecipeStore
    wantCode   int
}{
    {"db error", func() RecipeStore { return &fakeStore{findFn: func(...) { return nil, errors.New("err") }} }, 500},
    {"empty",    func() RecipeStore { return &fakeStore{findFn: func(...) { return []models.Recipe{}, nil }} }, 404},
}
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) { ... })
}
```

---

## 4. Build Tags

Control which tests run in which context:

```go
//go:build integration      // only runs with: go test -tags integration
//go:build !integration     // only runs without the tag (unit tests)
```

**Unit tests** — no tag, runs always:
```bash
go test ./handlers/ -v
```

**Integration tests** — requires tag + timeout:
```bash
go test ./handlers/ -tags integration -v -timeout 10m
```

---

## 5. The Test Pyramid

```
k6 load test              ← E2E: hits live server, real JWT, real network
api_E2E_test.go           ← Flow: all 3 real containers, in-process HTTP
*_integration_test.go     ← Adapter: one real container, tests one store
handler_test.go           ← Unit: fakes, no I/O, milliseconds
handler_bench_test.go     ← Benchmarks: measure hot paths
```

---

## 6. Integration Tests with testcontainers-go

Each adapter has its own integration test that spins up a real container.

**MongoDB:**
```go
container, _ := mongodb.Run(context.Background(), "mongo:latest")
uri, _        := container.ConnectionString(ctx)
client, _     := mongo.Connect(options.Client().ApplyURI(uri))
col           := client.Database("test").Collection("recipes")
store         := NewMongoRecipeStore(col)
t.Cleanup(func() { container.Terminate(ctx) })
```

**Redis:**
```go
container, _ := tcredis.Run(context.Background(), "redis:7")
uri, _        := container.ConnectionString(ctx)
opts, _       := redis.ParseURL(uri)
client        := redis.NewClient(opts)
cache         := NewRedisCache(client)
t.Cleanup(func() { container.Terminate(ctx) })
```

**Elasticsearch:**
```go
container, _ := tcelastic.Run(ctx, "elasticsearch:8.15.3", tcelastic.WithPassword("elastic"))
client, _    := es.NewClient(es.Config{
    Addresses: []string{container.Settings.Address},
    Username:  "elastic",
    Password:  container.Settings.Password,
    CACert:    container.Settings.CACert,
})
store := NewElasticSearchStore(client)
t.Cleanup(func() { container.Terminate(ctx) })
```

**Key rule — use `t.Cleanup`, NOT `defer`:**
```go
// ✅ runs after the test finishes
t.Cleanup(func() { container.Terminate(ctx) })

// ❌ runs when the helper function returns — container dies too early
defer container.Terminate(ctx)
```

---

## 7. Flow / E2E Test

Starts all 3 containers, wires into `RecipeHandler`, drives the full lifecycle via `httptest.NewRecorder()` — no live server needed.

**Lifecycle covered:**
```
POST /recipe          → Insert (MongoDB + Redis invalidate + ES index)
GET  /recipes         → Cache miss → MongoDB → Redis populated
GET  /recipes         → Cache hit → Redis served
GET  /recipe/:id      → By ID
GET  /recipes/search  → Elasticsearch full-text
PATCH /recipe/:id     → Update + re-index
DELETE /recipe/:id    → Delete from all 3 stores
GET  /recipe/:id      → 404 verified
GET  /recipes/search  → Empty ES results verified
```

**Run:**
```bash
go test ./handlers/ -tags integration -run TestRecipeFlow -v -timeout 10m
```

---

## 8. Benchmarks

Use fakes for zero I/O — measures pure handler logic only.

```go
func BenchmarkGetRecipes_CacheHit(b *testing.B) {
    cache := &fakeCache{store: map[string]string{"recipes": `[{"name":"Paneer"}]`}}
    router := buildTestRouter(&fakeStore{}, cache, &fakeSearch{})
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        w := httptest.NewRecorder()
        req, _ := http.NewRequest(http.MethodGet, "/recipes", nil)
        router.ServeHTTP(w, req)
    }
}
```

**Run:**
```bash
go test ./handlers/ -bench=. -benchmem
```

---

## 9. Common Issues & Fixes

| Issue | Cause | Fix |
|---|---|---|
| `port "9200" not found` | ES container not ready in 60s | Add `-timeout 5m`; first pull is slow |
| Second ES test fails: `connection refused` | `t.Cleanup` on first test's `t` kills container before second test | Don't register shared container teardown on a per-test `t` |
| `reaper: started hook` Ryuk failure | Docker Desktop slow on Mac | `TESTCONTAINERS_RYUK_DISABLED=true` |
| `no tests to run` | Test file not named `*_test.go` | Rename file to end in `_test.go` |
| `id` field not a `map[string]interface{}` | `bson.ObjectID` serialises to plain hex string, not `{"$oid":"..."}` | Assert as `string`, not `map` |

---

## 10. Key Run Commands

```bash
# Unit tests only
go test ./handlers/ -v

# All integration tests
go test ./handlers/ -tags integration -v -timeout 10m

# Specific adapter
go test ./handlers/ -tags integration -run TestElasticStore -v -timeout 5m

# Flow E2E
go test ./handlers/ -tags integration -run TestRecipeFlow -v -timeout 10m

# Benchmarks
go test ./handlers/ -bench=. -benchmem

# Disable Ryuk (Mac Docker Desktop issues)
TESTCONTAINERS_RYUK_DISABLED=true go test ./handlers/ -tags integration -v -timeout 10m
```
