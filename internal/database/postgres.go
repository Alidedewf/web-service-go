// Package database отвечает за подключение к PostgreSQL и создание схемы.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"library-management-api/migrations"
)

// Open создаёт пул соединений с PostgreSQL.
func Open(databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

// WaitForConnection повторяет попытки подключения, пока не истечёт timeout.
func WaitForConnection(ctx context.Context, db *sql.DB, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		pingCtx, pingCancel := context.WithTimeout(ctx, 2*time.Second)
		err := db.PingContext(pingCtx)
		pingCancel()
		if err == nil {
			return nil
		}
		log.Printf("PostgreSQL недоступен, повтор через секунду: %v", err)

		select {
		case <-ctx.Done():
			return errors.New("не удалось подключиться к PostgreSQL: истекло время ожидания")
		case <-time.After(time.Second):
		}
	}
}

// Migrate создаёт таблицы, если их ещё нет.
func Migrate(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if _, err := db.ExecContext(ctx, migrations.InitSQL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
