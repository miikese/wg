// Command migrate applies embedded SQL migrations without Docker.
package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/project-mission/project-mission/server/migrations"
)

func main() {
	down := flag.Bool("down", false, "roll back one migration")
	flag.Parse()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://mission:mission@localhost:5432/mission?sslmode=disable"
	}
	if err := migrations.Apply(databaseURL, *down); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations complete")
}
