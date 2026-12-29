// Package db — подключение к PostgreSQL по DATABASE_URL.
//
// На проверке платформа сама поднимает базу и передаёт её адрес; локально его задаёт compose.yaml.
package db

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"time"

	_ "github.com/lib/pq" // драйвер PostgreSQL для database/sql
)

const schema = `
CREATE  TABLE IF NOT EXISTS vehicles (
	vehicle_id TEXT PRIMARY KEY,
	plate TEXT NOT NULL UNIQUE,
	brand TEXT NOT NULL,
	model TEXT NOT NULL,
	type TEXT NOT NULL,
	year INT NOT NULL,
	fuel_type TEXT NOT NULL,
	base_consumption_l_100km NUMERIC(6,2) NOT NULL,
	odometer_km INT NOT NULL,
	last_service_odometer_km INT,
	service_interval_km INT NOT NULL,
	license_category TEXt NOT NULL,
	status TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS drivers (
	driver_id TEXT PRIMARY KEY,
	full_name TEXT NOT NULL, 
	license_number TEXT NOT NULL UNIQUE,
	license_categories TEXT NOT NULL,
	license_valid_until DATE NOT NULL,
	hired_at DATE NOT NULL,
	status TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS fuel_norms (
	PRIMARY KEY(fuel_type,season),
	fuel_type TEXT NOT NULL,
	season TEXT NOT NULL,
	coefficient NUMERIC(5,2) NOT NULL

);

CREATE TABLE IF NOT EXISTS waybills (
	waybill_id TEXT PRIMARY KEY,
	vehicle_id TEXT NOT NULL REFERENCES vehicles(vehicle_id),
	driver_id TEXT NOT NULL REFERENCES drivers(driver_id),
	departure_at TIMESTAMP NOT NULL,
	return_at TIMESTAMP NOT NULL,
	odometer_start INT NOT NULL,
	odometer_end INT NOT NULL,
	route TEXT
);

CREATE TABLE IF NOT EXISTS fuel_records (
	record_id TEXT PRIMARY KEY,
	vehicle_id TEXT NOT NULL REFERENCES vehicles(vehicle_id),
	driver_id TEXT REFERENCES drivers(driver_id),
	filled_at TIMESTAMP NOT NULL,
	liters NUMERIC(8,2) NOT NULL,
	price_per_liter NUMERIC(8,2) NOT NULL,
	station TEXT
);

CREATE TABLE IF NOT EXISTS maintenance (
	maintenance_id TEXT PRIMARY KEY,
	vehicle_id TEXT NOT NULL REFERENCES vehicles(vehicle_id),
	type TEXT NOT NULL,
	started_at TIMESTAMP NOT NULL,
	finished_at TIMESTAMP,
	odometer_km INT NOT NULL,
	cost NUMERIC(10,2) NOT NULL,
	description TEXT
);

CREATE INDEX IF NOT EXISTS idx_waybills_vehicle_departure ON waybills(vehicle_id, departure_at);
CREATE INDEX IF NOT EXISTS idx_waybills_driver_departure ON waybills(driver_id, departure_at);
CREATE INDEX IF NOT EXISTS idx_fuel_records_vehicle_filled ON fuel_records(vehicle_id, filled_at);
CREATE INDEX IF NOT EXISTS idx_maintenance_vehicle_started ON  maintenance(vehicle_id, started_at);
`

const timeout = 5 * time.Second

// URL — адрес базы из DATABASE_URL, без неё — локальная база. База на проверке и в compose.yaml
// работает без TLS, а драйвер по умолчанию его требует: если sslmode в адресе не задан, ставим disable.
func URL() string {
	raw := os.Getenv("DATABASE_URL")
	if raw == "" {
		raw = "postgresql://app:app@localhost:5432/app"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	if q.Get("sslmode") == "" {
		q.Set("sslmode", "disable")
	}
	if q.Get("connect_timeout") == "" {
		q.Set("connect_timeout", "5")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Connect открывает пул соединений и проверяет, что база отвечает.
func Connect(ctx context.Context) (*sql.DB, error) {
	pool, err := sql.Open("postgres", URL())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := pool.PingContext(ctx); err != nil {
		_ = pool.Close()
		return nil, err
	}
	return pool, nil
}

// Migrate создаёт схему; повторный запуск ничего не меняет.
func Migrate(ctx context.Context, pool *sql.DB) error {
	_, err := pool.ExecContext(ctx, schema)
	if err != nil {
		return err
	}
	return nil
	
}

// Ping отвечает, доступна ли база.
func Ping(ctx context.Context, pool *sql.DB) bool {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err := pool.ExecContext(ctx, "SELECT 1")
	return err == nil
}
