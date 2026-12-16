package ledger

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Entry struct {
	ID, User, Amount    int64
	RequestID, Category string
	At                  time.Time
	Canceled            bool
}

var Categories = map[string]string{
	"food": "Продукты", "cafe": "Кафе", "transport": "Транспорт", "home": "Дом", "health": "Здоровье", "fun": "Досуг", "other": "Другое",
	"in_salary": "Зарплата", "in_bonus": "Премия", "in_work": "Подработка", "in_gift": "Подарок", "in_other": "Прочие доходы",
}

// Category codes are stable on disk and in offline requests. No separate type can contradict them.
func (e Entry) Income() bool { return strings.HasPrefix(e.Category, "in_") }
func (e Entry) Label() string {
	if e.Income() {
		return "Доход"
	}
	return "Расход"
}

var decimal = regexp.MustCompile(`^[0-9]{1,9}([,.][0-9]{1,2})?$`)

// ParseAmount returns kopecks, or zero for an invalid purchase.
func ParseAmount(s string) int64 {
	if !decimal.MatchString(s) {
		return 0
	}
	whole, frac, _ := strings.Cut(strings.Replace(s, ",", ".", 1), ".")
	n, err := strconv.ParseInt(whole+(frac + "00")[:2], 10, 64)
	if err != nil {
		return 0
	}
	return n
}
func Money(n int64) string {
	rubles, kopecks := n/100, n%100
	sign := ""
	if n < 0 {
		sign = "−"
		rubles, kopecks = -rubles, -kopecks
	}
	whole := strconv.FormatInt(rubles, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + " " + whole[i:]
	}
	if kopecks != 0 {
		whole += fmt.Sprintf(",%02d", kopecks)
	}
	return sign + whole + " ₽"
}

func Period(now time.Time, key string) (time.Time, time.Time) {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	first := today.AddDate(0, 0, 1-d)
	switch key {
	case "today":
		return today, today.AddDate(0, 0, 1)
	case "week":
		return today.AddDate(0, 0, -6), today.AddDate(0, 0, 1)
	case "prev":
		return first.AddDate(0, -1, 0), first
	default:
		return first, first.AddDate(0, 1, 0)
	}
}
