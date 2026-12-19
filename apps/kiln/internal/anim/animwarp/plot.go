package animwarp

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// Scenario is one warped playback a plot draws: the named window's target placed at Target in clip space.
type Scenario struct {
	Window string
	Target Transform
}

var (
	plotBG       = color.RGBA{16, 18, 24, 255}
	plotGrid     = color.RGBA{40, 44, 54, 255}
	plotAxis     = color.RGBA{70, 76, 90, 255}
	plotAuthored = color.RGBA{150, 156, 170, 255}
	plotWindow   = color.RGBA{255, 196, 64, 255}
	plotLabel    = color.RGBA{230, 232, 238, 255}
	plotPill     = color.RGBA{0, 0, 0, 170}
	plotColors   = []color.RGBA{{96, 186, 255, 255}, {240, 110, 150, 255}, {120, 226, 140, 255}, {200, 150, 255, 255}}
)

// Plot draws the clip's root trajectory seen from above, with the character's start facing up the image and its right to the right: the authored path in grey with its windows in amber, and for each scenario the path warped toward its target, in its own colour, with the target marked. Every path is played at fps.
func Plot(c *Clip, windows []Window, scenarios []Scenario, fps float64, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, img.Bounds(), plotBG)
	start := c.Track.At(0)
	type path struct {
		times []float64
		roots []Transform
		col   color.RGBA
		win   []Window
		tgt   *Scenario
	}
	at, ar := Simulate(nil, c.Track, start, nil, fps)
	paths := []path{{at, ar, plotAuthored, windows, nil}}
	for i := range scenarios {
		sc := scenarios[i]
		var ws []Window
		for _, win := range windows {
			if win.Target == sc.Window {
				ws = append(ws, win)
			}
		}
		t, r := Simulate(ws, c.Track, start, map[string]Transform{sc.Window: sc.Target}, fps)
		paths = append(paths, path{t, r, plotColors[i%len(plotColors)], ws, &scenarios[i]})
	}
	// Bounds in the ground plane, screen x = -x, screen up = +z.
	minX, maxX, minZ, maxZ := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	grow := func(p [3]float64) {
		minX, maxX = min(minX, -p[0]), max(maxX, -p[0])
		minZ, maxZ = min(minZ, p[2]), max(maxZ, p[2])
	}
	for _, p := range paths {
		for _, r := range p.roots {
			grow(r.Pos)
		}
		if p.tgt != nil {
			grow(p.tgt.Target.Pos)
		}
	}
	const pad, top = 48, 56
	scale := min(float64(w-2*pad)/max(maxX-minX, 0.5), float64(h-pad-top)/max(maxZ-minZ, 0.5))
	cx, cz := (minX+maxX)/2, (minZ+maxZ)/2
	px := func(p [3]float64) (float64, float64) {
		return float64(w)/2 + (-p[0]-cx)*scale, float64(top) + float64(h-pad-top)/2 - (p[2]-cz)*scale
	}
	// Grid every 0.5 m.
	step := 0.5
	for step*scale < 40 {
		step *= 2
	}
	for g := math.Floor((cx-float64(w)/2/scale)/step) * step; g <= cx+float64(w)/2/scale; g += step {
		x := int(math.Round(float64(w)/2 + (g-cx)*scale))
		col := plotGrid
		if math.Abs(g) < 1e-9 {
			col = plotAxis
		}
		fill(img, image.Rect(x, 0, x+1, h), col)
	}
	for g := math.Floor((cz-float64(h)/2/scale)/step) * step; g <= cz+float64(h)/2/scale; g += step {
		y := int(math.Round(float64(top) + float64(h-pad-top)/2 - (g-cz)*scale))
		col := plotGrid
		if math.Abs(g) < 1e-9 {
			col = plotAxis
		}
		fill(img, image.Rect(0, y, w, y+1), col)
	}
	inWindow := func(ws []Window, t0, t1 float64) bool {
		for _, win := range ws {
			if t0 >= win.Start-1e-9 && t1 <= win.End+1e-9 {
				return true
			}
		}
		return false
	}
	for pi, p := range paths {
		for k := 1; k < len(p.roots); k++ {
			x0, y0 := px(p.roots[k-1].Pos)
			x1, y1 := px(p.roots[k].Pos)
			col, r := p.col, 1.5
			if inWindow(p.win, p.times[k-1], p.times[k]) {
				r = 3.5
				if pi == 0 {
					col = plotWindow
				}
			}
			line(img, x0, y0, x1, y1, r, col)
		}
		end := p.roots[len(p.roots)-1]
		x, y := px(end.Pos)
		f := rotY([3]float64{0, 0, 1}, end.Yaw)
		line(img, x, y, x-f[0]*18, y-f[2]*18, 1.5, p.col)
		disc(img, x, y, 4, p.col)
		if p.tgt != nil {
			tx, ty := px(p.tgt.Target.Pos)
			line(img, tx-9, ty-9, tx+9, ty+9, 1.5, p.col)
			line(img, tx-9, ty+9, tx+9, ty-9, 1.5, p.col)
			tf := rotY([3]float64{0, 0, 1}, p.tgt.Target.Yaw)
			line(img, tx, ty, tx-tf[0]*26, ty-tf[2]*26, 1, p.col)
		}
	}
	sx, sy := px(start.Pos)
	disc(img, sx, sy, 5, plotLabel)
	// Mark where each window's target lands in the authored clip.
	for _, win := range windows {
		end := c.Track.At(win.End)
		tp := end.Pos
		o := rotY(win.TargetOffset, end.Yaw)
		tp = [3]float64{tp[0] + o[0], tp[1] + o[1], tp[2] + o[2]}
		x, y := px(tp)
		ring(img, x, y, 7, plotWindow)
	}
	mediacore.DrawLabel(img, image.Pt(10, 10), strings.ToUpper(fmt.Sprintf("%s  ROOT %s  %.2f S  GRID %.1f M", c.Name, c.Root, c.Duration, step)), 2, plotLabel, plotPill)
	legend := []struct {
		s   string
		col color.RGBA
	}{{"AUTHORED", plotAuthored}, {"WINDOW", plotWindow}}
	for i, sc := range scenarios {
		legend = append(legend, struct {
			s   string
			col color.RGBA
		}{strings.ToUpper(fmt.Sprintf("%s TO %.2f %.2f %.2f YAW %.0f", sc.Window, sc.Target.Pos[0], sc.Target.Pos[1], sc.Target.Pos[2], deg(sc.Target.Yaw))), plotColors[i%len(plotColors)]})
	}
	x := 10
	for _, l := range legend {
		fill(img, image.Rect(x, 34, x+12, 46), l.col)
		mediacore.DrawLabel(img, image.Pt(x+16, 32), l.s, 2, plotLabel, plotPill)
		x += 16 + len(l.s)*8 + 18
	}
	return img
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func disc(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	for y := int(math.Floor(cy - r)); y <= int(math.Ceil(cy+r)); y++ {
		for x := int(math.Floor(cx - r)); x <= int(math.Ceil(cx+r)); x++ {
			if dx, dy := float64(x)-cx, float64(y)-cy; dx*dx+dy*dy <= r*r && image.Pt(x, y).In(img.Bounds()) {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func ring(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	for a := 0.0; a < 2*math.Pi; a += 0.02 {
		disc(img, cx+r*math.Cos(a), cy+r*math.Sin(a), 1, c)
	}
}

func line(img *image.RGBA, x0, y0, x1, y1, r float64, c color.RGBA) {
	n := int(math.Ceil(math.Hypot(x1-x0, y1-y0)/0.5)) + 1
	for i := 0; i <= n; i++ {
		u := float64(i) / float64(n)
		disc(img, x0+u*(x1-x0), y0+u*(y1-y0), r, c)
	}
}
