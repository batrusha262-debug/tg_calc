package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

type Config struct {
	DSN, Token, Username, Secret string
	IDs                          [2]int64
	Names                        [2]string
	Zone                         *time.Location
}

func Load() (Config, error) {
	c := Config{DSN: os.Getenv("DATABASE_URL"), Token: os.Getenv("TELEGRAM_TOKEN"), Username: os.Getenv("BOT_USERNAME"), Secret: os.Getenv("WEBHOOK_SECRET")}
	u, err := url.Parse(c.DSN)
	if err != nil || u.Host == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return c, errors.New("invalid DATABASE_URL")
	}
	if os.Getenv("VERCEL") != "" && u.Query().Get("sslmode") != "verify-full" {
		return c, errors.New("DATABASE_URL requires sslmode=verify-full")
	}
	if !regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`).MatchString(c.Token) || !regexp.MustCompile(`(?i)^[a-z][a-z0-9_]{1,28}bot$`).MatchString(c.Username) {
		return c, errors.New("invalid TELEGRAM_TOKEN or BOT_USERNAME")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{32,256}$`).MatchString(c.Secret) {
		return c, errors.New("invalid WEBHOOK_SECRET")
	}
	for i := range 2 {
		key := fmt.Sprintf("USER_%d_", i+1)
		if raw := os.Getenv(key + "ID"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				return c, fmt.Errorf("invalid %sID", key)
			}
			c.IDs[i] = id
		}
		name := strings.TrimSpace(os.Getenv(key + "NAME"))
		if name == "" {
			name = "Партнёр"
		}
		if utf8.RuneCountInString(name) > 16 || strings.ContainsAny(name, "\r\n") {
			return c, fmt.Errorf("invalid %sNAME", key)
		}
		c.Names[i] = name
	}
	if c.IDs != [2]int64{} && (c.IDs[0] == c.IDs[1] || c.IDs[0] == 0 || c.IDs[1] == 0) {
		return c, errors.New("configure two distinct Telegram IDs or leave both empty for /id")
	}
	zone := os.Getenv("FAMILY_TZ")
	if zone == "" {
		zone = "Europe/Kaliningrad"
	}
	c.Zone, err = time.LoadLocation(zone)
	if err != nil {
		return c, errors.New("invalid FAMILY_TZ")
	}
	return c, nil
}
