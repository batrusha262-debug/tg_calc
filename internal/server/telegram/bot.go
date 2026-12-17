package telegram

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
	"github.com/batrusha262-debug/tg_calc/internal/infrastructure/persistence"
)

type Bot struct {
	AppURL       string
	db           *persistence.Store
	ids          [2]int64
	names        [2]string
	zone         *time.Location
	base, secret string
	client       *http.Client
}

func New(db *persistence.Store, ids [2]int64, names [2]string, zone *time.Location, token, secret string) *Bot {
	return &Bot{db: db, ids: ids, names: names, zone: zone, base: "https://api.telegram.org/bot" + token + "/", secret: secret, client: &http.Client{Timeout: 7 * time.Second}}
}

type sender struct{ ID int64 }
type message struct {
	From sender
	Chat struct {
		ID   int64
		Type string
	}
	Text string
	ID   int64 `json:"message_id"`
}
type update struct {
	Message  message
	Callback *struct {
		ID      string
		From    sender
		Message message
		Data    string
	} `json:"callback_query"`
}
type button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}
type keyboard struct {
	Rows [][]button `json:"inline_keyboard"`
}

func (b *Bot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if b.secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token")), []byte(b.secret)) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var u update
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&u); err != nil {
		w.WriteHeader(400)
		return
	}
	m := u.Message
	id := m.From.ID
	if u.Callback != nil {
		m = u.Callback.Message
		id = u.Callback.From.ID
	}
	if id <= 0 || m.Chat.Type != "private" || m.Chat.ID != id {
		return
	}
	ctx := r.Context()
	bucket := fmt.Sprintf("bot-%d", id)
	if id != b.ids[0] && id != b.ids[1] {
		if m.Text != "/id" || u.Callback != nil {
			return
		}
		bucket = "public-id"
	}
	ok, err := b.db.Allow(ctx, bucket, 60)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	if u.Callback != nil {
		answer := map[string]any{"callback_query_id": u.Callback.ID}
		if !ok {
			answer["text"] = "Слишком часто. Повторите через минуту."
		}
		if err := b.call(ctx, "answerCallbackQuery", answer); err != nil {
			slog.Warn("could not acknowledge callback")
		}
	}
	if !ok {
		return
	}
	switch {
	case u.Callback != nil:
		err = b.click(ctx, id, m.ID, u.Callback.Data)
	case m.Text == "/id":
		err = b.send(ctx, id, fmt.Sprintf("Ваш Telegram ID — %d", id), nil)
	case m.Text != "":
		err = b.command(ctx, id, m.Text)
	}
	if err != nil {
		// Transport errors can include the token in the URL.
		slog.Error("Telegram update failed")
		if !errors.Is(err, errRejected) {
			w.WriteHeader(502)
		}
	}
}

func (b *Bot) command(ctx context.Context, id int64, text string) error {
	command, arg, _ := strings.Cut(strings.TrimSpace(text), " ")
	switch command {
	case "/start":
		if arg != "" {
			code, err := b.db.Claim(ctx, arg, id)
			if err != nil {
				return fmt.Errorf("start pairing: %w", err)
			}
			if code == "" {
				return b.send(ctx, id, "Ссылка недействительна. Запустите команду заново.", nil)
			}
			return b.send(ctx, id, "Сверьте код "+code+" с командой на своём iPhone. Подтверждайте только свою привязку. Предыдущий ключ отключится.", [][]button{{{"Это мой iPhone", "pair:" + arg}}})
		}
	case "/report", "/income":
		return b.report(ctx, id, 0, "month", "all", command == "/income")
	case "/last":
		return b.last(ctx, id)
	case "/revoke":
		return b.revokePrompt(ctx, id)
	}
	return b.menu(ctx, id, 0)
}

func (b *Bot) click(ctx context.Context, user, messageID int64, data string) error {
	key, arg, _ := strings.Cut(data, ":")
	switch key {
	case "menu":
		return b.menu(ctx, user, 0)
	case "refresh":
		return b.menu(ctx, user, messageID)
	case "income":
		return b.report(ctx, user, 0, "month", "all", true)
	case "show":
		if periodNames[arg] == "" {
			return nil
		}
		return b.report(ctx, user, 0, arg, "all", false)
	case "pair":
		ok, err := b.db.Confirm(ctx, arg, user)
		if err != nil {
			return fmt.Errorf("confirm pairing: %w", err)
		}
		if !ok {
			return b.send(ctx, user, "Ссылка истекла или уже использована.", nil)
		}
		return b.confirmed(ctx, user, "iPhone подключён. Назначьте «Расход» на двойное касание в настройках iPhone.")
	case "revoke":
		if arg == "" {
			return b.revokePrompt(ctx, user)
		}
		ok, err := b.db.Revoke(ctx, user, arg)
		if err != nil {
			return fmt.Errorf("disconnect phone: %w", err)
		}
		if !ok {
			return b.send(ctx, user, "Привязка уже изменилась. Другие устройства не затронуты.", navigation())
		}
		return b.confirmed(ctx, user, "Ключ телефона отключён.")
	case "last":
		return b.last(ctx, user)
	case "check", "cancel":
		id, err := strconv.ParseInt(arg, 10, 64)
		if err != nil || id <= 0 {
			return nil
		}
		if key == "check" {
			rows, err := b.db.Latest(ctx, user)
			if err != nil {
				return fmt.Errorf("check purchase: %w", err)
			}
			for _, row := range rows {
				if row.ID == id {
					return b.send(ctx, user, "Отменить операцию?\n"+b.entryLabel(row), [][]button{{{"Подтвердить", "cancel:" + arg}, {"Назад", "last"}}})
				}
			}
			return b.send(ctx, user, "Откройте список операций заново.", navigation())
		}
		ok, err := b.db.Cancel(ctx, user, id)
		if err != nil {
			return fmt.Errorf("cancel expense: %w", err)
		}
		if !ok {
			return b.send(ctx, user, "Запись уже отменена или недоступна.", navigation())
		}
		return b.confirmed(ctx, user, "Операция отменена.")
	case "r", "i":
		period, filter, _ := strings.Cut(arg, ":")
		if periodNames[period] == "" || (filter != "all" && filter != "me" && filter != "other") {
			return nil
		}
		return b.report(ctx, user, messageID, period, filter, key == "i")
	}
	return nil
}

func (b *Bot) last(ctx context.Context, user int64) error {
	rows, err := b.db.Latest(ctx, user)
	if err != nil {
		return fmt.Errorf("list own purchases: %w", err)
	}
	if len(rows) == 0 {
		return b.send(ctx, user, "Пока нет операций.", navigation())
	}
	var keys [][]button
	for _, row := range rows {
		keys = append(keys, []button{{b.entryLabel(row), fmt.Sprint("check:", row.ID)}})
	}
	keys = append(keys, []button{{"Отчёт", "show:month"}, {"Меню", "menu"}})
	return b.send(ctx, user, "Мои последние операции\nНажмите на запись, чтобы проверить её и отменить.", keys)
}

func (b *Bot) entryLabel(row entity.Entry) string {
	sign := "−"
	if row.Income() {
		sign = "+"
	}
	return fmt.Sprintf("#%d  %s%s · %s · %s", row.ID, sign, rule.Money(row.Amount), row.CategoryTitle, row.At.In(b.zone).Format("02.01 15:04"))
}

func (b *Bot) revokePrompt(ctx context.Context, user int64) error {
	version, err := b.db.DeviceVersion(ctx, user)
	if err != nil {
		return err
	}
	if version == "" {
		return b.send(ctx, user, "У вас нет подключённого iPhone.", navigation())
	}
	return b.send(ctx, user, "Отключить запись с вашего iPhone?", [][]button{{{"Отключить", "revoke:" + version}, {"Назад", "menu"}}})
}

// The transaction already committed. Retrying the webhook would replay the action.
func (b *Bot) confirmed(ctx context.Context, user int64, text string) error {
	if err := b.send(ctx, user, text, navigation()); err != nil {
		slog.Warn("could not deliver operation receipt")
	}
	return nil
}
