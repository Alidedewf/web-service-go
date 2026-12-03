// Package storage хранит данные приложения в оперативной памяти.
package storage

import (
	"errors"
	"sort"
	"sync"

	"library-management-api/internal/models"
)

// ErrNotFound возвращается, если объекта с таким ID нет.
var ErrNotFound = errors.New("not found")

// Memory — хранилище в памяти на основе map.
//
// Методы Memory не берут блокировку сами: её берёт сервис на всю
// бизнес-операцию, чтобы проверка и изменение данных были атомарными.
type Memory struct {
	sync.RWMutex
	books   map[int]models.Book
	readers map[int]models.Reader
	loans   map[int]models.Loan

	nextBookID   int
	nextReaderID int
	nextLoanID   int
}

// NewMemory создаёт пустое хранилище.
func NewMemory() *Memory {
	return &Memory{
		books:        make(map[int]models.Book),
		readers:      make(map[int]models.Reader),
		loans:        make(map[int]models.Loan),
		nextBookID:   1,
		nextReaderID: 1,
		nextLoanID:   1,
	}
}

// AllBooks возвращает все книги, отсортированные по ID (порядок обхода map случаен).
func (m *Memory) AllBooks() []models.Book {
	result := make([]models.Book, 0, len(m.books))
	for _, b := range m.books {
		result = append(result, b)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// GetBook возвращает копию книги; изменения сохраняются через SaveBook.
func (m *Memory) GetBook(id int) (*models.Book, error) {
	b, ok := m.books[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &b, nil
}

// AddBook присваивает книге новый ID и сохраняет её.
func (m *Memory) AddBook(b *models.Book) {
	b.ID = m.nextBookID
	m.nextBookID++
	m.books[b.ID] = *b
}

// SaveBook перезаписывает существующую книгу.
func (m *Memory) SaveBook(b *models.Book) error {
	if _, ok := m.books[b.ID]; !ok {
		return ErrNotFound
	}
	m.books[b.ID] = *b
	return nil
}

// DeleteBook удаляет книгу по ID.
func (m *Memory) DeleteBook(id int) error {
	if _, ok := m.books[id]; !ok {
		return ErrNotFound
	}
	delete(m.books, id)
	return nil
}

// AllReaders возвращает всех читателей, отсортированных по ID.
func (m *Memory) AllReaders() []models.Reader {
	result := make([]models.Reader, 0, len(m.readers))
	for _, r := range m.readers {
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// GetReader возвращает копию читателя.
func (m *Memory) GetReader(id int) (*models.Reader, error) {
	r, ok := m.readers[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &r, nil
}

// AddReader присваивает читателю новый ID и сохраняет его.
func (m *Memory) AddReader(r *models.Reader) {
	r.ID = m.nextReaderID
	m.nextReaderID++
	m.readers[r.ID] = *r
}

// SaveReader перезаписывает существующего читателя.
func (m *Memory) SaveReader(r *models.Reader) error {
	if _, ok := m.readers[r.ID]; !ok {
		return ErrNotFound
	}
	m.readers[r.ID] = *r
	return nil
}

// DeleteReader удаляет читателя по ID.
func (m *Memory) DeleteReader(id int) error {
	if _, ok := m.readers[id]; !ok {
		return ErrNotFound
	}
	delete(m.readers, id)
	return nil
}

// AllLoans возвращает все выдачи, отсортированные по ID.
func (m *Memory) AllLoans() []models.Loan {
	result := make([]models.Loan, 0, len(m.loans))
	for _, l := range m.loans {
		result = append(result, l)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// GetLoan возвращает копию выдачи.
func (m *Memory) GetLoan(id int) (*models.Loan, error) {
	l, ok := m.loans[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &l, nil
}

// AddLoan присваивает выдаче новый ID и сохраняет её.
func (m *Memory) AddLoan(l *models.Loan) {
	l.ID = m.nextLoanID
	m.nextLoanID++
	m.loans[l.ID] = *l
}

// SaveLoan перезаписывает существующую выдачу.
func (m *Memory) SaveLoan(l *models.Loan) error {
	if _, ok := m.loans[l.ID]; !ok {
		return ErrNotFound
	}
	m.loans[l.ID] = *l
	return nil
}
