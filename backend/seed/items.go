package seed

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type SeedItem struct {
	Title string
}

func SeedItems(db *pgxpool.Pool) error {
	items := []SeedItem{
		{Title: "Первая запись"},
		{Title: "Вторая запись"},
	}

	for _, it := range items {
		_, err := db.Exec(
			context.Background(),
			`INSERT INTO items (title) VALUES ($1)`,
			it.Title,
		)
		if err != nil {
			return err
		}
	}

	return nil
}
