package entity

import "time"

type Entry struct {
	ID, User, Amount       int64
	RequestID, Category    string
	CategoryTitle, Comment string
	At                     time.Time
	Canceled               bool
}

// Category codes are stable on disk and in offline requests.
func (e Entry) Income() bool { return (Category{Code: e.Category}).Income() }

func (e Entry) Label() string {
	if e.Income() {
		return "Доход"
	}
	return "Расход"
}
