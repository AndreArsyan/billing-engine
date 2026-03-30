package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"billing-engine/internal/domain"
	"billing-engine/internal/service"

	"github.com/go-chi/chi/v5"
)

type BillingHandler struct {
	svc service.BillingService
}

func NewBillingHandler(svc service.BillingService) *BillingHandler {
	return &BillingHandler{svc: svc}
}

// ─── Request / Response types ────────────────────────────────────────────────

type createUserRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type createLoanRequest struct {
	UserID        string  `json:"user_id"`
	Principal     float64 `json:"principal"`
	DurationWeeks int     `json:"duration_weeks"`
}

type makePaymentRequest struct{}

type outstandingResponse struct {
	Outstanding float64 `json:"outstanding"`
}

type delinquentResponse struct {
	IsDelinquent bool `json:"is_delinquent"`
}

type apiResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// ─── Handlers ────────────────────────────────────────────────────────────────

// POST /users
func (h *BillingHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.Email == "" {
		respond(w, http.StatusBadRequest, apiResponse{Error: "name and email are required"})
		return
	}

	user, err := h.svc.CreateUser(r.Context(), req.Name, req.Email)
	if err != nil {
		respond(w, http.StatusInternalServerError, apiResponse{Error: err.Error()})
		return
	}
	respond(w, http.StatusCreated, apiResponse{Success: true, Data: user})
}

// POST /loans
func (h *BillingHandler) CreateLoan(w http.ResponseWriter, r *http.Request) {
	var req createLoanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond(w, http.StatusBadRequest, apiResponse{Error: "invalid request body"})
		return
	}
	if req.UserID == "" {
		respond(w, http.StatusBadRequest, apiResponse{Error: "user_id is required"})
		return
	}
	if req.Principal <= 0 {
		respond(w, http.StatusBadRequest, apiResponse{Error: "principal must be greater than zero"})
		return
	}
	if req.DurationWeeks < 1 {
		respond(w, http.StatusBadRequest, apiResponse{Error: "duration_weeks must be at least 1"})
		return
	}

	loan, err := h.svc.CreateLoan(r.Context(), req.UserID, req.Principal, req.DurationWeeks)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			respond(w, http.StatusNotFound, apiResponse{Error: err.Error()})
			return
		}
		respond(w, http.StatusInternalServerError, apiResponse{Error: err.Error()})
		return
	}
	respond(w, http.StatusCreated, apiResponse{Success: true, Data: loan})
}

// GET /loans/{loanID}/schedule
func (h *BillingHandler) GetSchedule(w http.ResponseWriter, r *http.Request) {
	loanID := chi.URLParam(r, "loanID")

	schedule, err := h.svc.GetLoanSchedule(r.Context(), loanID)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, http.StatusOK, apiResponse{Success: true, Data: schedule})
}

// GET /loans/{loanID}/outstanding
func (h *BillingHandler) GetOutstanding(w http.ResponseWriter, r *http.Request) {
	loanID := chi.URLParam(r, "loanID")

	amount, err := h.svc.GetOutstanding(r.Context(), loanID)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, http.StatusOK, apiResponse{
		Success: true,
		Data:    outstandingResponse{Outstanding: amount},
	})
}

// GET /users/{userID}/delinquent
func (h *BillingHandler) IsDelinquent(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userID")

	isDelinquent, err := h.svc.IsDelinquent(r.Context(), userID)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, http.StatusOK, apiResponse{
		Success: true,
		Data:    delinquentResponse{IsDelinquent: isDelinquent},
	})
}

// POST /loans/{loanID}/payment
func (h *BillingHandler) MakePayment(w http.ResponseWriter, r *http.Request) {
	loanID := chi.URLParam(r, "loanID")

	payment, err := h.svc.MakePayment(r.Context(), loanID)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, http.StatusOK, apiResponse{Success: true, Data: payment})
}

// GET /loans/{loanID}/summary
func (h *BillingHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	loanID := chi.URLParam(r, "loanID")

	summary, err := h.svc.GetLoanSummary(r.Context(), loanID)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, http.StatusOK, apiResponse{Success: true, Data: summary})
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

func handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrLoanNotFound):
		respond(w, http.StatusNotFound, apiResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrLoanAlreadyClosed):
		respond(w, http.StatusConflict, apiResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrWrongPaymentAmount),
		errors.Is(err, domain.ErrInvalidPayment),
		errors.Is(err, domain.ErrNoSchedulePending),
		errors.Is(err, domain.ErrInvalidLoanScheme):
		respond(w, http.StatusBadRequest, apiResponse{Error: err.Error()})
	default:
		respond(w, http.StatusInternalServerError, apiResponse{Error: err.Error()})
	}
}

func respond(w http.ResponseWriter, status int, body apiResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck
}
