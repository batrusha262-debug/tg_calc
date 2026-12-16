package ledger

import (
	"testing"
	"time"
)

func TestAmount(t *testing.T) {
	for input, want := range map[string]int64{"0,01": 1, "1250.50": 125050, "100": 10000, "1,2": 120, "0": 0, "1.003": 0, "-1": 0, "1e2": 0, "1 000": 0, "": 0, "1.": 0, "9223372036854775808": 0} {
		if got := ParseAmount(input); got != want {
			t.Errorf("%q => %d, want %d", input, got, want)
		}
	}
	if Money(125050) != "1 250,50 ₽" {
		t.Fatal(Money(125050))
	}
}
func TestCalendar(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Kaliningrad")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 31, 23, 10, 0, 0, time.UTC).In(zone)
	for p, want := range map[string]string{"today": "04-01/04-02", "week": "03-26/04-02", "month": "04-01/05-01", "prev": "03-01/04-01"} {
		a, b := Period(now, p)
		if got := a.Format("01-02") + "/" + b.Format("01-02"); got != want || a.Hour() != 0 {
			t.Errorf("%s: %s", p, got)
		}
	}
}

func TestNegativeMoney(t *testing.T) {
	for n, want := range map[int64]string{-1: "−0,01 ₽", -10000: "−100 ₽", -125050: "−1 250,50 ₽", 0: "0 ₽"} {
		if got := Money(n); got != want {
			t.Errorf("%d: %s", n, got)
		}
	}
}
