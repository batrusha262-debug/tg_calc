package main

import (
	"log/slog"
	"os"

	"github.com/batrusha262-debug/tg_calc/internal/application"
)

func main() {
	if err := application.Run(); err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
}
