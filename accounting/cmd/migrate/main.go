// Command migrate applies all goose migrations to DATABASE_URL.
package main

import (
	"context"
	"database/sql"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"simpletask/accounting/internal/engine/migrate"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://accounting_app:accounting_app@127.0.0.1:5432/accounting?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("ping: %v", err)
	}
	if err := migrate.Run(context.Background(), db); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	log.Printf("migrations applied")
}