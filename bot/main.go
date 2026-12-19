package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"wallt/bot/internal/api"
	"wallt/bot/internal/bot"
	"wallt/bot/internal/config"
	"wallt/bot/internal/telegram"
)

func main() {
	logger := log.New(os.Stdout, "wallt-bot ", log.LstdFlags|log.LUTC)

	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("configuration error: %v", err)
	}

	apiClient := api.NewClient(cfg.APIBaseURL, cfg.BotAPIToken)
	telegramClient := telegram.NewClient(cfg.BotToken, logger)
	app := bot.New(cfg, apiClient, telegramClient, logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Printf("stopped with error: %v", err)
		os.Exit(1)
	}
}
