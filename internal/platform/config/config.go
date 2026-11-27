package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Config holds 12-factor configuration loaded from environment variables.
type Config struct {
	APIAddr                  string
	IngestAddr               string
	DatabaseURL              string
	DatabaseMigrateURL       string
	RedisAddr                string
	RedisPassword            string
	FirebaseProjectID        string
	FirebaseAuthEmulatorHost string
	AnthropicAPIKey          string
	AIDefaultModel           string
	AIMonthlyBudgetUSD       float64
	IPHashSalt               string
	CORSAllowedOrigins       []string
	LogLevel                 string
}

// Load reads configuration from environment variables (falling back to local .env if present).
func Load() Config {
	loadDotEnv(".env")
	loadDotEnv("../../.env")
	budget, err := strconv.ParseFloat(getEnv("AI_MONTHLY_BUDGET_USD", "100"), 64)
	if err != nil {
		budget = 100
	}
	originsRaw := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return Config{
		APIAddr:                  getEnv("API_ADDR", ":8080"),
		IngestAddr:               getEnv("INGEST_ADDR", ":8081"),
		DatabaseURL:              getEnv("DATABASE_URL", "postgres://leadpulse_app:leadpulse_app_dev@localhost:5432/leadpulse?sslmode=disable"),
		DatabaseMigrateURL:       getEnv("DATABASE_MIGRATE_URL", "postgres://leadpulse_owner:leadpulse_owner_dev@localhost:5432/leadpulse?sslmode=disable"),
		RedisAddr:                getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:            os.Getenv("REDIS_PASSWORD"),
		FirebaseProjectID:        getEnv("FIREBASE_PROJECT_ID", "leadpulse-local"),
		FirebaseAuthEmulatorHost: os.Getenv("FIREBASE_AUTH_EMULATOR_HOST"),
		AnthropicAPIKey:          os.Getenv("ANTHROPIC_API_KEY"),
		AIDefaultModel:           getEnv("AI_DEFAULT_MODEL", "claude-sonnet-4-20250514"),
		AIMonthlyBudgetUSD:       budget,
		IPHashSalt:               getEnv("IP_HASH_SALT", "dev-local-salt-change-in-prod"),
		CORSAllowedOrigins:       origins,
		LogLevel:                 getEnv("LOG_LEVEL", "info"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path) // #nosec G304 -- fixed local config filename
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.Trim(strings.TrimSpace(v), `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}
