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
	"strings"
	"testing"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/postgres"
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
	db, err := postgres.Open(ctx, dsn)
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
