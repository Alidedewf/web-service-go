package models

import "time"

// Роли пользователей API.
const (
	RoleUser  = "USER"
	RoleAdmin = "ADMIN"
)

// User — пользователь API. PasswordHash никогда не попадает в JSON.
type User struct {
	ID           int       `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"createdAt"`
}
