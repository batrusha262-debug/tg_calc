package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/infrastructure/persistence"
)

func TestLedgerFlow(t *testing.T) {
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
	alice := time.Now().UnixMicro()
	bob := alice + 1
	now := time.Now().UTC().Truncate(time.Second)
	h := New(db, "family_test_bot", [2]int64{alice, bob}, http.NotFoundHandler(), MiniApp{})
	post := func(path, key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, "POST", "/api/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	pair := func(who int64) string {
		w := post("pair", "", "{}")
		var p struct {
			Token string
			URL   string
			Code  string
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p.Token) < 32 || len(p.Code) != 6 {
			t.Fatalf("pair %d", w.Code)
		}
		_, ticket, ok := strings.Cut(p.URL, "?start=")
		if !ok {
			t.Fatal("missing ticket")
		}
		if code, err := db.Claim(ctx, ticket, who); err != nil || code != p.Code {
			t.Fatalf("claim %v", err)
		}
		if ok, err := db.Confirm(ctx, ticket, who+1); ok || err != nil {
			t.Fatalf("foreign confirm %v", err)
		}
		if ok, err := db.Confirm(ctx, ticket, who); !ok || err != nil {
			t.Fatalf("confirm %v", err)
		}
		if ok, err := db.Confirm(ctx, ticket, who); ok || err != nil {
			t.Fatalf("reuse %v", err)
		}
		return p.Token
	}
	key := pair(alice)
	body := fmt.Sprintf(`{"category":"food","amount":"1250,50","occurred_at":"%s","request_id":"order-001"}`, now.Format(time.RFC3339))
	check := func(token, payload string, want int) {
		w := post("expenses", token, payload)
		if w.Code != want {
			t.Errorf("status %d want %d, response %s", w.Code, want, w.Body.String())
		}
	}
	var logs bytes.Buffer
	oldLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(oldLogger) })
	check(key, `{"amount":"235671","category":"food","occurred_at":"private_input","request_id":"private_id"}`, 400)
	check(key, `{"unexpected_private_key":"private_value"}`, 400)
	check(key, `{"amount":"235671","category":"food","occurred_at":123,"request_id":"private_id"}`, 400)
	if !strings.Contains(logs.String(), "occurred_at_format") || !strings.Contains(logs.String(), "occurred_at_type") || !strings.Contains(logs.String(), "invalid_json") {
		t.Error("missing expense diagnostic")
	}
	for _, sensitive := range []string{key, "235671", "food", "private_input", "private_id", "unexpected_private_key", "private_value"} {
		if strings.Contains(logs.String(), sensitive) {
			t.Fatal("request data leaked into logs")
		}
	}
	slog.SetDefault(oldLogger)
	check(strings.Repeat("x", 43), body, 401)
	check(key, strings.Replace(body, "1250,50", "0", 1), 400)
	check(key, strings.Replace(body, `"1250,50"`, "null", 1), 400)
	check(key, strings.Replace(body, `"amount":"1250,50",`, "", 1), 400)
	check(key, body+"{}", 400)
	if rows, err := db.Latest(ctx, alice); err != nil || len(rows) != 0 {
		t.Fatal("invalid request persisted", err)
	}
	check(key, strings.Replace(body, "food", "no", 1), 400)
	check(key, strings.Replace(body, "{", `{"payer":2,`, 1), 400)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { check(key, body, 200) })
	}
	wg.Wait()
	check(key, strings.Replace(body, "1250,50", "42", 1), 409)
	other := pair(bob)
	check(other, strings.Replace(body, "1250,50", "349.50", 1), 200)
	ids := [2]int64{alice, bob}
	read := func() []entity.Entry {
		rows, err := db.Range(ctx, ids, now, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := read()
	if len(rows) != 2 || rows[0].Amount+rows[1].Amount != 160000 {
		t.Fatalf("rows %v", rows)
	}
	latest, err := db.Latest(ctx, alice)
	if err != nil || len(latest) != 1 {
		t.Fatalf("latest %v %v", latest, err)
	}
	id := latest[0].ID
	if ok, err := db.Cancel(ctx, bob, id); ok || err != nil {
		t.Fatal("cross cancel", err)
	}
	for _, want := range []bool{true, false} {
		if ok, err := db.Cancel(ctx, alice, id); ok != want || err != nil {
			t.Fatal("cancel", err)
		}
	}
	check(key, body, 200)
	if len(read()) != 1 {
		t.Fatal("replay restored canceled row")
	}
	newKey := pair(alice)
	check(key, body, 401)
	check(newKey, strings.Replace(body, "order-001", "order-002", 1), 200)
	if len(read()) != 2 {
		t.Fatal("new purchase lost")
	}
	// The first iPhone template produced an empty timestamp and only the
	// six-digit random suffix. A retry must reuse the first receipt time.
	legacy := `{"category":"food","amount":"250","occurred_at":"","request_id":"-123456"}`
	check(newKey, strings.Replace(legacy, "-123456", "normal", 1), 400)
	check(newKey, strings.Replace(legacy, `"occurred_at":""`, `"occurred_at":null`, 1), 400)
	check(newKey, strings.Replace(legacy, `"occurred_at":"",`, "", 1), 400)
	check(newKey, strings.Replace(legacy, `"occurred_at":""`, `"occurred_at":"bad"`, 1), 400)
	received := time.Now().Add(-time.Second)
	check(newKey, legacy, 200)
	check(newKey, legacy, 200)
	check(newKey, strings.Replace(legacy, "250", "251", 1), 409)
	check(newKey, strings.Replace(legacy, "food", "cafe", 1), 409)
	check(newKey, strings.Replace(legacy, `"occurred_at":""`, `"occurred_at":"2025-01-03T10:00:00Z"`, 1), 409)
	entries, err := db.Latest(ctx, alice)
	if err != nil || len(entries) != 2 || entries[0].Amount != 25000 || entries[0].At.Before(received) {
		t.Fatal("expected a single new purchase at receipt time", err)
	}
	if ok, err := db.Cancel(ctx, alice, entries[0].ID); err != nil || !ok {
		t.Fatal("cancel legacy purchase", err)
	}
	w := post("expenses", newKey, legacy)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "canceled") {
		t.Fatal("replayed canceled legacy purchase")
	}
	income := strings.NewReplacer("order-001", "salary-001", "food", "in_salary").Replace(body)
	w = post("expenses", newKey, income)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Доход") {
		t.Errorf("income response %d", w.Code)
	}
	check(newKey, income, 200)
	check(newKey, strings.Replace(income, "in_salary", "food", 1), 409)
	check(newKey, strings.Replace(income, "in_salary", "in_unknown", 1), 400)
	current, err := db.Latest(ctx, alice)
	if err != nil || len(current) != 2 || current[0].Category != "in_salary" || current[0].Amount != 125050 {
		t.Fatal("missing or duplicate income", err)
	}
	if ok, err := db.Cancel(ctx, bob, current[0].ID); ok || err != nil {
		t.Fatal("income ownership")
	}
	if ok, err := db.Cancel(ctx, alice, current[0].ID); !ok || err != nil {
		t.Fatal("cancel income")
	}
	if got := post("expenses", newKey, income); got.Code != 200 || !strings.Contains(got.Body.String(), "canceled") {
		t.Fatal("income resurrected")
	}
	version, err := db.DeviceVersion(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Revoke(ctx, alice, version); !ok || err != nil {
		t.Fatal(err)
	}
	check(newKey, body, 401)
}
