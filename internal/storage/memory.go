package storage

import (
	"errors"
	"sort"
	"sync"

	"library-management-api/internal/models"
)

var ErrNotFound = errors.New("not found")

type Memory struct {
	sync.RWMutex
	books   map[int]models.Book
	readers map[int]models.Reader
	loans   map[int]models.Loan

	nextBookID   int
	nextReaderID int
	nextLoanID   int
}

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
func (m *Memory) AllBooks() []models.Book {
	result := make([]models.Book, 0, len(m.books))
	for _, b := range m.books {
		result = append(result, b)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
func (m *Memory) GetBook(id int) (*models.Book, error) {
	b, ok := m.books[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &b, nil
}
func (m *Memory) AddBook(b *models.Book) {
	b.ID = m.nextBookID
	m.nextBookID++
	m.books[b.ID] = *b
}
func (m *Memory) SaveBook(b *models.Book) error {
	if _, ok := m.books[b.ID]; !ok {
		return ErrNotFound
	}
	m.books[b.ID] = *b
	return nil
}
func (m *Memory) DeleteBook(id int) error {
	if _, ok := m.books[id]; !ok {
		return ErrNotFound
	}
	delete(m.books, id)
	return nil
}

func (m *Memory) AllReaders() []models.Reader {
	result := make([]models.Reader, 0, len(m.readers))
	for _, r := range m.readers {
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
func (m *Memory) GetReader(id int) (*models.Reader, error) {
	r, ok := m.readers[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &r, nil
}
func (m *Memory) AddReader(r *models.Reader) {
	r.ID = m.nextReaderID
	m.nextReaderID++
	m.readers[r.ID] = *r
}
func (m *Memory) SaveReader(r *models.Reader) error {
	if _, ok := m.readers[r.ID]; !ok {
		return ErrNotFound
	}
	m.readers[r.ID] = *r
	return nil
}
func (m *Memory) DeleteReader(id int) error {
	if _, ok := m.readers[id]; !ok {
		return ErrNotFound
	}
	delete(m.readers, id)
	return nil
}
func (m *Memory) AllLoans() []models.Loan {
	result := make([]models.Loan, 0, len(m.loans))
	for _, l := range m.loans {
		result = append(result, l)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
func (m *Memory) GetLoan(id int) (*models.Loan, error) {
	l, ok := m.loans[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &l, nil
}
func (m *Memory) AddLoan(l *models.Loan) {
	l.ID = m.nextLoanID
	m.nextLoanID++
	m.loans[l.ID] = *l
}
func (m *Memory) SaveLoan(l *models.Loan) error {
	if _, ok := m.loans[l.ID]; !ok {
		return ErrNotFound
	}
	m.loans[l.ID] = *l
	return nil
}
