package service_test

import (
	"context"
	"testing"
	"time"

	"billing-engine/internal/domain"
	"billing-engine/internal/service"
)

// ─── In-memory mock repository ───────────────────────────────────────────────

type mockRepo struct {
	users     map[string]*domain.User
	loans     map[string]*domain.Loan
	schedules map[string][]domain.BillingSchedule
	payments  map[string][]domain.Payment
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		users:     make(map[string]*domain.User),
		loans:     make(map[string]*domain.Loan),
		schedules: make(map[string][]domain.BillingSchedule),
		payments:  make(map[string][]domain.Payment),
	}
}

func (m *mockRepo) CreateUser(_ context.Context, user *domain.User) error {
	cp := *user
	m.users[user.ID] = &cp
	return nil
}

func (m *mockRepo) GetUserByID(_ context.Context, userID string) (*domain.User, error) {
	u, ok := m.users[userID]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}

func (m *mockRepo) CreateLoan(_ context.Context, loan *domain.Loan) error {
	cp := *loan
	m.loans[loan.ID] = &cp
	return nil
}

func (m *mockRepo) GetLoanByID(_ context.Context, loanID string) (*domain.Loan, error) {
	l, ok := m.loans[loanID]
	if !ok {
		return nil, domain.ErrLoanNotFound
	}
	cp := *l
	return &cp, nil
}

func (m *mockRepo) UpdateLoanStatus(_ context.Context, loanID string, status domain.LoanStatus) error {
	m.loans[loanID].Status = status
	return nil
}

func (m *mockRepo) CreateSchedules(_ context.Context, schedules []domain.BillingSchedule) error {
	if len(schedules) == 0 {
		return nil
	}
	loanID := schedules[0].LoanID
	m.schedules[loanID] = append(m.schedules[loanID], schedules...)
	return nil
}

func (m *mockRepo) GetScheduleByLoanID(_ context.Context, loanID string) ([]domain.BillingSchedule, error) {
	return m.schedules[loanID], nil
}

func (m *mockRepo) GetUnpaidSchedules(_ context.Context, loanID string) ([]domain.BillingSchedule, error) {
	var unpaid []domain.BillingSchedule
	for _, s := range m.schedules[loanID] {
		if !s.IsPaid {
			unpaid = append(unpaid, s)
		}
	}
	return unpaid, nil
}

func (m *mockRepo) MarkSchedulePaid(_ context.Context, scheduleID string, payment *domain.Payment) error {
	scheds := m.schedules[payment.LoanID]
	now := time.Now()
	for i, s := range scheds {
		if s.ID == scheduleID {
			scheds[i].IsPaid = true
			scheds[i].AmountPaid = payment.Amount
			scheds[i].PaidAt = &now
			break
		}
	}
	m.schedules[payment.LoanID] = scheds
	m.payments[payment.LoanID] = append(m.payments[payment.LoanID], *payment)
	return nil
}

func (m *mockRepo) CreatePayment(_ context.Context, payment *domain.Payment) error {
	m.payments[payment.LoanID] = append(m.payments[payment.LoanID], *payment)
	return nil
}

func (m *mockRepo) GetPaymentsByLoanID(_ context.Context, loanID string) ([]domain.Payment, error) {
	return m.payments[loanID], nil
}

func (m *mockRepo) GetLoansByUserID(_ context.Context, userID string) ([]domain.Loan, error) {
	var loans []domain.Loan
	for _, l := range m.loans {
		if l.UserID == userID {
			loans = append(loans, *l)
		}
	}
	return loans, nil
}

func (m *mockRepo) SetUserDelinquent(_ context.Context, userID string) error {
	if u, ok := m.users[userID]; ok {
		u.IsDelinquent = true
	}
	return nil
}

// ─── Tests ───────────────────────────────────────────────────────────────────

func newTestService() (service.BillingService, *mockRepo) {
	repo := newMockRepo()
	// Seed a default test user
	repo.users["user-1"] = &domain.User{ID: "user-1", Name: "Test User", Email: "test@example.com"}
	svc := service.NewBillingService(repo)
	return svc, repo
}

func TestCreateLoan_GeneratesCorrectSchedule(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	loan, err := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)
	if err != nil {
		t.Fatalf("CreateLoan error: %v", err)
	}

	const principal = 5_000_000.0
	const durationWeeks = 50
	const expectedWeeklyPayment = principal * (1 + domain.AnnualInterestRate) / durationWeeks

	if loan.WeeklyPayment != expectedWeeklyPayment {
		t.Errorf("expected weekly payment %v, got %v", expectedWeeklyPayment, loan.WeeklyPayment)
	}
	if loan.TotalAmount != principal*(1+domain.AnnualInterestRate) {
		t.Errorf("unexpected total amount: %v", loan.TotalAmount)
	}

	sched, err := svc.GetLoanSchedule(ctx, loan.ID)
	if err != nil {
		t.Fatalf("GetLoanSchedule error: %v", err)
	}
	if len(sched) != durationWeeks {
		t.Errorf("expected %d schedule entries, got %d", durationWeeks, len(sched))
	}
	for i, s := range sched {
		if s.WeekNumber != i+1 {
			t.Errorf("week %d: wrong week number %d", i+1, s.WeekNumber)
		}
		if s.AmountDue != expectedWeeklyPayment {
			t.Errorf("week %d: expected amount_due %v, got %v", i+1, expectedWeeklyPayment, s.AmountDue)
		}
	}
}

func TestGetOutstanding_FullAmountAtStart(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)
	outstanding, err := svc.GetOutstanding(ctx, loan.ID)
	if err != nil {
		t.Fatalf("GetOutstanding error: %v", err)
	}

	expected := 5_000_000.0 * (1 + domain.AnnualInterestRate) // 5,500,000
	if outstanding != expected {
		t.Errorf("expected outstanding %v, got %v", expected, outstanding)
	}
}

func TestMakePayment_ReducesOutstanding(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	_, err := svc.MakePayment(ctx, loan.ID)
	if err != nil {
		t.Fatalf("MakePayment error: %v", err)
	}

	outstanding, _ := svc.GetOutstanding(ctx, loan.ID)
	expected := 5_000_000.0*(1+domain.AnnualInterestRate) - loan.WeeklyPayment
	if outstanding != expected {
		t.Errorf("after 1 payment: expected outstanding %v, got %v", expected, outstanding)
	}
}

func TestMakePayment_ClosesLoanWhenFullyPaid(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	// Pay all 50 weeks
	for i := 0; i < loan.TotalWeeks; i++ {
		_, err := svc.MakePayment(ctx, loan.ID)
		if err != nil {
			t.Fatalf("payment %d failed: %v", i+1, err)
		}
	}

	if repo.loans[loan.ID].Status != domain.LoanStatusClosed {
		t.Error("loan should be CLOSED after all payments")
	}

	outstanding, _ := svc.GetOutstanding(ctx, loan.ID)
	if outstanding != 0 {
		t.Errorf("outstanding should be 0 after full repayment, got %v", outstanding)
	}
}

func TestIsDelinquent_TwoMissedPayments(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	// Back-date the first 3 due dates so they appear overdue
	scheds := repo.schedules[loan.ID]
	for i := 0; i < 3 && i < len(scheds); i++ {
		scheds[i].DueDate = time.Now().AddDate(0, 0, -((i + 1) * 7))
	}
	repo.schedules[loan.ID] = scheds

	// No payments made → 2 consecutive missed → delinquent
	isDelinq, err := svc.IsDelinquent(ctx, "user-1")
	if err != nil {
		t.Fatalf("IsDelinquent error: %v", err)
	}
	if !isDelinq {
		t.Error("expected delinquent=true with 2+ missed payments")
	}
}

func TestIsDelinquent_RemainsDelinquentAfterLatePayment(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	// Back-date week 1 and 2 so they appear overdue
	scheds := repo.schedules[loan.ID]
	scheds[0].DueDate = time.Now().AddDate(0, 0, -14)
	scheds[1].DueDate = time.Now().AddDate(0, 0, -7)
	repo.schedules[loan.ID] = scheds

	// Pay week 1 now (late — paid_at is now, due_date was 14 days ago)
	_, _ = svc.MakePayment(ctx, loan.ID)

	// Still delinquent: week 1 was paid late, week 2 still unpaid — 2 historical consecutive misses
	isDelinq, _ := svc.IsDelinquent(ctx, "user-1")
	if !isDelinq {
		t.Error("expected delinquent=true: late payment does not clear delinquency")
	}
}

func TestIsDelinquent_NotDelinquentWithOnTimePayment(t *testing.T) {
	_, repo := newTestService()
	ctx := context.Background()

	svc := service.NewBillingService(repo)
	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	scheds := repo.schedules[loan.ID]
	// Week 1: past due, paid on time (paid_at <= due_date)
	pastDue := time.Now().AddDate(0, 0, -14)
	paidOnTime := pastDue.AddDate(0, 0, -1)
	scheds[0].DueDate = pastDue
	scheds[0].IsPaid = true
	scheds[0].AmountPaid = loan.WeeklyPayment
	scheds[0].PaidAt = &paidOnTime
	// Week 2: past due, not paid
	scheds[1].DueDate = time.Now().AddDate(0, 0, -7)
	repo.schedules[loan.ID] = scheds

	// Only 1 consecutive miss (week 2); week 1 paid on time resets the counter
	isDelinq, err := svc.IsDelinquent(ctx, "user-1")
	if err != nil {
		t.Fatalf("IsDelinquent error: %v", err)
	}
	if isDelinq {
		t.Error("expected delinquent=false: on-time payment resets consecutive counter")
	}
}

func TestIsDelinquent_UserDelinquentAcrossLoans(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()

	loan2, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	// Back-date first 2 weeks of loan2 only
	scheds := repo.schedules[loan2.ID]
	scheds[0].DueDate = time.Now().AddDate(0, 0, -14)
	scheds[1].DueDate = time.Now().AddDate(0, 0, -7)
	repo.schedules[loan2.ID] = scheds

	// Checking via userID — should be delinquent because of loan2
	isDelinq, err := svc.IsDelinquent(ctx, "user-1")
	if err != nil {
		t.Fatalf("IsDelinquent error: %v", err)
	}
	if !isDelinq {
		t.Error("expected delinquent=true: user missed 2 payments on another loan")
	}
}

func TestIsDelinquent_PersistsAndShortCircuits(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	// Back-date 2 weeks to trigger delinquency
	scheds := repo.schedules[loan.ID]
	scheds[0].DueDate = time.Now().AddDate(0, 0, -14)
	scheds[1].DueDate = time.Now().AddDate(0, 0, -7)
	repo.schedules[loan.ID] = scheds

	// First call: computes and persists
	isDelinq, _ := svc.IsDelinquent(ctx, "user-1")
	if !isDelinq {
		t.Fatal("expected delinquent=true")
	}
	if !repo.users["user-1"].IsDelinquent {
		t.Error("expected IsDelinquent flag to be persisted on user record")
	}

	// Remove all schedule backdating to simulate "clean" data — short-circuit must still return true
	scheds[0].DueDate = time.Now().AddDate(0, 0, 7)
	scheds[1].DueDate = time.Now().AddDate(0, 0, 14)
	repo.schedules[loan.ID] = scheds

	isDelinqAgain, _ := svc.IsDelinquent(ctx, "user-1")
	if !isDelinqAgain {
		t.Error("expected delinquent=true from cached DB flag, regardless of current schedule state")
	}
}

func TestMakePayment_OnClosedLoan_Fails(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	loan, _ := svc.CreateLoan(ctx, "user-1", 5_000_000, 50)

	for i := 0; i < loan.TotalWeeks; i++ {
		svc.MakePayment(ctx, loan.ID) //nolint:errcheck
	}

	_, err := svc.MakePayment(ctx, loan.ID)
	if err == nil {
		t.Fatal("expected error when paying a closed loan")
	}
}
