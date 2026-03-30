package domain

import (
	"errors"
	"time"
)

// User represents a borrower
type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	IsDelinquent bool      `json:"is_delinquent"`
	CreatedAt    time.Time `json:"created_at"`
}

// Errors
var (
	ErrUserNotFound = errors.New("user not found")
)
