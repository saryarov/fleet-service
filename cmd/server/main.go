// Стартовый сервис: chi и PostgreSQL.
//
// Платформа собирает его так же, как вы локально: `go build ./cmd/server`, и запускает бинарник
// на порту 8000, адрес базы — в переменной DATABASE_URL. Отсюда начинается решение кейса:
// добавляйте свои пакеты в папку internal/ и эндпоинты по контракту API из задания.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"fleet/internal/api"
	"fleet/internal/db"
)

func main() {
	ctx := context.Background()

	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("база недоступна: %v", err)
	}
	// Схема создаётся при старте и переживает перезапуск сервиса.
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("схема не создана: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           api.NewRouter(pool),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("сервис слушает порт %s", port)
	log.Fatal(server.ListenAndServe())
}
