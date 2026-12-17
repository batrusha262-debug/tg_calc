package entity

import "strings"

type Category struct {
	Code  string
	Title string
	Icon  string
}

func (c Category) Income() bool { return strings.HasPrefix(c.Code, "in_") }
