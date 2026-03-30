package repository

import (
	"context"

	"billing-engine/internal/domain"
)

// LoanRepository defines all DB operations for loans
type LoanRepository interface {
	// User
	CreateUser(ctx context.Context, user *domain.User) error
	GetUserByID(ctx context.Context, userID string) (*domain.User, error)
	SetUserDelinquent(ctx context.Context, userID string) error

	// Loan CRUD
	CreateLoan(ctx context.Context, loan *domain.Loan) error
	GetLoanByID(ctx context.Context, loanID string) (*domain.Loan, error)
	GetLoansByUserID(ctx context.Context, userID string) ([]domain.Loan, error)
	UpdateLoanStatus(ctx context.Context, loanID string, status domain.LoanStatus) error

	// Schedule
	CreateSchedules(ctx context.Context, schedules []domain.BillingSchedule) error
	GetScheduleByLoanID(ctx context.Context, loanID string) ([]domain.BillingSchedule, error)
	GetUnpaidSchedules(ctx context.Context, loanID string) ([]domain.BillingSchedule, error)
	MarkSchedulePaid(ctx context.Context, scheduleID string, payment *domain.Payment) error

	// Payments
	CreatePayment(ctx context.Context, payment *domain.Payment) error
	GetPaymentsByLoanID(ctx context.Context, loanID string) ([]domain.Payment, error)
}
