package telegram

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
)

func navigation() [][]button {
	return [][]button{{{"Сводка", "menu"}, {"Мои операции", "last"}}}
}

func (b *Bot) otherName(user int64) string {
	if user == b.ids[1] {
		return b.names[0]
	}
	return b.names[1]
}

func menuText(now time.Time, rows []entity.Entry) string {
	var text strings.Builder
	fmt.Fprintf(&text, "Семейный бюджет · %s\n", now.Format("02.01"))
	for _, key := range []string{"today", "week", "month"} {
		start, end := rule.Period(now, key)
		var spent, income int64
		for _, e := range rows {
			if e.At.Before(start) || !e.At.Before(end) {
				continue
			}
			if e.Income() {
				income += e.Amount
			} else {
				spent += e.Amount
			}
		}
		fmt.Fprintf(&text, "\n%s · %s\nРасходы %s  /  Доходы %s\n", periodNames[key], rule.Money(income-spent), rule.Money(spent), rule.Money(income))
	}
	return text.String()
}

func (b *Bot) menu(ctx context.Context, user, messageID int64) error {
	now := time.Now().In(b.zone)
	week, tomorrow := rule.Period(now, "week")
	from, _ := rule.Period(now, "month")
	if week.Before(from) {
		from = week
	}
	rows, err := b.db.Range(ctx, b.ids, from, tomorrow)
	if err != nil {
		return fmt.Errorf("load menu: %w", err)
	}
	markup := []any{
		[]button{{"График расходов", "show:month"}, {"График доходов", "income"}},
		[]button{{"Мои операции", "last"}, {"Обновить", "refresh"}},
		[]button{{"Отключить iPhone", "revoke"}},
	}

	if b.AppURL != "" {
		launch := map[string]any{"text": "Открыть бюджет", "web_app": map[string]string{"url": b.AppURL}}
		markup = append([]any{[]any{launch}}, markup...)
	}
	payload := map[string]any{"chat_id": user, "text": menuText(now, rows), "reply_markup": map[string]any{"inline_keyboard": markup}}
	method := "sendMessage"
	if messageID != 0 {
		method = "editMessageText"
		payload["message_id"] = messageID
	}
	return b.call(ctx, method, payload)
}
