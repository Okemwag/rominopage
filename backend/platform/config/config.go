package config

import (
	"log"
	"strings"

	"github.com/spf13/viper"
)

// Config holds shared configuration values for backend services.
// It is intentionally small and can be extended per service as needed.
type Config struct {
	Env          string
	HTTPAddr     string
	PostgresURL  string
	RedisAddr    string
	KafkaBrokers []string
	APIKeySecret string
	APIKeySecretLegacy string
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
}

func Load() Config {
	v := viper.New()
	v.SetEnvPrefix("ROMINO")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	v.SetDefault("ENV", "development")
	v.SetDefault("HTTP_ADDR", ":8080")

	cfg := Config{
		Env:         v.GetString("ENV"),
		HTTPAddr:    v.GetString("HTTP_ADDR"),
		PostgresURL: v.GetString("DATABASE_URL"),
		RedisAddr:   v.GetString("REDIS_ADDR"),
		APIKeySecret: v.GetString("API_KEY_SECRET"),
		APIKeySecretLegacy: v.GetString("API_KEY_SECRET_LEGACY"),
		GoogleClientID:     v.GetString("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: v.GetString("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL:  v.GetString("GOOGLE_REDIRECT_URL"),
	}

	if brokers := v.GetString("KAFKA_BROKERS"); brokers != "" {
		cfg.KafkaBrokers = strings.Split(brokers, ",")
	}

	if cfg.PostgresURL == "" {
		log.Println("warning: ROMINO_DATABASE_URL is not set")
	}

	if cfg.APIKeySecret == "" {
		log.Println("warning: API_KEY_SECRET is not set; API key HMAC will be weaker")
	}

	if (cfg.GoogleClientID == "" && (cfg.GoogleClientSecret != "" || cfg.GoogleRedirectURL != "")) ||
		(cfg.GoogleClientID != "" && (cfg.GoogleClientSecret == "" || cfg.GoogleRedirectURL == "")) {
		log.Println("warning: Partial Google OAuth config detected; GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, and GOOGLE_REDIRECT_URL must all be set for Google SSO to work")
	}

	return cfg
}

