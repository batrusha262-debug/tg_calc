package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/batrusha262-debug/tg_calc/internal/bot"
	"github.com/batrusha262-debug/tg_calc/internal/postgres"
	"github.com/batrusha262-debug/tg_calc/internal/server"
)

type config struct {
	dsn, token, username, secret string
	ids                          [2]int64
	names                        [2]string
	zone                         *time.Location
}

func load() (config, error) {
	c := config{dsn: os.Getenv("DATABASE_URL"), token: os.Getenv("TELEGRAM_TOKEN"), username: os.Getenv("BOT_USERNAME"), secret: os.Getenv("WEBHOOK_SECRET")}
	u, err := url.Parse(c.dsn)
	if err != nil || u.Host == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return c, errors.New("invalid DATABASE_URL")
	}
	if os.Getenv("VERCEL") != "" && u.Query().Get("sslmode") != "verify-full" {
		return c, errors.New("DATABASE_URL requires sslmode=verify-full")
	}
	if !regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`).MatchString(c.token) || !regexp.MustCompile(`(?i)^[a-z][a-z0-9_]{1,28}bot$`).MatchString(c.username) {
		return c, errors.New("invalid TELEGRAM_TOKEN or BOT_USERNAME")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{32,256}$`).MatchString(c.secret) {
		return c, errors.New("invalid WEBHOOK_SECRET")
	}
	for i := range 2 {
		key := fmt.Sprintf("USER_%d_", i+1)
		if raw := os.Getenv(key + "ID"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				return c, fmt.Errorf("invalid %sID", key)
			}
			c.ids[i] = id
		}
		name := strings.TrimSpace(os.Getenv(key + "NAME"))
		if name == "" {
			name = "Партнёр"
		}
		if utf8.RuneCountInString(name) > 16 || strings.ContainsAny(name, "\r\n") {
			return c, fmt.Errorf("invalid %sNAME", key)
		}
		c.names[i] = name
	}
	if c.ids != [2]int64{} && (c.ids[0] == c.ids[1] || c.ids[0] == 0 || c.ids[1] == 0) {
		return c, errors.New("configure two distinct Telegram IDs or leave both empty for /id")
	}
	zone := os.Getenv("FAMILY_TZ")
	if zone == "" {
		zone = "Europe/Kaliningrad"
	}
	c.zone, err = time.LoadLocation(zone)
	if err != nil {
		return c, errors.New("invalid FAMILY_TZ")
	}
	return c, nil
}

func run() error {
	c, err := load()
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	store, err := postgres.Open(context.Background(), c.dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer store.Close()
	hook := bot.New(store, c.ids, c.names, c.zone, c.token, c.secret)
	if host := os.Getenv("VERCEL_PROJECT_PRODUCTION_URL"); host != "" {
		hook.AppURL = "https://" + host + "/app"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := http.Server{Addr: ":" + port, Handler: server.New(store, c.username, c.ids, hook, server.MiniApp{Token: c.token, Zone: c.zone, Names: c.names}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second}
	if err = srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
}
