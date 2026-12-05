package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"hackathon/backend/routers"
)

func main() {
	// Local backend runs from backend/, while Compose injects env vars directly.
	_ = godotenv.Load("../.env", ".env")
	r := gin.Default()
	routers.SetupRoutes(r)
	if err := r.Run(); err != nil {
		log.Fatal(err)
	}
}
