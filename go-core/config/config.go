package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	DBHost            string
	DBPort            string
	DBUser            string
	DBPassword        string
	DBName            string
	DBMaxConns        int32
	DBMinConns        int32
	DBConnTimeout     time.Duration
	DBMaxConnLifetime time.Duration
	DBMaxConnIdleTime time.Duration

	JavaAPIURL               string
	JavaHTTPMaxIdleConns     int
	JavaHTTPMaxIdlePerHost   int
	JavaHTTPIdleTimeout      time.Duration
	JavaHTTPTimeout          time.Duration
	JavaHTTPMaxRetryAttempts int
	JavaHTTPRetryBackoff     time.Duration

	EmailAPIURL      string
	EmailAPIKey      string
	DutyOfficerEmail string
	EmailTimeout     time.Duration

	ServerPort string
	RateLimit  int
}

func Load() *Config {
	return &Config{
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBPort:            getEnv("DB_PORT", "5432"),
		DBUser:            getEnv("DB_USER", "customs"),
		DBPassword:        getEnv("DB_PASSWORD", "customs123"),
		DBName:            getEnv("DB_NAME", "customs_db"),
		DBMaxConns:        getEnvInt32("DB_MAX_CONNS", 400),
		DBMinConns:        getEnvInt32("DB_MIN_CONNS", 50),
		DBConnTimeout:     getEnvDuration("DB_CONN_TIMEOUT", 3*time.Second),
		DBMaxConnLifetime: getEnvDuration("DB_MAX_CONN_LIFETIME", 30*time.Minute),
		DBMaxConnIdleTime: getEnvDuration("DB_MAX_CONN_IDLE_TIME", 10*time.Minute),

		JavaAPIURL:               getEnv("JAVA_API_URL", "http://localhost:8081"),
		JavaHTTPMaxIdleConns:     getEnvInt("JAVA_HTTP_MAX_IDLE_CONNS", 200),
		JavaHTTPMaxIdlePerHost:   getEnvInt("JAVA_HTTP_MAX_IDLE_PER_HOST", 100),
		JavaHTTPIdleTimeout:      getEnvDuration("JAVA_HTTP_IDLE_TIMEOUT", 90*time.Second),
		JavaHTTPTimeout:          getEnvDuration("JAVA_HTTP_TIMEOUT", 15*time.Second),
		JavaHTTPMaxRetryAttempts: getEnvInt("JAVA_HTTP_MAX_RETRY", 3),
		JavaHTTPRetryBackoff:     getEnvDuration("JAVA_HTTP_RETRY_BACKOFF", 100*time.Millisecond),

		EmailAPIURL:      getEnv("EMAIL_API_URL", "http://localhost:8082/api/v1/email"),
		EmailAPIKey:      getEnv("EMAIL_API_KEY", "email-api-key-123"),
		DutyOfficerEmail: getEnv("DUTY_OFFICER_EMAIL", "duty.officer@customs.gov.cn"),
		EmailTimeout:     getEnvDuration("EMAIL_TIMEOUT", 5*time.Second),

		ServerPort: getEnv("SERVER_PORT", "8080"),
		RateLimit:  getEnvInt("RATE_LIMIT", 2000),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvInt32(key string, defaultValue int32) int32 {
	if value, exists := os.LookupEnv(key); exists {
		if intValue, err := strconv.ParseInt(value, 10, 32); err == nil {
			return int32(intValue)
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}

