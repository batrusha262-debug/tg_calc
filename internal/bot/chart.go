package bot

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/go-fonts/dejavu/dejavusans"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/batrusha262-debug/tg_calc/internal/ledger"
)

func (s summary) chart(me, other string) ([]byte, error) {
	ttf, err := opentype.Parse(dejavusans.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse embedded font: %w", err)
	}
	face, err := opentype.NewFace(ttf, &opentype.FaceOptions{Size: 25, DPI: 72})
	if err != nil {
		return nil, fmt.Errorf("prepare font: %w", err)
	}
	defer func() { _ = face.Close() }()
	img := image.NewRGBA(image.Rect(0, 0, 1000, 525+len(s.order)*72))
	ink := color.RGBA{24, 46, 68, 255}
	teal := color.RGBA{0, 118, 124, 255}
	violet := color.RGBA{123, 79, 186, 255}
	line := color.RGBA{232, 238, 244, 255}
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	rect := func(x, y, w, h int, c color.RGBA) {
		if h > 0 && w > 0 {
			draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
	label := func(x, y int, str string, right bool) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: face}
		if right {
			x -= d.MeasureString(str).Ceil()
		}
		d.Dot = fixed.P(x, y)
		d.DrawString(str)
	}
	label(44, 55, "Расходы по категориям", false)
	label(956, 55, ledger.Money(s.totals.sum()), true)
	for i, name := range []string{me, other} {
		x := 44 + 456*i
		rect(x, 87, 20, 20, []color.RGBA{teal, violet}[i])
		if len([]rune(name)) > 12 {
			name = string([]rune(name)[:11]) + "…"
		}
		label(x+30, 107, name, false)
		label(x+30, 147, ledger.Money(s.totals[i]), false)
	}
	y := 206
	for _, key := range s.order {
		cat := s.categories[key]
		peak := s.categories[s.order[0]].sum()
		label(44, y, ledger.Categories[key], false)
		label(956, y, ledger.Money(cat.sum()), true)
		rect(44, y+12, 912, 16, line)
		split := int(cat[0] * 912 / peak)
		rect(44, y+12, split, 16, teal)
		rect(44+split, y+12, int(cat.sum()*912/peak)-split, 16, violet)
		y += 72
	}
	if s.totals.sum() == 0 {
		label(44, y, "Расходов нет", false)
		y += 40
	}
	label(44, y, "По дням · "+s.from.Format("02.01")+" — "+s.from.AddDate(0, 0, len(s.days)-1).Format("02.01"), false)
	var peak int64 = 1
	for _, d := range s.days {
		peak = max(peak, d.sum())
	}
	if s.totals.sum() > 0 {
		label(956, y, "Максимум "+ledger.Money(peak), true)
	}
	step := 912 / len(s.days)
	width := min(72, step-6)
	y += 202
	rect(44, y, 912, 2, line)
	for i, d := range s.days {
		x := 44 + i*step + (step-width)/2
		h := int(d.sum() * 174 / peak)
		split := int(d[0] * 174 / peak)
		rect(x, y-split, width, split, teal)
		rect(x, y-h, width, h-split, violet)
		if len(s.days) <= 7 || i%3 == 0 {
			label(x+width/2-14, y+38, s.from.AddDate(0, 0, i).Format("02"), false)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode report: %w", err)
	}
	return buf.Bytes(), nil
}
