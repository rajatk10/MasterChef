//go:build integration

package handlers

import (
	"context"
	"framework-api/models"
	"testing"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/testcontainers/testcontainers-go/modules/mongodb"
)

/*
Integration test setup:
- Spins up a real MongoDB container via Docker
- Tests MongoRecipeStore adapter methods directly — no mocks
- Gated by //go:build integration — never runs in normal `go test ./...`
- Run with: go test ./handlers/ -tags integration -v
*/

func setUpMongoIntegrationStore(ctx context.Context, t *testing.T) (*MongoRecipeStore, func()) {
	t.Helper()

	container, err := mongodb.Run(context.Background(), "mongo:latest")
	require.NoError(t, err, "failed to start MongoDB container")
	t.Log("MongoDB container started")

	//connect to container
	uri, err := container.ConnectionString(ctx)
	//t.Logf("MongoDB connection string: %s", uri)
	require.NoError(t, err)

	//create client
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	//t.Logf("MongoDB client created: %v", client)
	require.NoError(t, err)
	require.NoError(t, client.Ping(ctx, nil))
	t.Logf("MongoDB client pinged ")

	col := client.Database("test").Collection("recipes")
	//t.Logf("MongoDB collection created: %v", col)
	store := NewMongoRecipeStore(col)
	//t.Log("MongoDB store created")

	cleanup := func() {
		col.Drop(ctx)
		container.Terminate(ctx)
		client.Disconnect(ctx)
	}
	t.Log("MongoDB container stopped ")
	t.Cleanup(cleanup)
	return store, cleanup
}

//InsertOne

func TestMongoStore_InsertAndFind(t *testing.T) {
	ctx := context.Background()
	store, cleanup := setUpMongoIntegrationStore(ctx, t)
	defer cleanup()

	//Insert
	recipe := models.Recipe{
		Name:         "Paneer Tikka",
		Tags:         []string{"Indian", "Tikka", "Paneer"},
		Ingredients:  []string{"paneer", "curd"},
		Instructions: []string{"boil water", "cook paneer", "cook curd", "cook paneer and curd", "serve"},
		//PublishedAt:  time.Now(),
	}
	require.NoError(t, store.InsertOne(ctx, recipe))

	//Return Inserted Recipe - Find
	t.Logf("Inserting recipe: %v", recipe)
	results, err := store.Find(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, len(results))
	require.Equal(t, recipe, results[0])
}

func TestMongoStore_FindOne(t *testing.T) {
	ctx := context.Background()
	store, cleanup := setUpMongoIntegrationStore(ctx, t)
	defer cleanup()

	recipe := models.Recipe{
		ID:           bson.NewObjectID(),
		Name:         "Paneer Tikka",
		Tags:         []string{"Indian", "Tikka", "Paneer"},
		Ingredients:  []string{"paneer", "curd"},
		Instructions: []string{"boil water", "cook paneer", "cook curd", "cook paneer and curd", "serve"},
	}
	require.NoError(t, store.InsertOne(ctx, recipe))

	//Return Inserted Recipe - FindOne
	result, err := store.FindOne(ctx, recipe.ID.Hex())
	require.NoError(t, err)
	require.Equal(t, recipe.Name, result.Name)
	require.Equal(t, recipe.ID, result.ID)
}
