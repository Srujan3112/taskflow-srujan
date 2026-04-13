package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	JWTSecret   string
	CORSOrigin  string
	RunSeed     bool
}

func Load() (*Config, error) {
	// Try cwd first, then repo root (GoLand often uses backend/ as working directory).
	for _, path := range []string{".env", "../.env"} {
		err := godotenv.Load(path)
		if err == nil {
			continue
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		return nil, fmt.Errorf("godotenv %s: %w", path, err)
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8080"
	}

	cors := os.Getenv("CORS_ORIGIN")
	if cors == "" {
		cors = "http://localhost:8080"
	}

	runSeed, _ := strconv.ParseBool(os.Getenv("RUN_SEED"))

	return &Config{
		HTTPAddr:    addr,
		DatabaseURL: dbURL,
		JWTSecret:   secret,
		CORSOrigin:  cors,
		RunSeed:     runSeed,
	}, nil
}
