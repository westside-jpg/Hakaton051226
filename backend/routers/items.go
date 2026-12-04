package routers

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type NewItem struct {
	Title string `json:"title"`
}

type Item struct {
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// Роуты для примера, чтобы проверить путь фронт -> бэк -> база. Заменить на роуты своего кейса
func RegisterItemsRoutes(r *gin.Engine, db *pgxpool.Pool, rdb *redis.Client) {

	r.GET("/api/get-items", func(c *gin.Context) {
		rows, err := db.Query(
			context.Background(),
			`SELECT id, title, created_at
            FROM items
            ORDER BY id DESC`,
		)
		if err != nil {
			log.Printf("Ошибка получения записей из БД: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка загрузки записей"})
			return
		}
		defer rows.Close()

		items := []Item{}
		for rows.Next() {
			var it Item
			if err := rows.Scan(&it.ID, &it.Title, &it.CreatedAt); err != nil {
				log.Printf("Ошибка чтения записи: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка чтения записей"})
				return
			}
			items = append(items, it)
		}

		c.JSON(http.StatusOK, gin.H{"items": items})
	})

	r.POST("/api/add-item", func(c *gin.Context) {
		var req NewItem
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректный запрос"})
			return
		}

		title := strings.TrimSpace(req.Title)
		if title == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Название не может быть пустым"})
			return
		}

		var it Item
		err := db.QueryRow(
			context.Background(),
			`INSERT INTO items (title) VALUES ($1)
            RETURNING id, title, created_at`,
			title,
		).Scan(&it.ID, &it.Title, &it.CreatedAt)
		if err != nil {
			log.Printf("Ошибка добавления записи в БД: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка добавления записи"})
			return
		}

		c.JSON(http.StatusCreated, gin.H{"item": it})
	})
}
