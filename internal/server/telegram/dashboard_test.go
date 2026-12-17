package telegram

import (
	"strings"
	"testing"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
)

func TestBudgetSummary(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.FixedZone("UTC+2", 7200))
	var rows []entity.Entry
	for _, item := range []struct {
		day            int
		person, amount int64
		key            string
	}{
		{0, 7, 125050, "food"}, {0, 8, 89000, "cafe"}, {1, 7, 442000, "home"}, {2, 8, 259900, "transport"}, {3, 8, 328000, "food"}, {4, 7, 653000, "food"}, {7, 8, 380000, "cafe"}, {9, 7, 749000, "home"}, {10, 8, 782000, "food"}, {11, 7, 200000, "fun"}, {12, 8, 353000, "health"}, {13, 8, 100000, "other"},
		{0, 7, 560000, "in_work"}, {2, 8, 950000, "in_bonus"}, {7, 7, 6200000, "in_salary"}, {8, 8, 1500000, "in_salary"},
	} {
		rows = append(rows, entity.Entry{User: item.person, Amount: item.amount, At: now.AddDate(0, 0, -item.day), Category: item.key})
	}
	text := menuText(now, rows)
	if !strings.Contains(text, "Сегодня · 3 459,50 ₽") {
		t.Fatal("mixed totals", text)
	}
	from, to := rule.Period(now, "month")
	for i, in := range []bool{false, true} {
		s := summarize(rows, from, to, 7, "all", in)
		if s.totals.sum() != ([2]int64{4460950, 9210000})[i] || s.totals[0] != ([2]int64{2169050, 6760000})[i] || !strings.Contains(text, rule.Money(s.totals.sum())) {
			t.Fatal("chart and menu disagree")
		}
		other := summarize(rows, from, to, 7, "other", in)
		if other.totals[0] != 0 || other.totals[1] != s.totals[1] {
			t.Fatal("filter mismatch")
		}
	}
}
