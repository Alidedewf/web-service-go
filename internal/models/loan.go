package models

import "time"

// Loan — операция выдачи книги читателю.
type Loan struct {
	ID         int       `json:"id"`
	BookID     int       `json:"bookId"`
	ReaderID   int       `json:"readerId"`
	BorrowedAt time.Time `json:"borrowedAt"`
	DueDate    time.Time `json:"dueDate"`
	// ReturnedAt равен nil, пока книга не возвращена.
	ReturnedAt *time.Time `json:"returnedAt"`
	IsReturned bool       `json:"isReturned"`
}
