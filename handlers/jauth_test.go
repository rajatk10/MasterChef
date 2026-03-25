//go:build !integration

package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/dgrijalva/jwt-go"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func makeTestToken(secret string, expiry time.Time) string {
	claims := &JClaims{
		Username: "testuser",
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: expiry.Unix(),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, _ := token.SignedString([]byte(secret))
	return signed
}

func setupMiddlewareRouter(h *JAuthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engineTest := gin.New()
	engineTest.Use(h.JAuthMiddleware())
	engineTest.GET("/testSecure", func(c *gin.Context) {
		c.String(http.StatusOK, "OK")
	})
	return engineTest

}

func TestJAuthMiddleware_MalformedToken(t *testing.T) {
	os.Setenv("JWT_SECRET", "secret")
	h := &JAuthHandler{}
	r := setupMiddlewareRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/testSecure", nil)
	req.Header.Set("Authorization", "Bearer invalidToken")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status code %d, got %d", http.StatusUnauthorized, w.Code)
	}
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestJAuthMiddleware_ExpiredToken(t *testing.T) {
	os.Setenv("JWT_SECRET", "secret")
	h := &JAuthHandler{}
	r := setupMiddlewareRouter(h)
	expiredToken := makeTestToken("secret", time.Now().Add(-time.Hour))
	req := httptest.NewRequest(http.MethodGet, "/testSecure", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", expiredToken))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status code %d, got %d", http.StatusUnauthorized, w.Code)

	}
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestJAuthMiddleware_ValidToken(t *testing.T) {
	os.Setenv("JWT_SECRET", "secret")
	h := &JAuthHandler{}
	r := setupMiddlewareRouter(h)
	validToken := makeTestToken(os.Getenv("JWT_SECRET"), time.Now().Add(time.Hour*12))
	req := httptest.NewRequest(http.MethodGet, "/testSecure", nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", validToken))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	//t.Log(w)                                       //Just prints pointer address
	//t.Log(req)                                     //Just prints pointer address
	//t.Logf("%+v", w.Code)                          //Prints the actual value
	//t.Logf("%+v", req.Header.Get("Authorization")) //Prints the actual value
	//t.Logf("%+v", req.Header.Get("Content-Type"))  //Prints the actual value
	//t.Logf("%+v", req.Header.Get("User-Agent")) //Prints the actual value
	t.Logf("%+v", req.Header.Get("Accept")) //Prints the actual value
	t.Logf("Response Body : %s", w.Body.String())
	t.Logf("Headers are %v", w.Header())
	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
	}
	require.Equal(t, http.StatusOK, w.Code)
}
