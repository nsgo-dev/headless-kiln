package fantasymap

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// palette is a style's inks and paper.
type palette struct {
	paper, margin        rgb
	seaShallow, seaDeep  rgb
	ink, river, border   rgb
	glyphFill, treeFill  rgb
	biomeTint, hillshade float64
	ripples              int
	paperGrain           float64
	trees                bool
}

func paletteFor(s Style) palette {
	switch s {
	case StyleAtlas:
		return palette{
			paper: rgb{0.97, 0.96, 0.92}, margin: rgb{0.93, 0.92, 0.87},
			seaShallow: rgb{0.70, 0.83, 0.90}, seaDeep: rgb{0.45, 0.62, 0.79},
			ink: rgb{0.16, 0.14, 0.13}, river: rgb{0.22, 0.42, 0.68}, border: rgb{0.20, 0.16, 0.16},
			glyphFill: rgb{0.93, 0.90, 0.84}, treeFill: rgb{0.60, 0.74, 0.52},
			biomeTint: 0.3, hillshade: 0.55, ripples: 2, paperGrain: 0.03,
		}
	case StyleInk:
		return palette{
			paper: rgb{0.98, 0.97, 0.94}, margin: rgb{0.98, 0.97, 0.94},
			seaShallow: rgb{0.98, 0.97, 0.94}, seaDeep: rgb{0.98, 0.97, 0.94},
			ink: rgb{0.07, 0.07, 0.08}, river: rgb{0.07, 0.07, 0.08}, border: rgb{0.07, 0.07, 0.08},
			glyphFill: rgb{0.98, 0.97, 0.94}, treeFill: rgb{0.98, 0.97, 0.94},
			ripples: 6, paperGrain: 0.04, trees: true,
		}
	}
	return palette{
		paper: rgb{0.93, 0.86, 0.70}, margin: rgb{0.86, 0.77, 0.60},
		seaShallow: rgb{0.80, 0.80, 0.70}, seaDeep: rgb{0.67, 0.72, 0.68},
		ink: rgb{0.25, 0.16, 0.09}, river: rgb{0.24, 0.33, 0.42}, border: rgb{0.58, 0.18, 0.13},
		glyphFill: rgb{0.93, 0.87, 0.72}, treeFill: rgb{0.80, 0.80, 0.60},
		biomeTint: 0.2, hillshade: 0.35, ripples: 4, paperGrain: 0.1, trees: true,
	}
}

// Label is a placed map label; its box is in pixels.
type Label struct {
	Text string
	Kind string // kingdom, capital, town, village or sea
	Ref  int    // the kingdom or settlement it names, -1 for a sea
	X, Y float64
	W, H float64
}

// Rendering is a drawn map with its label layer.
type Rendering struct {
	Image  *image.NRGBA
	Labels *image.NRGBA // the labels alone on transparent pixels
	Placed []Label
	Seas   []Sea
	land   *image.Gray
}

// Sea is a named body of open water.
type Sea struct {
	Name string
	X, Y float64
}

// drawer holds what every drawing step shares.
type drawer struct {
	m        *Map
	pal      palette
	style    Style
	c        *canvas
	w, h     int
	s        float64 // pixel scale, 1 at a 1024-pixel short side
	hp       []float64
	sd       []float64 // signed distance to the coast in pixels, positive on land
	seaDist  []float64 // distance from sea pixels to land
	noise    *random.Noise
	rng      *random.Stream
	frame    float64 // inner frame inset
	labels   *labelSet
	riverPts [][][2]float64
	riverW   [][]float64
}

// Draw renders m in style. The pixels are a pure function of the map and the style.
func Draw(m *Map, style Style) *Rendering {
	d := &drawer{m: m, pal: paletteFor(style), style: style, w: m.Width, h: m.Height, c: newCanvas(m.Width, m.Height)}
	d.s = float64(min(d.w, d.h)) / 1024
	root := random.New(m.Seed ^ 0x6a09e667f3bcc908)
	d.noise = random.NewNoise(root.Fork("ink").Uint64())
	d.rng = root.Fork("glyphs")
	d.frame = math.Max(3, math.Round(18*d.s))
	d.labels = newLabelSet(d)
	d.fields()
	d.base()
	d.ripples()
	if style == StyleAtlas {
		d.graticule()
	}
	d.borders()
	d.rivers()
	d.coast()
	d.glyphs()
	d.settlementIcons()
	decor := d.decorations()
	d.placeLabels()
	d.labels.draw()
	decor()
	d.frameAndPaper()
	land := image.NewGray(image.Rect(0, 0, d.w, d.h))
	for y := range d.h {
		for x := range d.w {
			land.Pix[y*d.w+x] = uint8(math.Round(d.landness(x, y) * 255))
		}
	}
	return &Rendering{Image: d.c.image(), Labels: d.labels.layer(), Placed: d.labels.placed, Seas: d.labels.seas, land: land}
}

// fields samples the shore field at every pixel, slightly warped so coasts wobble like a pen line, and the signed distance to the coast.
func (d *drawer) fields() {
	m := d.m
	w, h := d.w, d.h
	d.hp = make([]float64, w*h)
	amp := math.Max(0.6, 2.2*d.s)
	freq := 1 / math.Max(8, 28*d.s)
	cfg := random.FractalConfig{Octaves: 2}
	for y := range h {
		for x := range w {
			fx, fy := float64(x), float64(y)
			wx := amp * d.noise.FBM2D(fx*freq, fy*freq, cfg)
			wy := amp * d.noise.FBM2D(fx*freq+31.7, fy*freq-12.9, cfg)
			d.hp[y*w+x] = m.shoreAt(fx+wx, fy+wy)
		}
	}
	land := make([]bool, w*h)
	sea := make([]bool, w*h)
	for i, v := range d.hp {
		land[i] = v > 0
		sea[i] = !land[i]
	}
	d.seaDist = mediacore.MaskEDT(land, w, h)
	landDist := mediacore.MaskEDT(sea, w, h)
	d.sd = make([]float64, w*h)
	for y := range h {
		for x := range w {
			i := y*w + x
			var e float64
			if land[i] {
				e = landDist[i] - 0.5
			} else {
				e = -(d.seaDist[i] - 0.5)
			}
			if math.Abs(e) < 2.5 {
				gx := d.hp[y*w+min(x+1, w-1)] - d.hp[y*w+max(x-1, 0)]
				gy := d.hp[min(y+1, h-1)*w+x] - d.hp[max(y-1, 0)*w+x]
				if g := math.Hypot(gx, gy) / 2; g > 1e-9 {
					if v := d.hp[i] / g; math.Abs(v) < 2.5 {
						e = v
					}
				}
			}
			d.sd[i] = e
		}
	}
}

// landness is 1 on land and 0 at sea, anti-aliased across the coast.
func (d *drawer) landness(x, y int) float64 {
	if x < 0 || y < 0 || x >= d.w || y >= d.h {
		return 0
	}
	return clamp01(d.sd[y*d.w+x] + 0.5)
}

// base paints the sea darkening away from the coast, and the land in its biome's tint (and kingdom colour in the atlas style) shaded by the relief.
func (d *drawer) base() {
	m := d.m
	cellCol := make([]rgb, len(m.Heights))
	shade := make([]float64, len(m.Heights))
	for i := range m.Heights {
		col := d.pal.paper
		if d.style == StyleAtlas && m.Region[i] >= 0 {
			col = mix(rgb8(m.Kingdoms[m.Region[i]].Color), rgb{1, 1, 1}, 0.25)
		}
		cellCol[i] = mix(col, rgb8(Biomes[m.Biome[i]].Color), d.pal.biomeTint)
		x, y := i%m.GridW, i/m.GridW
		hx := m.Heights[y*m.GridW+min(x+1, m.GridW-1)] - m.Heights[y*m.GridW+max(x-1, 0)]
		hy := m.Heights[min(y+1, m.GridH-1)*m.GridW+x] - m.Heights[max(y-1, 0)*m.GridW+x]
		k := 40.0 / math.Max(m.CellX, 1)
		nx, ny, nz := -hx*k, -hy*k, 1.0
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		shade[i] = (-0.6*nx - 0.6*ny + 0.53*nz) / l
	}
	red, green, blue := make([]float64, len(cellCol)), make([]float64, len(cellCol)), make([]float64, len(cellCol))
	for i, c := range cellCol {
		red[i], green[i], blue[i] = c[0], c[1], c[2]
	}
	reach := math.Max(6, 90*d.s)
	for y := range d.h {
		for x := range d.w {
			i := y*d.w + x
			sea := mix(d.pal.seaShallow, d.pal.seaDeep, smoothstep(0, reach, d.seaDist[i]))
			gx, gy := float64(x)/m.CellX, float64(y)/m.CellY
			land := rgb{bilinear(red, m.GridW, m.GridH, gx, gy), bilinear(green, m.GridW, m.GridH, gx, gy), bilinear(blue, m.GridW, m.GridH, gx, gy)}
			sh := bilinear(shade, m.GridW, m.GridH, gx, gy)
			f := 1 + d.pal.hillshade*(sh-0.53)
			land = rgb{land[0] * f, land[1] * f, land[2] * f}
			d.c.set(x, y, mix(sea, land, d.landness(x, y)))
		}
	}
}

// ripples draws lines echoing the coast offshore, fading and breaking up further out, as engravers hatched shallow water.
func (d *drawer) ripples() {
	n := d.pal.ripples
	if n == 0 {
		return
	}
	sp := math.Max(2.2, 7*d.s)
	lw := math.Max(0.5, 0.9*d.s)
	cfg := random.FractalConfig{Octaves: 2}
	freq := 1 / math.Max(6, 40*d.s)
	for y := range d.h {
		for x := range d.w {
			dist := d.seaDist[y*d.w+x]
			if dist <= 0 || dist > sp*(float64(n)+0.6) {
				continue
			}
			k := math.Round(dist / sp)
			if k < 1 || k > float64(n) {
				continue
			}
			a := clamp01(lw/2 + 0.5 - math.Abs(dist-k*sp))
			fade := 1 - (k-1)/float64(n)
			if k > 1 {
				fade *= smoothstep(-0.25, 0.15, d.noise.FBM2D(float64(x)*freq+k*3.1, float64(y)*freq, cfg))
			}
			d.c.blend(x, y, d.pal.ink, a*0.55*fade)
		}
	}
}

// graticule draws faint meridians and parallels for the atlas style.
func (d *drawer) graticule() {
	step := float64(d.w) / 12
	lw := math.Max(0.5, 0.8*d.s)
	for gx := step; gx < float64(d.w); gx += step {
		for _, dash := range dashes([][2]float64{{gx, 0}, {gx, float64(d.h)}}, 6*lw, 4*lw, 0) {
			d.c.fill(strokeW(dash, lw), d.pal.ink, 0.18, nil)
		}
	}
	for gy := step; gy < float64(d.h); gy += step {
		for _, dash := range dashes([][2]float64{{0, gy}, {float64(d.w), gy}}, 6*lw, 4*lw, 0) {
			d.c.fill(strokeW(dash, lw), d.pal.ink, 0.18, nil)
		}
	}
}

// coast inks the coastline, heavier than every other line.
func (d *drawer) coast() {
	cw := math.Max(0.9, 2.1*d.s)
	for y := range d.h {
		for x := range d.w {
			a := clamp01(cw/2 + 0.5 - math.Abs(d.sd[y*d.w+x]))
			d.c.blend(x, y, d.pal.ink, a)
		}
	}
}

// rivers draws each river from its smoothed course, widening with its flow from a hairline at the source, clipped to the land.
func (d *drawer) rivers() {
	m := d.m
	maxFlow := 1.0
	for _, r := range m.Rivers {
		for _, f := range m.riverFlow(r) {
			maxFlow = math.Max(maxFlow, f)
		}
	}
	wMax := math.Max(1.1, 4.2*d.s)
	wMin := math.Max(0.35, 0.5*d.s)
	t := m.riverThreshold()
	amp := math.Max(1, 3.2*d.s)
	freq := 1 / math.Max(6, 22*d.s)
	cfg := random.FractalConfig{Octaves: 2}
	for _, r := range m.Rivers {
		flow := m.riverFlow(r)
		pts := make([][2]float64, len(r.Cells))
		for i, c := range r.Cells {
			pts[i][0], pts[i][1] = m.Pos(c)
		}
		ws := make([]float64, len(pts))
		for i := range pts {
			ws[i] = wMin + (wMax-wMin)*math.Sqrt(clamp01((flow[i]-t)/(maxFlow-t)))
		}
		// Taper the first stretch to a point at the source.
		for i := 0; i < len(ws) && i < 4; i++ {
			ws[i] *= 0.3 + 0.7*float64(i)/4
		}
		sp := chaikin(pts, 3)
		// Meander: displace the course by noise of position, so a tributary's end moves with the river it joins.
		for i := range sp {
			x, y := sp[i][0]*freq, sp[i][1]*freq
			sp[i][0] += amp * d.noise.FBM2D(x+71.3, y, cfg)
			sp[i][1] += amp * d.noise.FBM2D(x, y-53.9, cfg)
		}
		sw := resample(ws, len(sp))
		d.riverPts = append(d.riverPts, sp)
		d.riverW = append(d.riverW, sw)
		d.c.fill(stroke(sp, func(i int) float64 { return sw[i] / 2 }), d.pal.river, 0.95, func(x, y int) float64 { return clamp01(d.landness(x, y) * 1.5) })
	}
}

// resample stretches v to n values by linear interpolation.
func resample(v []float64, n int) []float64 {
	out := make([]float64, n)
	for i := range n {
		t := float64(i) / float64(max(n-1, 1)) * float64(len(v)-1)
		k := min(int(t), len(v)-2)
		if len(v) == 1 {
			out[i] = v[0]
			continue
		}
		f := t - float64(k)
		out[i] = v[k] + (v[k+1]-v[k])*f
	}
	return out
}

// borders draws the boundaries between kingdoms as smoothed dashed lines along the cell edges that separate them.
func (d *drawer) borders() {
	m := d.m
	lw := math.Max(0.7, 1.7*d.s)
	on, off := math.Max(3, 9*d.s), math.Max(2, 5*d.s)
	for _, line := range m.borderLines() {
		pts := chaikin(line, 3)
		if d.style == StyleAtlas {
			d.c.fill(strokeW(pts, lw*3.2), d.pal.paper, 0.35, d.landness)
		}
		for _, dash := range dashes(pts, on, off, 0) {
			d.c.fill(strokeW(dash, lw), d.pal.border, 0.85, d.landness)
		}
	}
}

// borderLines chains the cell edges between land cells of different kingdoms into polylines in pixels.
func (m *Map) borderLines() [][][2]float64 {
	gw, gh := m.GridW, m.GridH
	// Corner (i, j) is the corner up-left of cell (i, j); corners run 0..gw by 0..gh.
	cw := gw + 1
	adj := map[int][]int{}
	edge := func(a, b int) {
		adj[a] = append(adj[a], b)
		adj[b] = append(adj[b], a)
	}
	differ := func(a, b int) bool {
		return m.Region[a] >= 0 && m.Region[b] >= 0 && m.Region[a] != m.Region[b]
	}
	for y := range gh {
		for x := range gw {
			c := y*gw + x
			if x+1 < gw && differ(c, c+1) {
				edge(y*cw+x+1, (y+1)*cw+x+1)
			}
			if y+1 < gh && differ(c, c+gw) {
				edge((y+1)*cw+x, (y+1)*cw+x+1)
			}
		}
	}
	pos := func(v int) [2]float64 {
		return [2]float64{(float64(v%cw) - 0.5) * m.CellX, (float64(v/cw) - 0.5) * m.CellY}
	}
	used := map[[2]int]bool{}
	key := func(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }
	var lines [][][2]float64
	walk := func(start int) {
		for _, nb := range adj[start] {
			if used[key(start, nb)] {
				continue
			}
			line := [][2]float64{pos(start)}
			prev, cur := start, nb
			used[key(prev, cur)] = true
			for {
				line = append(line, pos(cur))
				if len(adj[cur]) != 2 {
					break
				}
				next := adj[cur][0]
				if next == prev {
					next = adj[cur][1]
				}
				if used[key(cur, next)] {
					break
				}
				used[key(cur, next)] = true
				prev, cur = cur, next
			}
			lines = append(lines, line)
		}
	}
	verts := make([]int, 0, len(adj))
	for v := range adj {
		verts = append(verts, v)
	}
	slices.Sort(verts)
	for _, v := range verts {
		if len(adj[v]) != 2 {
			walk(v)
		}
	}
	for _, v := range verts {
		walk(v)
	}
	return lines
}
