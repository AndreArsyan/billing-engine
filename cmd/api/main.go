package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"billing-engine/internal/handler"
	"billing-engine/internal/repository"
	"billing-engine/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	// Load .env if present
	_ = godotenv.Load()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://billing:billing@localhost:5432/billing_engine?sslmode=disable"
	}

	// Connect to PostgreSQL with retry
	db, err := connectWithRetry(dsn, 10, 2*time.Second)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()
	log.Println("DB Connected")

	// Wire up layers
	repo := repository.NewPostgresRepository(db)
	svc := service.NewBillingService(repo)
	h := handler.NewBillingHandler(svc)

	// Router
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	r.Route("/users", func(r chi.Router) {
		r.Post("/", h.CreateUser)
		r.Get("/{userID}/delinquent", h.IsDelinquent)
	})

	r.Route("/loans", func(r chi.Router) {
		r.Post("/", h.CreateLoan)
		r.Get("/{loanID}/schedule", h.GetSchedule)
		r.Get("/{loanID}/outstanding", h.GetOutstanding)
		r.Post("/{loanID}/payment", h.MakePayment)
		r.Get("/{loanID}/summary", h.GetSummary)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	addr := fmt.Sprintf(":%s", port)
	log.Printf("Billing Engine listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func connectWithRetry(dsn string, maxAttempts int, delay time.Duration) (*sql.DB, error) {
	for i := 1; i <= maxAttempts; i++ {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			log.Printf("DB open failed (attempt %d/%d): %v", i, maxAttempts, err)
			time.Sleep(delay)
			continue
		}
		if err = db.Ping(); err != nil {
			db.Close()
			log.Printf("DB not ready (attempt %d/%d): %v", i, maxAttempts, err)
			time.Sleep(delay)
			continue
		}
		return db, nil
	}
	return nil, fmt.Errorf("could not connect after %d attempts", maxAttempts)
}
