package bot

import (
	"context"
	"fmt"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/ledger"
)

func navigation() [][]button {
	return [][]button{{{"🏠 Меню", "menu"}, {"🧾 Мои покупки", "last"}}}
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
	keys := [][]button{
		{{"Сегодня", "show:today"}, {"7 дней", "show:week"}, {"Месяц", "show:month"}},
		{{"🧾 Мои покупки", "last"}, {"↻ Обновить", "refresh"}},
	}
	text := menuText(now, rows)
	if messageID == 0 {
		return b.send(ctx, user, text, keys)
	}
	return b.call(ctx, "editMessageText", map[string]any{
		"chat_id": user, "message_id": messageID, "text": text, "reply_markup": keyboard{keys},
	})
}

func menuText(now time.Time, rows []ledger.Expense) string {
	total := func(period string) string {
		start, end := ledger.Period(now, period)
		var sum int64
		for _, row := range rows {
			if !row.At.Before(start) && row.At.Before(end) {
				sum += row.Amount
			}
		}
		return ledger.Money(sum)
	}
	return fmt.Sprintf("Семейные расходы · %s\n\nСегодня · %s\n7 дней · %s\nМесяц · %s\n\nВыберите период для графика.",
		now.Format("02.01"), total("today"), total("week"), total("month"))
}
