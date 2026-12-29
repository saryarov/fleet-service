// Package api — HTTP-эндпоинты сервиса. Свои добавляйте в NewRouter по контракту API из задания.
package api

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"fleet/internal/db"
)

// NewRouter собирает маршруты сервиса.
func NewRouter(pool *sql.DB) http.Handler {
	r := chi.NewRouter()
	r.Get("/health", health(pool))
	return r
}

type healthResponse struct {
	Status string `json:"status"`
	DB     bool   `json:"db"`
}

// health: платформа ждёт, пока сервис ответит здесь, и только потом начинает проверку.
func health(pool *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{Status: "ok", DB: db.Ping(r.Context(), pool)})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
