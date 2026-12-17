package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/infrastructure/persistence"
)

func TestChart(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	rows := []entity.Entry{{At: start, User: 7, Amount: 125050, Category: "food"}, {At: start.AddDate(0, 0, 6), User: 8, Amount: 34950, Category: "food"}}
	for _, tc := range []struct {
		filter string
		total  int64
	}{{"all", 160000}, {"me", 125050}, {"other", 34950}} {
		s := summarize(rows, start, start.AddDate(0, 0, 7), 7, tc.filter, false)
		if s.totals[0]+s.totals[1] != tc.total || len(s.days) != 7 || s.days[0][0]+s.days[6][1] != tc.total {
			t.Fatalf("bad sums %+v", s)
		}
		buf, err := s.chart("Вы", "Александра")
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(bytes.NewReader(buf))
		if err != nil || im.Bounds().Dx() != 1000 {
			t.Fatal("invalid PNG", err)
		}
		if path := os.Getenv("REPORT_SAMPLE"); path != "" && tc.filter == "all" {
			if err := os.WriteFile(path, buf, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestLargeCategoryReport(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	var rows []entity.Entry
	for i := 1; i <= 30; i++ {
		rows = append(rows, entity.Entry{
			User: 7, At: start, Amount: int64(i),
			Category: fmt.Sprint("custom_", i), CategoryTitle: fmt.Sprint("Покупки ", i),
		})
	}
	s := summarize(rows, start, start.AddDate(0, 0, 1), 7, "all", false)
	if len(s.order) > 10 || s.totals.sum() != 465 {
		t.Fatal("report must fit a Telegram photo without losing the total")
	}
	var total int64
	for _, key := range s.order {
		total += s.categories[key].sum()
	}
	if total != 465 || s.titles[s.order[0]] != "Покупки 30" {
		t.Fatal("incorrect grouped breakdown")
	}
}

func TestWebhook(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_URL")
	}
	ctx := t.Context()
	db, err := persistence.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	user := time.Now().UnixMicro()
	ids := [2]int64{user, user + 1}
	creds := fmt.Sprint(user)
	if err := db.Pair(ctx, creds, creds, "000123"); err != nil {
		t.Fatal(err)
	}
	var failReceipt atomic.Bool
	calls := make(chan string, 30)
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload string
		if strings.Contains(r.Header.Get("Content-Type"), "multipart") {
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				t.Error(err)
			}
			f, _, err := r.FormFile("photo")
			if err != nil {
				t.Error(err)
			} else {
				defer func() { _ = f.Close() }()
				if _, err := png.Decode(f); err != nil {
					t.Error(err)
				}
			}
			payload = r.FormValue("caption") + r.FormValue("media") + r.FormValue("reply_markup")
		} else {
			data, _ := io.ReadAll(r.Body)
			payload = string(data)
		}
		calls <- r.URL.Path + " " + payload
		if failReceipt.Load() && r.URL.Path == "/sendMessage" {
			w.WriteHeader(502)
			_, _ = io.WriteString(w, `{"ok":false}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
	}))
	defer tg.Close()
	b := New(db, ids, [2]string{"А", "Б"}, time.UTC, "test", "secret")
	b.base = tg.URL + "/"
	b.AppURL = "https://example.org/app"
	send := func(id int64, kind, secret, text, cb string) int {
		sender := map[string]any{"id": id}
		msg := map[string]any{"from": sender, "chat": map[string]any{"type": kind, "id": id}, "text": text, "message_id": 12}
		update := map[string]any{"message": msg}
		if cb != "" {
			update = map[string]any{"callback_query": map[string]any{"id": "cb", "message": msg, "from": sender, "data": cb}}
		}
		data, _ := json.Marshal(update)
		r := httptest.NewRequestWithContext(ctx, "POST", "/", bytes.NewReader(data))
		r.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		w := httptest.NewRecorder()
		b.ServeHTTP(w, r)
		return w.Code
	}
	want := func(expected ...string) {
		t.Helper()
		select {
		case msg := <-calls:
			for _, contains := range expected {
				if !strings.Contains(msg, contains) {
					t.Fatalf("wanted %s, got %s", contains, msg)
				}
			}
		default:
			t.Fatalf("missing %v", expected)
		}
	}
	if send(user, "private", "bad", "/report", "") != 403 {
		t.Fatal("untrusted request")
	}
	send(user, "group", "secret", "/report", "")
	send(user+2, "private", "secret", "/report", "")
	if len(calls) != 0 {
		t.Fatal("data leaked")
	}
	send(user, "private", "secret", "/start "+creds, "")
	want("000123")
	send(user, "private", "secret", "", "pair:"+creds)
	want("answerCallbackQuery")
	want("подключ", "menu")
	e, err := db.Record(ctx, creds, ids, entity.Entry{RequestID: "one", Amount: 125050, At: time.Now(), Category: "food"})
	if err != nil {
		t.Fatal(err)
	}
	for _, viewer := range ids {
		send(viewer, "private", "secret", "/menu", "")
		want("sendMessage", "web_app", "https://example.org/app", "Сегодня", "1 250,50", "income", "show:month", "last", "refresh")
	}
	send(user, "private", "secret", "", "refresh")
	want("answerCallbackQuery")
	want("editMessageText", "web_app")
	send(user, "private", "secret", "", "show:today")
	want("answerCallbackQuery")
	want("sendPhoto", "1 250,50", "menu")
	send(user, "private", "secret", "", "menu")
	want("answerCallbackQuery")
	want("sendMessage", "income", "web_app")
	send(user, "private", "secret", "/report", "")
	want("1 250,50")
	send(user, "private", "secret", "", "r:week:me")
	want("answerCallbackQuery")
	want("editMessageMedia")
	send(user, "private", "secret", "/income", "")
	want("sendPhoto", "Доходов нет", "i:week:all")
	send(user, "private", "secret", "", "i:week:me")
	want("answerCallbackQuery")
	want("editMessageMedia", "Доходы · Вы", "i:month:me")
	send(user, "private", "secret", "/last", "")
	want("Продукты")
	send(user, "private", "secret", "", fmt.Sprint("check:", e.ID))
	want("answerCallbackQuery")
	want("Подтвердить")
	if rows, err := db.Latest(ctx, user); err != nil || len(rows) != 1 {
		t.Fatal("canceled without confirmation", err)
	}
	failReceipt.Store(true)
	if code := send(user, "private", "secret", "", fmt.Sprint("cancel:", e.ID)); code != 200 {
		t.Fatal("retried a committed operation")
	}
	failReceipt.Store(false)
	want("answerCallbackQuery")
	want("отмен")
	send(user, "private", "secret", "/report", "")
	want("Расходов нет")
	b.AppURL = ""
	send(user, "private", "secret", "/menu", "")

	want("sendMessage", "Сегодня", "Доходы", "show:month")
	send(user, "private", "secret", "", "revoke")
	want("answerCallbackQuery")
	want("Отключить", "revoke:")
	if version, err := db.DeviceVersion(ctx, user); err != nil || version == "" {
		t.Fatal("legacy button disconnected phone", err)
	}
	send(user+2, "private", "secret", "", "income")
	if len(calls) != 0 {
		t.Fatal("foreign callback reached Telegram")
	}
}

func TestMenuAcrossMonths(t *testing.T) {
	now := time.Date(2026, 4, 2, 12, 0, 0, 0, time.FixedZone("UTC+2", 7200))
	rows := []entity.Entry{
		{At: now.AddDate(0, 0, -7), Amount: 10000},
		{At: now.AddDate(0, 0, -6), Amount: 20000},
		{At: now.AddDate(0, 0, -1), Amount: 30000},
		{At: now.Add(-12 * time.Hour).UTC(), Amount: 40000},
	}
	text := menuText(now, rows)
	for _, want := range []string{"Сегодня · −400 ₽", "7 дней · −900 ₽", "Месяц · −700 ₽"} {
		if !strings.Contains(text, want) {
			t.Errorf("want %q in %s", want, text)
		}
	}
}
