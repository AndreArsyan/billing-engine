package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"billing-engine/internal/domain"

	_ "github.com/lib/pq"
)

type postgresRepo struct {
	db *sql.DB
}

// NewPostgresRepository creates a new PostgreSQL-backed repository
func NewPostgresRepository(db *sql.DB) LoanRepository {
	return &postgresRepo{db: db}
}

// ─── User ────────────────────────────────────────────────────────────────────

func (r *postgresRepo) CreateUser(ctx context.Context, user *domain.User) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, name, email, is_delinquent, created_at) VALUES ($1, $2, $3, $4, $5)`,
		user.ID, user.Name, user.Email, user.IsDelinquent, user.CreatedAt,
	)
	return err
}

func (r *postgresRepo) GetUserByID(ctx context.Context, userID string) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, name, email, is_delinquent, created_at FROM users WHERE id = $1`, userID,
	)
	var u domain.User
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.IsDelinquent, &u.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *postgresRepo) SetUserDelinquent(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET is_delinquent = TRUE WHERE id = $1`, userID,
	)
	return err
}

// ─── Loan ────────────────────────────────────────────────────────────────────

func (r *postgresRepo) CreateLoan(ctx context.Context, loan *domain.Loan) error {
	q := `
		INSERT INTO loans (id, user_id, principal, interest_rate, total_amount,
		                   weekly_payment, total_weeks, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	_, err := r.db.ExecContext(ctx, q,
		loan.ID, loan.UserID, loan.Principal, loan.InterestRate,
		loan.TotalAmount, loan.WeeklyPayment, loan.TotalWeeks,
		loan.Status, loan.CreatedAt, loan.UpdatedAt,
	)
	return err
}

func (r *postgresRepo) GetLoanByID(ctx context.Context, loanID string) (*domain.Loan, error) {
	q := `
		SELECT id, user_id, principal, interest_rate, total_amount,
		       weekly_payment, total_weeks, status, created_at, updated_at
		FROM loans WHERE id = $1`
	row := r.db.QueryRowContext(ctx, q, loanID)

	var l domain.Loan
	err := row.Scan(
		&l.ID, &l.UserID, &l.Principal, &l.InterestRate, &l.TotalAmount,
		&l.WeeklyPayment, &l.TotalWeeks, &l.Status, &l.CreatedAt, &l.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrLoanNotFound
	}
	return &l, err
}

func (r *postgresRepo) UpdateLoanStatus(ctx context.Context, loanID string, status domain.LoanStatus) error {
	q := `UPDATE loans SET status=$1, updated_at=$2 WHERE id=$3`
	_, err := r.db.ExecContext(ctx, q, status, time.Now(), loanID)
	return err
}

func (r *postgresRepo) GetLoansByUserID(ctx context.Context, userID string) ([]domain.Loan, error) {
	q := `
		SELECT id, user_id, principal, interest_rate, total_amount,
		       weekly_payment, total_weeks, status, created_at, updated_at
		FROM loans WHERE user_id = $1
		ORDER BY created_at ASC`
	rows, err := r.db.QueryContext(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var loans []domain.Loan
	for rows.Next() {
		var l domain.Loan
		if err := rows.Scan(
			&l.ID, &l.UserID, &l.Principal, &l.InterestRate, &l.TotalAmount,
			&l.WeeklyPayment, &l.TotalWeeks, &l.Status, &l.CreatedAt, &l.UpdatedAt,
		); err != nil {
			return nil, err
		}
		loans = append(loans, l)
	}
	return loans, rows.Err()
}

// ─── Schedule ────────────────────────────────────────────────────────────────

func (r *postgresRepo) CreateSchedules(ctx context.Context, schedules []domain.BillingSchedule) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	q := `
		INSERT INTO billing_schedules (id, loan_id, week_number, due_date, amount_due,
		                               amount_paid, is_paid, paid_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

	for _, s := range schedules {
		_, err = tx.ExecContext(ctx, q,
			s.ID, s.LoanID, s.WeekNumber, s.DueDate,
			s.AmountDue, s.AmountPaid, s.IsPaid, s.PaidAt,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *postgresRepo) GetScheduleByLoanID(ctx context.Context, loanID string) ([]domain.BillingSchedule, error) {
	q := `
		SELECT id, loan_id, week_number, due_date, amount_due, amount_paid, is_paid, paid_at
		FROM billing_schedules
		WHERE loan_id = $1
		ORDER BY week_number ASC`
	return r.scanSchedules(ctx, q, loanID)
}

func (r *postgresRepo) GetUnpaidSchedules(ctx context.Context, loanID string) ([]domain.BillingSchedule, error) {
	q := `
		SELECT id, loan_id, week_number, due_date, amount_due, amount_paid, is_paid, paid_at
		FROM billing_schedules
		WHERE loan_id = $1 AND is_paid = false
		ORDER BY week_number ASC`
	return r.scanSchedules(ctx, q, loanID)
}

func (r *postgresRepo) scanSchedules(ctx context.Context, query, loanID string) ([]domain.BillingSchedule, error) {
	rows, err := r.db.QueryContext(ctx, query, loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var schedules []domain.BillingSchedule
	for rows.Next() {
		var s domain.BillingSchedule
		if err := rows.Scan(
			&s.ID, &s.LoanID, &s.WeekNumber, &s.DueDate,
			&s.AmountDue, &s.AmountPaid, &s.IsPaid, &s.PaidAt,
		); err != nil {
			return nil, err
		}
		schedules = append(schedules, s)
	}
	return schedules, rows.Err()
}

func (r *postgresRepo) MarkSchedulePaid(ctx context.Context, scheduleID string, payment *domain.Payment) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	now := time.Now()

	// Mark the schedule as paid
	_, err = tx.ExecContext(ctx, `
		UPDATE billing_schedules
		SET is_paid=true, amount_paid=$1, paid_at=$2
		WHERE id=$3`,
		payment.Amount, now, scheduleID,
	)
	if err != nil {
		return err
	}

	// Insert the payment record
	_, err = tx.ExecContext(ctx, `
		INSERT INTO payments (id, loan_id, schedule_id, amount, paid_at)
		VALUES ($1,$2,$3,$4,$5)`,
		payment.ID, payment.LoanID, payment.ScheduleID, payment.Amount, now,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// ─── Payments ────────────────────────────────────────────────────────────────

func (r *postgresRepo) CreatePayment(ctx context.Context, payment *domain.Payment) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO payments (id, loan_id, schedule_id, amount, paid_at)
		VALUES ($1,$2,$3,$4,$5)`,
		payment.ID, payment.LoanID, payment.ScheduleID, payment.Amount, payment.PaidAt,
	)
	return err
}

func (r *postgresRepo) GetPaymentsByLoanID(ctx context.Context, loanID string) ([]domain.Payment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, loan_id, schedule_id, amount, paid_at
		FROM payments WHERE loan_id=$1 ORDER BY paid_at ASC`, loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payments []domain.Payment
	for rows.Next() {
		var p domain.Payment
		if err := rows.Scan(&p.ID, &p.LoanID, &p.ScheduleID, &p.Amount, &p.PaidAt); err != nil {
			return nil, err
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}
