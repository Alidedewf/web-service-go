package models

// BookFilter — параметры поиска книг; пустое поле или 0 означает «не фильтровать».
type BookFilter struct {
	Title  string
	Author string
	Genre  string
	Year   int
}
