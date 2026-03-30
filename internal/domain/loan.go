package domain

import (
	"errors"
	"time"
)

// Loan constants
const (
	AnnualInterestRate   = 0.10 // 10% per annum
	DelinquencyThreshold = 2    // consecutive missed payments
)

// LoanStatus represents the status of a loan
type LoanStatus string

const (
	LoanStatusActive LoanStatus = "ACTIVE"
	LoanStatusClosed LoanStatus = "CLOSED"
)

// Loan represents a loan entity
type Loan struct {
	ID            string     `json:"id"`
	UserID        string     `json:"user_id"`
	Principal     float64    `json:"principal"`
	InterestRate  float64    `json:"interest_rate"`
	TotalAmount   float64    `json:"total_amount"`
	WeeklyPayment float64    `json:"weekly_payment"`
	TotalWeeks    int        `json:"total_weeks"`
	Status        LoanStatus `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// BillingSchedule represents a single weekly billing entry
type BillingSchedule struct {
	ID         string     `json:"id"`
	LoanID     string     `json:"loan_id"`
	WeekNumber int        `json:"week_number"`
	DueDate    time.Time  `json:"due_date"`
	AmountDue  float64    `json:"amount_due"`
	AmountPaid float64    `json:"amount_paid"`
	IsPaid     bool       `json:"is_paid"`
	PaidAt     *time.Time `json:"paid_at,omitempty"`
}

// Payment represents a payment made on a loan
type Payment struct {
	ID         string    `json:"id"`
	LoanID     string    `json:"loan_id"`
	ScheduleID string    `json:"schedule_id"`
	Amount     float64   `json:"amount"`
	PaidAt     time.Time `json:"paid_at"`
}

// LoanSummary contains the full status of a loan
type LoanSummary struct {
	Loan         *Loan             `json:"loan"`
	Schedule     []BillingSchedule `json:"schedule"`
	Outstanding  float64           `json:"outstanding"`
	IsDelinquent bool              `json:"is_delinquent"`
	PaidWeeks    int               `json:"paid_weeks"`
	PendingWeeks int               `json:"pending_weeks"`
}

// Errors
var (
	ErrLoanNotFound       = errors.New("loan not found")
	ErrLoanAlreadyClosed  = errors.New("loan is already closed")
	ErrInvalidPayment     = errors.New("invalid payment amount")
	ErrNoSchedulePending  = errors.New("no pending schedule found")
	ErrWrongPaymentAmount = errors.New("payment must match exact weekly amount")
	ErrInvalidPrincipal   = errors.New("principal must be greater than zero")
	ErrInvalidDuration    = errors.New("duration must be at least 1 week")
)
