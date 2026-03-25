package handlers

import (
	"context"
	"framework-api/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type MongoRecipeStore struct {
	collection *mongo.Collection
}

func NewMongoRecipeStore(col *mongo.Collection) *MongoRecipeStore {
	return &MongoRecipeStore{collection: col}
}

func (s *MongoRecipeStore) Find(ctx context.Context) ([]models.Recipe, error) {
	cur, err := s.collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []models.Recipe
	for cur.Next(ctx) {
		var r models.Recipe
		if err := cur.Decode(&r); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *MongoRecipeStore) FindOne(ctx context.Context, id string) (models.Recipe, error) {
	objectId, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return models.Recipe{}, err
	}
	var r models.Recipe
	err = s.collection.FindOne(ctx, bson.M{"_id": objectId}).Decode(&r)
	return r, err
}

func (s *MongoRecipeStore) InsertOne(ctx context.Context, recipe models.Recipe) error {
	_, err := s.collection.InsertOne(ctx, recipe)
	return err
}

func (s *MongoRecipeStore) UpdateOne(ctx context.Context, id string, update interface{}) error {
	objectId, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return err
	}
	_, err = s.collection.UpdateOne(ctx, bson.M{"_id": objectId}, update)
	return err
}

func (s *MongoRecipeStore) DeleteOne(ctx context.Context, id string) (int64, error) {
	objectId, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return 0, err
	}
	res, err := s.collection.DeleteOne(ctx, bson.M{"_id": objectId})
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}
