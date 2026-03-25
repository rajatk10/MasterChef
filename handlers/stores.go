package handlers

import (
	"context"
	"framework-api/models"
)

/*
RecipeStore interface is used to abstract the storage layer of the application.
It is used to store and retrieve recipes from the database. This is needed for correctly mocking the
database layer in the tests.
*/
type RecipeStore interface {
	Find(ctx context.Context) ([]models.Recipe, error)
	FindOne(ctx context.Context, id string) (models.Recipe, error)
	InsertOne(ctx context.Context, recipe models.Recipe) error
	UpdateOne(ctx context.Context, id string, update interface{}) error
	DeleteOne(ctx context.Context, id string) (int64, error)
}

/*
Cache interface is used to abstract the cache layer of the application.
It is used to store and retrieve recipes from the cache. This is needed for correctly mocking the redis cache
*/
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string) error
	Delete(ctx context.Context, keys ...string) error
}

/*
SearchStore interface is used to abstract the search layer of the application.
It is used to store and retrieve recipes from the search index. This is needed for correctly mocking the
search layer in the tests.
*/
type SearchStore interface {
	Index(ctx context.Context, id string, body []byte) error
	Delete(ctx context.Context, id string) error
	Search(ctx context.Context, query string) ([]models.RecipeSearchResult, error)
}
