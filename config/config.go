package config

import "os"

type Config struct {
    Port      string
    DatabaseURL string
    JWTSecret string
}

func Load() *Config {
    return &Config{
        Port:        getEnv("PORT", "8080"),
        DatabaseURL: getEnv("DATABASE_URL", "postgres://localhost:5432/seend?sslmode=disable"),
        JWTSecret:   getEnv("JWT_SECRET", "seend-secret-key-2024"),
    }
}

func getEnv(key, def string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return def
}
