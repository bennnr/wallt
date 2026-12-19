package config

import (
	"fmt"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"
)

type CookieSecureMode string

const (
	CookieSecureAuto  CookieSecureMode = "auto"
	CookieSecureTrue  CookieSecureMode = "true"
	CookieSecureFalse CookieSecureMode = "false"
)

type Config struct {
	Port          int
	DBPath        string
	UploadDir     string
	JWTSecret     string
	AdminEmail    string
	AdminPassword string
	AdminName     string
	CookieSecure  CookieSecureMode
	PublicBaseURL string
	BotAPIToken   string
	BotUsername   string

	LLMBaseURL     string
	LLMAPIKey      string
	LLMModel       string
	LLMVisionModel string
	LLMTimeout     time.Duration

	SeedOnEmpty bool
	Location    *time.Location
	TZ          string
}

func Load() (Config, error) {
	cfg := Config{
		Port:           envInt("PORT", 8080),
		DBPath:         envString("DB_PATH", "/data/wallt.db"),
		UploadDir:      envString("UPLOAD_DIR", "/data/uploads"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		AdminEmail:     os.Getenv("ADMIN_EMAIL"),
		AdminPassword:  os.Getenv("ADMIN_PASSWORD"),
		AdminName:      envString("ADMIN_NAME", "Owner"),
		CookieSecure:   CookieSecureMode(strings.ToLower(envString("COOKIE_SECURE", "auto"))),
		PublicBaseURL:  envString("PUBLIC_BASE_URL", "http://localhost:8088"),
		BotAPIToken:    os.Getenv("BOT_API_TOKEN"),
		BotUsername:    envString("BOT_USERNAME", "wallt_bot"),
		LLMBaseURL:     os.Getenv("LLM_BASE_URL"),
		LLMAPIKey:      os.Getenv("LLM_API_KEY"),
		LLMModel:       envString("LLM_MODEL", "google/gemma-4-26B-A4B-it"),
		LLMVisionModel: envString("LLM_VISION_MODEL", "PaddleOCR-VL"),
		LLMTimeout:     envDuration("LLM_TIMEOUT", 60*time.Second),
		SeedOnEmpty:    envBool("SEED_ON_EMPTY", true),
		TZ:             envString("TZ", "Asia/Jakarta"),
	}

	loc, err := time.LoadLocation(cfg.TZ)
	if err != nil {
		loc = time.UTC
		cfg.TZ = "UTC"
	}
	cfg.Location = loc

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("PORT must be between 1 and 65535")
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return fmt.Errorf("DB_PATH is required")
	}
	if strings.TrimSpace(c.UploadDir) == "" {
		return fmt.Errorf("UPLOAD_DIR is required")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 bytes")
	}
	if _, err := mail.ParseAddress(c.AdminEmail); err != nil {
		return fmt.Errorf("ADMIN_EMAIL must be a valid email address")
	}
	if len(c.AdminPassword) < 8 {
		return fmt.Errorf("ADMIN_PASSWORD must be at least 8 characters")
	}
	if strings.TrimSpace(c.BotAPIToken) == "" {
		return fmt.Errorf("BOT_API_TOKEN is required")
	}
	switch c.CookieSecure {
	case CookieSecureAuto, CookieSecureTrue, CookieSecureFalse:
	default:
		return fmt.Errorf("COOKIE_SECURE must be auto, true, or false")
	}
	if c.LLMTimeout <= 0 {
		return fmt.Errorf("LLM_TIMEOUT must be positive")
	}
	if c.Location == nil {
		return fmt.Errorf("TZ is invalid")
	}
	return nil
}

func (c Config) CookieSecureFor(isHTTPS bool) bool {
	switch c.CookieSecure {
	case CookieSecureTrue:
		return true
	case CookieSecureFalse:
		return false
	default:
		return isHTTPS
	}
}

func envString(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
