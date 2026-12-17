package categories

import "strings"

func titleKey(title string) string {
	return strings.ReplaceAll(strings.ToLower(title), "ё", "е")
}
