package api

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
)

func strPtr(s string) *string {
	return &s
}

func reject(field, code string) (string, *string, string, error) {
	if field == "" {
		return "rejected", nil, code, nil
	} else {
		return "rejected", strPtr(field), code, nil
	}
}

func getCol(records []string, colIndex map[string]int, col string) string {
	return strings.TrimSpace(records[colIndex[col]])
}

func existsInDB(ctx context.Context, pool *sql.DB, query string, arg any) (bool, error) {
	var exists bool
	err := pool.QueryRowContext(ctx, query, arg).Scan(&exists)
	return exists, err
}

func processRow(ctx context.Context, pool *sql.DB, dataset string, records []string, colIndex map[string]int) (string, *string, string, error) {
	if len(records) != len(requiredColumns[dataset]) {
		return reject("", "PARSE_ERROR")
	}
	switch dataset {
	case "vehicles":
		return importVehicle(ctx, pool, records, colIndex)
	default:
		return "accepted", nil, "", nil
	}
}

var reVehicleID = regexp.MustCompile(`^V-\d+$`)

func importVehicle(ctx context.Context, pool *sql.DB, records []string, colIndex map[string]int) (string, *string, string, error) {
	vehicleID := getCol(records, colIndex, "vehicle_id")
	if vehicleID != "" {
		exists, err := existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM vehicles WHERE vehicle_id = $1)", vehicleID)
		if err != nil {
			return "", nil, "", err
		}
		if exists {
			return "skipped", nil, "", nil
		}
	}

	required := []string{
		"vehicle_id", "plate", "brand", "model", "type", "year",
		"fuel_type", "base_consumption_l_100km", "odometer_km",
		"service_interval_km", "license_category", "status",
	}
	for _, col := range required {
		if getCol(records, colIndex, col) == "" {
			return reject(col, "REQUIRED_FIELD_MISSING")
		}
	}

	if !reVehicleID.MatchString(vehicleID) {
		return reject("vehicle_id", "INVALID_FORMAT")
	}
	year, err := strconv.Atoi(getCol(records, colIndex, "year"))
	if err != nil {
		return reject("year", "INVALID_FORMAT")
	}
	odometerKm, err := strconv.Atoi(getCol(records, colIndex, "odometer_km"))
	if err != nil {
		return reject("odometer_km", "INVALID_FORMAT")
	}
	serviceIntervalKm, err := strconv.Atoi(getCol(records, colIndex, "service_interval_km"))
	if err != nil {
		return reject("service_interval_km", "INVALID_FORMAT")
	}
	lastServiceStr := getCol(records, colIndex, "last_service_odometer_km")
	var lastServiceOdometer sql.NullInt64
	if lastServiceStr != "" {
		val, err := strconv.Atoi(lastServiceStr)
		if err != nil {
			return reject("last_service_odometer_km", "INVALID_FORMAT")
		}
		lastServiceOdometer = sql.NullInt64{Int64: int64(val), Valid: true}
	}
	baseConsumption, err := strconv.ParseFloat(getCol(records, colIndex, "base_consumption_l_100km"), 64)
	if err != nil {
		return reject("base_consumption_l_100km", "INVALID_FORMAT")
	}
	vType := getCol(records, colIndex, "type")
	switch vType {
	case "car", "truck", "bus":
	default:
		return reject("type", "INVALID_VALUE")
	}
	fuelType := getCol(records, colIndex, "fuel_type")
	switch fuelType {
	case "petrol", "diesel", "gas":
	default:
		return reject("fuel_type", "INVALID_VALUE")
	}
	licCat := getCol(records, colIndex, "license_category")
	switch licCat {
	case "B", "C", "D":
	default:
		return reject("license_category", "INVALID_VALUE")
	}
	status := getCol(records, colIndex, "status")
	switch status {
	case "active", "decommissioned":
	default:
		return reject("status", "INVALID_VALUE")
	}
	if year < 1990 || year > 2026 {
		return reject("year", "INVALID_VALUE")
	}
	if baseConsumption <= 0 {
		return reject("base_consumption_l_100km", "INVALID_VALUE")
	}
	if odometerKm < 0 {
		return reject("odometer_km", "INVALID_VALUE")
	}
	if lastServiceOdometer.Valid && lastServiceOdometer.Int64 < 0 {
		return reject("last_service_odometer_km", "INVALID_VALUE")
	}
	if serviceIntervalKm <= 0 {
		return reject("service_interval_km", "INVALID_VALUE")
	}
	if lastServiceOdometer.Valid && int(lastServiceOdometer.Int64) > odometerKm {
		return reject("last_service_odometer_km", "CROSS_FIELD_VIOLATION")
	}
	plate := getCol(records, colIndex, "plate")
	exists, err := existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM vehicles WHERE plate = $1)", plate)
	if err != nil {
		return "", nil, "", err
	}
	if exists {
		return reject("plate", "UNIQUE_VIOLATION")
	}
	insertSql := `INSERT INTO vehicles (
    vehicle_id, plate, brand, model, type, year, fuel_type,
    base_consumption_l_100km, odometer_km, last_service_odometer_km,
    service_interval_km, license_category, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
`
	_, err = pool.ExecContext(ctx, insertSql, vehicleID, plate, getCol(records, colIndex, "brand"), getCol(records, colIndex, "model"), vType, year, fuelType, baseConsumption, odometerKm, lastServiceOdometer, serviceIntervalKm, licCat, status)
	if err != nil {
		return "", nil, "", err
	}
	return "accepted", nil, "", nil
}
