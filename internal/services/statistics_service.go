package services

import (
	"math"
	"sort"
	"time"

	"library-management-api/internal/storage"
)

// TopBook — книга из рейтинга самых выдаваемых.
type TopBook struct {
	BookID    int    `json:"bookId"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	LoanCount int    `json:"loanCount"`
}

// Statistics — сводка по библиотеке, вычисляемая из текущих данных.
type Statistics struct {
	TotalBooks          int       `json:"totalBooks"`
	TotalCopies         int       `json:"totalCopies"`
	AvailableCopies     int       `json:"availableCopies"`
	AvailabilityPercent float64   `json:"availabilityPercent"`
	TotalReaders        int       `json:"totalReaders"`
	ActiveLoans         int       `json:"activeLoans"`
	OverdueLoans        int       `json:"overdueLoans"`
	TopBooks            []TopBook `json:"topBooks"`

	Year int `json:"year"`
	// LoansByMonth — выдачи за текущий год: индекс 0 — январь, 11 — декабрь.
	LoansByMonth [12]int `json:"loansByMonth"`
}

const topBooksLimit = 3

// StatisticsService вычисляет статистику.
type StatisticsService struct {
	store *storage.Memory
	now   func() time.Time
}

// NewStatisticsService создаёт сервис статистики.
func NewStatisticsService(store *storage.Memory) *StatisticsService {
	return &StatisticsService{store: store, now: time.Now}
}

// Get собирает статистику за один проход по данным.
func (s *StatisticsService) Get() Statistics {
	s.store.RLock()
	defer s.store.RUnlock()

	now := s.now()
	stats := Statistics{Year: now.Year()}

	books := s.store.AllBooks()
	stats.TotalBooks = len(books)
	for _, b := range books {
		stats.TotalCopies += b.TotalCopies
		stats.AvailableCopies += b.AvailableCopies
	}
	stats.AvailabilityPercent = percent(stats.AvailableCopies, stats.TotalCopies)

	stats.TotalReaders = len(s.store.AllReaders())

	loanCounts := make(map[int]int)
	for _, loan := range s.store.AllLoans() {
		loanCounts[loan.BookID]++

		if !loan.IsReturned {
			stats.ActiveLoans++
		}
		if isOverdue(loan, now) {
			stats.OverdueLoans++
		}
		if loan.BorrowedAt.Year() == now.Year() {
			stats.LoansByMonth[loan.BorrowedAt.Month()-1]++
		}
	}

	stats.TopBooks = topBooks(s.store, loanCounts, topBooksLimit)
	return stats
}

// topBooks строит рейтинг книг по числу выдач (при равенстве — по ID).
func topBooks(store *storage.Memory, counts map[int]int, limit int) []TopBook {
	result := []TopBook{}
	for bookID, count := range counts {
		book, err := store.GetBook(bookID)
		if err != nil {
			continue
		}
		result = append(result, TopBook{
			BookID:    book.ID,
			Title:     book.Title,
			Author:    book.Author,
			LoanCount: count,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].LoanCount != result[j].LoanCount {
			return result[i].LoanCount > result[j].LoanCount
		}
		return result[i].BookID < result[j].BookID
	})

	if len(result) > limit {
		result = result[:limit]
	}
	return result
}

// percent возвращает долю part от total в процентах с точностью до сотых.
func percent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	p := float64(part) / float64(total) * 100
	return math.Round(p*100) / 100
}
