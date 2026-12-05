package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"hackathon/backend/demand"
)

// Store reads historical demand inputs from PostgreSQL.
type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, connectionString string) (*Store, error) {
	db, err := sql.Open("pgx", connectionString)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// HistoryBefore excludes the requested date and every later date to prevent leakage.
func (s *Store) HistoryBefore(ctx context.Context, target time.Time) ([]demand.Sale, []demand.Sale, error) {
	sales, err := readHistory(ctx, s.db, `
		SELECT sale_date, sku, qty
		FROM demand_sales
		WHERE sale_date < $1
		ORDER BY sale_date, sku`, target)
	if err != nil {
		return nil, nil, fmt.Errorf("read sales history: %w", err)
	}

	writeoffs, err := readHistory(ctx, s.db, `
		SELECT writeoff_date, sku, qty
		FROM demand_writeoffs
		WHERE writeoff_date < $1
		ORDER BY writeoff_date, sku`, target)
	if err != nil {
		return nil, nil, fmt.Errorf("read writeoff history: %w", err)
	}
	return sales, writeoffs, nil
}

func readHistory(ctx context.Context, db *sql.DB, query string, before time.Time) ([]demand.Sale, error) {
	rows, err := db.QueryContext(ctx, query, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	observations := make([]demand.Sale, 0)
	for rows.Next() {
		var observation demand.Sale
		if err := rows.Scan(&observation.Date, &observation.SKU, &observation.Qty); err != nil {
			return nil, err
		}
		observations = append(observations, observation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return observations, nil
}
