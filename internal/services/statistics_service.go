package services

import (
	"context"
	"database/sql"
	"math"
	"time"

	"library-management-api/internal/repository"
)

// topBooksLimit — сколько книг показывать в рейтинге.
const topBooksLimit = 3

// TopBook — книга из рейтинга самых выдаваемых.
type TopBook struct {
	BookID    int    `json:"bookId"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	LoanCount int    `json:"loanCount"`
}

// Statistics — сводка по библиотеке, вычисляемая из данных PostgreSQL.
type Statistics struct {
	TotalBooks          int       `json:"totalBooks"`
	TotalCopies         int       `json:"totalCopies"`
	AvailableCopies     int       `json:"availableCopies"`
	AvailabilityPercent float64   `json:"availabilityPercent"`
	TotalReaders        int       `json:"totalReaders"`
	ActiveLoans         int       `json:"activeLoans"`
	OverdueLoans        int       `json:"overdueLoans"`
	TopBooks            []TopBook `json:"topBooks"`
	Year                int       `json:"year"`
	// LoansByMonth — выдачи за текущий год: индекс 0 — январь, 11 — декабрь.
	LoansByMonth [12]int `json:"loansByMonth"`
}

// StatisticsService вычисляет статистику.
type StatisticsService struct {
	store *repository.Store
	now   func() time.Time
}

// NewStatisticsService создаёт сервис статистики.
func NewStatisticsService(store *repository.Store) *StatisticsService {
	return &StatisticsService{store: store, now: time.Now}
}

// readOnlySnapshot — согласованный снимок данных для статистики.
var readOnlySnapshot = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}

// Get собирает статистику несколькими агрегирующими SQL-запросами.
func (s *StatisticsService) Get(ctx context.Context) (Statistics, error) {
	now := s.now()
	stats := Statistics{Year: now.Year()}

	err := s.store.WithTx(ctx, readOnlySnapshot, func(tx *repository.Store) error {
		books, err := tx.Stats.BookTotals(ctx)
		if err != nil {
			return err
		}
		stats.TotalBooks = books.Titles
		stats.TotalCopies = books.TotalCopies
		stats.AvailableCopies = books.AvailableCopies
		stats.AvailabilityPercent = percent(books.AvailableCopies, books.TotalCopies)

		if stats.TotalReaders, err = tx.Stats.ReaderCount(ctx); err != nil {
			return err
		}

		loans, err := tx.Stats.LoanTotals(ctx, now)
		if err != nil {
			return err
		}
		stats.ActiveLoans = loans.Active
		stats.OverdueLoans = loans.Overdue

		top, err := tx.Stats.TopBooks(ctx, topBooksLimit)
		if err != nil {
			return err
		}
		stats.TopBooks = make([]TopBook, 0, len(top))
		for _, row := range top {
			stats.TopBooks = append(stats.TopBooks, TopBook(row))
		}

		stats.LoansByMonth, err = tx.Stats.LoansByMonth(ctx, now.Year(), now.Location())
		return err
	})
	return stats, err
}

// percent возвращает долю part от total в процентах с точностью до сотых.
func percent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	p := float64(part) / float64(total) * 100
	return math.Round(p*100) / 100
}
