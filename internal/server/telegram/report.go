package telegram

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
)

var periodNames = map[string]string{"today": "Сегодня", "week": "7 дней", "month": "Месяц", "prev": "Прошлый месяц"}

type amounts [2]int64

func (a amounts) sum() int64 { return a[0] + a[1] }

type summary struct {
	totals     amounts
	categories map[string]amounts
	titles     map[string]string
	order      []string
	days       []amounts
	from       time.Time
	income     bool
	filter     string
}

func dayIndices(from, to time.Time) map[string]int {
	days := make(map[string]int)
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		days[d.Format(time.DateOnly)] = len(days)
	}
	return days
}

func summarize(rows []entity.Entry, from, to time.Time, user int64, filter string, income bool) summary {
	s := summary{from: from, income: income, filter: filter, categories: make(map[string]amounts), titles: make(map[string]string)}
	dayIndex := dayIndices(from, to)
	s.days = make([]amounts, len(dayIndex))
	for _, e := range rows {
		if e.Income() != income || e.At.Before(from) || !e.At.Before(to) {
			continue
		}
		i := 0
		if e.User != user {
			i = 1
		}
		if (filter == "me" && i == 1) || (filter == "other" && i == 0) {
			continue
		}
		s.totals[i] += e.Amount
		cat := s.categories[e.Category]
		cat[i] += e.Amount
		s.categories[e.Category] = cat
		s.titles[e.Category] = e.CategoryTitle
		day := dayIndex[e.At.In(from.Location()).Format(time.DateOnly)]
		s.days[day][i] += e.Amount
	}
	for key := range s.categories {
		s.order = append(s.order, key)
	}
	sort.Slice(s.order, func(i, j int) bool {
		a, c := s.order[i], s.order[j]
		if s.categories[a].sum() == s.categories[c].sum() {
			return a < c
		}
		return s.categories[a].sum() > s.categories[c].sum()
	})
	// Bound both the PNG height and the 1024-character Telegram caption.
	const maxRows = 10
	if len(s.order) > maxRows {
		var rest amounts
		for _, key := range s.order[maxRows-1:] {
			rest[0] += s.categories[key][0]
			rest[1] += s.categories[key][1]
		}
		s.categories[""] = rest
		s.titles[""] = fmt.Sprintf("Остальные (%d)", len(s.order)-maxRows+1)
		s.order = append(s.order[:maxRows-1], "")
	}
	return s
}

func (s summary) heading() (string, string) {
	if s.income {
		return "Доходы", "Доходов нет"
	}
	return "Расходы", "Расходов нет"
}

func (b *Bot) report(ctx context.Context, user, messageID int64, period, filter string, income bool) error {
	from, to := rule.Period(time.Now().In(b.zone), period)
	rows, err := b.db.Range(ctx, b.ids, from, to)
	if err != nil {
		return fmt.Errorf("load report: %w", err)
	}
	s := summarize(rows, from, to, user, filter, income)
	other := b.otherName(user)
	title, empty := s.heading()
	owner := map[string]string{"all": "Вместе", "me": "Вы", "other": other}[filter]
	var caption strings.Builder
	fmt.Fprintf(&caption, "%s · %s  /  %s — %s\n", title, owner, from.Format("02.01"), to.AddDate(0, 0, -1).Format("02.01.06"))
	if s.totals.sum() == 0 {
		caption.WriteString(empty)
	} else {
		fmt.Fprintf(&caption, "Всего  %s", rule.Money(s.totals.sum()))
		if filter == "all" {
			fmt.Fprintf(&caption, "\nВы · %s\n%s · %s", rule.Money(s.totals[0]), other, rule.Money(s.totals[1]))
		}
		for _, key := range s.order {
			fmt.Fprintf(&caption, "\n%s · %s", s.titles[key], rule.Money(s.categories[key].sum()))
		}
	}
	flow := "r"
	if income {
		flow = "i"
	}
	choice := func(k, p, f, label string) button {
		if k == flow && p == period && f == filter {
			label = "✓ " + label
		}
		return button{label, k + ":" + p + ":" + f}
	}
	keys := [][]button{
		{choice("r", period, filter, "Расходы"), choice("i", period, filter, "Доходы")},
		{choice(flow, "today", filter, "Сегодня"), choice(flow, "week", filter, "7 дней"), choice(flow, "month", filter, "Месяц")},
		{choice(flow, period, "all", "Вместе"), choice(flow, period, "me", "Я"), choice(flow, period, "other", other)},
		{choice(flow, "prev", filter, "Прошлый месяц"), {"Обновить", flow + ":" + period + ":" + filter}},
		navigation()[0],
	}
	png, err := s.chart("Вы", other)
	if err != nil {
		return b.send(ctx, user, caption.String(), keys)
	}
	return b.photo(ctx, user, messageID, caption.String(), keys, png)
}
