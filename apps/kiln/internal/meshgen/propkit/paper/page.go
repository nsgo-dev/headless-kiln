package paper

import (
	"image"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

const (
	regular = iota
	italic
	smallCaps
)

// The Go fonts ship inside golang.org/x/image, so parsing them cannot fail.
var fonts = sync.OnceValue(func() (out [3]*opentype.Font) {
	for i, ttf := range [][]byte{goregular.TTF, goitalic.TTF, gosmallcaps.TTF} {
		out[i], _ = opentype.Parse(ttf)
	}
	return out
})

// page is a sheet of paper under the pen: a canvas and how many of its texels make a millimetre.
type page struct {
	*Canvas
	mm   float64
	seed uint64
}

// newPage returns a blank page of w by h metres. gutter is the side bound into the book, 1 for the right one; the paper darkens there and at its edges.
func newPage(w, h float64, color string, gutter int, seed uint64) *page {
	px := 896
	p := &page{Canvas: NewCanvas(px, int(math.Round(float64(px)*h/w)), RGB(color), 0.9), mm: float64(px) / (w * 1000), seed: seed}
	age := RGB("#a07c46")
	p.Each(func(i int, x, y float64) {
		edge := min(x, y, float64(p.W)-x, float64(p.H)-y) / p.mm
		a := 0.12*Fractal(x/120, y/120, 0, 0, 4, seed) + 0.03*Noise(x/1.6, y/1.6, 0, 0, seed+3) + 0.2*math.Exp(-edge/4)
		in := x
		if gutter > 0 {
			in = float64(p.W) - x
		}
		p.Over(i, age, a)
		p.Color[i] = Scale(p.Color[i], 1-0.35*math.Exp(-in/p.mm/7))
	})
	return p
}

func (p *page) face(style int, mm float64) font.Face {
	f, _ := opentype.NewFace(fonts()[style], &opentype.FaceOptions{Size: mm * p.mm, DPI: 72, Hinting: font.HintingNone})
	return f
}

func width(f font.Face, s string) float64 { return float64(font.MeasureString(f, s)) / 64 }

// write sets s with its baseline starting at x, y, in texels.
func (p *page) write(f font.Face, s string, x, y float64, ink Vec, a float64) {
	b, _ := font.BoundString(f, s)
	x0, y0 := int(math.Floor(x))+b.Min.X.Floor()-1, int(math.Floor(y))+b.Min.Y.Floor()-1
	mask := image.NewAlpha(image.Rect(x0, y0, x0+(b.Max.X-b.Min.X).Ceil()+4, y0+(b.Max.Y-b.Min.Y).Ceil()+4))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6(math.Round(x * 64)), Y: fixed.Int26_6(math.Round(y * 64))}}
	d.DrawString(s)
	r := mask.Rect.Intersect(image.Rect(0, 0, p.W, p.H))
	for v := r.Min.Y; v < r.Max.Y; v++ {
		for u := r.Min.X; u < r.Max.X; u++ {
			if k := mask.AlphaAt(u, v).A; k > 0 {
				// Ink takes to paper unevenly.
				p.Over(v*p.W+u, ink, a*float64(k)/255*(0.85+0.15*Noise(float64(u)/5, float64(v)/5, 0, 0, p.seed+9)))
			}
		}
	}
}

func (p *page) centred(f font.Face, s string, y float64, ink Vec, a float64) {
	p.write(f, s, (float64(p.W)-width(f, s))/2, y, ink, a)
}

// set flows paragraphs into lines from top to bottom between left and right, all in texels, justified when full is true, and returns where the next line would go. narrow tells how far a line that starts at y is indented, as beside a drop cap.
func (p *page) set(f font.Face, paragraphs []string, left, right, top, bottom, leading float64, full bool, ink Vec, a float64, narrow func(y float64) float64) float64 {
	space := width(f, " ")
	y := top
	for n, text := range paragraphs {
		words := strings.Fields(text)
		first := true
		for len(words) > 0 && y <= bottom {
			x := left
			if narrow != nil {
				x += narrow(y)
			}
			if first && n > 0 {
				x += leading * 0.9
			}
			first = false
			used, k := 0.0, 0
			for k < len(words) {
				w := width(f, words[k])
				if k > 0 && x+used+w+space*float64(k) > right {
					break
				}
				used += w
				k++
			}
			gap := space
			if full && k < len(words) && k > 1 {
				gap = (right - x - used) / float64(k-1)
			}
			for _, w := range words[:k] {
				p.write(f, w, x, y, ink, a)
				x += width(f, w) + gap
			}
			words = words[k:]
			y += leading
		}
	}
	return y
}

// story is what the books print; it was written for them.
var story = []string{
	"The ferry came in at dusk with its lamps already lit, and nobody on the landing said a word until the rope was fast. There were eleven passengers and a goat. The harbour master counted them twice, wrote eleven in the book, and after some thought wrote down the goat as well.",
	"Ines had waited since noon. She had brought a coat for her uncle, because he never remembered the wind on this side of the water, and a loaf in a cloth, because he never remembered supper either. When the last lantern had gone up the hill she was still holding both.",
	"“He was to come today,” she said. “He wrote it. The third of the month, by the evening boat.”",
	"The harbour master turned the pages back with one finger. He was a careful man, and slow, and it was said in the village that he had never lost a boat, a letter or an argument. “There is a parcel,” he said at last. “It came in his name. It has holes in the lid.”",
	"It was a flat wooden box, no heavier than a hat, tied with green string. She set it on the wall under the lamp. Something inside it moved, very quietly, like a hand feeling its way along a shelf in the dark.",
	"Above them the first stars had come out over the lighthouse, and the keeper was late with his fire. That was the second odd thing that evening. The third was that the box, when she put her ear to it, was humming a song her uncle used to sing.",
	"She knew the words. Everyone on the island knew them. It was the song about the road under the sea, the one that children are taught to forget when they are old enough to swim.",
	"So she sat down on the cold stones, with the coat round her own shoulders now, and untied the string.",
}

// turnedStory starts the story at another paragraph for every seed.
func turnedStory(k int) []string {
	k %= len(story)
	return append(append([]string{}, story[k:]...), story[:k]...)
}
