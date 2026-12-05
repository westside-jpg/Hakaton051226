package main

import (
	"context"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"hackathon/backend/database"
	"hackathon/backend/routers"
)

func main() {
	// Local backend runs from backend/, while Compose injects env vars directly.
	_ = godotenv.Load("../.env", ".env")

	historyStore, err := database.Open(context.Background(), databaseURL())
	if err != nil {
		log.Fatal(err)
	}
	defer historyStore.Close()

	r := gin.Default()
	routers.SetupRoutes(r, historyStore)
	if err := r.Run(); err != nil {
		log.Fatal(err)
	}
}

func databaseURL() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}
	return "postgres://demand:demand@localhost:5433/demand?sslmode=disable"
}
