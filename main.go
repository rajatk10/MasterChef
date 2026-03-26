package main

import (
	"context"
	"crypto/tls"
	"framework-api/utils"
	//"crypto/tls"
	"framework-api/handlers"
	"os"

	_ "framework-api/docs"
	"net/http"
	"time"

	"github.com/elastic/go-elasticsearch/v9"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/zap"
)

//type Recipe struct {
//	ID           bson.ObjectID `json:"id" bson:"_id"`
//	Name         string        `json:"name" bson:"name"`
//	Tags         []string      `json:"tags" bson:"tags"`
//	Ingredients  []string      `json:"ingredients" bson:"ingredients"`
//	Instructions []string      `json:"instructions" bson:"instructions"`
//	PublishedAt  time.Time     `json:"publishedAt" bson:"publishedAt"`
//}

// mongodb connection
var ctx context.Context
var err error
var client *mongo.Client
var collectionRecipes *mongo.Collection
var redisClient *redis.Client

// From Home
var homeHandler *handlers.HomeHandler

// From RecipeHandler
var recipeHandler *handlers.RecipeHandler

// From AuthHandler
var authHandler *handlers.AuthHandler

// From JWT Auth
var jAuthHandler *handlers.JAuthHandler

// For AWS Service
var region string
var userPoolID string

// var clientID string
// var issuer string
// var jwks *keyfunc.JWKS
var logger *zap.Logger
var loggerCleanup func()

func init() {
	logger, loggerCleanup, err = utils.InitLogger()
	if err != nil {
		panic(err)
	}
	zap.ReplaceGlobals(logger)
	logger.Info("Initializing the init() function...")
	ctx = context.Background()

	//Init only home page
	logger.Info("Initializing home page handler")
	homeHandler = handlers.NewHomeHandler(ctx)

	//MONGODB_HOST := "mongodb://localhost:27017"
	mongoDBUri := os.Getenv("MONGODB_URI")
	if mongoDBUri == "" {
		logger.Fatal("MONGODB_URI is not set")
	}
	//client, err = mongo.Connect(options.Client().ApplyURI("mongodb://localhost:27017"))
	client, err = mongo.Connect(options.Client().ApplyURI(mongoDBUri))
	if err != nil {
		logger.Fatal("Failed to connect to mongodb", zap.Error(err))
	}
	if err = client.Ping(ctx, nil); err != nil {
		logger.Fatal("Failed to ping mongodb", zap.Error(err))
	}
	logger.Info("Connected to mongodb client")
	collectionRecipes = client.Database("recipeDB").Collection("recipes")
	logger.Info("Connected to mongodb collection recipes")

	//Setup Redis
	redisAddr := os.Getenv("REDIS_ADDR")
	redisPass := os.Getenv("REDIS_PASS")
	var redisTlsConfig *tls.Config
	if redisPass != "" {
		redisTlsConfig = &tls.Config{
			InsecureSkipVerify: true,
		}
	}

	redisClient = redis.NewClient(&redis.Options{
		Addr:      redisAddr,
		Password:  redisPass, // no password set
		DB:        0,         // use default DB
		TLSConfig: redisTlsConfig,
	})
	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Fatal("Failed to connect to redis", zap.Error(err))
	}
	//status := redisClient.Ping
	//log.Printf("Redis Status: %v", status)
	logger.Info("Connected to redis client")
	//Setup Elasticsearch
	elasticSearchUri := os.Getenv("ELASTICSEARCH_URI")
	elasticSearchCfg := elasticsearch.Config{
		Addresses: []string{
			elasticSearchUri,
		},
	}
	elasticsearchClient, err := elasticsearch.NewClient(elasticSearchCfg)
	if err != nil {
		logger.Fatal("Failed to connect to elasticsearch", zap.Error(err))
	} else {
		logger.Info("Connected to elasticsearch")
	}

	//Setup AWS
	//region = os.Getenv("AWS_REGION")
	//userPoolID = os.Getenv("AWS_USER_POOL_ID")
	//clientID = os.Getenv("AWS_CLIENT_ID")
	//issuer = os.Getenv("AWS_ISSUER")
	//jwks, err = handlers.InitCognitoJWKS(region, userPoolID)
	//if err != nil {
	//	logger.Fatal("Failed to initialize AWS Cognito JWKS", zap.Error(err))
	//}
	recipeHandler = handlers.NewRecipesHandler(
		ctx,
		handlers.NewMongoRecipeStore(collectionRecipes),
		handlers.NewRedisCache(redisClient),
		handlers.NewElasticSearchStore(elasticsearchClient),
	)
	//logger.Info("Initialize Authentication Handler")
	//authHandler = handlers.NewAuthHandler()
	logger.Debug("Initialize JWT Authentication Handlder")
	collectionUsers := client.Database("recipeDB").Collection("users")
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		logger.Fatal("JWT_SECRET is not set")
	}
	jAuthHandler = handlers.JNewAuthHandler(ctx, collectionUsers)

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
	if loggerCleanup != nil {
		defer loggerCleanup()
	}
	logger.Info("Initializing server-main now...")
	engine := gin.Default()
	engine.LoadHTMLGlob("static/*.html")
	engine.Static("/static", "static")
	engine.GET("/favicon.ico", homeHandler.HomePageIconHandler)
	//Setting up CORS
	engine.Use(cors.New(cors.Config{
		AllowOrigins: []string{
			"http://localhost:3000",
			"https://recipes-react-web-f7e2c8f8d269.herokuapp.com",
		},
		AllowMethods:     []string{"GET", "OPTIONS", "HEAD"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           24 * time.Hour,
	}))
	//Check Server API status
	engine.GET("/", homeHandler.HomePageHandler)
	engine.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, "pong")
	})

	//RECIPE APIs
	engine.GET("/recipes", recipeHandler.GetRecipes)
	engine.GET("/recipe/:id", recipeHandler.GetRecipeById)
	engine.GET("/recipes/search", recipeHandler.SearchRecipeInElasticStore)

	//AUTH Middleware (Protects the routes below)
	//engine.Use(authHandler.AuthMiddleware(jwks, issuer, clientID))

	//JAUTH Middleware
	engine.POST("/signin", jAuthHandler.SignInHandler)
	engine.POST("/signup", jAuthHandler.SignUpHandler)
	engine.POST("/signout", jAuthHandler.SignOutHandler)

	protected := engine.Group("/", jAuthHandler.JAuthMiddleware())
	protected.POST("/recipe", recipeHandler.InsertRecipe)
	protected.PATCH("/recipe/:id", recipeHandler.UpdateRecipeById)
	protected.DELETE("/recipe/:id", recipeHandler.DeleteRecipeById)
	//Setting up CORS

	//engine.Use(jAuthHandler.JAuthMiddleware()) - this mutates all routes, therefore need to group protected URLs and apply middleware on them selectively

	//start the server
	port := os.Getenv("PORT")
	if err := engine.Run(":" + port); err != nil {
		logger.Fatal("Failed to start server", zap.Error(err))
	}

	//engine.RunTLS(":443", "certs/localhost.crt", "certs/localhost.key")

}
