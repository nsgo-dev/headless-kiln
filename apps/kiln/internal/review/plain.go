package review

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The places Look can tell are plain, the one that shows most first. They are no faults: they are where a second look at a model finds the least to see.
const (
	PlainSeam   = "open-seam"
	PlainGlow   = "one-glow"
	PlainSide   = "bare-side"
	PlainPieces = "like-pieces"
	PlainMirror = "mirror-image"
)

const (
	// plainStep is how many pixels apart two points are whose difference counts as something to see, and plainCell the side of a cell that is bare when less than one in plainBusy of its points has any.
	plainStep = 2
	plainCell = 10
	plainBusy = 25
	// plainTone is the least difference of a colour, of 255, that counts, more than the grain of plaster or concrete and less than a joint between stones, and plainTurn the cosine of the least turn of a surface.
	plainTone = 18
	plainTurn = 0.96
	// bareShare is how much of a side has to be bare for it to be named, where another side is bare over less than half of that: a vase is plain all round because it is a vase.
	bareShare = 0.6
	// likePieces is the least number of pieces of one material to be told apart, likeShare how much of what is seen they take, and likeTone how far from each other their colours may lie, of 255, to be taken for one.
	likePieces = 40
	likeShare  = 0.06
	likeTone   = 2.5
	// glowShare is how much of what is seen has to glow for its colour to matter.
	glowShare = 0.004
	// glowTone is how bright, of 255, light has to be to be seen as such.
	glowTone = 150
	// mirrorShare is how much of the front has to be the mirror image of itself.
	mirrorShare = 0.99
	// plainMost is how many plain places are worth a round of changes.
	plainMost = 3
)

// quarters are the level sides of sideDirs, a quarter turn apart, by what they show.
var quarters = []struct {
	side int
	name string
}{{0, "front"}, {4, "+X side"}, {8, "back"}, {12, "-X side"}}

// label is the name of p's material in the file, or the one it was given since.
func (p *part) label() string { return cmp.Or(p.name, p.material.Name) }

// tone is the colour of one pixel of a side as a screen shows it, 0 to 255, without light, and glow the light it gives off itself.
type tone struct{ c, glow [3]float32 }

func (a tone) apart(b tone) float32 {
	d := float32(0)
	for k := range 3 {
		d = max(d, abs32(a.c[k]-b.c[k]), abs32(a.glow[k]-b.glow[k]))
	}
	return d
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// plainest finds up to plainMost places that have little to look at.
func plainest(s *surface, sides []side, o Options) []Finding {
	tones := make([][]tone, len(quarters))
	p := newPainter(s)
	for i, q := range quarters {
		tones[i] = p.paint(s, &sides[q.side])
	}
	var out []Finding
	for _, f := range []*Finding{openSeam(s, sides, o), oneGlow(s, sides, tones, o), bareSide(s, sides, tones, o), likePiecesOf(s, sides, tones, o), mirrorImage(s, sides, tones, o)} {
		if f != nil && len(out) < plainMost {
			if f.spot != nil {
				f.At = [3]float32{f.spot.At.X, f.spot.At.Y, f.spot.At.Z}
			}
			out = append(out, *f)
		}
	}
	return out
}

// bareSide finds the side with the least on it, such as the outer face of a wall that is finished on the inside only.
func bareSide(s *surface, sides []side, tones [][]tone, o Options) *Finding {
	type seen struct{ cells, bare int }
	all := make([]seen, len(quarters))
	parts := make([]map[int32]int, len(quarters))
	for qi, q := range quarters {
		v := &sides[q.side]
		parts[qi] = map[int32]int{}
		for cy := 0; cy+plainCell <= v.size; cy += plainCell {
			for cx := 0; cx+plainCell <= v.size; cx += plainCell {
				hit, busy := 0, 0
				on := map[int32]int{}
				for y := cy; y < cy+plainCell; y++ {
					for x := cx; x < cx+plainCell; x++ {
						i := y*v.size + x
						if v.face[i] < 0 {
							continue
						}
						hit++
						on[s.faces[v.face[i]].part]++
						if s.changes(v, tones[qi], x, y) {
							busy++
						}
					}
				}
				if hit < plainCell*plainCell*2/3 {
					continue
				}
				all[qi].cells++
				if busy*plainBusy < hit {
					all[qi].bare++
					for p, n := range on {
						parts[qi][p] += n
					}
				}
			}
		}
	}
	largest := 0
	for _, a := range all {
		largest = max(largest, a.cells)
	}
	worst, share, least, best := -1, bareShare, 1.0, 0
	for i, a := range all {
		if a.cells*4 < largest || a.cells < 20 {
			continue
		}
		b := float64(a.bare) / float64(a.cells)
		if b > share {
			worst, share = i, b
		}
		if b < least {
			least, best = b, i
		}
	}
	if worst < 0 || least > share/2 {
		return nil
	}
	part, most := int32(-1), 0
	for p, n := range parts[worst] {
		if n > most || n == most && p < part {
			part, most = p, n
		}
	}
	name := quarters[worst].name
	mostly := ""
	if m := s.parts[part].label(); m != "" {
		mostly = ", mostly " + m + ","
	}
	msg := fmt.Sprintf("%s of the %s%s is bare, against %s of the %s", percent(share), name, mostly, percent(least), quarters[best].name)
	at := s.bounds.Center()
	if spot := s.spotOf(sides, part, at, s.diag*0.2); spot != nil {
		at = spot.At
	}
	return &Finding{Code: PlainSide, Message: msg, Fix: dressFix(o.at(at), name)}
}

func dressFix(o Options, side string) string {
	switch {
	case strings.HasSuffix(o.Authored, ".cad.yaml"):
		return "finish it as the front is: in " + o.Authored + " a cover of stones, bricks or boards on its face, a frame, a vent, pipes, or a second tone"
	case strings.HasSuffix(o.Authored, ".sculpt.yaml"):
		return "in " + o.Authored + " give it what it would have: folds, a seam, a strap, spots, or coats"
	}
	return "give it what the thing would have there"
}

// changes reports whether the surface turns, steps or changes its colour within plainStep pixels of x, y.
func (s *surface) changes(v *side, tones []tone, x, y int) bool {
	i := y*v.size + x
	f := &s.faces[v.face[i]]
	for _, d := range [2][2]int{{plainStep, 0}, {0, plainStep}} {
		if x+d[0] >= v.size || y+d[1] >= v.size {
			continue
		}
		j := (y+d[1])*v.size + x + d[0]
		if v.face[j] < 0 {
			continue
		}
		g := &s.faces[v.face[j]]
		if tones[i].apart(tones[j]) > plainTone || f.normal.Dot(g.normal) < plainTurn || math.Abs(float64(v.depth[i]-v.depth[j])) > s.diag*0.015 {
			return true
		}
	}
	return false
}

// oneGlow finds things that glow in a single colour: coals, flames, windows and screens have hot and dim places.
func oneGlow(s *surface, sides []side, tones [][]tone, o Options) *Finding {
	seen, lit := 0, map[int32]int{}
	first := map[int32]math3d.Vec3{}
	var lo, hi = map[int32][3]float32{}, map[int32][3]float32{}
	for qi, q := range quarters {
		v := &sides[q.side]
		for i, f := range v.face {
			if f < 0 {
				continue
			}
			seen++
			g := tones[qi][i].glow
			p := s.faces[f].part
			if m := s.parts[p].material; max(m.Emissive.X, m.Emissive.Y, m.Emissive.Z) <= 0 || m.AlphaMode != render3d.AlphaOpaque {
				continue
			}
			if max(g[0], g[1], g[2]) >= glowTone {
				if lit[p]++; lit[p] == 1 {
					first[p] = v.at(i%v.size, i/v.size)
				}
			}
			if _, ok := lo[p]; !ok {
				lo[p], hi[p] = g, g
				continue
			}
			l, h := lo[p], hi[p]
			for k := range 3 {
				l[k], h[k] = min(l[k], g[k]), max(h[k], g[k])
			}
			lo[p], hi[p] = l, h
		}
	}
	total, worst := 0, int32(-1)
	for p := range s.parts {
		p := int32(p)
		n := lit[p]
		if n == 0 {
			continue
		}
		total += n
		if l, h := lo[p], hi[p]; max(h[0]-l[0], h[1]-l[1], h[2]-l[2]) < 12 && (worst < 0 || n > lit[worst]) {
			worst = p
		}
	}
	if worst < 0 || float64(lit[worst]) < float64(seen)*glowShare || lit[worst]*2 < total {
		return nil
	}
	name := cmp.Or(s.parts[worst].label(), "a material")
	return &Finding{
		Code:    PlainGlow,
		Message: fmt.Sprintf("%s glows in one flat colour", name),
		Fix:     "give it something in front or within: bars, a curtain, a shadow, a brighter middle; an emissive material named dusk_sky is drawn as a sky that fades",
		spot:    s.spotOf(sides, worst, first[worst], s.diag*0.1),
	}
}

// likePiecesOf finds a material whose many pieces are all of one colour, as no row of bricks, shingles or feathers is.
func likePiecesOf(s *surface, sides []side, tones [][]tone, o Options) *Finding {
	type piece struct {
		n   int
		sum [3]float64
	}
	type family struct {
		name   string
		seen   int
		pieces map[int32]*piece
		any    int32
	}
	byName := map[string]*family{}
	var order []*family
	total := 0
	for qi, q := range quarters {
		v := &sides[q.side]
		for i, f := range v.face {
			if f < 0 {
				continue
			}
			total++
			sh := s.faces[f].shell
			pt := &s.parts[s.shells[sh].part]
			m := pt.material
			name := pt.label()
			if name == "" || m.Transmission > 0 || m.Metallic > 0.5 || m.AlphaMode == render3d.AlphaBlend || m.Emissive.Len() > 0.01 {
				continue
			}
			fam := byName[name]
			if fam == nil {
				fam = &family{name: name, pieces: map[int32]*piece{}, any: sh}
				byName[name] = fam
				order = append(order, fam)
			}
			fam.seen++
			p := fam.pieces[sh]
			if p == nil {
				p = &piece{}
				fam.pieces[sh] = p
			}
			p.n++
			for k := range 3 {
				p.sum[k] += float64(tones[qi][i].c[k])
			}
		}
	}
	var worst *family
	count := 0
	for _, fam := range order {
		if float64(fam.seen) < float64(total)*likeShare || worst != nil && fam.seen <= worst.seen {
			continue
		}
		n := 0
		var mean, square [3]float64
		for _, p := range fam.pieces {
			if p.n < 8 {
				continue
			}
			n++
			for k := range 3 {
				c := p.sum[k] / float64(p.n)
				mean[k] += c
				square[k] += c * c
			}
		}
		if n < likePieces {
			continue
		}
		spread := 0.0
		for k := range 3 {
			spread = max(spread, math.Sqrt(max(0, square[k]/float64(n)-mean[k]/float64(n)*mean[k]/float64(n))))
		}
		if spread < likeTone {
			worst, count = fam, len(fam.pieces)
		}
	}
	if worst == nil {
		return nil
	}
	sh := &s.shells[worst.any]
	return &Finding{
		Code:    PlainPieces,
		Message: fmt.Sprintf("all %d pieces of %s have one colour", count, worst.name),
		Fix:     "three tones of it: materials: [" + worst.name + "_a, " + worst.name + "_b, " + worst.name + "_c] on the cover or pattern, or colors: [...] on a cover of a sculpt",
		spot:    s.spotOf(sides, sh.part, sh.bounds.Center(), s.diag*0.1),
	}
}

// mirrorImage finds a living thing whose halves are the same to a hair, which no creature's are once it stands still.
func mirrorImage(s *surface, sides []side, tones [][]tone, o Options) *Finding {
	// What has a skin is posed later, and a mirrored rest pose is what its rig needs.
	if !strings.HasSuffix(o.Authored, ".sculpt.yaml") || s.skinned {
		return nil
	}
	v := &sides[quarters[0].side]
	all, same := 0, 0
	for y := range v.size {
		for x := range v.size / 2 {
			i, j := y*v.size+x, y*v.size+v.size-1-x
			a, b := v.face[i] >= 0, v.face[j] >= 0
			if !a && !b {
				continue
			}
			all++
			if a && b && math.Abs(float64(v.depth[i]-v.depth[j])) < s.diag*0.006 && tones[0][i].apart(tones[0][j]) < 24 {
				same++
			}
		}
	}
	if all == 0 || float64(same) < float64(all)*mirrorShare {
		return nil
	}
	return &Finding{
		Code:    PlainMirror,
		Message: percent(float64(same)/float64(all)) + " of the front is its own mirror image",
		Fix:     "unless it is to be rigged, turn the head, lift a foot, or put a part, a scar or a paint with mirror: false on one side",
	}
}

// openSeam finds two large pieces that stand beside each other with a slit between them, such as two walls that miss each other at the corner.
func openSeam(s *surface, sides []side, o Options) *Finding {
	var large []int
	for i := range s.shells {
		if s.shells[i].size() > s.diag*0.3 && s.shells[i].open == 0 {
			large = append(large, i)
		}
	}
	// A model of hundreds of planks has gaps on purpose.
	if len(large) < 2 || len(large) > 24 {
		return nil
	}
	axis := func(p math3d.Vec3, a int) float32 { return [3]float32{p.X, p.Y, p.Z}[a] }
	// wall is how much of the side of shell i's box that faces along a, at its upper end when up is set, its faces fill.
	wall := func(i, a int, up bool) float64 {
		b := s.shells[i].bounds
		at := axis(b.Min, a)
		if up {
			at = axis(b.Max, a)
		}
		size := b.Size()
		full := float64(axis(size, (a+1)%3)) * float64(axis(size, (a+2)%3))
		sum := 0.0
		for fi := range s.faces {
			f := &s.faces[fi]
			if f.shell == int32(i) && abs32(axis(f.normal, a)) > 0.99 && abs32(axis(s.pos[f.v[0]], a)-at) < float32(s.diag*2e-4) {
				sum += f.area
			}
		}
		return sum / max(full, 1e-12)
	}
	type seam struct {
		at   math3d.Vec3
		i, j int
		gap  float64
		long float64
	}
	var worst *seam
	for _, i := range large {
		for _, j := range large {
			if i == j {
				continue
			}
			a, b := s.shells[i].bounds, s.shells[j].bounds
			for k := range 3 {
				gap := float64(axis(b.Min, k) - axis(a.Max, k))
				if gap < s.diag*4e-4 || gap > s.diag*0.012 {
					continue
				}
				u, w := (k+1)%3, (k+2)%3
				lo := [2]float32{max(axis(a.Min, u), axis(b.Min, u)), max(axis(a.Min, w), axis(b.Min, w))}
				hi := [2]float32{min(axis(a.Max, u), axis(b.Max, u)), min(axis(a.Max, w), axis(b.Max, w))}
				long, short := float64(hi[0]-lo[0]), float64(hi[1]-lo[1])
				if min(long, short) <= 0 || max(long, short) < s.diag*0.2 || wall(i, k, true) < 0.6 || wall(j, k, false) < 0.6 {
					continue
				}
				set := func(at, du, dw float32) math3d.Vec3 {
					var q [3]float32
					q[k], q[u], q[w] = at, lo[0]+(hi[0]-lo[0])*du, lo[1]+(hi[1]-lo[1])*dw
					return math3d.Vec3{X: q[0], Y: q[1], Z: q[2]}
				}
				mid := axis(a.Max, k) + float32(gap/2)
				open, tried := 0, 0
				var at math3d.Vec3
				for n := range 8 {
					for _, rim := range []float32{0.02, 0.98} {
						t := (float32(n) + 0.5) / 8
						p := set(mid, t, rim)
						if long < short {
							p = set(mid, rim, t)
						}
						tried++
						if s.filled(p, i, j) || seenFrom(sides[:16], p) == 0 {
							continue
						}
						if open++; open == 1 {
							at = p
						}
					}
				}
				if open*3 < tried {
					continue
				}
				if l := max(long, short); worst == nil || l > worst.long {
					worst = &seam{at, i, j, gap, l}
				}
			}
		}
	}
	if worst == nil {
		return nil
	}
	name := func(i int) string { return cmp.Or(s.parts[s.shells[i].part].label(), "a part") }
	return &Finding{
		Code:    PlainSeam,
		Message: fmt.Sprintf("a slit %s m wide and %s m long is open between %s and %s", number(worst.gap), number(worst.long), name(worst.i), name(worst.j)),
		Fix:     "let one reach into the other, or put a post or a board over it",
		spot:    &Spot{At: worst.at, From: math3d.Vec3{X: 0.5, Y: 0.35, Z: 0.8}.Norm(), Radius: float32(s.diag * 0.12)},
	}
}

// filled reports whether another shell than i and j has p within its bounds.
func (s *surface) filled(p math3d.Vec3, i, j int) bool {
	for k := range s.shells {
		if k != i && k != j && s.shells[k].bounds.Contains(p) {
			return true
		}
	}
	return false
}

// painter reads the colours of a model's surface.
type painter struct {
	maps map[*scenemodel.Texture]*shrunk
	// density is how many repeats of its texture a part has to the unit of length.
	density []float64
}

// shrunk is a texture at half its size, and half again, in sRGB steps.
type shrunk struct {
	levels []shrunkLevel
}

type shrunkLevel struct {
	w, h int
	pix  [][3]float32
}

func newPainter(s *surface) *painter {
	p := &painter{maps: map[*scenemodel.Texture]*shrunk{}, density: make([]float64, len(s.parts))}
	flat, area := make([]float64, len(s.parts)), make([]float64, len(s.parts))
	for i := range s.faces {
		f := &s.faces[i]
		uv := s.parts[f.part].mesh.UVs
		if len(uv) == 0 {
			continue
		}
		a, b, c := uv[f.corner[0]], uv[f.corner[1]], uv[f.corner[2]]
		flat[f.part] += math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X))) / 2
		area[f.part] += f.area
	}
	for i := range p.density {
		if area[i] > 0 {
			p.density[i] = math.Sqrt(flat[i] / area[i])
		}
		for _, t := range []*scenemodel.Texture{s.parts[i].material.BaseColorTexture, s.parts[i].material.EmissiveTexture} {
			if t != nil && t.Image != nil && p.maps[t] == nil {
				p.maps[t] = shrink(t.Image)
			}
		}
	}
	return p
}

// shrink averages img down to 512 texels at most, and from there by halves.
func shrink(img image.Image) *shrunk {
	b := img.Bounds()
	step := max(1, (max(b.Dx(), b.Dy())+511)/512)
	l := shrunkLevel{w: max(1, b.Dx()/step), h: max(1, b.Dy()/step)}
	l.pix = make([][3]float32, l.w*l.h)
	// A few points of each block tell its colour well enough.
	taps := min(step, 3)
	for y := range l.h {
		for x := range l.w {
			c := &l.pix[y*l.w+x]
			for k := range taps * taps {
				r, g, bl, _ := img.At(b.Min.X+min(b.Dx()-1, x*step+k%taps*step/taps), b.Min.Y+min(b.Dy()-1, y*step+k/taps*step/taps)).RGBA()
				n := float32(257 * taps * taps)
				c[0], c[1], c[2] = c[0]+float32(r)/n, c[1]+float32(g)/n, c[2]+float32(bl)/n
			}
		}
	}
	out := &shrunk{levels: []shrunkLevel{l}}
	for l.w > 1 && l.h > 1 {
		h := shrunkLevel{w: l.w / 2, h: l.h / 2}
		h.pix = make([][3]float32, h.w*h.h)
		for y := range h.h {
			for x := range h.w {
				for k := range 3 {
					h.pix[y*h.w+x][k] = (l.pix[2*y*l.w+2*x][k] + l.pix[2*y*l.w+2*x+1][k] + l.pix[(2*y+1)*l.w+2*x][k] + l.pix[(2*y+1)*l.w+2*x+1][k]) / 4
				}
			}
		}
		out.levels = append(out.levels, h)
		l = h
	}
	return out
}

// at is the colour at u, v, averaged over about the share across of the texture's width.
func (m *shrunk) at(u, v, across float64) [3]float32 {
	l := &m.levels[min(len(m.levels)-1, max(0, int(math.Round(math.Log2(max(1e-9, across*float64(m.levels[0].w)))))))]
	x, y := int((u-math.Floor(u))*float64(l.w)), int((v-math.Floor(v))*float64(l.h))
	return l.pix[min(l.h-1, y)*l.w+min(l.w-1, x)]
}

// paint is what v shows of s.
func (p *painter) paint(s *surface, v *side) []tone {
	out := make([]tone, len(v.face))
	for i, fi := range v.face {
		if fi < 0 {
			continue
		}
		f := &s.faces[fi]
		pt := &s.parts[f.part]
		m := pt.material
		q := v.at(i%v.size, i/v.size)
		a, b, c := s.pos[f.v[0]], s.pos[f.v[1]], s.pos[f.v[2]]
		w0 := b.Sub(q).Cross(c.Sub(q)).Dot(f.normal) / float32(2*f.area)
		w1 := c.Sub(q).Cross(a.Sub(q)).Dot(f.normal) / float32(2*f.area)
		w0, w1 = min(1, max(0, w0)), min(1, max(0, w1))
		w2 := max(0, 1-w0-w1)
		base := [3]float32{m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z}
		if len(pt.colors) == len(pt.mesh.Positions) && len(pt.colors) > 0 {
			ca, cb, cc := pt.colors[f.corner[0]], pt.colors[f.corner[1]], pt.colors[f.corner[2]]
			base[0] *= ca.X*w0 + cb.X*w1 + cc.X*w2
			base[1] *= ca.Y*w0 + cb.Y*w1 + cc.Y*w2
			base[2] *= ca.Z*w0 + cb.Z*w1 + cc.Z*w2
		}
		glow := [3]float32{m.Emissive.X, m.Emissive.Y, m.Emissive.Z}
		// What is brighter than white keeps its hue.
		if most := max(glow[0], glow[1], glow[2]); most > 1 {
			glow = [3]float32{glow[0] / most, glow[1] / most, glow[2] / most}
		}
		t := tone{screen(base), screen(glow)}
		if uv := pt.mesh.UVs; len(uv) == len(pt.mesh.Positions) && len(uv) > 0 {
			ua, ub, uc := uv[f.corner[0]], uv[f.corner[1]], uv[f.corner[2]]
			u, w := float64(ua.X*w0+ub.X*w1+uc.X*w2), float64(ua.Y*w0+ub.Y*w1+uc.Y*w2)
			if tr := m.UVTransform; tr.Scale[0] != 0 && tr.Scale[1] != 0 {
				u, w = u*float64(tr.Scale[0])+float64(tr.Offset[0]), w*float64(tr.Scale[1])+float64(tr.Offset[1])
			}
			across := p.density[f.part] * v.perPixel
			// Two colours multiplied as light are about multiplied on the screen too.
			if d := p.maps[m.BaseColorTexture]; d != nil {
				c := d.at(u, w, across)
				for k := range 3 {
					t.c[k] *= c[k] / 255
				}
			}
			if d := p.maps[m.EmissiveTexture]; d != nil {
				c := d.at(u, w, across)
				for k := range 3 {
					t.glow[k] *= c[k] / 255
				}
			}
		}
		out[i] = t
	}
	return out
}

// screen is the linear colour c in sRGB steps.
func screen(c [3]float32) [3]float32 {
	for k, v := range c {
		v = min(1, max(0, v))
		if v <= 0.0031308 {
			c[k] = 255 * 12.92 * v
			continue
		}
		c[k] = float32(255 * (1.055*math.Pow(float64(v), 1/2.4) - 0.055))
	}
	return c
}
