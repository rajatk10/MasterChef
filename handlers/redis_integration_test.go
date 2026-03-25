//go:build integration

package handlers

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

func setupRedisIntegrationCache(ctx context.Context, t *testing.T) *RedisCache {
	t.Helper()

	container, err := tcredis.Run(context.Background(), "redis:latest")
	require.NoError(t, err, "failed to start Redis container")
	t.Log("Redis container started")

	uri, err := container.ConnectionString(ctx)
	require.NoError(t, err)
	t.Logf("Redis connection string: %s", uri)

	opts, err := redis.ParseURL(uri)
	require.NoError(t, err)
	client := redis.NewClient(opts)
	require.NoError(t, client.Ping(ctx).Err())
	t.Logf("Redis client pinged")

	cache := NewRedisCache(client)

	cleanup := func() {
		client.FlushAll(ctx)
		client.FlushDB(ctx)
		client.Close()
		container.Terminate(ctx)
	}
	t.Cleanup(cleanup)
	return cache
}

func TestRedisCache_SetAndGet(t *testing.T) {
	ctx := context.Background()
	cache := setupRedisIntegrationCache(ctx, t)
	//defer cache.Close()
	require.NoError(t, cache.Set(ctx, "recipes", "[{\"name\":\"Paneer Tikka\"}]"))
	value, err := cache.Get(ctx, "recipes")
	require.NoError(t, err)
	require.Equal(t, "[{\"name\":\"Paneer Tikka\"}]", value)
}

func TestRedisCache_Get_Miss(t *testing.T) {
	ctx := context.Background()
	cache := setupRedisIntegrationCache(ctx, t)
	//defer cache.Close()
	value, err := cache.Get(ctx, "recipes")
	require.ErrorIs(t, err, redis.Nil)
	require.Empty(t, value)
}

func TestRedisCache_Delete(t *testing.T) {
	ctx := context.Background()
	cache := setupRedisIntegrationCache(ctx, t)

	require.NoError(t, cache.Set(ctx, "recipe:1", "[{\"name\":\"Paneer Tikka\"}]"))
	require.NoError(t, cache.Set(ctx, "recipes", "[{\"name\":\"Paneer Tikka\"}]"))

	//Delete keys now
	require.NoError(t, cache.Delete(ctx, "recipe:1"))
	require.NoError(t, cache.Delete(ctx, "recipes"))

	_, err := cache.Get(ctx, "recipe:1")
	require.ErrorIs(t, err, redis.Nil)
	_, err = cache.Get(ctx, "recipes")
	require.ErrorIs(t, err, redis.Nil)
}
