package application

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/config"
	"github.com/batrusha262-debug/tg_calc/internal/infrastructure/persistence"
	"github.com/batrusha262-debug/tg_calc/internal/server"
	"github.com/batrusha262-debug/tg_calc/internal/server/telegram"
)

func Run() error {
	c, err := config.Load()
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	store, err := persistence.Open(context.Background(), c.DSN)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer store.Close()
	hook := telegram.New(store, c.IDs, c.Names, c.Zone, c.Token, c.Secret)
	if host := os.Getenv("VERCEL_PROJECT_PRODUCTION_URL"); host != "" {
		hook.AppURL = "https://" + host + "/app"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	mini := server.MiniApp{Token: c.Token, Zone: c.Zone, Names: c.Names}
	srv := http.Server{
		Addr: ":" + port, Handler: server.New(store, c.Username, c.IDs, hook, mini),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second,
	}
	if err = srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}
	return nil
}
