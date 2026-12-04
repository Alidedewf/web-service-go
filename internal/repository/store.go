// Package repository реализует доступ к PostgreSQL.
package repository

import (
	"context"
	"database/sql"
	"time"
)

// queryTimeout — максимальное время выполнения одного запроса.
const queryTimeout = 5 * time.Second

// DBTX — общий интерфейс *sql.DB и *sql.Tx.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Store объединяет репозитории всех таблиц.
type Store struct {
	db *sql.DB

	Books   *BookRepository
	Readers *ReaderRepository
	Loans   *LoanRepository
	Users   *UserRepository
	Stats   *StatsRepository
}

// NewStore создаёт репозитории поверх пула соединений.
func NewStore(db *sql.DB) *Store {
	return newStore(db, db)
}

func newStore(db *sql.DB, q DBTX) *Store {
	return &Store{
		db:      db,
		Books:   &BookRepository{q: q},
		Readers: &ReaderRepository{q: q},
		Loans:   &LoanRepository{q: q},
		Users:   &UserRepository{q: q},
		Stats:   &StatsRepository{q: q},
	}
}

// Ping проверяет соединение с базой.
func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return translate(s.db.PingContext(ctx))
}

// WithTx выполняет fn в транзакции: COMMIT при успехе, ROLLBACK при ошибке.
func (s *Store) WithTx(ctx context.Context, opts *sql.TxOptions, fn func(tx *Store) error) error {
	tx, err := s.db.BeginTx(ctx, opts)
	if err != nil {
		return translate(err)
	}
	defer tx.Rollback() //nolint:errcheck

	if err := fn(newStore(s.db, tx)); err != nil {
		return err
	}
	return translate(tx.Commit())
}

func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, queryTimeout)
}

// rowScanner — общий интерфейс *sql.Row и *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}
