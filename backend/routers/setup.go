package routers

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Все роуты проекта. Новая группа роутов, значит новый файл и строчка тут
func SetupRoutes(r *gin.Engine, db *pgxpool.Pool, rdb *redis.Client) {
	RegisterItemsRoutes(r, db, rdb)
}
