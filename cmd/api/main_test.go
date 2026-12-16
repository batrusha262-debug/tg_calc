package main

import "testing"

func TestConfiguration(t *testing.T) {
	for k, v := range map[string]string{
		"DATABASE_URL":   "postgres://test@localhost/test?sslmode=disable",
		"TELEGRAM_TOKEN": "111:sample", "BOT_USERNAME": "calc_test_bot", "WEBHOOK_SECRET": "01234567890123456789012345678901",
		"USER_1_ID": "", "USER_2_ID": "", "VERCEL": "", "FAMILY_TZ": "", "USER_1_NAME": "", "USER_2_NAME": "",
	} {
		t.Setenv(k, v)
	}
	c, err := load()
	if err != nil || c.ids != [2]int64{} {
		t.Fatal("bootstrap must deny family access", err)
	}
	t.Setenv("USER_1_ID", "100")
	if _, err = load(); err == nil {
		t.Fatal("accepted one id")
	}
	t.Setenv("USER_2_ID", "100")
	if _, err = load(); err == nil {
		t.Fatal("accepted duplicate ids")
	}
	t.Setenv("USER_2_ID", "200")
	c, err = load()
	if err != nil || c.ids[1] != 200 || c.zone.String() != "Europe/Kaliningrad" {
		t.Fatal("valid config rejected", err)
	}
	t.Setenv("VERCEL", "1")
	if _, err = load(); err == nil {
		t.Fatal("accepted unsafe production connection")
	}
}
