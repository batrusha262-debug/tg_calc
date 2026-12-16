package server

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/ledger"
	"github.com/batrusha262-debug/tg_calc/internal/postgres"
)

type api struct {
	store    *postgres.Store
	username string
	users    [2]int64
}

func New(store *postgres.Store, username string, users [2]int64, hook http.Handler) http.Handler {
	a := api{store, username, users}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/pair", a.pair)
	mux.HandleFunc("POST /api/expenses", a.record)
	mux.Handle("POST /api/telegram", hook)
	return http.TimeoutHandler(mux, 20*time.Second, "timeout")
}

type pairing struct {
	Token string `json:"token"`
	URL   string `json:"url"`
	Code  string `json:"code"`
}
type purchase struct {
	Category  string    `json:"category"`
	Amount    string    `json:"amount"`
	RequestID string    `json:"request_id"`
	At        time.Time `json:"occurred_at"`
}
type receipt struct {
	ID      int64  `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

func (a api) pair(w http.ResponseWriter, r *http.Request) {
	if a.users[0] == 0 {
		respond(w, 503, "setup_required")
		return
	}
	if !a.allowed(w, r, "pair", 20) {
		return
	}
	code, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		respond(w, 503, "unavailable")
		return
	}
	ticket := secret()
	p := pairing{secret(), "https://t.me/" + a.username + "?start=" + ticket, fmt.Sprintf("%06d", code)}
	if err := a.store.Pair(r.Context(), p.Token, ticket, p.Code); err != nil {
		respond(w, 503, "unavailable")
		return
	}
	respond(w, 200, p)
}

var requestID = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,100}$`)

func (a api) record(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) != 43 {
		respond(w, 401, "unauthorized")
		return
	}
	if !a.allowed(w, r, "expenses", 120) {
		return
	}
	var input purchase
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		respond(w, 400, "invalid_json")
		return
	}
	amount := ledger.ParseAmount(input.Amount)
	if amount == 0 || ledger.Categories[input.Category] == "" || !requestID.MatchString(input.RequestID) || input.At.Year() < 2000 || input.At.After(time.Now().Add(10*time.Minute)) {
		respond(w, 400, "invalid_purchase")
		return
	}
	result, err := a.store.Record(r.Context(), token, a.users, ledger.Expense{RequestID: input.RequestID, At: input.At, Amount: amount, Category: input.Category})
	switch {
	case errors.Is(err, postgres.ErrUnauthorized):
		respond(w, 401, "unauthorized")
	case errors.Is(err, postgres.ErrConflict):
		respond(w, 409, "request_id_conflict")
	case err != nil:
		respond(w, 503, "unavailable")
	case result.Canceled:
		respond(w, 200, receipt{result.ID, "canceled", "Запись уже отменена"})
	default:
		respond(w, 200, receipt{result.ID, "saved", "Записано " + ledger.Money(amount) + " · " + ledger.Categories[input.Category]})
	}
}

func (a api) allowed(w http.ResponseWriter, r *http.Request, key string, n int) bool {
	ok, err := a.store.Allow(r.Context(), key, n)
	if err != nil {
		respond(w, 503, "unavailable")
		return false
	}
	if !ok {
		w.Header().Set("Retry-After", "60")
		respond(w, 429, "rate_limited")
	}
	return ok
}

func secret() string {
	var buf [32]byte
	rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:])
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if msg, ok := v.(string); ok {
		v = map[string]string{"error": msg}
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
