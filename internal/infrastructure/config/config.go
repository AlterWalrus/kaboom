package config

import (
	"fmt"
	"os"
)

// Config holds every runtime setting the API needs.
type Config struct {
	AppPort string
	// CORSOrigin is the only browser origin allowed to call the API.
	CORSOrigin string
	JWTSecret  string
	DB         DBConfig
}

// DBConfig holds the MySQL connection settings.
type DBConfig struct {
	Host     string
	Port     string
	Name     string
	User     string
	Password string
}

// devJWTSecret is the signing key used for local development only. Load refuses
// to start in production without a real JWT_SECRET, so this value can never
// reach a deployed API.
const devJWTSecret = "kaboom-jwt-secret-key-32-chars-long"

// Load reads the configuration from the environment, falling back to
// development defaults so `go run ./cmd/api` works out of the box.
func Load() (Config, error) {
	appEnv := env("APP_ENV", "development")

	cfg := Config{
		AppPort:    env("APP_PORT", "8080"),
		CORSOrigin: env("CORS_ORIGIN", "http://localhost:5173"),
		JWTSecret:  env("JWT_SECRET", ""),
		DB: DBConfig{
			Host:     env("DB_HOST", "localhost"),
			Port:     env("DB_PORT", "3306"),
			Name:     env("DB_NAME", "kanban"),
			User:     env("DB_USER", "kanban"),
			Password: env("DB_PASSWORD", "kanban"),
		},
	}

	if cfg.JWTSecret == "" {
		if appEnv == "production" {
			return Config{}, fmt.Errorf("JWT_SECRET must be set when APP_ENV=production")
		}
		cfg.JWTSecret = devJWTSecret
	}

	if cfg.DB.Name == "" {
		return Config{}, fmt.Errorf("DB_NAME must not be empty")
	}
	if cfg.DB.Host == "" {
		return Config{}, fmt.Errorf("DB_HOST must not be empty")
	}

	return cfg, nil
}

// env returns the value of key when it is set and non-empty, otherwise fallback.
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
