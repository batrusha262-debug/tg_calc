package bot

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/ledger"
)

var periodNames = map[string]string{"today": "Сегодня", "week": "7 дней", "month": "Месяц", "prev": "Прошлый месяц"}

type amounts [2]int64

func (a amounts) sum() int64 { return a[0] + a[1] }

type summary struct {
	totals     amounts
	categories map[string]amounts
	order      []string
	days       []amounts
	from       time.Time
}

func summarize(rows []ledger.Expense, from, to time.Time, user int64, filter string) summary {
	s := summary{from: from, categories: make(map[string]amounts)}
	dayIndex := map[string]int{}
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		dayIndex[d.Format(time.DateOnly)] = len(s.days)
		s.days = append(s.days, amounts{})
	}
	for _, e := range rows {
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
	return s
}

func (b *Bot) report(ctx context.Context, user, messageID int64, period, filter string) error {
	from, to := ledger.Period(time.Now().In(b.zone), period)
	rows, err := b.db.Range(ctx, b.ids, from, to)
	if err != nil {
		return fmt.Errorf("load report: %w", err)
	}
	s := summarize(rows, from, to, user, filter)
	other := b.names[1]
	if user == b.ids[1] {
		other = b.names[0]
	}
	title := from.Format("02.01.06") + " — " + to.AddDate(0, 0, -1).Format("02.01.06")
	var caption strings.Builder
	fmt.Fprintf(&caption, "%s · %s", title, ledger.Money(s.totals.sum()))
	if s.totals.sum() == 0 {
		caption.WriteString("\nРасходов нет")
	} else {
		fmt.Fprintf(&caption, "\nВы · %s\n%s · %s", ledger.Money(s.totals[0]), other, ledger.Money(s.totals[1]))
		for _, key := range s.order {
			fmt.Fprintf(&caption, "\n%s · %s", ledger.Categories[key], ledger.Money(s.categories[key].sum()))
		}
	}
	choice := func(p, f, label string) button {
		if p == period && f == filter {
			label = "✓ " + label
		}
		return button{label, "r:" + p + ":" + f}
	}
	keys := [][]button{
		{choice("today", filter, "Сегодня"), choice("week", filter, "7 дней")},
		{choice("month", filter, "Месяц"), choice("prev", filter, "Прошлый месяц")},
		{choice(period, "all", "Вместе"), choice(period, "me", "Я"), choice(period, "other", other)},
		{{"Обновить", "r:" + period + ":" + filter}, {"Покупки", "last"}, {"Меню", "menu"}},
	}
	png, err := s.chart("Вы", other)
	if err != nil {
		return b.send(ctx, user, caption.String(), keys)
	}
	return b.photo(ctx, user, messageID, caption.String(), keys, png)
}
