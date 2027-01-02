package config

import (
	"database/sql"
	"log"
	"os"

	_ "github.com/lib/pq"
)

func ConnectPostgreSQL() (*sql.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	// dsn := "postgres://user:password@localhost/dbname?sslmode=disable"
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(err)
		return nil, err
	}
	if err := db.Ping(); err != nil {
		log.Fatal(err)
		return nil, err
	}
	return db, nil
}
