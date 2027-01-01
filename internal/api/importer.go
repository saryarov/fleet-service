package api

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var reVehicleID = regexp.MustCompile(`^V-\d+$`)
var reDriverID = regexp.MustCompile(`^D-\d+$`)
var reLicenseNum = regexp.MustCompile(`^\d{2} \d{2} \d{6}$`)
var reWaybillID = regexp.MustCompile(`^WB-\d+$`)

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
	case "drivers":
		return importDriver(ctx, pool, records, colIndex)
	case "fuel_norms":
		return importFuelNorm(ctx, pool, records, colIndex)
	case "waybills":
		return importWaybill(ctx, pool, records, colIndex)
	default:
		return "accepted", nil, "", nil
	}
}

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

func importDriver(ctx context.Context, pool *sql.DB, records []string, colIndex map[string]int) (string, *string, string, error) {
	driverID := getCol(records, colIndex, "driver_id")
	if driverID != "" {
		exists, err := existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM drivers WHERE driver_id = $1)", driverID)
		if err != nil {
			return "", nil, "", err
		}
		if exists {
			return "skipped", nil, "", nil
		}
	}
	required := []string{
		"driver_id", "full_name", "license_number", "license_categories", "license_valid_until", "hired_at", "status",
	}
	for _, col := range required {
		if getCol(records, colIndex, col) == "" {
			return reject(col, "REQUIRED_FIELD_MISSING")
		}
	}
	if !reDriverID.MatchString(driverID) {
		return reject("driver_id", "INVALID_FORMAT")
	}
	licenseNum := getCol(records, colIndex, "license_number")
	if !reLicenseNum.MatchString(licenseNum) {
		return reject("license_number", "INVALID_FORMAT")
	}
	validUntil, err := time.Parse("2006-01-02", getCol(records, colIndex, "license_valid_until"))
	if err != nil {
		return reject("license_valid_until", "INVALID_FORMAT")
	}
	hiredAt, err := time.Parse("2006-01-02", getCol(records, colIndex, "hired_at"))
	if err != nil {
		return reject("hired_at", "INVALID_FORMAT")
	}

	licCat := getCol(records, colIndex, "license_categories")
	cat := strings.Split(licCat, ";")
	for _, c := range cat {
		c = strings.TrimSpace(c)
		switch c {
		case "B", "C", "D":
		default:
			return reject("license_categories", "INVALID_VALUE")
		}
	}

	status := getCol(records, colIndex, "status")
	switch status {
	case "active", "dismissed":
	default:
		return reject("status", "INVALID_VALUE")
	}

	exists, err := existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM drivers WHERE license_number = $1)", licenseNum)
	if err != nil {
		return "", nil, "", err
	}
	if exists {
		return reject("license_number", "UNIQUE_VIOLATION")
	}
	insertSql := `INSERT INTO drivers (
    driver_id, full_name, license_number, license_categories, license_valid_until, hired_at, status
) VALUES ($1, $2, $3, $4, $5, $6, $7)
`
	_, err = pool.ExecContext(ctx, insertSql, driverID, getCol(records, colIndex, "full_name"), licenseNum, licCat, validUntil, hiredAt, status)
	if err != nil {
		return "", nil, "", err
	}
	return "accepted", nil, "", nil
}

func importFuelNorm(ctx context.Context, pool *sql.DB, records []string, colIndex map[string]int) (string, *string, string, error) {
	required := []string{
		"fuel_type", "season", "coefficient",
	}
	for _, col := range required {
		if getCol(records, colIndex, col) == "" {
			return reject(col, "REQUIRED_FIELD_MISSING")
		}
	}
	coefficient, err := strconv.ParseFloat(getCol(records, colIndex, "coefficient"), 64)
	if err != nil {
		return reject("coefficient", "INVALID_FORMAT")
	}
	fuelType := getCol(records, colIndex, "fuel_type")
	switch fuelType {
	case "petrol", "diesel", "gas":
	default:
		return reject("fuel_type", "INVALID_VALUE")
	}
	season := getCol(records, colIndex, "season")
	switch season {
	case "winter", "summer":
	default:
		return reject("season", "INVALID_VALUE")
	}
	if coefficient <= 0 || coefficient > 2.0 {
		return reject("coefficient", "INVALID_VALUE")
	}
	insertSql := `INSERT INTO fuel_norms (fuel_type, season, coefficient)
	VALUES ($1, $2, $3)
	ON CONFLICT (fuel_type, season) DO NOTHING`
	res, err := pool.ExecContext(ctx, insertSql, fuelType, season, coefficient)
	if err != nil {
		return "", nil, "", err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return "", nil, "", err
	}
	if affected == 0 {
		return "skipped", nil, "", nil
	}
	return "accepted", nil, "", nil
}

func importWaybill(ctx context.Context, pool *sql.DB, records []string, colIndex map[string]int) (string, *string, string, error) {
	waybillID := getCol(records, colIndex, "waybill_id")
	if waybillID != "" {
		exists, err := existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM waybills WHERE waybill_id = $1)", waybillID)
		if err != nil {
			return "", nil, "", err
		}
		if exists {
			return "skipped", nil, "", nil
		}
	}
	required := []string{
		"waybill_id", "vehicle_id", "driver_id", "departure_at", "return_at", "odometer_start", "odometer_end",
	}
	for _, col := range required {
		if getCol(records, colIndex, col) == "" {
			return reject(col, "REQUIRED_FIELD_MISSING")
		}
	}

	if !reWaybillID.MatchString(waybillID) {
		return reject("waybill_id", "INVALID_FORMAT")
	}
	departureAt, err := time.Parse("2006-01-02T15:04:05", getCol(records, colIndex, "departure_at"))
	if err != nil {
		return reject("departure_at", "INVALID_FORMAT")
	}
	returnAt, err := time.Parse("2006-01-02T15:04:05", getCol(records, colIndex, "return_at"))
	if err != nil {
		return reject("return_at", "INVALID_FORMAT")
	}
	odometerStart, err := strconv.Atoi(getCol(records, colIndex, "odometer_start"))
	if err != nil {
		return reject("odometer_start", "INVALID_FORMAT")
	}
	odometerEnd, err := strconv.Atoi(getCol(records, colIndex, "odometer_end"))
	if err != nil {
		return reject("odometer_end", "INVALID_FORMAT")
	}
	if odometerStart < 0 {
		return reject("odometer_start", "INVALID_VALUE")
	}
	if odometerEnd < 0 || odometerEnd > 2000000 {
		return reject("odometer_end", "INVALID_VALUE")
	}
	if odometerEnd < odometerStart {
		return reject("odometer_end", "CROSS_FIELD_VIOLATION")
	}
	if returnAt.Before(departureAt) {
		return reject("return_at", "CROSS_FIELD_VIOLATION")
	}
	vehicleID := getCol(records, colIndex, "vehicle_id")
	exists, err := existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM vehicles WHERE vehicle_id = $1)", vehicleID)
	if err != nil {
		return "", nil, "", err
	}
	if !exists {
		return reject("vehicle_id", "REFERENCE_NOT_FOUND")
	}

	driverID := getCol(records, colIndex, "driver_id")
	exists, err = existsInDB(ctx, pool, "SELECT EXISTS(SELECT 1 FROM drivers WHERE driver_id = $1)", vehicleID)
	if err != nil {
		return "", nil, "", err
	}
	if !exists {
		return reject("driver_id", "REFERENCE_NOT_FOUND")
	}
	routeStr := getCol(records, colIndex, "route_description")
	var route sql.NullString
	if routeStr != "" {
		route = sql.NullString{String: routeStr, Valid: true}
	}
	sqlInsert := `INSERT INTO waybills (waybill_id, vehicle_id, driver_id, departure_at, return_at, odometer_start, odometer_end, route) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err = pool.ExecContext(ctx, sqlInsert, waybillID, vehicleID, driverID, departureAt, returnAt, odometerStart, odometerEnd, route)
	if err != nil {
		return "", nil, "", err
	}
	return "accepted", nil, "", nil
}
