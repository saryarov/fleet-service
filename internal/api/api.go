// Package api — HTTP-эндпоинты сервиса. Свои добавляйте в NewRouter по контракту API из задания.
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type recordsCount struct {
	Vehicles    int `json:"vehicles"`
	Drivers     int `json:"drivers"`
	FuelNorms   int `json:"fuel_norms"`
	Waybills    int `json:"waybills"`
	FuelRecords int `json:"fuel_records"`
	Maintenance int `json:"maintenance"`
}

// NewRouter собирает маршруты сервиса.
func NewRouter(pool *sql.DB) http.Handler {
	r := chi.NewRouter()
	r.Get("/health", health(pool))
	return r
}

type healthResponse struct {
	Status  string       `json:"status"`
	Records recordsCount `json:"records"`
}

func newRecordsCount(ctx context.Context, pool *sql.DB) (recordsCount, error) {
	var r recordsCount
	SqlStr := ` SELECT (SELECT COUNT(*) FROM vehicles),
							(SELECT COUNT(*) FROM drivers),
							(SELECT COUNT(*) FROM fuel_norms),
							(SELECT COUNT(*) FROM waybills),
							(SELECT COUNT(*) FROM fuel_records),
							(SELECT COUNT(*) FROM maintenance)`
	if err := pool.QueryRowContext(ctx, SqlStr).Scan(&r.Vehicles, &r.Drivers, &r.FuelNorms, &r.Waybills, &r.FuelRecords, &r.Maintenance); err != nil {
		return recordsCount{}, err
	}
	return r, nil
}

// health: платформа ждёт, пока сервис ответит здесь, и только потом начинает проверку.
func health(pool *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec, err := newRecordsCount(r.Context(), pool)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "error"})
			return
		}

		writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Records: rec})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
