// Package api — HTTP-эндпоинты сервиса. Свои добавляйте в NewRouter по контракту API из задания.
package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
)

var requiredColumns = map[string][]string{
	"vehicles":     {"vehicle_id", "plate", "brand", "model", "type", "year", "fuel_type", "base_consumption_l_100km", "odometer_km", "last_service_odometer_km", "service_interval_km", "license_category", "status"},
	"drivers":      {"driver_id", "full_name", "license_number", "license_categories", "license_valid_until", "hired_at", "status"},
	"fuel_norms":   {"fuel_type", "season", "coefficient"},
	"waybills":     {"waybill_id", "vehicle_id", "driver_id", "departure_at", "return_at", "odometer_start", "odometer_end", "route_description"},
	"fuel_records": {"record_id", "vehicle_id", "driver_id", "filled_at", "liters", "price_per_liter", "station"},
	"maintenance":  {"maintenance_id", "vehicle_id", "type", "started_at", "finished_at", "odometer_km", "cost", "description"},
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}
type rowError struct {
	Row   int     `json:"row"`
	Field *string `json:"field"`
	Code  string  `json:"code"`
}

type importResponse struct {
	Total    int        `json:"total"`
	Accepted int        `json:"accepted"`
	Rejected int        `json:"rejected"`
	Skipped  int        `json:"skipped"`
	Errors   []rowError `json:"errors"`
}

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
	r.Post("/import/{dataset}", importDataset(pool))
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

func importDataset(pool *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dataset := chi.URLParam(r, "dataset")
		switch dataset {
		case "vehicles", "drivers", "fuel_norms", "waybills", "fuel_records", "maintenance":
		default:
			WriteError(w, http.StatusBadRequest, "UNKNOWN_DATASET", "неизвестный набор данных")
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			WriteError(w, http.StatusBadRequest, "FILE_REQUIRED", "файл обязателен")
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "READ_ERROR", "ошибка чтения файла")
			return
		}
		if !utf8.Valid(data) {
			WriteError(w, http.StatusBadRequest, "INVALID_ENCODING", "ожидается кодировка utf8")
			return
		}

		reader := csv.NewReader(bytes.NewReader(data))
		reader.FieldsPerRecord = -1
		header, err := reader.Read()
		if len(header) == 0 || err != nil {
			WriteError(w, http.StatusBadRequest, "EMPTY_FILE", "пустой файл")
			return
		}

		colIndex := make(map[string]int, len(header))
		for i, col := range header {
			cleanName := strings.TrimSpace(strings.TrimPrefix(col, "\uFEFF"))
			colIndex[cleanName] = i
		}
		for _, reqCol := range requiredColumns[dataset] {
			if _, ok := colIndex[reqCol]; !ok {
				WriteError(w, http.StatusBadRequest, "MISSING_COLUMNS", "не хватает обязательных колонок")
				return
			}
		}
		resp := importResponse{Errors: make([]rowError, 0)}
		rowNum := 2
		record, err := reader.Read()
		if err == io.EOF {
			WriteError(w, http.StatusBadRequest, "EMPTY_FILE", "файл не содержит данных")
			return
		}

		for {
			resp.Total++
			status, field, code, procErr := processRow(r.Context(), pool, dataset, record, colIndex)
			if procErr != nil {
				WriteError(w, http.StatusInternalServerError, "ERROR SQL", "техническая ошибка БД")
				return
			}
			switch status {
			case "accepted":
				resp.Accepted++
			case "skipped":
				resp.Skipped++
			case "rejected":
				resp.Rejected++
				resp.Errors = append(resp.Errors, rowError{Row: rowNum, Field: field, Code: code})
			}
			rowNum++
			record, err = reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				resp.Rejected++
				resp.Errors = append(resp.Errors, rowError{Row: rowNum, Field: nil, Code: "PARSE_ERROR"})
			}
		}
		writeJSON(w, http.StatusOK, resp)
	}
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

func WriteError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Error: errorDetail{Code: code, Message: message},
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
