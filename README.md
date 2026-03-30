# Billing Engine

A billing system for a Loan Engine built in **Go** with **PostgreSQL**.

## Loan Schemes

Loans are validated against a fixed set of available schemes. Currently supported:

| Principal | Duration | Interest Rate | Weekly Payment | Total Repayment |
|-----------|----------|---------------|----------------|-----------------|
| Rp 5,000,000 | 50 weeks | 10% per annum (flat) | Rp 110,000 | Rp 5,500,000 |

Requests with a principal/duration combination not in the scheme list are rejected with `400 Bad Request`. New schemes can be added to `AvailableSchemes` in `internal/domain/loan_scheme.go`.

---

## Architecture

```
cmd/api/         → main entry point (chi router, middleware)
internal/
  domain/        → entities, errors, loan scheme registry
    user.go      → User struct
    loan.go      → Loan, BillingSchedule, Payment, LoanSummary, errors
    loan_scheme.go → LoanScheme, AvailableSchemes, ValidateLoanScheme
  repository/    → DB interface + PostgreSQL implementation (database/sql + lib/pq)
  service/       → core business logic (BillingService)
  handler/       → HTTP handlers (chi router)
migrations/
  001_init.sql              → loans, billing_schedules, payments tables
  002_add_users.sql         → users table, loan.user_id FK, drop borrower_name
  003_add_user_delinquency.sql → users.is_delinquent column
```

### Key Design Decisions

- **Users are separate from loans**: a `User` must be created first; loans reference `user_id`
- **Flexible loan parameters**: `principal` and `duration_weeks` are provided at creation time, validated against `AvailableSchemes`
- **FIFO payment order**: payments always settle the oldest unpaid week first
- **Fixed payment amount**: each payment is always exactly the loan's weekly installment — no amount needed in the request
- **Delinquency is user-scoped and permanent**: missing 2+ consecutive payments on any loan permanently marks the user as delinquent; late payment does not clear the status
- **Delinquency is cached**: once flagged, `users.is_delinquent` is set to `true` in the DB; subsequent checks short-circuit without scanning schedules
- **Auto-close**: loan is automatically marked `CLOSED` after the final payment

---

## Quick Start

### With Docker Compose (recommended)
```bash
docker compose up --build
```
Starts PostgreSQL and the API on port 8080, with the schema automatically applied.

### Local Development
```bash
# 1. Start PostgreSQL
docker run -d \
  -e POSTGRES_USER=billing \
  -e POSTGRES_PASSWORD=billing \
  -e POSTGRES_DB=billing_engine \
  -p 5432:5432 postgres:16-alpine

# 2. Apply schema
psql "postgres://billing:billing@localhost:5432/billing_engine" \
  -f migrations/001_init.sql
psql "postgres://billing:billing@localhost:5432/billing_engine" \
  -f migrations/002_add_users.sql
psql "postgres://billing:billing@localhost:5432/billing_engine" \
  -f migrations/003_add_user_delinquency.sql

# 3. Run the API
cp .env.example .env
go run ./cmd/api
```

### Run Tests
```bash
go test ./... -v
```

---

## API Reference

### Health Check
```
GET /health
```
Returns `{"status":"ok"}` with `200 OK`. Used by Docker's `HEALTHCHECK` and any load balancer probes.

### Create User
```
POST /users
Content-Type: application/json

{ "name": "Budi Santoso", "email": "budi@example.com" }
```

### Check Delinquency
```
GET /users/{userID}/delinquent
```
Returns `true` if the user has ever had 2 or more consecutive missed payments across any of their loans. This status is permanent — it is not cleared by making payments.

### Create Loan
```
POST /loans
Content-Type: application/json

{
  "user_id": "<userID>",
  "principal": 5000000,
  "duration_weeks": 50
}
```
`principal` and `duration_weeks` must match one of the available loan schemes.

### Get Billing Schedule
```
GET /loans/{loanID}/schedule
```
Returns all weekly installments with paid/unpaid status.

### Get Outstanding Balance
```
GET /loans/{loanID}/outstanding
```
Returns the total amount still owed. Returns `0` if the loan is closed.

### Make a Payment
```
POST /loans/{loanID}/payment
```
No request body required. Each payment settles the oldest unpaid installment at the loan's fixed weekly amount.

### Loan Summary
```
GET /loans/{loanID}/summary
```
Full overview: loan details, schedule, outstanding balance, delinquency status.

---

## Example Walkthrough

```bash
BASE=http://localhost:8080

# 1. Create a user
USER=$(curl -s -X POST $BASE/users \
  -H "Content-Type: application/json" \
  -d '{"name":"Andre","email":"andre@google.com"}')
USER_ID=$(echo $USER | jq -r '.data.id')
echo "User ID: $USER_ID"

# 2. Create a loan
LOAN=$(curl -s -X POST $BASE/loans \
  -H "Content-Type: application/json" \
  -d "{\"user_id\":\"$USER_ID\",\"principal\":5000000,\"duration_weeks\":50}")
LOAN_ID=$(echo $LOAN | jq -r '.data.id')
echo "Loan ID: $LOAN_ID"

# 3. Check outstanding (should be 5,500,000)
curl -s $BASE/loans/$LOAN_ID/outstanding | jq .

# 4. Make a payment (no body needed)
curl -s -X POST $BASE/loans/$LOAN_ID/payment | jq .

# 5. Check outstanding again (should be 5,390,000)
curl -s $BASE/loans/$LOAN_ID/outstanding | jq .

# 6. Check delinquency status for the user
curl -s $BASE/users/$USER_ID/delinquent | jq .

# 7. View full schedule
curl -s $BASE/loans/$LOAN_ID/schedule | jq .

# 8. View summary
curl -s $BASE/loans/$LOAN_ID/summary | jq .
```

---

## Delinquency Logic

A user is **permanently** delinquent once they have 2 or more consecutive historically missed payments on any loan. A payment is considered missed if it was never paid or paid after its due date — paying late does not undo the miss.

| Week | Due Date Passed | Paid On Time | Consecutive Missed | Delinquent? |
|------|-----------------|--------------|---------------------|-------------|
| 1    | ✅              | ✅           | 0                   | No          |
| 2    | ✅              | ❌ (late)    | 1                   | No          |
| 3    | ✅              | ❌           | 2                   | **Yes** (permanent) |
| 4    | ✅              | ✅           | —                   | **Yes** (unchanged) |

Once flagged, the result is cached in `users.is_delinquent` and returned directly from the DB on all subsequent checks.

