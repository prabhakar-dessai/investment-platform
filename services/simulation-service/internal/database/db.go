package database

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/lib/pq"
)

func Connect(dsn string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	log.Println("connected to a database")
	return db, nil
}

func Migrate(db *sql.DB) error {
	_, err := db.Exec(`
	CREATE SCHEMA IF NOT EXISTS simulation;

	CREATE TABLE IF NOT EXISTS simulation.entities (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		name TEXT NOT NULL,
		entity_type TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS simulation.simulations (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		entity_id UUID NOT NULL REFERENCES simulation.entities(id),
		name TEXT NOT NULL,
		version TEXT NOT NULL DEFAULT '1.0.0',
		status TEXT NOT NULL DEFAULT 'draft',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS simulation.audit_logs (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		entity_id UUID,
		simulation_id UUID,
		action TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	`)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	log.Println("migrations applied")
	return nil
}
