package main

import (
	"context"
	"log"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"hackathon/backend/config"
	"hackathon/backend/database"
	"hackathon/backend/routers"
	"hackathon/backend/seed"
)

func main() {
	db := database.Connect(config.GetDatabaseURL())
	defer db.Close()

	// Пока в разработке, сносим таблицы при старте (RESET_DB=true в .env)
	// Перед демо поставить false, чтобы данные не пропадали при перезапуске
	if config.IsResetDB() {
		err := database.DropTables(db)
		if err != nil {
			log.Fatal("Не удалось удалить таблицы!\n", err)
		}
	}

	err := database.CreateTables(db)
	if err != nil {
		log.Fatal("Не удалось создать таблицы!\n", err)
	}

	_ = seed.SetupSeeds(db)

	rdb := database.NewRedisClient(config.GetRedisConfig())

	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("Не удалось подключиться к Redis: %v", err)
	}

	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:5173", "http://localhost:8081"},
		AllowMethods:     []string{"GET", "POST", "OPTIONS", "DELETE", "PATCH"},
		AllowHeaders:     []string{"Content-Type"},
		AllowCredentials: true,
	}))

	routers.SetupRoutes(r, db, rdb)

	err = r.Run()
	if err != nil {
		log.Fatal(err)
	}
}
