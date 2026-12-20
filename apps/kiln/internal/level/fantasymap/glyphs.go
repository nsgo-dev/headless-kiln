package fantasymap

import (
	"math"
	"slices"
)

// glyph is one drawn symbol standing on its base point.
type glyph struct {
	kind       int
	x, y, w, h float64
	tilt       float64
}

const (
	glyphMountain = iota
	glyphHill
	glyphTree
	glyphConifer
	glyphPalm
	glyphTuft
	glyphDune
)

// blocks marks pixels, in 4-pixel blocks, that glyphs keep off: rivers and settlements.
type blocks struct {
	w, h int
	b    []bool
}

const blockPx = 4

func newBlocks(w, h int) *blocks {
	bw, bh := (w+blockPx-1)/blockPx, (h+blockPx-1)/blockPx
	return &blocks{bw, bh, make([]bool, bw*bh)}
}

func (b *blocks) mark(x, y, r float64) {
	for by := int((y - r) / blockPx); by <= int((y+r)/blockPx); by++ {
		for bx := int((x - r) / blockPx); bx <= int((x+r)/blockPx); bx++ {
			if bx >= 0 && by >= 0 && bx < b.w && by < b.h {
				b.b[by*b.w+bx] = true
			}
		}
	}
}

func (b *blocks) free(x0, y0, x1, y1 float64) bool {
	for by := int(y0 / blockPx); by <= int(y1/blockPx); by++ {
		for bx := int(x0 / blockPx); bx <= int(x1/blockPx); bx++ {
			if bx >= 0 && by >= 0 && bx < b.w && by < b.h && b.b[by*b.w+bx] {
				return false
			}
		}
	}
	return true
}

// glyphs scatters mountains and hills over high ground and trees, swamp tufts and dunes over their biomes on jittered grids, then draws them back to front so nearer glyphs overlap farther ones.
func (d *drawer) glyphs() {
	m := d.m
	if min(d.w, d.h) < 96 {
		return
	}
	occ := newBlocks(d.w, d.h)
	for i, pts := range d.riverPts {
		for k, p := range pts {
			occ.mark(p[0], p[1], d.riverW[i][k]/2+1)
		}
	}
	for _, st := range m.Settlements {
		x, y := m.Pos(st.Cell)
		occ.mark(x, y, math.Max(5, 14*d.s))
	}
	onLand := func(x, y float64) bool {
		xi, yi := int(x), int(y)
		return xi >= 0 && yi >= 0 && xi < d.w && yi < d.h && d.sd[yi*d.w+xi] > 1.5
	}
	inFrame := func(x0, y0, x1, y1 float64) bool {
		f := d.frame + 2
		return x0 > f && y0 > f && x1 < float64(d.w)-f && y1 < float64(d.h)-f
	}
	var gs []glyph
	scatter := func(spacing float64, try func(x, y float64)) {
		row := 0
		for y := spacing / 2; y < float64(d.h); y += spacing * 0.866 {
			off := 0.0
			if row%2 == 1 {
				off = spacing / 2
			}
			row++
			for x := spacing/2 + off; x < float64(d.w); x += spacing {
				try(x+(d.rng.Float64()-0.5)*spacing*0.7, y+(d.rng.Float64()-0.5)*spacing*0.7)
			}
		}
	}
	ms := math.Max(9, 30*d.s)
	scatter(ms*0.8, func(x, y float64) {
		h := m.heightAt(x, y)
		if h < m.HillLevel {
			return
		}
		g := glyph{kind: glyphHill, x: x, y: y, w: ms * (0.7 + 0.25*d.rng.Float64()), tilt: d.rng.Float64()*2 - 1}
		g.h = g.w * 0.42
		if h >= m.MountainLevel {
			e := (h - m.MountainLevel) / math.Max(1e-9, 1-m.MountainLevel)
			g.kind = glyphMountain
			g.w = ms * (1 + 0.5*e) * (0.85 + 0.3*d.rng.Float64())
			g.h = g.w * (0.75 + 0.35*e + 0.15*d.rng.Float64())
		}
		x0, y0, x1, y1 := x-g.w/2, y-g.h, x+g.w/2, y+1
		if !onLand(x0, y) || !onLand(x1, y) || !onLand(x, y) || !inFrame(x0, y0, x1, y1) || !occ.free(x-g.w*0.3, y-g.h*0.4, x+g.w*0.3, y) {
			return
		}
		gs = append(gs, g)
	})
	if d.pal.trees {
		ts := math.Max(4, 11*d.s)
		scatter(ts, func(x, y float64) {
			c := m.cellAt(x, y)
			if m.Water[c] || m.Heights[c] >= m.HillLevel {
				return
			}
			var kind int
			switch m.Biome[c] {
			case BiomeForest:
				kind = glyphTree
			case BiomeTaiga:
				kind = glyphConifer
			case BiomeRainforest:
				kind = glyphPalm
			case BiomeSwamp:
				if d.rng.Float64() > 0.35 {
					return
				}
				kind = glyphTuft
			case BiomeDesert:
				if d.rng.Float64() > 0.12 {
					return
				}
				kind = glyphDune
			default:
				return
			}
			if d.rng.Float64() > 0.25+0.85*m.Moisture[c] && kind != glyphDune {
				return
			}
			g := glyph{kind: kind, x: x, y: y, w: ts * (0.75 + 0.3*d.rng.Float64())}
			g.h = g.w * 1.25
			if kind == glyphDune {
				g.w *= 2.2
				g.h = g.w * 0.25
			}
			if !onLand(x-g.w/2, y) || !onLand(x+g.w/2, y) || !inFrame(x-g.w/2, y-g.h, x+g.w/2, y) || !occ.free(x-g.w/2, y-g.h*0.5, x+g.w/2, y) {
				return
			}
			gs = append(gs, g)
		})
	}
	slices.SortStableFunc(gs, func(a, b glyph) int {
		switch {
		case a.y < b.y:
			return -1
		case a.y > b.y:
			return 1
		}
		return 0
	})
	for _, g := range gs {
		d.drawGlyph(g)
	}
}

// cellAt returns the grid cell nearest pixel (x, y).
func (m *Map) cellAt(x, y float64) int {
	i := min(max(int(math.Round(x/m.CellX)), 0), m.GridW-1)
	j := min(max(int(math.Round(y/m.CellY)), 0), m.GridH-1)
	return j*m.GridW + i
}

func (d *drawer) drawGlyph(g glyph) {
	ink := d.pal.ink
	lw := math.Max(0.55, 1.15*d.s)
	opaque := d.style != StyleAtlas
	fillA := 1.0
	if !opaque {
		fillA = 0.55
	}
	x, y, w, h := g.x, g.y, g.w, g.h
	switch g.kind {
	case glyphMountain:
		px := x + g.tilt*w*0.08
		peak := [2]float64{px, y - h}
		l, r := [2]float64{x - w/2, y}, [2]float64{x + w/2, y}
		foot := [2]float64{px + w*0.12, y}
		d.c.fill([]poly{{l, peak, r, {x, y + h*0.04}}}, d.pal.glyphFill, fillA, nil)
		d.c.fill([]poly{{peak, r, foot}}, ink, 0.2, nil)
		// Hatching down the shaded face, parallel to its ridge.
		for k := 1; k <= 3; k++ {
			t := float64(k) / 4
			a := [2]float64{peak[0] + (r[0]-peak[0])*t, peak[1] + (r[1]-peak[1])*t}
			b := [2]float64{a[0] + (foot[0]-peak[0])*0.55*(1-t*0.6), a[1] + (foot[1]-peak[1])*0.55*(1-t*0.6)}
			d.c.fill(strokeW([][2]float64{a, b}, lw*0.6), ink, 0.75, nil)
		}
		d.c.fill(strokeW([][2]float64{l, {x - w*0.18, y - h*0.45}, peak, {x + w*0.2, y - h*0.5}, r}, lw), ink, 1, nil)
		d.c.fill(strokeW([][2]float64{peak, {px + w*0.05, y - h*0.55}, {foot[0], y - h*0.15}}, lw*0.7), ink, 0.85, nil)
	case glyphHill:
		pts := make([][2]float64, 0, 13)
		for k := 0; k <= 12; k++ {
			t := math.Pi * float64(k) / 12
			pts = append(pts, [2]float64{x - math.Cos(t)*w/2, y - math.Sin(t)*h})
		}
		d.c.fill([]poly{pts}, d.pal.glyphFill, fillA, nil)
		d.c.fill(strokeW(pts[2:11], lw), ink, 0.95, nil)
		d.c.fill(strokeW([][2]float64{{x + w*0.12, y - h*0.55}, {x + w*0.28, y - h*0.12}}, lw*0.6), ink, 0.7, nil)
	case glyphTree, glyphPalm:
		r := w * 0.36
		if g.kind == glyphPalm {
			r = w * 0.42
		}
		cy := y - r - h*0.18
		d.c.fill(strokeW([][2]float64{{x, y}, {x, cy}}, lw*0.8), ink, 0.9, nil)
		d.c.fill([]poly{circle(x, cy, r)}, d.pal.treeFill, 1, nil)
		d.c.fill([]poly{circle(x+r*0.3, cy+r*0.2, r*0.55)}, ink, 0.18, nil)
		ring := circle(x, cy, r)
		ring = append(ring, ring[0])
		d.c.fill(strokeW(ring, lw*0.8), ink, 0.95, nil)
	case glyphConifer:
		top := [2]float64{x, y - h}
		base := y - h*0.15
		l, r := [2]float64{x - w*0.32, base}, [2]float64{x + w*0.32, base}
		d.c.fill(strokeW([][2]float64{{x, y}, {x, base}}, lw*0.8), ink, 0.9, nil)
		d.c.fill([]poly{{l, top, r}}, d.pal.treeFill, 1, nil)
		d.c.fill([]poly{{top, r, {x, base}}}, ink, 0.2, nil)
		d.c.fill(strokeW([][2]float64{l, top, r, l}, lw*0.8), ink, 0.95, nil)
	case glyphTuft:
		for k := -1; k <= 1; k++ {
			d.c.fill(strokeW([][2]float64{{x + float64(k)*w*0.12, y}, {x + float64(k)*w*0.3, y - h*0.5}}, lw*0.6), ink, 0.8, nil)
		}
		d.c.fill(strokeW([][2]float64{{x - w*0.45, y + lw}, {x + w*0.45, y + lw}}, lw*0.6), d.pal.river, 0.7, nil)
	case glyphDune:
		pts := make([][2]float64, 0, 9)
		for k := 0; k <= 8; k++ {
			t := float64(k) / 8
			pts = append(pts, [2]float64{x - w/2 + w*t, y - h*math.Sin(math.Pi*t)*(1-0.4*t)})
		}
		d.c.fill(strokeW(pts, lw*0.7), ink, 0.7, nil)
	}
}
