package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/service/categories"
)

func (a api) createCategory(w http.ResponseWriter, r *http.Request) {
	user := a.viewer(r.Header.Get("Authorization"), time.Now())
	if user == 0 {
		respond(w, 401, "unauthorized")
		return
	}
	if !a.allowed(w, r, fmt.Sprintf("categories-%d", user), 20) {
		return
	}
	var input struct {
		Title string `json:"title"`
		Kind  string `json:"kind"`
		Icon  string `json:"icon"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil || dec.Decode(new(any)) != io.EOF {
		respond(w, 400, "invalid_json")
		return
	}
	category, err := a.catalog.Create(r.Context(), input.Kind, input.Title, input.Icon)
	switch {
	case errors.Is(err, categories.ErrInvalid):
		respond(w, 400, "invalid_category")
	case errors.Is(err, categories.ErrDuplicate):
		respond(w, 409, "category_exists")
	case err != nil:
		respond(w, 503, "unavailable")
	default:
		respond(w, 201, map[string]string{"code": category.Code, "title": category.Title, "kind": input.Kind, "icon": category.Icon})
	}
}
