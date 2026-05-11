package models

import "time"

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

func IsValidRole(s string) bool {
	return s == RoleAdmin || s == RoleUser
}

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}
