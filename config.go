package main

import (
	"bufio"
	"os"
	"strings"
)

// Config holds the settings the core service needs. Bureau adapters read
// their own settings (URLs, credentials) from environment variables.
type Config struct {
	ListenAddr string
	Currency   string

	// MySQL (optional: without it assessments are returned but not saved)
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
}

// loadDotEnv reads KEY=VALUE lines from a file into the environment.
// Variables that are already set are left alone.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadConfig() (*Config, error) {
	loadDotEnv(".env")

	cfg := &Config{
		ListenAddr: getenv("LISTEN_ADDR", ":8080"),
		Currency:   getenv("CURRENCY", "MWK"),
		DBHost:     os.Getenv("DB_HOST"),
		DBPort:     getenv("DB_PORT", "3306"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBName:     os.Getenv("DB_NAME"),
	}
	currencyCode = cfg.Currency
	return cfg, nil
}
