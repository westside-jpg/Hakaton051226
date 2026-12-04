package seed

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Наполняет базу при первом запуске. Если данные уже есть, то ничего не делает
func SetupSeeds(db *pgxpool.Pool) error {
	var count int
	err := db.QueryRow(
		context.Background(),
		`SELECT COUNT(*) FROM items`,
	).Scan(&count)

	if err != nil {
		log.Fatal("Ошибка проверки состояния БД перед сидированием", err)
	}

	if count > 0 {
		log.Println("seed: данные уже есть, пропуск сидирования")
		return nil
	}

	err = SeedItems(db)
	if err != nil {
		log.Fatal("Ошибка добавления записей в БД (seed/items.go)", err)
	}

	return nil
}
