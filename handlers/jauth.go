package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"framework-api/models"
	"strings"

	//"github.com/MicahParks/keyfunc/v2"
	"github.com/dgrijalva/jwt-go"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/zap"
	"net/http"
	"os"
	"time"
)

type JAuthHandler struct {
	ctx        context.Context
	collection *mongo.Collection
	//jwks       *keyfunc.JWKS
	//issuer     string
	//clientID   string
}
type JClaims struct {
	Username string `json:"username"`
	jwt.StandardClaims
}

type JWTOutput struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	Expires      time.Time `json:"expires"`
}

func JNewAuthHandler(ctx context.Context, collection *mongo.Collection) *JAuthHandler {
	return &JAuthHandler{
		ctx:        ctx,
		collection: collection,
	}
}

func (h *JAuthHandler) SignInHandler(c *gin.Context) {
	zap.L().Info("Signing in")
	var userCred models.UserCreds
	if err := c.ShouldBindJSON(&userCred); err != nil {
		zap.L().Error("Failed to bind JSON", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	zap.L().Info("Processing User credentials  for : ", zap.String("username", userCred.Username))

	//Check user
	hasher := sha256.New()
	hasher.Write([]byte(userCred.Password))
	hashedPassword := hex.EncodeToString(hasher.Sum(nil))
	zap.L().Info("Hashing password : ", zap.String("password", userCred.Password), zap.String("hash", hashedPassword))

	//Query DB for user
	curr := h.collection.FindOne(h.ctx, bson.M{"username": userCred.Username, "password": hashedPassword})
	if curr.Err() != nil {
		zap.L().Error("Failed to find user ", zap.Error(curr.Err()))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	zap.L().Info("User found")
	expirationTime := time.Now().Add(time.Hour * 12)
	claims := &JClaims{
		Username: userCred.Username,
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: expirationTime.Unix(),
		},
	}
	zap.L().Info("Generating JWT")
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		zap.L().Error("Failed to sign JWT", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	output := &JWTOutput{
		AccessToken: tokenString,
		Expires:     expirationTime,
	}
	c.JSON(http.StatusOK, output)
}

func (h *JAuthHandler) SignOutHandler(c *gin.Context) {
	zap.L().Info("Signing out")
	c.JSON(http.StatusOK, gin.H{"message": "Successfully signed out"})
}

func (h *JAuthHandler) SignUpHandler(c *gin.Context) {
	zap.L().Info("Signing up")
	var user models.UserProfile
	if err := c.ShouldBindJSON(&user); err != nil {
		zap.L().Error("Failed to bind JSON", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user.ID = bson.NewObjectID()
	curr := h.collection.FindOne(h.ctx, bson.M{"username": user.UserName})
	if curr.Err() == nil {
		zap.L().Error("User already exists", zap.String("username", user.UserName))
		c.JSON(http.StatusConflict, gin.H{"error": "User already exists"})
		return
	}
	hasher := sha256.New()
	hasher.Write([]byte(user.Password))
	hashedPassword := hex.EncodeToString(hasher.Sum(nil))
	user.Password = hashedPassword
	user.ID = bson.NewObjectID()

	//dbUserData := bson.M{
	//	"username": user.UserName,
	//	"password": hashedPassword,
	//	"email":    user.Email,
	//	"age":      user.Age,
	//	"gender":   user.Gender,
	//}
	_, err := h.collection.InsertOne(h.ctx, user)
	if err != nil {
		zap.L().Error("Failed to insert user ", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
	zap.L().Info("User inserted successfully")
	c.JSON(http.StatusOK, gin.H{"message": "User inserted successfully"})

}

func (h *JAuthHandler) JAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		zap.L().Info("Authenticating JWT")
		tokenValue := c.Request.Header.Get("Authorization")
		if strings.HasPrefix(tokenValue, "Bearer ") {
			tokenValue = tokenValue[7:]
		}
		zap.L().Debug("Token value", zap.String("token", tokenValue))
		claims := &JClaims{}
		tokenStr, err := jwt.ParseWithClaims(tokenValue, claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(os.Getenv("JWT_SECRET")), nil
		})
		if err != nil {
			zap.L().Error("Failed to parse JWT", zap.Error(err))
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		if !tokenStr.Valid {
			zap.L().Error("Invalid token")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			return
		}
		zap.L().Info("JWT authenticated successfully")
		c.Next()
	}
}
