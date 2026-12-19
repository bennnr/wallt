package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPIBaseURL   = "http://api:8080"
	defaultPublicURL    = "http://localhost:8088"
	defaultTimezoneName = "Asia/Jakarta"
)

type Config struct {
	BotToken      string
	APIBaseURL    string
	BotAPIToken   string
	PublicBaseURL string
	OCR           bool
	STT           bool
	WhisperBin    string
	WhisperModel  string
	FFmpegBin     string
	Timezone      string
	Location      *time.Location
}

func Load() (Config, error) {
	cfg := Config{
		BotToken:      strings.TrimSpace(os.Getenv("BOT_TOKEN")),
		APIBaseURL:    envOrDefault("API_BASE_URL", defaultAPIBaseURL),
		BotAPIToken:   strings.TrimSpace(os.Getenv("BOT_API_TOKEN")),
		PublicBaseURL: envOrDefault("PUBLIC_BASE_URL", defaultPublicURL),
		OCR:           true,
		STT:           true,
		WhisperBin:    envOrDefault("WHISPER_BIN", "whisper-cli"),
		WhisperModel:  envOrDefault("WHISPER_MODEL", "/opt/whisper/ggml-base-q5_1.bin"),
		FFmpegBin:     envOrDefault("FFMPEG_BIN", "ffmpeg"),
		Timezone:      envOrDefault("TZ", defaultTimezoneName),
	}

	if cfg.BotToken == "" {
		return cfg, fmt.Errorf("BOT_TOKEN is required")
	}
	if cfg.BotAPIToken == "" {
		return cfg, fmt.Errorf("BOT_API_TOKEN is required")
	}

	if raw := strings.TrimSpace(os.Getenv("OCR_ENABLED")); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return cfg, fmt.Errorf("OCR_ENABLED must be a boolean")
		}
		cfg.OCR = enabled
	}
	if raw := strings.TrimSpace(os.Getenv("STT_ENABLED")); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return cfg, fmt.Errorf("STT_ENABLED must be a boolean")
		}
		cfg.STT = enabled
	}

	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	cfg.PublicBaseURL = strings.TrimRight(cfg.PublicBaseURL, "/")
	if err := validateBaseURL("API_BASE_URL", cfg.APIBaseURL); err != nil {
		return cfg, err
	}
	if err := validateBaseURL("PUBLIC_BASE_URL", cfg.PublicBaseURL); err != nil {
		return cfg, err
	}

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return cfg, fmt.Errorf("invalid TZ %q: %w", cfg.Timezone, err)
	}
	cfg.Location = loc
	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func validateBaseURL(name, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", name)
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%s must be an http(s) URL", name)
	}
	return nil
}
