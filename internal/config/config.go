package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	Host           string
	Port           string
	SecretKey      string
	DatabaseURL    string
	MinIOEndpoint  string
	MinIOAccessKey string
	MinIOSecretKey string
	MinIOBucket    string
	MinIOUseSSL    bool
	MinIOEnabled   bool
	AdminUsername  string
	AdminPassword  string
	AdminName      string
}

// Load reads .env (if present) and populates Config from environment variables.
func Load() Config {
	_ = godotenv.Load()

	useSSL, _ := strconv.ParseBool(getEnv("MINIO_USE_SSL", "false"))
	minioEnabled, err := strconv.ParseBool(getEnv("MINIO_ENABLED", "true"))
	if err != nil {
		minioEnabled = true
	}

	return Config{
		Host:           getEnv("HOST", "0.0.0.0"),
		Port:           getEnv("PORT", "3000"),
		SecretKey:      getEnv("SECRETKEY", "THISISMYSECRET"),
		DatabaseURL:    getEnv("DATABASE_URL", ""),
		MinIOEndpoint:  getEnv("MINIO_ENDPOINT", "localhost:9000"),
		MinIOAccessKey: getEnv("MINIO_ACCESS_KEY", "minioadmin"),
		MinIOSecretKey: getEnv("MINIO_SECRET_KEY", "minioadmin"),
		MinIOBucket:    getEnv("MINIO_BUCKET", "nicklibrary"),
		MinIOUseSSL:    useSSL,
		MinIOEnabled:   minioEnabled,
		AdminUsername:  getEnv("ADMIN_USERNAME", "admin"),
		AdminPassword:  getEnv("ADMIN_PASSWORD", "Admin123"),
		AdminName:      getEnv("ADMIN_NAME", "Administrator"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
