package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"effective-mobile/subscriptions/internal/apperrs"
	"effective-mobile/subscriptions/internal/model"
	"effective-mobile/subscriptions/internal/repository"
	"effective-mobile/subscriptions/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type Handler struct {
	Svc    *service.Subscription
	Logger *slog.Logger
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/", h.Create)
	r.Get("/", h.List)
	r.Get("/cost", h.TotalCost)
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Delete("/{id}", h.Delete)
	return r
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var body model.CreateSubscription
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	out, err := h.Svc.Create(r.Context(), body)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	h.writeJSON(w, http.StatusCreated, out)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := model.ListFilter{Limit: limit, Offset: offset}
	if v := strings.TrimSpace(q.Get("user_id")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			h.writeErr(w, http.StatusBadRequest, "invalid user_id")
			return
		}
		f.UserID = &id
	}
	if v := strings.TrimSpace(q.Get("service_name")); v != "" {
		f.ServiceName = &v
	}
	list, total, err := h.Svc.List(r.Context(), f)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, listSubscriptionsResp{Items: list, Total: total})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	out, err := h.Svc.Get(r.Context(), id)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, out)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body model.UpdateSubscription
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	out, err := h.Svc.Update(r.Context(), id, body)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, out)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.Svc.Delete(r.Context(), id); err != nil {
		h.mapErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) TotalCost(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from := strings.TrimSpace(q.Get("from"))
	to := strings.TrimSpace(q.Get("to"))
	if from == "" || to == "" {
		h.writeErr(w, http.StatusBadRequest, "from and to are required (MM-YYYY)")
		return
	}
	cq := model.CostQuery{FromMonthYear: from, ToMonthYear: to}
	if v := strings.TrimSpace(q.Get("user_id")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			h.writeErr(w, http.StatusBadRequest, "invalid user_id")
			return
		}
		cq.UserID = &id
	}
	if v := strings.TrimSpace(q.Get("service_name")); v != "" {
		cq.ServiceName = &v
	}
	out, err := h.Svc.TotalCost(r.Context(), cq)
	if err != nil {
		h.mapErr(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, out)
}

type errResp struct {
	Error string `json:"error"`
}

type listSubscriptionsResp struct {
	Items []model.Subscription `json:"items"`
	Total int                  `json:"total"`
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handler) writeErr(w http.ResponseWriter, status int, msg string) {
	h.writeJSON(w, status, errResp{Error: msg})
}

func (h *Handler) mapErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		h.writeErr(w, http.StatusNotFound, "not found")
	default:
		var ve apperrs.ValidationError
		if errors.As(err, &ve) {
			h.writeErr(w, http.StatusBadRequest, ve.Error())
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			h.Logger.Error("database error", "code", pgErr.Code, "err", err)
			h.writeErr(w, http.StatusInternalServerError, "internal error")
			return
		}
		h.Logger.Error("unhandled error", "err", err)
		h.writeErr(w, http.StatusInternalServerError, "internal error")
	}
}
