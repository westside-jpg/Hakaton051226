package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"hackathon/backend/routers"
)

func main() {
	r := gin.Default()
	routers.SetupRoutes(r)
	if err := r.Run(); err != nil {
		log.Fatal(err)
	}
}
