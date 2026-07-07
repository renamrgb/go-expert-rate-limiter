package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	MaxRequestsPerSecondIP    int
	MaxRequestsPerSecondToken int
	BlockDurationSeconds      int
	RedisHost                 string
	RedisPort                 string
	RedisPassword             string
}

func Load() *Config {
	_ = godotenv.Load()

	return &Config{
		MaxRequestsPerSecondIP:    getEnvInt("MAX_REQUESTS_PER_SECOND_IP", 10),
		MaxRequestsPerSecondToken: getEnvInt("MAX_REQUESTS_PER_SECOND_TOKEN", 100),
		BlockDurationSeconds:      getEnvInt("BLOCK_DURATION_SECONDS", 300),
		RedisHost:                 getEnv("REDIS_HOST", "localhost"),
		RedisPort:                 getEnv("REDIS_PORT", "6379"),
		RedisPassword:             getEnv("REDIS_PASSWORD", ""),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}
