package bot

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/ledger"
)

func TestBudgetWidget(t *testing.T) {
	var buf bytes.Buffer
	writer, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.Write([]byte(widgetHTML)); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > 4096 || len(widgetHTML) > 32768 {
		t.Fatalf("widget too large %d", buf.Len())
	}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.FixedZone("UTC+2", 7200))
	var rows []ledger.Entry
	for _, item := range []struct {
		day            int
		person, amount int64
		key            string
	}{
		{0, 7, 125050, "food"}, {0, 8, 89000, "cafe"}, {1, 7, 442000, "home"}, {2, 8, 259900, "transport"}, {3, 8, 328000, "food"}, {4, 7, 653000, "food"}, {7, 8, 380000, "cafe"}, {9, 7, 749000, "home"}, {10, 8, 782000, "food"}, {11, 7, 200000, "fun"}, {12, 8, 353000, "health"}, {13, 8, 100000, "other"},
		{0, 7, 560000, "in_work"}, {2, 8, 950000, "in_bonus"}, {7, 7, 6200000, "in_salary"}, {8, 8, 1500000, "in_salary"},
	} {
		rows = append(rows, ledger.Entry{User: item.person, Amount: item.amount, At: now.AddDate(0, 0, -item.day), Category: item.key})
	}
	d := newDashboard(now, rows, 7, "Партнёр")
	if d.Periods[0].Total != [2]int64{214050, 560000} || d.Periods[0].Mine != [2]int64{125050, 560000} {
		t.Fatal("mixed totals", d)
	}
	if d.Periods[0].Curve != nil || len(d.Periods[1].Curve[0]) != 7 || len(d.Periods[2].Curve[1]) != 17 {
		t.Fatal("wrong chart length")
	}
	from, to := ledger.Period(now, "month")
	for i, in := range []bool{false, true} {
		s := summarize(rows, from, to, 7, "all", in)
		if s.totals.sum() != d.Periods[2].Total[i] || s.totals[0] != d.Periods[2].Mine[i] {
			t.Fatal("chart and widget disagree")
		}
		var cumulative int64
		for day, point := range d.Periods[2].Curve[i] {
			cumulative += s.days[day].sum()
			if point != int((100*cumulative+s.totals.sum()/2)/s.totals.sum()) {
				t.Fatal("incorrect cumulative value", day, point)
			}
		}
		other := summarize(rows, from, to, 7, "other", in)
		if other.totals[0] != 0 || other.totals[1] != s.totals[1] {
			t.Fatal("filter mismatch")
		}
		if path := os.Getenv("BUDGET_PREVIEW"); path != "" && !in {
			img, err := s.chart("Вы", "Партнёр")
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path+"/report.png", img, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	data, err := json.Marshal(d)
	if err != nil || len(data) > 1024 || strings.Contains(string(data), "request_id") {
		t.Fatal("invalid widget state", err)
	}
	t.Log("widget bytes", buf.Len(), "state", len(data))
	if path := os.Getenv("BUDGET_PREVIEW"); path != "" {
		if err := os.WriteFile(path+"/data.json", data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
