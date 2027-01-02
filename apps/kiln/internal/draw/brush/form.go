package brush

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
)

// form is a letter of a font as the brush fills it in: how far each place lies from its edge, on a grid in hundredths of the letter, with the corners rounded and the lines a little swollen and uneven as wet hairs leave them, and which stroke runs there.
type form struct {
	nx, ny int
	x0, y0 float64
	far    []float64
	runs   []run
	// A place p of the letter lies at turn*p + by on the writing plane.
	turn, back complex128
	by         complex128
	scale      float64
}

// run is a stretch of ink as the brush would draw it: which way, from where, how long, and where its middle is across and how far its edges are from there.
type run struct {
	way, from, long, mid, half float64
	seed                       float64
	in                         bool
}

// The sides of the cells of a form, how much of the plane it holds round a letter, and how far the ink spreads beyond the outline.
const (
	formCell = .5
	formEdge = 6
	formInk  = .25
)

// newForm fills in the outlines, which are in hundredths, by brush or clean to the edge.
func newForm(loops [][]typeface.Pt, seed int, clean bool) *form {
	lo, hi := typeface.Bounds(loops)
	f := &form{x0: lo.X - formEdge, y0: lo.Y - formEdge, turn: 1, back: 1, scale: 1}
	f.nx, f.ny = int(math.Ceil((hi.X-lo.X+2*formEdge)/formCell))+1, int(math.Ceil((hi.Y-lo.Y+2*formEdge)/formCell))+1
	f.far = make([]float64, f.nx*f.ny)
	for i := range f.far {
		f.far[i] = formEdge
	}
	at := func(i, j int) (x, y float64) { return f.x0 + float64(i)*formCell, f.y0 + float64(j)*formCell }
	in := make([]bool, len(f.far))
	for _, l := range loops {
		for k, a := range l {
			b := l[(k+1)%len(l)]
			ux, uy := b.X-a.X, b.Y-a.Y
			n := ux*ux + uy*uy
			i0, i1 := int((min(a.X, b.X)-formEdge-f.x0)/formCell), int((max(a.X, b.X)+formEdge-f.x0)/formCell)+1
			j0, j1 := int((min(a.Y, b.Y)-formEdge-f.y0)/formCell), int((max(a.Y, b.Y)+formEdge-f.y0)/formCell)+1
			for j := max(j0, 0); j <= min(j1, f.ny-1); j++ {
				for i := max(i0, 0); i <= min(i1, f.nx-1); i++ {
					x, y := at(i, j)
					t := 0.0
					if n > 0 {
						t = min(max(((x-a.X)*ux+(y-a.Y)*uy)/n, 0), 1)
					}
					c := j*f.nx + i
					f.far[c] = min(f.far[c], math.Hypot(x-a.X-t*ux, y-a.Y-t*uy))
				}
			}
			for j := range f.ny {
				_, y := at(0, j)
				if (a.Y > y) == (b.Y > y) {
					continue
				}
				x := a.X + (y-a.Y)/uy*ux
				for i := range f.nx {
					if cx, _ := at(i, j); cx >= x {
						break
					}
					in[j*f.nx+i] = !in[j*f.nx+i]
				}
			}
		}
	}
	for i, yes := range in {
		if yes {
			f.far[i] = -f.far[i]
		}
	}
	if clean {
		f.strokes()
		return f
	}
	for range 2 {
		f.far = f.soft(f.far)
	}
	for j := range f.ny {
		for i := range f.nx {
			x, y := at(i, j)
			f.far[j*f.nx+i] += .9*(noise(x/7, y/7, seed)-.5) + .5*(noise(x/2.5, y/2.5, seed+1)-.5) - formInk
		}
	}
	f.strokes()
	return f
}

// soft averages each place with those around it.
func (f *form) soft(d []float64) []float64 {
	out := make([]float64, len(d))
	for j := range f.ny {
		for i := range f.nx {
			sum, n := 0.0, 0.0
			for _, o := range [5][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if x, y := i+o[0], j+o[1]; x >= 0 && x < f.nx && y >= 0 && y < f.ny {
					sum, n = sum+d[y*f.nx+x], n+1
				}
			}
			out[j*f.nx+i] = sum / n
		}
	}
	return out
}

// strokes finds which way the brush went at each place: along the longest way through the ink there, to the right, down, or down to either side.
func (f *form) strokes() {
	f.runs = make([]run, len(f.far))
	ways := [4][2]int{{1, 0}, {0, -1}, {1, -1}, {-1, -1}}
	reach := func(i, j int, d [2]int) int {
		for n := 1; ; n++ {
			x, y := i+n*d[0], j+n*d[1]
			if x < 0 || x >= f.nx || y < 0 || y >= f.ny || f.far[y*f.nx+x] > 0 {
				return n - 1
			}
		}
	}
	for j := range f.ny {
		for i := range f.nx {
			if f.far[j*f.nx+i] > 0 {
				continue
			}
			best := -1.0
			var r run
			for w, d := range ways {
				step := formCell * math.Hypot(float64(d[0]), float64(d[1]))
				before, after := float64(reach(i, j, [2]int{-d[0], -d[1]}))*step, float64(reach(i, j, d))*step
				if before+after <= best+formCell {
					continue
				}
				best = before + after
				across := [2]int{-d[1], d[0]}
				left, right := float64(reach(i, j, across))*step, float64(reach(i, j, [2]int{d[1], -d[0]}))*step
				r = run{way: math.Atan2(float64(d[1]), float64(d[0])), long: best + formCell, half: (left+right)/2 + formCell, in: true}
				sin, cos := math.Sincos(r.way)
				x, y := f.x0+float64(i)*formCell, f.y0+float64(j)*formCell
				r.from = x*cos + y*sin - before
				r.mid = y*cos - x*sin + (left-right)/2
				r.seed = math.Round(r.mid/9)*31 + float64(w)*17
			}
			f.runs[j*f.nx+i] = r
		}
	}
	// The edge takes after the ink beside it.
	for range 3 {
		next := make([]run, len(f.runs))
		copy(next, f.runs)
		for j := 1; j < f.ny-1; j++ {
			for i := 1; i < f.nx-1; i++ {
				c := j*f.nx + i
				for _, o := range [4]int{1, -1, f.nx, -f.nx} {
					if !next[c].in && f.runs[c+o].in {
						next[c] = f.runs[c+o]
					}
				}
			}
		}
		f.runs = next
	}
}

// place turns the letter about mid, scales it from the origin and moves it.
func (f *form) place(turn complex128, mid Pt, scale float64, by Pt) {
	m, s := complex(mid.X, mid.Y), complex(scale, 0)
	f.turn *= turn * s
	f.by = ((f.by-m)*turn+m)*s + complex(by.X, by.Y)
	f.back, f.scale = 1/f.turn, f.scale*scale
}

func (f *form) local(p Pt) (x, y float64) {
	l := (complex(p.X, p.Y) - f.by) * f.back
	return real(l), imag(l)
}

func (f *form) runAt(p Pt) run {
	x, y := f.local(p)
	i, j := int(math.Round((x-f.x0)/formCell)), int(math.Round((y-f.y0)/formCell))
	return f.runs[min(max(j, 0), f.ny-1)*f.nx+min(max(i, 0), f.nx-1)]
}

// dist is Mark.dist for a letter of a font.
func (f *form) dist(p Pt) (d, at, side float64) {
	x, y := f.local(p)
	u, v := (x-f.x0)/formCell, (y-f.y0)/formCell
	cu, cv := min(max(u, 0), float64(f.nx-1)-1e-9), min(max(v, 0), float64(f.ny-1)-1e-9)
	i, j := int(cu), int(cv)
	c := j*f.nx + i
	d = lerp(lerp(f.far[c], f.far[c+1], cu-float64(i)), lerp(f.far[c+f.nx], f.far[c+f.nx+1], cu-float64(i)), cv-float64(j))
	d += formCell * math.Hypot(u-cu, v-cv)
	if r := f.runAt(p); r.in {
		sin, cos := math.Sincos(r.way)
		at = min(max(x*cos+y*sin-r.from, 0), r.long) * f.scale
		side = (y*cos-x*sin-r.mid)/r.half + r.seed
	}
	return d * f.scale, at, side
}

// Named reads the name of a font that may be the brush: brush, brush:<font file> for a brush whose missing letters come from a font, or a font file. It gives neither for any other name.
func Named(font string) (byBrush bool, file string) {
	rest, byBrush := strings.CutPrefix(font, "brush")
	if byBrush && rest == "" {
		return true, ""
	}
	if after, ok := strings.CutPrefix(rest, ":"); byBrush && ok && typeface.IsFile(strings.TrimSpace(after)) {
		return true, strings.TrimSpace(after)
	}
	if typeface.IsFile(font) && !strings.HasPrefix(font, "brush:") {
		return false, font
	}
	return false, ""
}

// writer knows who draws which letter of a text: the brush, or the font with the brush's ink.
type writer struct {
	Text
	// script is set when the font draws all Chinese characters and kana it can, because the brush lacks one: two hands in one word look like a mistake.
	script bool
}

func (t Text) writer() (*writer, error) {
	missing := Missing(t.Text)
	if t.Font == nil {
		if len(missing) == 0 {
			return &writer{Text: t}, nil
		}
		more := ""
		if found := typeface.Find(t.Text, true); len(found) > 0 {
			more = fmt.Sprintf(", and font: %s draws them from a font of this machine", strconv.Quote("brush:"+found[0].Ref))
		}
		return nil, fmt.Errorf("the brush has no strokes for %s: it writes Latin letters, digits, kana and %d kanji; brush:<font file> takes the others from a font%s", typeface.Quoted(missing), len(kanji), more)
	}
	w := &writer{Text: t}
	ask := missing
	if t.Whole {
		ask = []rune(t.Text)
	}
	for _, r := range missing {
		w.script = w.script || unicode.Is(unicode.Han, r)
	}
	if missing = t.Font.Missing(string(ask)); len(missing) > 0 {
		return nil, fmt.Errorf("font %s has no %s%s", t.Font.Name, typeface.Quoted(missing), typeface.Hint(string(ask), true))
	}
	return w, nil
}

func (w *writer) letter(r rune, upright bool) (*glyph, bool) {
	if unicode.IsSpace(r) {
		return nil, false
	}
	if !w.Whole && !(w.script && typeface.Boxed(r) && w.Font.Has(r)) {
		if g, ok := letter(r, upright); ok || w.Font == nil {
			return g, ok
		}
	}
	got, err := w.Font.Glyph(r, 6)
	if err != nil || len(got.Loops) == 0 {
		return nil, false
	}
	g := &glyph{box: typeface.Boxed(r), clean: w.Clean}
	s, by := 100/w.Font.Capital(), Pt{}
	if g.box {
		if upright {
			got.Stand(r)
		}
		// A font leaves ground round each letter in its square; the strokes of the brush fill theirs.
		s = 106
		by = Pt{50 - s*got.Advance/2, 50 - s*(typeface.Foot+.5)}
	}
	m := Mark{}
	for _, l := range got.Loops {
		for i, p := range l {
			l[i] = typeface.Pt{X: p.X*s + by.X, Y: p.Y*s + by.Y}
		}
		// The space between letters is measured from points on their edges.
		for i, p := range l {
			q := l[(i+1)%len(l)]
			n := max(1, int(math.Ceil(math.Hypot(q.X-p.X, q.Y-p.Y)/3)))
			for k := range n {
				t := float64(k) / float64(n)
				m.Pts, m.R = append(m.Pts, Pt{lerp(p.X, q.X, t), lerp(p.Y, q.Y, t)}), append(m.R, formInk)
			}
		}
	}
	m.At = make([]float64, len(m.Pts))
	m.form = newForm(got.Loops, int(r), w.Clean)
	g.marks, g.ink = []Mark{m}, latinInk
	return g, true
}
