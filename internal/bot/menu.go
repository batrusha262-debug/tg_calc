package bot

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/ledger"
)

//go:embed budget.html
var widgetHTML string

func navigation() [][]button {
	return [][]button{{{"Сводка", "menu"}, {"Мои операции", "last"}}}
}

func (b *Bot) otherName(user int64) string {
	if user == b.ids[1] {
		return b.names[0]
	}
	return b.names[1]
}

var menuPeriods = [...]string{"today", "week", "month"}

type periodData struct {
	Range      string   `json:"range"`
	Curve      [][]int  `json:"curve,omitempty"`
	Categories []int64  `json:"c"`
	Mine       [2]int64 `json:"m"`
	Total      [2]int64 `json:"t"`
}

type dashboard struct {
	Labels  []string      `json:"labels"`
	Split   int           `json:"split"`
	Other   string        `json:"other"`
	Date    string        `json:"date"`
	Periods [3]periodData `json:"periods"`
}

// Only aggregates belong in the message's private chat_data. The HTML is identical for both users.
func newDashboard(now time.Time, rows []ledger.Entry, user int64, other string) dashboard {
	d := dashboard{Date: now.Format("02.01"), Other: other}
	var keys []string
	for k := range ledger.Categories {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	// Expenses first, then income, with a stable index for all three periods.
	index := make(map[string]int, len(keys))
	for _, income := range []bool{false, true} {
		for _, k := range keys {
			if (ledger.Entry{Category: k}).Income() != income {
				continue
			}
			index[k] = len(d.Labels)
			d.Labels = append(d.Labels, ledger.Categories[k])
		}
		if !income {
			d.Split = len(d.Labels)
		}
	}
	_, tomorrow := ledger.Period(now, "today")
	for i, key := range menuPeriods {
		start, _ := ledger.Period(now, key)
		p := &d.Periods[i]
		days := dayIndices(start, tomorrow)
		p.Range = d.Date
		if len(days) > 1 {
			p.Range = start.Format("02.01") + " — " + d.Date
		}
		daily := make([][2]int64, len(days))
		p.Categories = make([]int64, len(keys))
		for _, e := range rows {
			offset, ok := days[e.At.In(now.Location()).Format(time.DateOnly)]
			if !ok {
				continue
			}
			flow := 0
			if e.Income() {
				flow = 1
			}
			p.Categories[index[e.Category]] += e.Amount
			p.Total[flow] += e.Amount
			daily[offset][flow] += e.Amount
			if e.User == user {
				p.Mine[flow] += e.Amount
			}
		}
		// Only the graph needs relative coordinates. Currency totals stay in kopecks.
		if len(days) > 1 {
			p.Curve = make([][]int, 2)
			for flow, total := range p.Total {
				if total == 0 {
					continue
				}
				var sum int64
				for _, day := range daily {
					sum += day[flow]
					p.Curve[flow] = append(p.Curve[flow], int(100*float64(sum)/float64(total)+0.5))
				}
			}
		}
	}
	return d
}

func (d dashboard) text() string {
	var text strings.Builder
	fmt.Fprintf(&text, "Семейный бюджет · %s\n", d.Date)
	for i, p := range d.Periods {
		fmt.Fprintf(&text, "\n%s · %s\nРасходы %s  /  Доходы %s\n", periodNames[menuPeriods[i]], ledger.Money(p.Total[1]-p.Total[0]), ledger.Money(p.Total[0]), ledger.Money(p.Total[1]))
	}
	return text.String()
}

func (b *Bot) menu(ctx context.Context, user, messageID int64) error {
	now := time.Now().In(b.zone)
	week, tomorrow := ledger.Period(now, "week")
	from, _ := ledger.Period(now, "month")
	if week.Before(from) {
		from = week
	}
	rows, err := b.db.Range(ctx, b.ids, from, tomorrow)
	if err != nil {
		return fmt.Errorf("load menu: %w", err)
	}
	d := newDashboard(now, rows, user, b.otherName(user))
	data, err := json.Marshal(d)
	if err == nil && len(data) > 1024 {
		// Keep the totals and breakdown interactive if the daily series cannot fit.
		for i := range d.Periods {
			d.Periods[i].Curve = nil
		}
		data, err = json.Marshal(d)
	}
	if err != nil {
		return fmt.Errorf("encode budget: %w", err)
	}
	keys := [][]button{
		{{"График расходов", "show:month"}, {"График доходов", "income"}},
		{{"Мои операции", "last"}, {"Обновить", "refresh"}},
	}
	if len(data) <= 1024 {
		payload := map[string]any{"chat_id": user, "chat_data": string(data)}
		method := "sendWidget"
		if messageID == 0 {
			payload["html"] = widgetHTML
			payload["protect_content"] = true
			payload["reply_markup"] = keyboard{keys}
		} else {
			method = "editMessageWidgetData"
			payload["message_id"] = messageID
		}
		if err = b.call(ctx, method, payload); !errors.Is(err, errRejected) {
			return err
		}
	}
	slog.WarnContext(ctx, "using text summary", "widget_bytes", len(data))
	// Works on deployments without widget support and for older text menus.
	return b.send(ctx, user, d.text(), keys)
}
