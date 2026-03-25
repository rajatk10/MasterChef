# Go Testing Strategy — The Test Pyramid

## Layers (bottom to top)

```
         k6 load test              ← E2E: live server, real JWT, real network
      flow_integration_test        ← Full lifecycle: all 3 real containers, in-process
    *_integration_test.go          ← Adapter: one real container per store
  handler_test.go (unit)           ← Fast: fakes, no I/O, comprehensive coverage
handler_bench_test.go              ← Benchmarks: measure hot paths
```

## Unit Tests (`handler_test.go`)
- Use fake structs with function fields — swap behaviour per test case
- No network, no Docker, runs in milliseconds
- Build tag: none (runs with plain `go test ./handlers/`)
- Cover: happy path, cache hit/miss, DB errors, invalid input

```go
type fakeStore struct {
    findFn func(ctx context.Context) ([]models.Recipe, error)
}
func (f *fakeStore) Find(ctx context.Context) ([]models.Recipe, error) {
    return f.findFn(ctx)
}
```

## Integration Tests (`*_integration_test.go`)
- Use `testcontainers-go` to spin up real Docker containers
- Test adapter methods directly — no handler, no HTTP
- Build tag: `//go:build integration`
- Run: `go test ./handlers/ -tags integration -v -timeout 5m`

| File | Container | Tests |
|---|---|---|
| `mongo_integration_test.go` | `mongo:latest` | InsertAndFind, FindOne |
| `redis_integration_test.go` | `redis:7` | Set/Get, Miss, Delete |
| `elasticsearch_integration_test.go` | `elasticsearch:8.15.3` | Index+Search, Delete |

## Flow / E2E Test (`api_E2E_test.go`)
- Starts all 3 containers, wires into `RecipeHandler`, drives via `httptest`
- Tests the full lifecycle: Insert → GetAll → GetById → Search → Update → Delete
- Run: `go test ./handlers/ -tags integration -run TestRecipeFlow -v -timeout 10m`

## Benchmarks (`handler_bench_test.go`)
- Uses fakes for zero I/O overhead — measures pure handler logic
- Run: `go test ./handlers/ -bench=. -benchmem`

## Build Tags
```
//go:build integration      → only runs with -tags integration
//go:build !integration     → only runs without the tag (unit tests)
```

## Key Lessons
- `t.Cleanup()` is preferred over `defer` for container teardown — runs after the test, not when the helper function returns
- Testcontainers Ryuk (cleanup daemon) can fail on Mac if Docker Desktop is slow — disable with `TESTCONTAINERS_RYUK_DISABLED=true`
- ES container takes ~15s when image is cached; first pull can take ~90s — always use `-timeout 5m` or higher
