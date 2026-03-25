package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"framework-api/models"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/zap"
)

type RecipeHandler struct {
	store  RecipeStore
	cache  Cache
	search SearchStore
	ctx    context.Context
}

//Constructor

func NewRecipesHandler(ctx context.Context, store RecipeStore, cache Cache, search SearchStore) *RecipeHandler {
	return &RecipeHandler{
		store:  store,
		cache:  cache,
		search: search,
		ctx:    ctx,
	}
}

// Swagger Documentation
// getRecipes godoc
// @Summary Get All Recipes
// @Description Gets all the recipes from the in-memory store
// @Tags recipes
// @Accept json
// @Produce json
// @Success 200 {array} main.Recipe
// @Failure 400 {object} map[string]string "error"
// @Router /recipes [get]
func (h *RecipeHandler) GetRecipes(c *gin.Context) {
	zap.L().Info("Fetching all recipes")
	//Check cache first
	val, err := h.cache.Get(h.ctx, "recipes")
	if err == nil {
		zap.L().Info("Found recipes in cache")
		recipes := make([]models.Recipe, 0)
		json.Unmarshal([]byte(val), &recipes)
		c.JSON(http.StatusOK, recipes)
		return
	}
	zap.L().Info("Request sent to MongoDB")
	dbRecipes, err := h.store.Find(h.ctx)
	if err != nil {
		zap.L().Error("Failed to fetch recipes from DB", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch recipes"})
		return
	}
	if len(dbRecipes) == 0 {
		zap.L().Warn("No recipes found")
		c.JSON(http.StatusNotFound, gin.H{"error": "No recipes found"})
		return
	}
	//update cache
	data, _ := json.Marshal(dbRecipes)
	zap.L().Info("Storing recipes in cache")
	h.cache.Set(h.ctx, "recipes", string(data))
	c.JSON(http.StatusOK, dbRecipes)
}

// Swagger Documentation
// getRecipesById godoc
// @Summary Get Recipe by ID
// @Description Gets the recipe by ID from the in-memory store
// @Tags recipes
// @Accept json
// @Produce json
// @Param id path string true "Recipe ID"
// @Success 200 {object} Recipe
// @Failure 400 {object} map[string]string "error"
// @Router /recipe/{id} [get]
func (h *RecipeHandler) GetRecipeById(c *gin.Context) {
	recipeId := c.Param("id")
	zap.L().Info("Fetching recipe by id", zap.String("recipe_id", recipeId))

	val, err := h.cache.Get(h.ctx, "recipe:"+recipeId)
	if err == nil {
		zap.L().Info("Found recipe in cache", zap.String("recipe_id", recipeId))
		var recipe models.Recipe
		json.Unmarshal([]byte(val), &recipe)
		c.JSON(http.StatusOK, recipe)
		return
	}
	zap.L().Info("Recipe not found in cache, fetching from DB", zap.String("recipe_id", recipeId))
	recipe, err := h.store.FindOne(h.ctx, recipeId)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			zap.L().Warn("Recipe not found", zap.String("recipe_id", recipeId))
			c.JSON(http.StatusNotFound, gin.H{"error": "Recipe not found"})
		} else {
			zap.L().Error("Failed to find recipe, database error", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to find recipe"})
		}
		return
	}
	//update cache
	data, _ := json.Marshal(recipe)
	zap.L().Info("Storing recipe in cache", zap.String("recipe_id", recipeId))
	h.cache.Set(h.ctx, "recipe:"+recipeId, string(data))
	c.JSON(http.StatusOK, recipe)
}

// Swagger Documentation
// insertRecipe godoc
// @Summary Create a new recipe
// @Description Adds a new recipe to the in-memory store
// @Tags recipes
// @Accept json
// @Produce json
// @Param recipe body Recipe true "Recipe Data"
// @Success 201 {object} Recipe
// @Failure 400 {object} map[string]string "error"
// @Router /recipe [post]
func (h *RecipeHandler) InsertRecipe(c *gin.Context) {
	var recipe models.Recipe
	if err := c.ShouldBindJSON(&recipe); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	recipe.ID = bson.NewObjectID()
	recipe.PublishedAt = time.Now()
	if err := h.store.InsertOne(h.ctx, recipe); err != nil {
		zap.L().Error("Failed to insert recipe", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert recipe"})
		return
	}
	//Invalidate cache
	h.cache.Delete(h.ctx, "recipes")
	//Add recipe to search index
	body, _ := json.Marshal(recipe)
	if err := h.search.Index(h.ctx, recipe.ID.Hex(), body); err != nil {
		zap.L().Error("Failed to insert recipe in search store", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert recipe in search store"})
		return
	}
	c.JSON(http.StatusCreated, recipe)
}

// Swagger Documentation
// updateRecipeById godoc
// @Summary UPDATE Recipe by ID
// @Description Update the recipe by ID from the in-memory store
// @Tags recipes
// @Accept json
// @Produce json
// @Param id path string true "Recipe ID"
// @Success 200 {object} Recipe
// @Failure 400 {object} map[string]string "error"
// @Router /recipe/{id} [put]
func (h *RecipeHandler) UpdateRecipeById(c *gin.Context) {
	recipeId := c.Param("id")
	var updateData bson.M
	zap.L().Info("Updating recipe", zap.String("recipe_id", recipeId))
	if err := c.ShouldBindJSON(&updateData); err != nil {
		zap.L().Error("Failed to bind JSON", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	delete(updateData, "_id")
	delete(updateData, "publishedAt")

	updatedRecipe := bson.M{"$set": updateData}
	if err := h.store.UpdateOne(h.ctx, recipeId, updatedRecipe); err != nil {
		zap.L().Error("Failed to update recipe", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update the recipe"})
		return
	}
	msg := fmt.Sprintf("Recipe Successfully Updated %v", recipeId)
	//Invalidate cache
	h.cache.Delete(h.ctx, "recipe:"+recipeId, "recipes")

	//Re-index updated recipe in search store
	recipe, err := h.store.FindOne(h.ctx, recipeId)
	if err != nil {
		zap.L().Error("Failed to find recipe after update", zap.Error(err))
	} else {
		body, _ := json.Marshal(recipe)
		if err := h.search.Index(h.ctx, recipeId, body); err != nil {
			zap.L().Error("Failed to re-index recipe in search store", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update recipe in search store"})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"message": msg})
}

// Swagger Documentation
// deleteRecipeById godoc
// @Summary Delete Recipe by ID from Recipes
// @Description Delete the recipe by ID from the in-memory store
// @Tags recipes
// @Accept json
// @Produce json
// @Param id path string true "Recipe ID"
// @Success 200 {object} Recipe
// @Failure 400 {object} map[string]string "error"
// @Router /recipe/{id} [delete]
func (h *RecipeHandler) DeleteRecipeById(c *gin.Context) {
	recipeId := c.Param("id")
	zap.L().Info("Deleting recipe", zap.String("recipe_id", recipeId))
	count, err := h.store.DeleteOne(h.ctx, recipeId)
	if err != nil {
		zap.L().Error("Failed to delete recipe", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete recipe"})
		return
	}
	if count == 0 {
		zap.L().Warn("Recipe not found to delete", zap.String("recipe_id", recipeId))
		c.JSON(http.StatusNotFound, gin.H{"error": "Recipe not found"})
		return
	}
	//Invalidate cache
	h.cache.Delete(h.ctx, "recipe:"+recipeId, "recipes")
	//Delete from search index
	if err := h.search.Delete(h.ctx, recipeId); err != nil {
		zap.L().Error("Failed to delete recipe from search store", zap.Error(err))
	}
	c.JSON(http.StatusOK, gin.H{"message": "Recipe deleted successfully"})
}


func (h *RecipeHandler) SearchRecipeInElasticStore(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	zap.L().Info("Searching recipes", zap.String("q", q))
	if q == "" {
		zap.L().Warn("Search query is required")
		c.JSON(http.StatusBadRequest, gin.H{"error": "Search query is required"})
		return
	}
	results, err := h.search.Search(h.ctx, q)
	if err != nil {
		zap.L().Error("Failed to search recipes", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to search recipes"})
		return
	}
	zap.L().Info("Found recipes", zap.Int("count", len(results)))
	c.JSON(http.StatusOK, results)
}
