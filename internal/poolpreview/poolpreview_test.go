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

package poolpreview

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onsi/gomega"
	"github.com/sqmgr/sqmgr-api/pkg/model"
)

func decode(t *testing.T, card Card) image.Image {
	t.Helper()
	g := gomega.NewWithT(t)

	data, err := card.PNG()
	g.Expect(err).ShouldNot(gomega.HaveOccurred())

	// Set POOL_PREVIEW_DIR to look at the pictures
	if dir := os.Getenv("POOL_PREVIEW_DIR"); dir != "" {
		name := strings.ReplaceAll(t.Name(), "/", "_") + ".png"
		g.Expect(os.WriteFile(filepath.Join(dir, name), data, 0o600)).Should(gomega.Succeed())
	}

	img, err := png.Decode(bytes.NewReader(data))
	g.Expect(err).ShouldNot(gomega.HaveOccurred())
	g.Expect(img.Bounds()).Should(gomega.Equal(image.Rect(0, 0, Width, Height)))
	return img
}

// countSquares counts separate runs of a color along one row or column of pixels.
func countSquares(img image.Image, from, to, step image.Point) (taken, open int) {
	previous := img.At(0, 0)
	for p := from; p.X <= to.X && p.Y <= to.Y; p = p.Add(step) {
		current := img.At(p.X, p.Y)
		if current != previous {
			switch current {
			case colorTaken:
				taken++
			case colorOpen:
				open++
			}
		}
		previous = current
	}
	return taken, open
}

func TestCardSquares(t *testing.T) {
	right, down := image.Pt(1, 0), image.Pt(0, 1)

	for gridType, size := range map[model.GridType]image.Point{
		model.GridTypeStd100:  image.Pt(10, 10),
		model.GridTypeRoll100: image.Pt(10, 10),
		model.GridTypeStd50:   image.Pt(5, 10),
		model.GridTypeStd25:   image.Pt(5, 5),
	} {
		t.Run(string(gridType), func(t *testing.T) {
			g := gomega.NewWithT(t)

			// The first square of the first row, and the first square of the second row
			img := decode(t, Card{
				Name:     "Booster Club Squares",
				Game:     "Rivertown vs. Lakeside",
				Date:     "Sunday, February 14",
				GridType: gridType,
				Taken:    map[int]bool{1: true, size.X + 1: true},
			})

			start := image.Pt(margin, margin)
			taken, open := countSquares(img, start.Sub(right), image.Pt(margin+gridSize, margin), right)
			g.Expect([]int{taken, open}).Should(gomega.Equal([]int{1, size.X - 1}))

			taken, open = countSquares(img, start.Sub(down), image.Pt(margin, margin+gridSize), down)
			g.Expect([]int{taken, open}).Should(gomega.Equal([]int{2, size.Y - 2}))
		})
	}

	t.Run("strip10", func(t *testing.T) {
		g := gomega.NewWithT(t)
		img := decode(t, Card{
			Name:     "Office Strip",
			Game:     "Rivertown vs. Lakeside",
			Date:     "Sunday, February 14",
			GridType: model.GridTypeStrip10,
			Taken:    map[int]bool{2: true, 9: true},
		})

		y := Height - margin - 1
		taken, open := countSquares(img, image.Pt(margin-1, y), image.Pt(Width-1, y), right)
		g.Expect([]int{taken, open}).Should(gomega.Equal([]int{2, 8}))
	})
}

// accentHeight is how far accents on capital letters can rise above the text.
const accentHeight = 12

// Whatever the pool is called, the text must stay clear of the grid and the edges.
func TestCardTextStaysInside(t *testing.T) {
	for name, card := range map[string]Card{
		"long name":    {Name: strings.Repeat("Saint Margaret Booster Club ", 12), Game: strings.Repeat("Rivertown Riverhawks ", 6), Date: "Wednesday, September 30"},
		"one word":     {Name: strings.Repeat("W", 200), Game: strings.Repeat("W", 200), Date: strings.Repeat("W", 200)},
		"name only":    {Name: "Squares"},
		"blank":        {},
		"accents":      {Name: "Ñandú Café Squares", Game: "Zürich vs. Málaga"},
		"emoji only":   {Name: "🏈🏈🏈"},
		"emoji in it":  {Name: "🏈 Big Game Squares 🏈", Game: "Rivertown vs. Lakeside"},
		"strip, long":  {Name: strings.Repeat("Office Strip ", 20), Game: strings.Repeat("Rivertown ", 20), Date: "Sunday, February 14", GridType: model.GridTypeStrip10},
		"strip, blank": {GridType: model.GridTypeStrip10},
	} {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			if card.GridType == "" {
				card.GridType = model.GridTypeStd100
			}
			img := decode(t, card)

			clear := []image.Rectangle{
				image.Rect(0, 0, Width, margin-accentHeight),
				image.Rect(0, Height-margin, Width, Height),
				image.Rect(Width-margin, 0, Width, Height),
				image.Rect(0, 0, margin-2, Height),
			}
			if !card.GridType.IsStrip() {
				clear = append(clear, image.Rect(margin+gridSize, 0, margin+gridSize+columnGap-4, Height))
			}
			for _, area := range clear {
				for y := area.Min.Y; y < area.Max.Y; y++ {
					for x := area.Min.X; x < area.Max.X; x++ {
						if img.At(x, y) != colorBackground {
							t.Fatalf("something was drawn at %d,%d, which should be empty", x, y)
						}
					}
				}
			}

			// There is always a name, even if none of it could be drawn
			drawn := false
			for x := margin + 1; x < Width-margin && !drawn; x++ {
				for y := margin; y < margin+90; y++ {
					if r, gr, b, _ := img.At(x, y).RGBA(); r == 0xffff && gr == 0xffff && b == 0xffff {
						drawn = true
						break
					}
				}
			}
			g.Expect(drawn).Should(gomega.BeTrue(), "no name was drawn")
		})
	}
}

func TestPrintable(t *testing.T) {
	g := gomega.NewWithT(t)
	g.Expect(printable(fontName, "  🏈 Big   Game\n🏈 ")).Should(gomega.Equal("Big Game"))
	g.Expect(printable(fontDetail, "José & Zoë’s")).Should(gomega.Equal("José & Zoë’s"))
	g.Expect(printable(fontDetail, "🏈")).Should(gomega.BeEmpty())
}

func TestWrap(t *testing.T) {
	g := gomega.NewWithT(t)
	face, err := newFace(fontDetail, 40)
	g.Expect(err).ShouldNot(gomega.HaveOccurred())
	defer face.Close()

	lines, complete := wrap(face, "Rivertown vs. Lakeside", 1000, 1)
	g.Expect(lines).Should(gomega.Equal([]string{"Rivertown vs. Lakeside"}))
	g.Expect(complete).Should(gomega.BeTrue())

	lines, complete = wrap(face, "Rivertown vs. Lakeside", 260, 2)
	g.Expect(lines).Should(gomega.Equal([]string{"Rivertown vs.", "Lakeside"}))
	g.Expect(complete).Should(gomega.BeTrue())

	lines, complete = wrap(face, "Rivertown vs. Lakeside", 260, 1)
	g.Expect(lines).Should(gomega.HaveLen(1))
	g.Expect(lines[0]).Should(gomega.HaveSuffix(ellipsis))
	g.Expect(complete).Should(gomega.BeFalse())
}

func BenchmarkCardPNG(b *testing.B) {
	card := Card{Name: "Booster Club Squares", Game: "Rivertown vs. Lakeside", Date: "Sunday, February 14", GridType: model.GridTypeStd100}
	for i := 0; i < b.N; i++ {
		if _, err := card.PNG(); err != nil {
			b.Fatal(err)
		}
	}
}
