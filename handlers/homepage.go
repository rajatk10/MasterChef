package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type HomeHandler struct {
	ctx context.Context
}

func NewHomeHandler(ctx context.Context) *HomeHandler {
	return &HomeHandler{
		ctx: ctx,
	}
}
func (h *HomeHandler) HomePageIconHandler(c *gin.Context) {
	c.Header("Etag", "icon")
	c.Header("Cache-Control", "max-age=144000")
	if matchEtag := c.GetHeader("If-None-Match"); matchEtag != "" {
		if strings.Contains(matchEtag, "icon") {
			c.Status(http.StatusNotModified)
			return
		}
	}
	c.File("static/images/cooking.png")
}

func (h *HomeHandler) HomePageHandler(c *gin.Context) {
	c.Header("Etag", "homePage")
	c.Header("Cache-Control", "max-age=144000")
	if matchEtag := c.GetHeader("If-None-Match"); matchEtag != "" {
		if strings.Contains(matchEtag, "homePage") {
			//c.Status(http.StatusNotModified)
			c.Writer.WriteHeader(http.StatusNotModified)
			return
		}
	}
	c.HTML(http.StatusOK, "home.html", nil)
}
