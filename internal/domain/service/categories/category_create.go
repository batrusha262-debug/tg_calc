package categories

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
)

var (
	ErrInvalid   = errors.New("invalid category")
	ErrDuplicate = errors.New("category title already in use")
)

func AvailableIcons() []string {
	return []string{
		"other", "food", "cafe", "home", "transport", "health",
		"pets", "sport", "travel", "shopping", "clothes", "beauty",
		"book", "music", "game", "phone", "heart", "fun",
		"in_gift", "in_salary", "wallet", "savings", "chart", "income",
	}
}

func (s Service) Create(ctx context.Context, kind, title, icon string) (entity.Category, error) {
	if icon != "" && !slices.Contains(AvailableIcons(), icon) {
		return entity.Category{}, ErrInvalid
	}
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || utf8.RuneCountInString(title) > 32 || strings.IndexFunc(title, unicode.IsControl) >= 0 ||
		strings.ContainsAny(title, "<>") || (kind != "expense" && kind != "income") {
		return entity.Category{}, ErrInvalid
	}
	code := "custom_" + rand.Text()
	if kind == "income" {
		code = "in_" + code
	}
	category := entity.Category{Code: code, Title: title, Icon: icon}
	created, err := s.Source.CreateCategory(ctx, category)
	if err != nil {
		return entity.Category{}, fmt.Errorf("create budget category: %w", err)
	}
	if !created {
		return entity.Category{}, ErrDuplicate
	}
	return category, nil
}
