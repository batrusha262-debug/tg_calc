package telegram

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"

	"github.com/go-fonts/dejavu/dejavusans"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/batrusha262-debug/tg_calc/internal/domain/rule"
)

var reportFont = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(dejavusans.TTF) })

func (s summary) chart(me, other string) ([]byte, error) {
	ttf, err := reportFont()
	if err != nil {
		return nil, fmt.Errorf("parse embedded font: %w", err)
	}
	face, err := opentype.NewFace(ttf, &opentype.FaceOptions{Size: 30, DPI: 72})
	if err != nil {
		return nil, fmt.Errorf("prepare font: %w", err)
	}
	defer func() { _ = face.Close() }()
	big, err := opentype.NewFace(ttf, &opentype.FaceOptions{Size: 54, DPI: 72})
	if err != nil {
		return nil, fmt.Errorf("prepare heading: %w", err)
	}
	defer func() { _ = big.Close() }()

	img := image.NewRGBA(image.Rect(0, 0, 1000, 628+max(1, len(s.order))*83))
	ink := color.RGBA{21, 24, 30, 255}
	hint := color.RGBA{94, 103, 116, 255}
	blue := color.RGBA{5, 105, 226, 255}
	sky := color.RGBA{119, 191, 251, 255}
	line := color.RGBA{231, 237, 245, 255}
	rect := func(x, y, w, h int, c color.Color) {
		if w > 0 && h > 0 {
			draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
	label := func(x, y int, str string, right bool, c color.Color, f font.Face) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f}
		if right {
			x -= d.MeasureString(str).Ceil()
		}
		d.Dot = fixed.P(x, y)
		d.DrawString(str)
	}
	title, empty := s.heading()
	dates := s.from.Format("02.01.06") + " — " + s.from.AddDate(0, 0, len(s.days)-1).Format("02.01.06")
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	rect(44, 219, 912, 2, line)
	label(44, 52, title, false, hint, face)
	label(956, 52, dates, true, hint, face)
	label(44, 115, rule.Money(s.totals.sum()), false, ink, big)
	for i, name := range []string{me, other} {
		if s.filter == "me" && i == 1 || s.filter == "other" && i == 0 {
			continue
		}
		x := 44
		if i == 1 && s.filter == "all" {
			x += 456
		}
		rect(x, 156, 12, 30, []color.RGBA{blue, sky}[i])
		value := " · " + rule.Money(s.totals[i])
		maxWidth := 865
		if s.filter == "all" {
			maxWidth = 418
		}
		for len([]rune(name)) > 1 && font.MeasureString(face, name+value).Ceil() > maxWidth {
			name = string([]rune(name)[:len([]rune(name))-1])
		}
		label(x+24, 181, name+value, false, ink, face)
	}
	section := "Категории"
	if s.income {
		section = "Источники"
	}
	label(44, 280, section, false, hint, face)
	y := 339
	if len(s.order) == 0 {
		label(44, y, empty, false, ink, face)
		y += 83
	}
	for _, key := range s.order {
		cat := s.categories[key]
		title, amount := s.titles[key], rule.Money(cat.sum())
		for len([]rune(title)) > 1 && font.MeasureString(face, title+"   "+amount).Ceil() > 912 {
			title = string([]rune(title)[:len([]rune(title))-1])
		}
		label(44, y, title, false, ink, face)
		label(956, y, amount, true, ink, face)
		rect(44, y+15, 912, 10, line)
		// Shares of the selected total, with each participant in a separate color.
		width := func(v int64) int { return int(float64(v) / float64(s.totals.sum()) * 912) }
		split := width(cat[0])
		rect(44, y+15, split, 10, blue)
		rect(44+split, y+15, width(cat.sum())-split, 10, sky)
		y += 83
	}
	rect(44, y-23, 912, 2, line)
	y += 27
	label(44, y, "По дням", false, hint, face)
	var peak int64
	for _, d := range s.days {
		peak = max(peak, d.sum())
	}
	if peak > 0 {
		label(956, y, "Максимум  "+rule.Money(peak), true, hint, face)
	}
	step := 912 / len(s.days)
	bar := min(72, step-6)
	y += 192
	rect(44, y, 912, 2, line)
	for i, d := range s.days {
		x := 44 + i*step + (step-bar)/2
		if peak > 0 && d.sum() > 0 {
			h := max(2, int(float64(d.sum())/float64(peak)*165))
			split := int(float64(d[0]) / float64(d.sum()) * float64(h))
			rect(x, y-split, bar, split, blue)
			rect(x, y-h, bar, h-split, sky)
		}
		if len(s.days) <= 7 || i%3 == 0 {
			label(x+bar/2-16, y+39, s.from.AddDate(0, 0, i).Format("02"), false, hint, face)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode report: %w", err)
	}
	return buf.Bytes(), nil
}
