package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/infrastructure/persistence"
)

const testToken = "1234:local-test-only"

func signedLaunch(id int64, now time.Time) string {
	user := fmt.Sprintf(`{"id":%d,"first_name":"Тест & +"}`, id)
	values := url.Values{"auth_date": {fmt.Sprint(now.Unix())}, "user": {user}, "query_id": {"example"}, "signature": {"example-signature"}}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(testToken))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	_, _ = fmt.Fprintf(mac, "auth_date=%d\nquery_id=example\nsignature=example-signature\nuser=%s", now.Unix(), user)
	values.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return values.Encode()
}

func TestMiniApp(t *testing.T) {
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
	now := time.Now().UTC()
	a := now.UnixMicro()
	ids := [2]int64{a, a + 1}
	h := New(db, "family_test_bot", ids, http.NotFoundHandler(), MiniApp{Token: testToken, Zone: time.UTC, Names: [2]string{"Первый", "Второй"}})
	call := func(method, path, auth, body string, want int) string {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "tma "+auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	page := call("GET", "/app", "", "", 200)
	if !strings.Contains(page, "telegram-web-app.js") || strings.Contains(page, testToken) || strings.Contains(page, "Второй") {
		t.Fatal("unsafe shell")
	}
	one, two := signedLaunch(a, now), signedLaunch(a+1, now)
	for _, raw := range []string{"", one + "&user=foo", one + "&hash=invalid", signedLaunch(a, now.Add(-2*time.Hour)), signedLaunch(a, now.Add(2*time.Minute)), strings.Replace(one, "example", "forged", 1), signedLaunch(a+2, now)} {
		call("GET", "/api/budget", raw, "", 401)
		call("POST", "/api/budget/entries", raw, "{}", 401)
		call("POST", "/api/budget/categories", raw, `{"kind":"expense","title":"Такси"}`, 401)
	}
	call("GET", "/api/budget?month=invalid", one, "", 400)
	at := now.Format(time.RFC3339)
	record := fmt.Sprintf(`{"amount":"250,50","category":"food","request_id":"mini-001","occurred_at":"%s"}`, at)
	add := func(auth, body string, code int) string { return call("POST", "/api/budget/entries", auth, body, code) }
	add(one, strings.Replace(record, "{", `{"owner_id":123,`, 1), 400)
	add(one, strings.Replace(record, "250,50", "0", 1), 400)
	add(one, strings.Replace(record, "food", "bad", 1), 400)
	first := add(one, record, 200)
	if first != add(one, record, 200) {
		t.Fatal("different receipt on retry")
	}
	for _, comment := range []string{`null`, `""`, `"  "`} {
		if first != add(one, strings.Replace(record, "{", `{"comment":`+comment+`,`, 1), 200) {
			t.Fatal("empty comment changed the receipt")
		}
	}
	income := strings.Replace(record, "food", "in_salary", 1)
	add(one, income, 409)
	add(two, income, 200)
	for _, auth := range []string{one, two} {
		raw := call("GET", "/api/budget?month="+now.Format("2006-01"), auth, "", 200)
		var data struct {
			Entries []struct {
				Mine     bool
				Amount   int64
				Category string
			}
			Other string
		}
		if json.Unmarshal([]byte(raw), &data) != nil || len(data.Entries) != 2 || strings.Contains(raw, "request_id") || strings.Contains(raw, fmt.Sprint(a)) {
			t.Fatal("incorrect or unsafe response")
		}
		for _, row := range data.Entries {
			if row.Amount != 25050 || row.Mine != ((auth == one) == (row.Category == "food")) {
				t.Fatal("wrong owner or amount")
			}
		}
	}
	var receipt receipt
	if json.Unmarshal([]byte(first), &receipt) != nil {
		t.Fatal("no receipt")
	}
	if ok, err := db.Cancel(ctx, a, receipt.ID); err != nil || !ok {
		t.Fatal("cancel", err)
	}
	if !strings.Contains(add(one, record, 200), "canceled") {
		t.Fatal("resurrected entry")
	}
	if strings.Contains(call("GET", "/api/budget", two, "", 200), `"category":"food"`) {
		t.Fatal("canceled entry visible")
	}
}

func TestBudgetDetails(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_URL")
	}
	db, err := persistence.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	id := now.UnixMicro()
	handler := New(db, "test_bot", [2]int64{id, id + 1}, http.NotFoundHandler(), MiniApp{Token: testToken, Zone: time.UTC})
	call := func(t *testing.T, user int64, path, body string, status int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/budget"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "tma "+signedLaunch(user, now))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d (%s), want %d", method, path, w.Code, w.Body, status)
		}
		return w.Body.String()
	}
	entry := func(category, comment string) string {
		return fmt.Sprintf(`{"amount":"24,30","category":%q,"request_id":"details","occurred_at":%q,"comment":%q}`, category, now.Format(time.RFC3339), comment)
	}
	t.Run("comment and replay", func(t *testing.T) {
		note := strings.Repeat("ё", 200)
		call(t, id, "/entries", entry("food", note+"!"), 400)
		body := entry("food", note)
		first := call(t, id, "/entries", body, 200)
		if first != call(t, id, "/entries", body, 200) {
			t.Fatal("receipt changed")
		}
		call(t, id, "/entries", entry("food", "изменён"), 409)
		raw := call(t, id+1, "", "", 200)
		if strings.Count(raw, `"comment":"`+note+`"`) != 1 {
			t.Fatal("partner cannot see exactly one comment")
		}
	})
	t.Run("category icon shared with partner", func(t *testing.T) {
		payload := fmt.Sprintf(`{"kind":"expense","title":"Спорт %d","icon":"sport"}`, id)
		call(t, id, "/categories", strings.Replace(payload, `"sport"`, `"unknown"`, 1), 400)
		var created struct{ Code, Icon string }
		if err := json.Unmarshal([]byte(call(t, id, "/categories", payload, 201)), &created); err != nil || created.Icon != "sport" {
			t.Fatalf("icon missing from category: %+v, %v", created, err)
		}
		var view struct {
			Icons     map[string]string `json:"category_icons"`
			Available []string          `json:"available_icons"`
		}
		if err := json.Unmarshal([]byte(call(t, id+1, "", "", 200)), &view); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(view.Available, "sport") || view.Icons[created.Code] != "sport" {
			t.Fatal("partner cannot see the selected icon")
		}
	})
	t.Run("shared categories", func(t *testing.T) {
		create := func(kind, title string, status int) string {
			return call(t, id, "/categories", fmt.Sprintf(`{"kind":%q,"title":%q}`, kind, title), status)
		}
		create("expense", "   ", 400)
		create("expense", strings.Repeat("ы", 33), 400)
		create("balance", "Баланс", 400)
		create("expense", " пРоДуКтЫ ", 409)
		name := fmt.Sprintf("Абонемент %d", id)
		var category struct{ Code, Title string }
		if err := json.Unmarshal([]byte(create("expense", " "+name+" ", 201)), &category); err != nil || category.Title != name || category.Code == "" || strings.HasPrefix(category.Code, "in_") {
			t.Fatalf("bad category %+v: %v", category, err)
		}
		create("expense", strings.ToUpper(name), 409)
		var income struct{ Code string }
		if err := json.Unmarshal([]byte(create("income", name, 201)), &income); err != nil || !strings.HasPrefix(income.Code, "in_") {
			t.Fatal("income code lost")
		}
		var fir struct{ Code string }
		if err := json.Unmarshal([]byte(create("expense", fmt.Sprintf("Ёлка %d", id), 201)), &fir); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(call(t, id+1, "/entries", entry(category.Code, "Бассейн"), 200), name) {
			t.Fatal("receipt has no category name")
		}
		var view struct {
			Categories map[string]string
			Order      []string `json:"category_order"`
		}
		raw := call(t, id, "", "", 200)
		if json.Unmarshal([]byte(raw), &view) != nil || view.Categories[category.Code] != name || len(view.Order) != len(view.Categories) || !strings.Contains(raw, "Бассейн") {
			t.Fatal("incomplete budget")
		}
		want := []string{category.Code, "home", "fun", "other", fir.Code, "health", "cafe", "food", "transport",
			income.Code, "in_salary", "in_gift", "in_work", "in_bonus", "in_other"}
		var got []string
		seen := map[string]bool{}
		for _, code := range view.Order {
			if seen[code] || view.Categories[code] == "" {
				t.Fatal("invalid category order")
			}
			seen[code] = true
			if slices.Contains(want, code) {
				got = append(got, code)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("category order %v, want %v", got, want)
		}
	})
}
