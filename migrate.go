package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

// runMigrations connects to MySQL and runs all .sql files in ./migrations
// in filename order, skipping any already recorded in schema_migrations.
func runMigrations(cfg *Config) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4&multiStatements=true",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName)

	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("Failed to open db: %v", err)
	}
	defer conn.Close()

	if err := conn.Ping(); err != nil {
		log.Fatalf("Failed to connect to MySQL: %v\n"+
			"Check DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, DB_NAME in your .env", err)
	}

	// Tracking table for which migrations have already run
	_, err = conn.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		filename VARCHAR(255) PRIMARY KEY,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB`)
	if err != nil {
		log.Fatalf("Failed to create schema_migrations table: %v", err)
	}

	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		log.Fatalf("Failed to list migration files: %v", err)
	}
	sort.Strings(files)

	if len(files) == 0 {
		fmt.Println("No migration files found in ./migrations")
		return
	}

	for _, file := range files {
		name := filepath.Base(file)

		var exists int
		err := conn.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE filename = ?", name).Scan(&exists)
		if err != nil {
			log.Fatalf("Failed checking migration status for %s: %v", name, err)
		}
		if exists > 0 {
			fmt.Printf("SKIP    %s (already applied)\n", name)
			continue
		}

		sqlBytes, err := os.ReadFile(file)
		if err != nil {
			log.Fatalf("Failed to read %s: %v", file, err)
		}

		statements := splitSQLStatements(string(sqlBytes))

		tx, err := conn.Begin()
		if err != nil {
			log.Fatalf("Failed to start transaction for %s: %v", name, err)
		}

		for _, stmt := range statements {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				log.Fatalf("Migration %s failed: %v\nStatement: %s", name, err, stmt)
			}
		}

		if _, err := tx.Exec("INSERT INTO schema_migrations (filename) VALUES (?)", name); err != nil {
			tx.Rollback()
			log.Fatalf("Failed to record migration %s: %v", name, err)
		}

		if err := tx.Commit(); err != nil {
			log.Fatalf("Failed to commit migration %s: %v", name, err)
		}

		fmt.Printf("APPLIED %s\n", name)
	}

	fmt.Println("Migrations complete.")
}

// splitSQLStatements splits a SQL file into individual statements,
// ignoring lines that are pure comments (-- ...).
// Statements must not contain semicolons inside string literals.
func splitSQLStatements(sqlText string) []string {
	var cleaned []string
	for _, line := range strings.Split(sqlText, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		cleaned = append(cleaned, line)
	}
	joined := strings.Join(cleaned, "\n")
	return strings.Split(joined, ";")
}
