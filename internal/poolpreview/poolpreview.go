/*
Copyright (C) 2026 Tom Peters

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

// Package poolpreview draws the picture that messaging apps show under a link
// to a pool.
package poolpreview

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/sqmgr/sqmgr-api/pkg/model"
)

// Width and Height are the size of the picture, in pixels. It's the size that
// link previews are designed around.
const (
	Width  = 1200
	Height = 630
)

const (
	margin     = 70
	gridSize   = Height - 2*margin
	columnGap  = 64
	logoWidth  = 260
	ellipsis   = "…"
	unnamed    = "Football squares pool"
	minCellGap = 4
)

var (
	colorBackground = color.RGBA{R: 0x0f, G: 0x12, B: 0x18, A: 0xff}
	colorTaken      = color.RGBA{R: 0x4c, G: 0xaf, B: 0x50, A: 0xff}
	colorOpen       = color.RGBA{R: 0x34, G: 0x3a, B: 0x45, A: 0xff}
	colorDetail     = color.RGBA{R: 0xd5, G: 0xd8, B: 0xdd, A: 0xff}
)

//go:embed assets/*.ttf assets/logo.png
var assets embed.FS

// The fonts are safe to share between requests. Faces made from them are not,
// so each picture makes its own.
var (
	fontName      = mustParseFont("assets/Anton-Regular.ttf")
	fontDetail    = mustParseFont("assets/Outfit-Regular.ttf")
	fontDetailTop = mustParseFont("assets/Outfit-SemiBold.ttf")
	logo          = mustScaleLogo("assets/logo.png", logoWidth)
)

// Card is what the picture shows. It has no field for who claimed a square,
// because the picture can be seen by anyone the link is forwarded to.
type Card struct {
	// Name is the pool's name
	Name string
	// Game describes what is being played. May be empty.
	Game string
	// Date is the day of the game. May be empty.
	Date string
	// GridType decides how the squares are laid out
	GridType model.GridType
	// Taken has the IDs of the squares that are no longer open. IDs start at 1.
	Taken map[int]bool
}

// PNG draws the card.
func (c Card) PNG() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	fill(img, img.Bounds(), colorBackground)

	text := image.Rect(margin+gridSize+columnGap, margin, Width-margin, Height-margin)
	if c.GridType.IsStrip() {
		// One row of squares needs the full width, so it goes under the text
		const stripHeight = 116
		text = image.Rect(margin, margin, Width-margin, Height-margin-stripHeight-40)
		c.drawSquares(img, image.Rect(margin, Height-margin-stripHeight, Width-margin, Height-margin))
	} else {
		c.drawSquares(img, image.Rect(margin, margin, margin+gridSize, margin+gridSize))
	}

	if err := c.drawText(img, text); err != nil {
		return nil, err
	}

	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		return nil, fmt.Errorf("encoding pool preview: %w", err)
	}

	return buf.Bytes(), nil
}

// layout returns the columns and rows the web app shows for a grid type.
func layout(gridType model.GridType) (cols, rows int) {
	switch gridType {
	case model.GridTypeStrip10:
		return 10, 1
	case model.GridTypeStd25:
		return 5, 5
	case model.GridTypeStd50:
		return 5, 10
	default:
		return 10, 10
	}
}

func (c Card) drawSquares(dst draw.Image, area image.Rectangle) {
	cols, rows := layout(c.GridType)

	for i := 0; i < cols*rows; i++ {
		col, row := i%cols, i/cols
		square := image.Rect(
			area.Min.X+col*(area.Dx()+minCellGap)/cols,
			area.Min.Y+row*(area.Dy()+minCellGap)/rows,
			area.Min.X+(col+1)*(area.Dx()+minCellGap)/cols-minCellGap,
			area.Min.Y+(row+1)*(area.Dy()+minCellGap)/rows-minCellGap,
		)

		squareColor := colorOpen
		if c.Taken[i+1] {
			squareColor = colorTaken
		}
		fill(dst, square, squareColor)
	}
}

func (c Card) drawText(dst draw.Image, area image.Rectangle) error {
	name := printable(fontName, c.Name)
	if name == "" {
		name = unnamed
	}

	logoTop := area.Max.Y - logo.Bounds().Dy()

	// Work out how tall the game and date are, so the name gets what's left
	details := []struct {
		text     string
		font     *opentype.Font
		maxLines int
	}{
		{text: printable(fontDetailTop, c.Game), font: fontDetailTop, maxLines: 2},
		{text: printable(fontDetail, c.Date), font: fontDetail, maxLines: 1},
	}

	const detailSize = 38
	const detailLineHeight = 50

	type line struct {
		text string
		face font.Face
	}
	var detailLines []line
	for _, detail := range details {
		if detail.text == "" {
			continue
		}

		face, err := newFace(detail.font, detailSize)
		if err != nil {
			return err
		}
		defer face.Close()

		wrapped, _ := wrap(face, detail.text, area.Dx(), detail.maxLines)
		for _, text := range wrapped {
			detailLines = append(detailLines, line{text: text, face: face})
		}
	}

	const nameGap = 24
	nameHeight := logoTop - nameGap - area.Min.Y - len(detailLines)*detailLineHeight - nameGap

	// Use the largest size that shows the whole name
	var nameLines []string
	var nameFace font.Face
	var nameLineHeight int
	for _, size := range []int{88, 74, 62, 52, 44} {
		face, err := newFace(fontName, float64(size))
		if err != nil {
			return err
		}
		defer face.Close()

		nameFace = face
		nameLineHeight = size * 6 / 5

		var complete bool
		nameLines, complete = wrap(face, name, area.Dx(), max(1, nameHeight/nameLineHeight))
		if complete {
			break
		}
	}

	y := area.Min.Y
	for _, text := range nameLines {
		drawLine(dst, nameFace, text, area.Min.X, y, nameLineHeight, color.White)
		y += nameLineHeight
	}

	y += nameGap
	for _, detail := range detailLines {
		drawLine(dst, detail.face, detail.text, area.Min.X, y, detailLineHeight, colorDetail)
		y += detailLineHeight
	}

	draw.Draw(dst, logo.Bounds().Add(image.Pt(area.Min.X, logoTop)), logo, image.Point{}, draw.Over)
	return nil
}

// wrap breaks text into at most maxLines lines that fit in width. It reports
// whether all of the text fit; if not, the last line ends in an ellipsis.
func wrap(face font.Face, text string, width, maxLines int) (lines []string, complete bool) {
	words := strings.Fields(text)
	complete = true

	current := ""
	for i, word := range words {
		next := word
		if current != "" {
			next = current + " " + word
		}

		if fits(face, next, width) {
			current = next
			continue
		}

		if current != "" {
			if len(lines) == maxLines-1 {
				rest := current + " " + strings.Join(words[i:], " ")
				return append(lines, truncate(face, rest, width)), false
			}
			lines = append(lines, current)
		}

		// A single word can be wider than the line
		current = word
		if !fits(face, word, width) {
			current = truncate(face, word, width)
			complete = false
		}
	}

	if current != "" {
		lines = append(lines, current)
	}

	return lines, complete
}

// truncate shortens text until it fits in width with an ellipsis on the end.
func truncate(face font.Face, text string, width int) string {
	runes := []rune(text)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		shortened := strings.TrimSpace(string(runes)) + ellipsis
		if fits(face, shortened, width) {
			return shortened
		}
	}

	return ellipsis
}

func fits(face font.Face, text string, width int) bool {
	return font.MeasureString(face, text).Ceil() <= width
}

// printable drops the characters the font can't draw, such as emoji, which
// would otherwise show up as empty boxes.
func printable(f *opentype.Font, text string) string {
	var buf sfnt.Buffer
	kept := strings.Map(func(r rune) rune {
		if r == ' ' {
			return r
		}
		if index, err := f.GlyphIndex(&buf, r); err != nil || index == 0 {
			return -1
		}
		return r
	}, text)

	return strings.Join(strings.Fields(kept), " ")
}

// drawLine draws text in a line that starts at top and is lineHeight tall.
func drawLine(dst draw.Image, face font.Face, text string, x, top, lineHeight int, textColor color.Color) {
	metrics := face.Metrics()
	leading := lineHeight - (metrics.Ascent + metrics.Descent).Ceil()
	drawer := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(textColor),
		Face: face,
		Dot:  fixed.P(x, top+leading/2+metrics.Ascent.Ceil()),
	}
	drawer.DrawString(text)
}

func fill(dst draw.Image, area image.Rectangle, fillColor color.Color) {
	draw.Draw(dst, area, image.NewUniform(fillColor), image.Point{}, draw.Src)
}

func newFace(f *opentype.Font, size float64) (font.Face, error) {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, fmt.Errorf("loading font face: %w", err)
	}

	return face, nil
}

func mustParseFont(path string) *opentype.Font {
	data, err := assets.ReadFile(path)
	if err != nil {
		panic(err)
	}

	f, err := opentype.Parse(data)
	if err != nil {
		panic(err)
	}

	return f
}

func mustScaleLogo(path string, width int) *image.RGBA {
	data, err := assets.ReadFile(path)
	if err != nil {
		panic(err)
	}

	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}

	scaled := image.NewRGBA(image.Rect(0, 0, width, src.Bounds().Dy()*width/src.Bounds().Dx()))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Src, nil)
	return scaled
}
