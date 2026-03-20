package main

import (
	"context"
	"crypto/tls"
	"framework-api/handlers"
	"os"
	"strings"

	_ "framework-api/docs"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Recipe struct {
	ID           bson.ObjectID `json:"id" bson:"_id"`
	Name         string        `json:"name" bson:"name"`
	Tags         []string      `json:"tags" bson:"tags"`
	Ingredients  []string      `json:"ingredients" bson:"ingredients"`
	Instructions []string      `json:"instructions" bson:"instructions"`
	PublishedAt  time.Time     `json:"publishedAt" bson:"publishedAt"`
}

// mongodb connection
var ctx context.Context
var err error
var client *mongo.Client
var collection *mongo.Collection
var redisClient *redis.Client

// From RecipeHandler
var recipeHandler *handlers.RecipeHandler

func init() {
	log.Println("Initializing the init() function...")
	ctx = context.Background()
	//MONGODB_HOST := "mongodb://localhost:27017"
	mongoDBUri := os.Getenv("MONGODB_URI")
	if mongoDBUri == "" {
		log.Fatal("MONGODB_URI is not set")
		os.Exit(1)
	}
	//client, err = mongo.Connect(options.Client().ApplyURI("mongodb://localhost:27017"))
	client, err = mongo.Connect(options.Client().ApplyURI(mongoDBUri))
	if err != nil {
		log.Fatal("Failed to connect to mongodb", err)
	}
	if err = client.Ping(ctx, nil); err != nil {
		log.Fatal("Failed to ping mongodb", err)
	}
	log.Print("Connected to mongodb client")
	collection = client.Database("recipeDB").Collection("recipes")
	log.Print("Connected to mongodb collection")

	//Setup Redis
	//redisAddr := os.Getenv("REDIS_ADDR")
	//redisPass := os.Getenv("REDIS_PASS")
	//Heroku
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatal("Failed to parse redis url", err)
	}
	if strings.HasPrefix(redisURL, "rediss://") {
		opt.TLSConfig = &tls.Config{
			InsecureSkipVerify: true,
		}
	}
	redisClient = redis.NewClient(opt)
	//redisClient = redis.NewClient(&redis.Options{
	//	Addr:     redisAddr,
	//	Password: redisPass, // no password set
	//	DB:       0,         // use default DB
	//})
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatal("Failed to connect to redis", err)
	}
	//status := redisClient.Ping
	//log.Printf("Redis Status: %v", status)
	log.Print("Connected to redis client")
	recipeHandler = handlers.NewRecipesHandler(ctx, collection, redisClient)
}

// Swagger Documentation
// @title Recipe API
// @version 1.0
// @description This is a sample recipe management API.
// @termsOfService http://swagger.io/terms/

// @contact.name API Support
// @contact.url http://www.swagger.io/support
// @contact.email support@swagger.io

// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html

// @host localhost:8088
// @BasePath /

func main() {
	log.Println("Initializing server...")
	engine := gin.Default()

	//Check Server API status
	engine.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, "Welcome to Recipe APIs")
	})
	engine.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, "pong")
	})

	//RECIPE APIs
	engine.GET("/recipes", recipeHandler.GetRecipes)
	engine.GET("/recipe/:id", recipeHandler.GetRecipeById)
	engine.POST("/recipe", recipeHandler.InsertRecipe)
	engine.PATCH("/recipe/:id", recipeHandler.UpdateRecipeById)
	engine.DELETE("/recipe/:id", recipeHandler.DeleteRecipeById)

	//Swagger Route
	engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	//start the server
	if err := engine.Run(":8088"); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

}
