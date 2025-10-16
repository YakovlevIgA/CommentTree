package api

import (
	"github.com/wb-go/wbf/ginext"
	"thirdOne/cmd/middleware"
	"thirdOne/internal/service"
)

type Routers struct {
	Service service.Service
}

func NewRouters(r *Routers) *ginext.Engine {
	app := ginext.New()

	app.Use(middleware.LoggingMiddleware())

	apiGroup := app.Group("/v1")

	apiGroup.POST("/comments", r.Service.CreateComment)
	apiGroup.GET("/comments/:id", r.Service.GetComments)
	apiGroup.DELETE("/comments/:id", r.Service.DeleteComments)
	apiGroup.GET("/comments/search", r.Service.SearchComments)

	return app
}
