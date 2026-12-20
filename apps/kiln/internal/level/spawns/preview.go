package spawns

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

// MaxPreview bounds the preview's longer side in pixels.
const MaxPreview = 1024

// Preview colours.
var (
	previewBack      = color.NRGBA{0x16, 0x18, 0x1d, 0xff}
	previewFloor     = color.NRGBA{0x4a, 0x50, 0x5a, 0xff}
	previewObjective = color.NRGBA{0xff, 0xd7, 0x40, 0xff}
	// previewTeam are the teams' colours in order.
	previewTeam = []color.NRGBA{
		{0xef, 0x53, 0x50, 0xff}, {0x42, 0xa5, 0xf5, 0xff}, {0x66, 0xbb, 0x6a, 0xff}, {0xab, 0x47, 0xbc, 0xff},
		{0xff, 0xa7, 0x26, 0xff}, {0x26, 0xc6, 0xda, 0xff}, {0xec, 0x40, 0x7a, 0xff}, {0xd4, 0xe1, 0x57, 0xff},
	}
	// previewPickup are the pickup kinds' colours, others white.
	previewPickup = map[string]color.NRGBA{
		"health": {0x69, 0xf0, 0xae, 0xff}, "ammo": {0xff, 0xcc, 0x80, 0xff}, "armor": {0x80, 0xd8, 0xff, 0xff}, "powerup": {0xea, 0x80, 0xfc, 0xff},
	}
)

// Preview draws res top-down within size pixels on its longer side (MaxPreview when 0), X to the right and Z down: the walkable floor grey, each objective's and pickup's NSGo Game trigger cylinder as a tinted disc with an outline (objectives yellow, pickups by kind), spawns as filled discs and respawns as rings in their team's colour, each with a line along its facing.
func Preview(res *Result, size int) *image.NRGBA {
	if size <= 0 {
		size = MaxPreview
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	grow := func(p [2]float64, r float64) {
		lo = [2]float64{math.Min(lo[0], p[0]-r), math.Min(lo[1], p[1]-r)}
		hi = [2]float64{math.Max(hi[0], p[0]+r), math.Max(hi[1], p[1]+r)}
	}
	for _, poly := range res.floor {
		for _, p := range poly {
			grow(p, 0)
		}
	}
	for _, m := range res.Markers {
		grow([2]float64{m.Position[0], m.Position[2]}, ObjectiveTriggerRadius)
	}
	if lo[0] > hi[0] {
		lo, hi = [2]float64{-1, -1}, [2]float64{1, 1}
	}
	pad := 0.04 * math.Max(hi[0]-lo[0], hi[1]-lo[1])
	lo, hi = [2]float64{lo[0] - pad, lo[1] - pad}, [2]float64{hi[0] + pad, hi[1] + pad}
	scale := float64(size) / math.Max(math.Max(hi[0]-lo[0], hi[1]-lo[1]), 1e-9)
	w, h := max(1, int(math.Ceil((hi[0]-lo[0])*scale))), max(1, int(math.Ceil((hi[1]-lo[1])*scale)))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(previewBack), image.Point{}, draw.Src)
	px := func(x, z float64) (float32, float32) {
		return float32((x - lo[0]) * scale), float32((z - lo[1]) * scale)
	}

	fill := func(c color.NRGBA, alpha float64, path func(z *vector.Rasterizer)) {
		z := vector.NewRasterizer(w, h)
		path(z)
		c.A = uint8(math.Round(alpha * 255))
		z.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{})
	}
	polygon := func(z *vector.Rasterizer, pts [][2]float64) {
		for i, p := range pts {
			x, y := px(p[0], p[1])
			if i == 0 {
				z.MoveTo(x, y)
			} else {
				z.LineTo(x, y)
			}
		}
		z.ClosePath()
	}
	circle := func(c [2]float64, r float64) [][2]float64 {
		const n = 48
		pts := make([][2]float64, n)
		for i := range pts {
			a := 2 * math.Pi * float64(i) / n
			pts[i] = [2]float64{c[0] + r*math.Cos(a), c[1] + r*math.Sin(a)}
		}
		return pts
	}
	// ring fills the band between radii r-t and r, the inner circle wound the other way.
	ring := func(z *vector.Rasterizer, c [2]float64, r, t float64) {
		polygon(z, circle(c, r))
		inner := circle(c, math.Max(r-t, 0))
		for i, j := 0, len(inner)-1; i < j; i, j = i+1, j-1 {
			inner[i], inner[j] = inner[j], inner[i]
		}
		polygon(z, inner)
	}
	line := func(z *vector.Rasterizer, a, b [2]float64, t float64) {
		d := [2]float64{b[0] - a[0], b[1] - a[1]}
		l := math.Hypot(d[0], d[1])
		if l == 0 {
			return
		}
		n := [2]float64{-d[1] / l * t / 2, d[0] / l * t / 2}
		polygon(z, [][2]float64{{a[0] + n[0], a[1] + n[1]}, {b[0] + n[0], b[1] + n[1]}, {b[0] - n[0], b[1] - n[1]}, {a[0] - n[0], a[1] - n[1]}})
	}

	fill(previewFloor, 1, func(z *vector.Rasterizer) {
		for _, poly := range res.floor {
			polygon(z, poly)
		}
	})
	// Marker glyphs keep a readable size on large levels.
	minR := 5 / scale
	pen := math.Max(0.12, 1.5/scale)
	for _, m := range res.Markers {
		c := [2]float64{m.Position[0], m.Position[2]}
		switch m.Kind {
		case KindObjective, KindPickup:
			col, r := previewObjective, ObjectiveTriggerRadius
			if m.Kind == KindPickup {
				col, r = color.NRGBA{0xff, 0xff, 0xff, 0xff}, PickupTriggerRadius
				if pc, ok := previewPickup[m.PickupKind]; ok {
					col = pc
				}
			}
			r = math.Max(r, minR)
			fill(col, 0.3, func(z *vector.Rasterizer) { polygon(z, circle(c, r)) })
			fill(col, 1, func(z *vector.Rasterizer) { ring(z, c, r, pen) })
		case KindSpawn, KindRespawn:
			col := previewTeam[max(m.Team, 0)%len(previewTeam)]
			r := math.Max(0.5, minR)
			tip := [2]float64{c[0] + 2.4*r*math.Sin(m.Yaw), c[1] + 2.4*r*math.Cos(m.Yaw)}
			fill(col, 1, func(z *vector.Rasterizer) {
				if m.Kind == KindSpawn {
					polygon(z, circle(c, r))
				} else {
					ring(z, c, r, 2*pen)
				}
			})
			// Separate from the disc, since overlapping paths of opposite winding would cancel.
			fill(col, 1, func(z *vector.Rasterizer) { line(z, c, tip, 2*pen) })
		}
	}
	return img
}
