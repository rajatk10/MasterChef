//go:build !integration

package handlers

import (
	"context"
	"errors"
	"framework-api/models"
)

// ---- Fake Implementations ----

type fakeRecipeStore struct {
	findAllFn   func(ctx context.Context) ([]models.Recipe, error)
	findOneFn   func(ctx context.Context, id string) (models.Recipe, error)
	insertOneFn func(ctx context.Context, recipe models.Recipe) error
	updateOneFn func(ctx context.Context, id string, update interface{}) error
	deleteOneFn func(ctx context.Context, id string) (int64, error)
}

func (f *fakeRecipeStore) Find(ctx context.Context) ([]models.Recipe, error) {
	if f.findAllFn != nil {
		return f.findAllFn(ctx)
	}
	return []models.Recipe{}, nil
}

func (f *fakeRecipeStore) FindOne(ctx context.Context, id string) (models.Recipe, error) {
	if f.findOneFn != nil {
		return f.findOneFn(ctx, id)
	}
	return models.Recipe{}, errors.New("not implemented")
}

func (f *fakeRecipeStore) InsertOne(ctx context.Context, recipe models.Recipe) error {
	if f.insertOneFn != nil {
		return f.insertOneFn(ctx, recipe)
	}
	return errors.New("not implemented")
}

func (f *fakeRecipeStore) UpdateOne(ctx context.Context, id string, update interface{}) error {
	if f.updateOneFn != nil {
		return f.updateOneFn(ctx, id, update)
	}
	return nil
}

func (f *fakeRecipeStore) DeleteOne(ctx context.Context, id string) (int64, error) {
	if f.deleteOneFn != nil {
		return f.deleteOneFn(ctx, id)
	}
	return 0, nil
}

// ---- Fake Cache ----
type fakeCache struct {
	getFn    func(ctx context.Context, key string) (string, error)
	setFn    func(ctx context.Context, key string, value string) error
	deleteFn func(ctx context.Context, key string) error
	store    map[string]string
}

func (f *fakeCache) Get(ctx context.Context, key string) (string, error) {
	if f.getFn != nil {
		return f.getFn(ctx, key)
	}
	v, ok := f.store[key]
	if !ok {
		return "", errors.New("cache miss")
	}
	return v, nil
}

func (f *fakeCache) Set(ctx context.Context, key string, value string) error {
	if f.setFn != nil {
		return f.setFn(ctx, key, value)
	}
	f.store[key] = value
	return nil
}

func (f *fakeCache) Delete(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(f.store, k)
	}
	return nil
}

// ---- Fake Search ----
type fakeSearchStore struct {
	indexFn  func(ctx context.Context, id string, body []byte) error
	deleteFn func(ctx context.Context, id string) error
	searchFn func(ctx context.Context, query string) ([]models.RecipeSearchResult, error)
}

func (f *fakeSearchStore) Index(ctx context.Context, id string, body []byte) error {
	if f.indexFn != nil {
		return f.indexFn(ctx, id, body)
	}
	return nil
}
func (f *fakeSearchStore) Delete(ctx context.Context, id string) error {
	if f.deleteFn != nil {
		return f.deleteFn(ctx, id)
	}
	return nil
}
func (f *fakeSearchStore) Search(ctx context.Context, q string) ([]models.RecipeSearchResult, error) {
	if f.searchFn != nil {
		return f.searchFn(ctx, q)
	}
	return nil, nil
}
