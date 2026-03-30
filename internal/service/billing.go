package service

import (
	"context"
	"math"
	"time"

	"billing-engine/internal/domain"
	"billing-engine/internal/repository"

	"github.com/google/uuid"
)

// BillingService defines the billing engine operations
type BillingService interface {
	// CreateUser creates a new user
	CreateUser(ctx context.Context, name, email string) (*domain.User, error)

	// CreateLoan creates a new loan and its full billing schedule
	CreateLoan(ctx context.Context, userID string, principal float64, durationWeeks int) (*domain.Loan, error)

	// GetLoanSchedule returns the full billing schedule for a loan
	GetLoanSchedule(ctx context.Context, loanID string) ([]domain.BillingSchedule, error)

	// GetOutstanding returns the current outstanding balance of a loan.
	// Returns 0 if the loan is closed or fully paid.
	GetOutstanding(ctx context.Context, loanID string) (float64, error)

	// IsDelinquent returns true if the user has ever missed 2 or more consecutive payments.
	IsDelinquent(ctx context.Context, userID string) (bool, error)

	// MakePayment applies a payment to the earliest unpaid schedule entry.
	// The payment amount is always the loan's weekly installment.
	MakePayment(ctx context.Context, loanID string) (*domain.Payment, error)

	// GetLoanSummary returns a full overview of the loan
	GetLoanSummary(ctx context.Context, loanID string) (*domain.LoanSummary, error)
}

type billingService struct {
	repo repository.LoanRepository
}

// NewBillingService creates a new instance of BillingService
func NewBillingService(repo repository.LoanRepository) BillingService {
	return &billingService{repo: repo}
}

// ─── CreateUser ──────────────────────────────────────────────────────────────

func (s *billingService) CreateUser(ctx context.Context, name, email string) (*domain.User, error) {
	user := &domain.User{
		ID:        uuid.NewString(),
		Name:      name,
		Email:     email,
		CreatedAt: time.Now(),
	}
	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// ─── CreateLoan ──────────────────────────────────────────────────────────────

func (s *billingService) CreateLoan(ctx context.Context, userID string, principal float64, durationWeeks int) (*domain.Loan, error) {
	if principal <= 0 {
		return nil, domain.ErrInvalidPrincipal
	}
	if durationWeeks < 1 {
		return nil, domain.ErrInvalidDuration
	}
	if err := domain.ValidateLoanScheme(principal, durationWeeks); err != nil {
		return nil, err
	}

	if _, err := s.repo.GetUserByID(ctx, userID); err != nil {
		return nil, err
	}

	interest := principal * domain.AnnualInterestRate
	totalAmount := principal + interest
	weeklyPayment := totalAmount / float64(durationWeeks)

	now := time.Now()
	loan := &domain.Loan{
		ID:            uuid.NewString(),
		UserID:        userID,
		Principal:     principal,
		InterestRate:  domain.AnnualInterestRate,
		TotalAmount:   totalAmount,
		WeeklyPayment: weeklyPayment,
		TotalWeeks:    durationWeeks,
		Status:        domain.LoanStatusActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.repo.CreateLoan(ctx, loan); err != nil {
		return nil, err
	}

	// Generate billing schedule: one entry per week
	schedules := make([]domain.BillingSchedule, durationWeeks)
	for i := 0; i < durationWeeks; i++ {
		schedules[i] = domain.BillingSchedule{
			ID:         uuid.NewString(),
			LoanID:     loan.ID,
			WeekNumber: i + 1,
			DueDate:    now.AddDate(0, 0, (i+1)*7),
			AmountDue:  weeklyPayment,
			AmountPaid: 0,
			IsPaid:     false,
		}
	}

	if err := s.repo.CreateSchedules(ctx, schedules); err != nil {
		return nil, err
	}

	return loan, nil
}

// ─── GetLoanSchedule ─────────────────────────────────────────────────────────

func (s *billingService) GetLoanSchedule(ctx context.Context, loanID string) ([]domain.BillingSchedule, error) {
	if _, err := s.repo.GetLoanByID(ctx, loanID); err != nil {
		return nil, err
	}
	return s.repo.GetScheduleByLoanID(ctx, loanID)
}

// ─── GetOutstanding ──────────────────────────────────────────────────────────

// GetOutstanding returns the total amount still owed on the loan.
// If the loan is closed, it returns 0.
func (s *billingService) GetOutstanding(ctx context.Context, loanID string) (float64, error) {
	loan, err := s.repo.GetLoanByID(ctx, loanID)
	if err != nil {
		return 0, err
	}

	if loan.Status == domain.LoanStatusClosed {
		return 0, nil
	}

	unpaid, err := s.repo.GetUnpaidSchedules(ctx, loanID)
	if err != nil {
		return 0, err
	}

	var outstanding float64
	for _, s := range unpaid {
		outstanding += s.AmountDue - s.AmountPaid
	}

	return roundToIDR(outstanding), nil
}

// ─── IsDelinquent ────────────────────────────────────────────────────────────

// IsDelinquent returns whether the user has ever had 2 or more consecutive missed
// payments across any of their loans. Delinquency is permanent.
//
// The result is cached on the user record. Once true is stored in the DB, subsequent
// calls skip the computation entirely. If not yet marked, the function computes the
// status, persists it when delinquent, and returns the result.
func (s *billingService) IsDelinquent(ctx context.Context, userID string) (bool, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return false, err
	}

	// Short-circuit: already permanently marked in the DB
	if user.IsDelinquent {
		return true, nil
	}

	// Not yet marked — compute across all user loans
	delinquent, err := s.computeUserDelinquency(ctx, userID)
	if err != nil {
		return false, err
	}

	// Persist if now delinquent (write-through; status is permanent)
	if delinquent {
		if err := s.repo.SetUserDelinquent(ctx, userID); err != nil {
			return false, err
		}
	}

	return delinquent, nil
}

// computeUserDelinquency checks all loans of a user for 2+ consecutive historically
// missed schedule entries. A miss is either unpaid past-due or paid after the due date.
func (s *billingService) computeUserDelinquency(ctx context.Context, userID string) (bool, error) {
	loans, err := s.repo.GetLoansByUserID(ctx, userID)
	if err != nil {
		return false, err
	}

	now := time.Now()

	for _, l := range loans {
		schedules, err := s.repo.GetScheduleByLoanID(ctx, l.ID)
		if err != nil {
			return false, err
		}

		consecutiveMissed := 0
		for _, sch := range schedules {
			if sch.DueDate.After(now) {
				break
			}
			if sch.PaidAt == nil || sch.PaidAt.After(sch.DueDate) {
				consecutiveMissed++
				if consecutiveMissed >= domain.DelinquencyThreshold {
					return true, nil
				}
			} else {
				consecutiveMissed = 0
			}
		}
	}

	return false, nil
}

// ─── MakePayment ─────────────────────────────────────────────────────────────

// MakePayment applies a payment to the earliest unpaid billing schedule entry.
// The payment amount is always the loan's weekly installment.
func (s *billingService) MakePayment(ctx context.Context, loanID string) (*domain.Payment, error) {
	loan, err := s.repo.GetLoanByID(ctx, loanID)
	if err != nil {
		return nil, err
	}
	if loan.Status == domain.LoanStatusClosed {
		return nil, domain.ErrLoanAlreadyClosed
	}

	unpaid, err := s.repo.GetUnpaidSchedules(ctx, loanID)
	if err != nil {
		return nil, err
	}
	if len(unpaid) == 0 {
		return nil, domain.ErrNoSchedulePending
	}

	// Always pay the oldest unpaid installment first (FIFO)
	target := unpaid[0]

	payment := &domain.Payment{
		ID:         uuid.NewString(),
		LoanID:     loanID,
		ScheduleID: target.ID,
		Amount:     loan.WeeklyPayment,
		PaidAt:     time.Now(),
	}

	if err := s.repo.MarkSchedulePaid(ctx, target.ID, payment); err != nil {
		return nil, err
	}

	// If this was the last unpaid schedule, close the loan
	if len(unpaid) == 1 {
		if err := s.repo.UpdateLoanStatus(ctx, loanID, domain.LoanStatusClosed); err != nil {
			return nil, err
		}
	}

	return payment, nil
}

// ─── GetLoanSummary ──────────────────────────────────────────────────────────

func (s *billingService) GetLoanSummary(ctx context.Context, loanID string) (*domain.LoanSummary, error) {
	loan, err := s.repo.GetLoanByID(ctx, loanID)
	if err != nil {
		return nil, err
	}

	schedule, err := s.repo.GetScheduleByLoanID(ctx, loanID)
	if err != nil {
		return nil, err
	}

	outstanding, err := s.GetOutstanding(ctx, loanID)
	if err != nil {
		return nil, err
	}

	isDelinquent, err := s.IsDelinquent(ctx, loan.UserID)
	if err != nil {
		return nil, err
	}

	paidWeeks := 0
	for _, sc := range schedule {
		if sc.IsPaid {
			paidWeeks++
		}
	}

	return &domain.LoanSummary{
		Loan:         loan,
		Schedule:     schedule,
		Outstanding:  outstanding,
		IsDelinquent: isDelinquent,
		PaidWeeks:    paidWeeks,
		PendingWeeks: loan.TotalWeeks - paidWeeks,
	}, nil
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

// roundToIDR rounds to the nearest integer (IDR has no sub-rupiah denominations)
func roundToIDR(amount float64) float64 {
	return math.Round(amount)
}
