package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort          string
	AuthServiceAddr  string
	AuditServiceAddr string
	WarehouseApiUrl  string
	JWTSecret        string
}

func LoadConfig() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system environment variables")
	}

	return &Config{
		AppPort:          getEnv("APP_PORT", "4000"),
		AuthServiceAddr:  getEnv("AUTH_SERVICE_ADDR", "localhost:50051"),
		AuditServiceAddr: getEnv("AUDIT_SERVICE_ADDR", "localhost:50052"),
		WarehouseApiUrl:  getEnv("WAREHOUSE_API_URL", "http://localhost:8080"),
		JWTSecret:        getEnv("JWT_SECRET", "rahasia-super-aman"),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
