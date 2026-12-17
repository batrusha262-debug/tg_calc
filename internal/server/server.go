package server

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
	"github.com/batrusha262-debug/tg_calc/internal/domain/service/categories"
	"github.com/batrusha262-debug/tg_calc/internal/infrastructure/persistence"
)

type api struct {
	store    *persistence.Store
	username string
	users    [2]int64
	mini     MiniApp
	catalog  categories.Service
}

func New(store *persistence.Store, username string, users [2]int64, hook http.Handler, mini MiniApp) http.Handler {
	a := api{store: store, username: username, users: users, mini: mini, catalog: categories.Service{Source: store}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /app", a.app)
	mux.HandleFunc("GET /api/budget", a.budget)
	mux.HandleFunc("POST /api/budget/entries", a.addEntry)
	mux.HandleFunc("POST /api/budget/categories", a.createCategory)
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
	Comment   string  `json:"comment"`
	Category  string  `json:"category"`
	Amount    string  `json:"amount"`
	RequestID string  `json:"request_id"`
	At        *string `json:"occurred_at"`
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
var categoryCode = regexp.MustCompile(`^[a-zA-Z0-9_]{1,48}$`)

// A broken date formatter also removed the timestamp from the old identifier.
var legacyID = regexp.MustCompile(`^-[1-9][0-9]{5}$`)

func (p purchase) entry(now time.Time) (entity.Entry, string) {
	e := entity.Entry{RequestID: p.RequestID, Category: p.Category, Amount: rule.ParseAmount(p.Amount), Comment: strings.TrimSpace(p.Comment)}
	switch {
	case e.Amount == 0:
		return e, "amount"
	case !rule.ValidComment(e.Comment):
		return e, "comment"
	case !categoryCode.MatchString(e.Category):
		return e, "category"
	case !requestID.MatchString(e.RequestID):
		return e, "request_id"
	case p.At == nil:
		return e, "occurred_at_missing"
	case *p.At == "" && legacyID.MatchString(p.RequestID):
		// Zero tells Record to use the first database receipt time.
		return e, ""
	case *p.At == "":
		return e, "occurred_at_empty"
	}
	at, err := time.Parse(time.RFC3339Nano, *p.At)
	if err != nil {
		return e, "occurred_at_format"
	}
	if at.Year() < 2000 || at.After(now.Add(10*time.Minute)) {
		return e, "occurred_at_range"
	}
	e.At = at
	return e, ""
}

// Log only server-defined codes. Decoder errors can include the actual input.
func reject(w http.ResponseWriter, r *http.Request, status int, code, reason string) {
	slog.WarnContext(r.Context(), "expense rejected", "status", status, "code", code, "reason", reason)
	respond(w, status, code)
}

func (a api) record(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) != 43 {
		reject(w, r, 401, "unauthorized", "authorization_header")
		return
	}
	a.save(w, r, token, 0)
}

func (a api) save(w http.ResponseWriter, r *http.Request, token string, telegramUser int64) {
	var input purchase
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		reason := "malformed_or_unknown_field"
		var fieldErr *json.UnmarshalTypeError
		var sizeErr *http.MaxBytesError
		switch {
		case errors.As(err, &fieldErr):
			reason = "field_type"
			switch fieldErr.Field {
			case "amount", "category", "request_id", "occurred_at", "comment":
				reason = fieldErr.Field + "_type"
			}
		case errors.As(err, &sizeErr):
			reason = "body_too_large"
		}
		reject(w, r, 400, "invalid_json", reason)
		return
	}
	if dec.Decode(new(any)) != io.EOF {
		reject(w, r, 400, "invalid_json", "trailing_data")
		return
	}
	entry, reason := input.entry(time.Now())
	if reason != "" {
		code := "invalid_purchase"
		if reason == "occurred_at_format" || reason == "occurred_at_empty" {
			code = "invalid_json"
		}
		reject(w, r, 400, code, reason)
		return
	}
	var result entity.Entry
	var err error
	if telegramUser > 0 {
		if entry.At.IsZero() {
			respond(w, 400, "invalid_purchase")
			return
		}
		result, err = a.store.RecordTelegram(r.Context(), telegramUser, entry)
	} else {
		result, err = a.store.Record(r.Context(), token, a.users, entry)
	}
	switch {
	case errors.Is(err, persistence.ErrUnauthorized):
		reject(w, r, 401, "unauthorized", "unconfirmed_or_revoked")
	case errors.Is(err, persistence.ErrCategory):
		reject(w, r, 400, "invalid_purchase", "category")
	case errors.Is(err, persistence.ErrRateLimited):
		w.Header().Set("Retry-After", "60")
		reject(w, r, 429, "rate_limited", "device_limit")
	case errors.Is(err, persistence.ErrConflict):
		reject(w, r, 409, "request_id_conflict", "changed_purchase")
	case err != nil:
		reject(w, r, 503, "unavailable", "storage")
	case result.Canceled:
		slog.InfoContext(r.Context(), "expense acknowledged", "status", "canceled")
		respond(w, 200, receipt{result.ID, "canceled", "Запись уже отменена"})
	default:
		slog.InfoContext(r.Context(), "expense acknowledged", "status", "saved", "legacy_empty_time", entry.At.IsZero())
		respond(w, 200, receipt{result.ID, "saved", result.Label() + " · " + rule.Money(result.Amount) + " · " + result.CategoryTitle})
	}
}

func (a api) allowed(w http.ResponseWriter, r *http.Request, key string, n int) bool {
	ok, err := a.store.Allow(r.Context(), key, n)
	if err != nil {
		slog.ErrorContext(r.Context(), "limit check failed", "route", r.Pattern)
		respond(w, 503, "unavailable")
		return false
	}
	if !ok {
		slog.WarnContext(r.Context(), "rate limited", "route", r.Pattern)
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
