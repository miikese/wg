// Command bot runs authenticated wandering clients against the realtime gateway.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/project-mission/project-mission/server/internal/bot"
)

func main() {
	if err := run(); err != nil {
		slog.Error("bot load failed", "error", err)
		os.Exit(1)
	}
}
func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
func run() error {
	count, err := strconv.Atoi(env("BOT_COUNT", "100"))
	if err != nil {
		return fmt.Errorf("BOT_COUNT: %w", err)
	}
	duration, err := time.ParseDuration(env("BOT_DURATION", "60s"))
	if err != nil {
		return fmt.Errorf("BOT_DURATION: %w", err)
	}
	compression, err := strconv.ParseBool(env("BOT_COMPRESSION", "false"))
	if err != nil {
		return fmt.Errorf("BOT_COMPRESSION: %w", err)
	}
	groupMission, err := strconv.ParseBool(env("BOT_GROUP", "false"))
	if err != nil {
		return fmt.Errorf("BOT_GROUP: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg := bot.Config{Compression: compression, URL: env("BOT_URL", "http://localhost:8080"), Zone: env("BOT_ZONE", "hub"), Count: count, Duration: duration, Prefix: os.Getenv("BOT_PREFIX"), Password: os.Getenv("BOT_PASSWORD")}
	if missionID := os.Getenv("BOT_MISSION"); missionID != "" {
		if groupMission {
			report, missionErr := bot.RunGroup(ctx, cfg, missionID, logger)
			if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
				return err
			}
			return missionErr
		}
		if mode := os.Getenv("BOT_PARTNER"); mode != "" {
			report, missionErr := bot.RunPartner(ctx, cfg, missionID, mode, logger)
			if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
				return err
			}
			return missionErr
		}
		report, missionErr := bot.RunSolo(ctx, cfg, missionID, logger)
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			return err
		}
		return missionErr
	}
	report, loadErr := bot.Run(ctx, cfg, logger)
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		return err
	}
	return loadErr
}
