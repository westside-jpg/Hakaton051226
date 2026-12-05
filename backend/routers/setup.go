package routers

import "github.com/gin-gonic/gin"

func SetupRoutes(r *gin.Engine) {
	RegisterDemandRoutes(r)
}
