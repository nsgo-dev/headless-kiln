package cuekit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cues"
	"github.com/nsgo-dev/nsgo-game/pkg/cues/cuefx"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Contact sheet layout: a header, then one row per cue of its label, its particles, its flash and its shake curve. particleSpan is how long after firing the particle column looks for a one-shot cue's fullest frame, and particleHeldAt when it shows a while-active one.
const (
	sheetHeader    = 18
	sheetRow       = 100
	labelW         = 150
	particlesW     = 160
	flashW2        = 160
	shakeW         = 220
	particleSpan   = time.Second
	particleHeldAt = 800 * time.Millisecond
)

var (
	sheetBG   = color.NRGBA{0x1b, 0x1d, 0x22, 0xff}
	cellBG    = color.NRGBA{0x10, 0x11, 0x14, 0xff}
	textMain  = color.NRGBA{0xee, 0xee, 0xee, 0xff}
	textDim   = color.NRGBA{0x9a, 0xa0, 0xa8, 0xff}
	gridLine  = color.NRGBA{0x3a, 0x3d, 0x44, 0xff}
	shakeX    = color.NRGBA{0xf9, 0x9a, 0x2e, 0xff}
	shakeY    = color.NRGBA{0x38, 0xbd, 0xf8, 0xff}
	limitLine = color.NRGBA{0xe1, 0x4d, 0x4d, 0xff}
	spriteCol = color.NRGBA{0x8a, 0x8f, 0x98, 0xff}
)

// Sheet draws the contact sheet of the cue file set, whose files load from root as the game's would, with what Build reported about it: per cue its particles a moment after firing, as NSGo Game's cuefx runner spawns and steps them, its target sprite at the flash's start and halfway through, as Runner.FlashState tints it, and its shake's camera offset over time against the comfort limit.
func Sheet(set *cues.Set, res *Result, root string) (*image.NRGBA, error) {
	w := labelW + particlesW + flashW2 + shakeW
	img := image.NewNRGBA(image.Rect(0, 0, w, sheetHeader+sheetRow*len(set.Cues)))
	fill(img, img.Bounds(), sheetBG)
	for _, h := range []struct {
		x int
		s string
	}{{4, "cue"}, {labelW + 4, "particles"}, {labelW + particlesW + 4, "flash"}, {labelW + particlesW + flashW2 + 4, "shake"}} {
		text(img, h.x, 2, h.s, textDim)
	}
	bg, _ := cuefx.ParseColor(res.Background)
	reports := map[string]CueReport{}
	for _, r := range res.Cues {
		reports[r.Tag] = r
	}
	for i, c := range set.Cues {
		y := sheetHeader + i*sheetRow
		rep := reports[c.Tag]
		label(img, 4, y+4, c, rep)
		cell := image.Rect(labelW+2, y+2, labelW+particlesW-2, y+sheetRow-2)
		fill(img, cell, cellBG)
		if c.Particles != nil {
			if err := drawParticles(img, cell, c, root, res.SpriteSize); err != nil {
				return nil, err
			}
		}
		cell = image.Rect(labelW+particlesW+2, y+2, labelW+particlesW+flashW2-2, y+sheetRow-2)
		fill(img, cell, toNRGBA(bg))
		if c.Flash != nil {
			drawFlash(img, cell, c)
		}
		cell = image.Rect(labelW+particlesW+flashW2+2, y+2, w-2, y+sheetRow-2)
		fill(img, cell, cellBG)
		if tr := res.Shakes[c.Tag]; tr != nil {
			drawShake(img, cell, tr, res.MaxShake)
		}
	}
	return img, nil
}

func label(img *image.NRGBA, x, y int, c cues.Cue, rep CueReport) {
	text(img, x, y, clip(c.Tag, 20), textMain)
	var lines []string
	if p := rep.Particles; p != nil {
		lines = append(lines, "fx "+p.Source)
	}
	if s := rep.Sound; s != nil {
		src := s.Source
		if s.Seconds > 0 {
			src += fmt.Sprintf(" %.2fs", s.Seconds)
		}
		lines = append(lines, "sfx "+src)
	}
	if s := rep.Shake; s != nil {
		lines = append(lines, fmt.Sprintf("shake %s %s", fnum(s.Amplitude), s.Duration))
	}
	if f := rep.Flash; f != nil {
		lines = append(lines, fmt.Sprintf("flash %s %s", f.Color, f.Duration))
	}
	if c.Animation != "" {
		lines = append(lines, "anim "+c.Animation)
	}
	mode := "once"
	if c.WhileActive {
		mode = "while active"
	}
	lines = append(lines, mode)
	for j, l := range lines {
		text(img, x, y+15+13*j, clip(l, 20), textDim)
	}
}

// drawParticles fires c on a cuefx runner loading root, attached at the bottom middle of cell, steps it at 60 Hz and draws every live particle of the frame where a one-shot's particles light the most pixels, or of a held cue's frame at particleHeldAt, as a disk the size of its frame, added onto the cell.
func drawParticles(img *image.NRGBA, cell image.Rectangle, c cues.Cue, root string, spriteSize float64) error {
	var loadErr error
	ax, ay := float32(cell.Min.X+cell.Dx()/2), float32(cell.Max.Y-cell.Dy()/4)
	r, err := cuefx.NewRunner(&cues.Set{Version: cues.CurrentVersion, Cues: []cues.Cue{{Tag: c.Tag, Once: c.Once, WhileActive: c.WhileActive, Particles: c.Particles}}}, cuefx.Config{
		FS:            os.DirFS(root),
		OnError:       func(_ cues.Event, err error) { loadErr = err },
		ResolveAttach: func(string, string) (float32, float32, bool) { return ax, ay, true },
	})
	if err != nil {
		return err
	}
	kind, span := cues.EventExecuted, particleSpan
	if !c.Once {
		kind, span = cues.EventAdded, particleHeldAt
	}
	r.Dispatch(cues.Event{Tag: c.Tag, Target: target, Instance: "sheet", Kind: kind, Step: 1})
	if loadErr != nil {
		return loadErr
	}
	type dot struct {
		x, y, r, a float64
		c          core.Color
	}
	var best []dot
	bestLit := -1
	scratch := image.NewNRGBA(cell)
	for t := time.Duration(0); t < span; t += frame {
		r.Update(frame)
		var dots []dot
		r.ForEachEmitter(func(e *particles.Emitter) {
			for _, p := range e.Particles() {
				x, y := e.ParticleWorldPos(p)
				dots = append(dots, dot{float64(x), float64(y), math.Max(0.75, float64(p.Size)*spriteSize/2), float64(p.Alpha), p.Color})
			}
		})
		// A one-shot shows the frame whose particles light the most pixels; a held cue its last.
		if !c.Once {
			best = dots
			continue
		}
		fill(scratch, cell, cellBG)
		for _, d := range dots {
			addDisk(scratch, cell, d.x, d.y, d.r, d.c, d.a)
		}
		lit := 0
		for i := 0; i < len(scratch.Pix); i += 4 {
			if scratch.Pix[i] != cellBG.R || scratch.Pix[i+1] != cellBG.G || scratch.Pix[i+2] != cellBG.B {
				lit++
			}
		}
		if lit > bestLit {
			best, bestLit = dots, lit
		}
	}
	for _, d := range best {
		addDisk(img, cell, d.x, d.y, d.r, d.c, d.a)
	}
	return nil
}

// drawFlash draws the target sprite twice: at the flash's start and halfway through it, as cuefx's FlashState tints it.
func drawFlash(img *image.NRGBA, cell image.Rectangle, c cues.Cue) {
	r, err := cuefx.NewRunner(&cues.Set{Version: cues.CurrentVersion, Cues: []cues.Cue{{Tag: c.Tag, Once: true, Flash: c.Flash}}}, cuefx.Config{})
	if err != nil {
		return
	}
	r.Dispatch(cues.Event{Tag: c.Tag, Target: target, Instance: "sheet", Kind: cues.EventExecuted, Step: 1})
	half := time.Duration(c.Flash.Duration) / 2
	for k, at := range []time.Duration{0, half} {
		if k == 1 {
			r.Update(at)
		}
		col, alpha, ok := r.FlashState(target)
		sprite := spriteCol
		if ok {
			sprite = blend(spriteCol, col, float64(alpha))
		}
		x := cell.Min.X + cell.Dx()/4 + k*cell.Dx()/2
		fill(img, image.Rect(x-18, cell.Min.Y+14, x+18, cell.Max.Y-18), sprite)
		text(img, x-18, cell.Max.Y-16, map[int]string{0: "start", 1: "half"}[k], textDim)
	}
}

// drawShake plots the shake's camera offset over its duration, X orange and Y blue, with the comfort limit in red.
func drawShake(img *image.NRGBA, cell image.Rectangle, tr *ShakeTrace, limit float64) {
	scale := math.Max(limit, tr.Peak) * 1.1
	if scale <= 0 {
		return
	}
	mid := (cell.Min.Y + cell.Max.Y) / 2
	half := float64(cell.Dy())/2 - 2
	yOf := func(v float64) int { return mid - int(math.Round(v/scale*half)) }
	line(img, cell.Min.X, mid, cell.Max.X-1, mid, gridLine)
	for x := cell.Min.X; x < cell.Max.X; x += 4 {
		img.SetNRGBA(x, yOf(limit), limitLine)
		img.SetNRGBA(x, yOf(-limit), limitLine)
	}
	n := len(tr.X)
	if n == 0 {
		return
	}
	xOf := func(i int) int { return cell.Min.X + i*(cell.Dx()-1)/max(1, n-1) }
	for _, s := range []struct {
		v []float64
		c color.NRGBA
	}{{tr.X, shakeX}, {tr.Y, shakeY}} {
		for i := 1; i < n; i++ {
			line(img, xOf(i-1), yOf(s.v[i-1]), xOf(i), yOf(s.v[i]), s.c)
		}
	}
	text(img, cell.Min.X+3, cell.Min.Y+1, fmt.Sprintf("peak %s, limit %s", fnum(tr.Peak), fnum(limit)), textDim)
}

func toNRGBA(c core.Color) color.NRGBA {
	return color.NRGBA{uint8(uint32(c) >> 24), uint8(uint32(c) >> 16), uint8(uint32(c) >> 8), 0xff}
}

// blend mixes c over base at alpha a times c's own alpha.
func blend(base color.NRGBA, c core.Color, a float64) color.NRGBA {
	a *= float64(uint32(c)&0xff) / 255
	m := func(b uint8, shift uint) uint8 {
		return uint8(math.Round(float64(b) + (float64(uint32(c)>>shift&0xff)-float64(b))*a))
	}
	return color.NRGBA{m(base.R, 24), m(base.G, 16), m(base.B, 8), 0xff}
}

// addDisk adds c at alpha a onto the pixels of a disk of radius r at x, y inside clip.
func addDisk(img *image.NRGBA, clip image.Rectangle, x, y, r float64, c core.Color, a float64) {
	if a <= 0 {
		return
	}
	rect := image.Rect(int(math.Floor(x-r)), int(math.Floor(y-r)), int(math.Ceil(x+r))+1, int(math.Ceil(y+r))+1).Intersect(clip)
	cr, cg, cb := float64(uint32(c)>>24), float64(uint32(c)>>16&0xff), float64(uint32(c)>>8&0xff)
	for py := rect.Min.Y; py < rect.Max.Y; py++ {
		for px := rect.Min.X; px < rect.Max.X; px++ {
			d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
			cov := math.Max(0, math.Min(1, r+0.5-d))
			if cov <= 0 {
				continue
			}
			k := a * cov
			o := img.NRGBAAt(px, py)
			add := func(v uint8, s float64) uint8 { return uint8(math.Min(255, float64(v)+s*k)) }
			img.SetNRGBA(px, py, color.NRGBA{add(o.R, cr), add(o.G, cg), add(o.B, cb), 0xff})
		}
	}
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func line(img *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	e := dx + dy
	for {
		img.SetNRGBA(x0, y0, c)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * e
		if e2 >= dy {
			e += dy
			x0 += sx
		}
		if e2 <= dx {
			e += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func text(img *image.NRGBA, x, y int, s string, c color.NRGBA) {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y+basicfont.Face7x13.Ascent)}
	d.DrawString(s)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.TrimSpace(s[:n-1]) + "~"
}
