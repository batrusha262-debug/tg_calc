package server

import (
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
	"github.com/batrusha262-debug/tg_calc/internal/domain/service/categories"
)

type MiniApp struct {
	Token string
	Names [2]string
	Zone  *time.Location
}

//go:embed mini.html
var miniPage string

func (a api) app(w http.ResponseWriter, _ *http.Request) {
	nonce := secret()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"' https://telegram.org; style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors https://web.telegram.org https://*.web.telegram.org; base-uri 'none'; form-action 'none'")
	page := strings.ReplaceAll(miniPage, "__NONCE__", nonce)
	_, _ = w.Write([]byte(strings.ReplaceAll(page, "__BOT__", a.username)))
}

func mac(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

// Telegram signs all decoded fields except hash, including signature when present.
func (a api) viewer(header string, now time.Time) int64 {
	raw, ok := strings.CutPrefix(header, "tma ")
	if !ok || len(raw) > 8192 || a.mini.Token == "" {
		return 0
	}
	data, err := url.ParseQuery(raw)
	if err != nil {
		return 0
	}
	lines := make([]string, 0, len(data))
	for name, values := range data {
		if len(values) != 1 || strings.ContainsAny(name, "=\r\n") || strings.ContainsAny(values[0], "\r\n") {
			return 0
		}
		if name != "hash" {
			lines = append(lines, name+"="+values[0])
		}
	}
	sort.Strings(lines)
	hash, err := hex.DecodeString(data.Get("hash"))
	key := mac([]byte("WebAppData"), a.mini.Token)
	if err != nil || !hmac.Equal(hash, mac(key, strings.Join(lines, "\n"))) {
		return 0
	}
	date, err := strconv.ParseInt(data.Get("auth_date"), 10, 64)
	if err != nil || date < now.Unix()-3600 || date > now.Unix()+30 {
		return 0
	}
	var user struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal([]byte(data.Get("user")), &user) != nil || user.ID <= 0 || (user.ID != a.users[0] && user.ID != a.users[1]) {
		return 0
	}
	return user.ID
}

func (a api) addEntry(w http.ResponseWriter, r *http.Request) {
	user := a.viewer(r.Header.Get("Authorization"), time.Now())
	if user == 0 {
		respond(w, 401, "unauthorized")
		return
	}
	a.save(w, r, "", user)
}

type movement struct {
	Comment  string `json:"comment,omitempty"`
	Category string `json:"category"`
	Amount   int64  `json:"amount"`
	Mine     bool   `json:"mine"`
	At       string `json:"at"`
}

type monthView struct {
	Month          string            `json:"month"`
	Today          string            `json:"today"`
	Other          string            `json:"other"`
	Categories     map[string]string `json:"categories"`
	CategoryOrder  []string          `json:"category_order"`
	CategoryIcons  map[string]string `json:"category_icons"`
	AvailableIcons []string          `json:"available_icons"`
	Entries        []movement        `json:"entries"`
}

func (a api) budget(w http.ResponseWriter, r *http.Request) {
	user := a.viewer(r.Header.Get("Authorization"), time.Now())
	if user == 0 {
		respond(w, 401, "unauthorized")
		return
	}
	now := time.Now().In(a.mini.Zone)
	from, _ := rule.Period(now, "month")
	if raw := r.URL.Query().Get("month"); raw != "" {
		selected, err := time.ParseInLocation("2006-01", raw, a.mini.Zone)
		if err != nil || selected.Year() < 2000 || selected.After(from) {
			respond(w, 400, "invalid_month")
			return
		}
		from = selected
	}
	if !a.allowed(w, r, fmt.Sprintf("budget-%d", user), 120) {
		return
	}
	rows, err := a.store.Range(r.Context(), a.users, from.AddDate(0, -1, 0), from.AddDate(0, 1, 0))
	if err != nil {
		respond(w, 503, "unavailable")
		return
	}
	other := a.mini.Names[1]
	if user == a.users[1] {
		other = a.mini.Names[0]
	}
	catalog, err := a.catalog.ListByTitle(r.Context())
	if err != nil {
		respond(w, 503, "unavailable")
		return
	}
	result := monthView{
		Month: from.Format("2006-01"), Today: now.Format(time.DateOnly), Other: other,
		Categories: make(map[string]string, len(catalog)), CategoryOrder: make([]string, 0, len(catalog)),
		CategoryIcons: make(map[string]string), AvailableIcons: categories.AvailableIcons(),
		Entries: make([]movement, 0, len(rows)),
	}
	for _, category := range catalog {
		result.Categories[category.Code] = category.Title
		result.CategoryOrder = append(result.CategoryOrder, category.Code)
		if category.Icon != "" {
			result.CategoryIcons[category.Code] = category.Icon
		}
	}
	for _, e := range rows {
		result.Entries = append(result.Entries, movement{
			Category: e.Category, Amount: e.Amount, Mine: e.User == user,
			At: e.At.In(a.mini.Zone).Format("2006-01-02T15:04"), Comment: e.Comment,
		})
	}
	respond(w, 200, result)
}
