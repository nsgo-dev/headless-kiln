package scenesurface

import (
	"bytes"
	"image"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// colours reads the base colour map at the middle of every triangle of p that keep accepts, as linear RGB times the material's colour, with roughness and metalness behind it.
func colours(p *scenemodel.Part, keep func(a, b, c math3d.Vec3) bool) [][5]float64 {
	base, orm := p.Material.BaseColorTexture.Image.(*image.NRGBA), p.Material.MetallicRoughnessTexture.Image.(*image.NRGBA)
	linear := func(v uint8) float64 {
		if s := float64(v) / 255; s > 0.04045 {
			return math.Pow((s+0.055)/1.055, 2.4)
		} else {
			return s / 12.92
		}
	}
	idx := indices(&p.Mesh)
	var out [][5]float64
	for i := 0; i < len(idx); i += 3 {
		a, b, c := idx[i], idx[i+1], idx[i+2]
		if !keep(p.Mesh.Positions[a], p.Mesh.Positions[b], p.Mesh.Positions[c]) {
			continue
		}
		// Points spread over the triangle, off its borders.
		for u := 1; u < 8; u++ {
			for v := 1; u+v < 8; v++ {
				w := [3]float32{float32(u) / 8, float32(v) / 8, float32(8-u-v) / 8}
				s := w[0]*p.Mesh.UVs[a].X + w[1]*p.Mesh.UVs[b].X + w[2]*p.Mesh.UVs[c].X
				t := w[0]*p.Mesh.UVs[a].Y + w[1]*p.Mesh.UVs[b].Y + w[2]*p.Mesh.UVs[c].Y
				q := base.NRGBAAt(int(s*float32(base.Rect.Dx())), int(t*float32(base.Rect.Dy())))
				o := orm.NRGBAAt(int(s*float32(orm.Rect.Dx())), int(t*float32(orm.Rect.Dy())))
				k := p.Material.BaseColor
				out = append(out, [5]float64{linear(q.R) * float64(k.X), linear(q.G) * float64(k.Y), linear(q.B) * float64(k.Z), float64(o.G) / 255 * float64(p.Material.Roughness), float64(o.B) / 255 * float64(p.Material.Metallic)})
			}
		}
	}
	return out
}

func indices(m *render3d.Mesh) []uint32 {
	idx := m.Indices
	if len(idx) == 0 {
		for i := range m.Positions {
			idx = append(idx, uint32(i))
		}
	}
	return idx
}

func mean(cs [][5]float64) (m [5]float64) {
	for _, c := range cs {
		for k := range c {
			m[k] += c[k] / float64(len(cs))
		}
	}
	return m
}

// TestWearKeepsColour checks a worn crate shows bare metal on its bevels and its own colour on its faces, that a used wooden one keeps no metal at all, and that a block's foot is dirtier than the open sheet it stands on.
func TestWearKeepsColour(t *testing.T) {
	red := math3d.Vec4{X: 0.45, Y: 0.04, Z: 0.03, W: 1}
	worn := func(name string, amount float64) *scenemodel.Part {
		b := model([]string{name}, chamfered(0.25, 0.5, 0.006))
		b.Drawables[0].Parts[0].Material.BaseColor = red
		if _, err := Dress(t.Context(), b, Options{Strength: 1, Wear: amount, Size: 1024}, func(p *scenemodel.Part) string { return p.Material.Name }); err != nil {
			t.Fatal(err)
		}
		return &b.Drawables[0].Parts[0]
	}
	strip := func(a, b, c math3d.Vec3) bool {
		x, z := max(a.X, b.X, c.X)-min(a.X, b.X, c.X), max(a.Z, b.Z, c.Z)-min(a.Z, b.Z, c.Z)
		return x > 0 && z > 0 && x < 0.02 && z < 0.02
	}
	side := func(a, b, c math3d.Vec3) bool {
		return !strip(a, b, c) && max(a.Y, b.Y, c.Y) > min(a.Y, b.Y, c.Y)
	}
	p := worn("red_paint", 0.6)
	face, edge := mean(colours(p, side)), mean(colours(p, strip))
	for k, want := range []float64{float64(red.X), float64(red.Y), float64(red.Z)} {
		if math.Abs(face[k]-want) > 0.2*want+0.02 {
			t.Errorf("the faces' channel %d is %.3f, want the paint's %.3f", k, face[k], want)
		}
	}
	if edge[4] < face[4]+0.25 || edge[1] < 2*face[1] {
		t.Errorf("the bevels are %.3v, no barer than the faces' %.3v", edge, face)
	}
	light := mean(colours(worn("red_paint", 0.15), strip))
	if light[4] >= edge[4] {
		t.Errorf("wear 0.15 bares %.3f of the bevels, wear 0.6 only %.3f", light[4], edge[4])
	}
	wood := worn("oak", 0.6)
	if m := mean(colours(wood, strip)); m[4] > 0.01 {
		t.Errorf("worn wood is %.3f metal", m[4])
	}
	again := worn("red_paint", 0.6)
	if !bytes.Equal(p.Material.BaseColorTexture.Image.(*image.NRGBA).Pix, again.Material.BaseColorTexture.Image.(*image.NRGBA).Pix) {
		t.Error("two runs wear the model differently")
	}

	b := model([]string{"white_paint", "blue_paint"}, box(2, 0.04, 2), box(0.6, 1.2, 0.6))
	if _, err := Dress(t.Context(), b, Options{Strength: 1, Wear: 0.6, Size: 2048}, func(p *scenemodel.Part) string { return p.Material.Name }); err != nil {
		t.Fatal(err)
	}
	sheet := &b.Drawables[0].Parts[0]
	var near, far [][5]float64
	base := sheet.Material.BaseColorTexture.Image.(*image.NRGBA)
	idx := indices(&sheet.Mesh)
	for i := 0; i < len(idx); i += 3 {
		var q [3]math3d.Vec3
		for k := range q {
			q[k] = sheet.Mesh.Positions[idx[i+k]]
		}
		if q[0].Y < 0.019 || q[1].Y < 0.019 || q[2].Y < 0.019 {
			continue
		}
		for u := range 200 {
			for v := range 200 - u {
				w := [3]float32{float32(u) / 200, float32(v) / 200, float32(200-u-v) / 200}
				var x, z, s, r float32
				for k := range w {
					x, z = x+w[k]*q[k].X, z+w[k]*q[k].Z
					s, r = s+w[k]*sheet.Mesh.UVs[idx[i+k]].X, r+w[k]*sheet.Mesh.UVs[idx[i+k]].Y
				}
				c := base.NRGBAAt(min(int(s*float32(base.Rect.Dx())), base.Rect.Dx()-1), min(int(r*float32(base.Rect.Dy())), base.Rect.Dy()-1))
				d := max(x, -x, z, -z)
				if d > 0.301 && d < 0.32 {
					near = append(near, [5]float64{float64(c.R)})
				} else if d > 0.6 && d < 0.8 {
					far = append(far, [5]float64{float64(c.R)})
				}
			}
		}
	}
	if a, b := mean(near)[0], mean(far)[0]; len(near) < 50 || a > 0.93*b {
		t.Errorf("the sheet is %.0f at the block's foot (%d points) and %.0f in the open", a, len(near), b)
	}
}

// TestShapeSparesLettersAndHiddenEdges checks that a letter's thin strokes hardly count as edges beside a block's, and that the edge of a block does not wear under another part or right beside one that stands higher, but does beside one as high as itself.
func TestShapeSparesLettersAndHiddenEdges(t *testing.T) {
	at := func(m render3d.Mesh, x, y, z float32) render3d.Mesh {
		for i := range m.Positions {
			m.Positions[i] = m.Positions[i].Add(math3d.Vec3{X: x, Y: y, Z: z})
		}
		return m
	}
	block := box(0.2, 0.1, 0.2)                         // its top at 0.05
	stroke := at(box(0.001, 0.001, 0.01), 0, 0.0505, 0) // a stroke of a letter on it
	cover := at(box(0.02, 0.02, 0.2), 0.1, 0.05, 0)     // a strip over one of its edges
	frame := at(box(0.2, 0.12, 0.02), 0, 0, 0.112)      // a taller one two millimetres past another edge
	flush := at(box(0.2, 0.1, 0.02), 0, 0, -0.112)      // and one no higher than the block past the last
	var tris [][3]vec
	for _, m := range []render3d.Mesh{block, stroke, cover, frame, flush} {
		idx := indices(&m)
		for i := 0; i < len(idx); i += 3 {
			var q [3]vec
			for k := range q {
				p := m.Positions[idx[i+k]]
				q[k] = vec{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			tris = append(tris, q)
		}
	}
	const reach = 0.02
	s := newShape(tris, reach, 0.002)
	around := &near{s: s}
	edge := func(piece int32, p vec) float64 {
		most := 0.0
		for ti := range tris {
			if s.piece[ti] == piece && s.normal[ti][1] > 0.9 {
				around.look(int32(ti), p, p)
				most = max(most, around.at(p).edge)
			}
		}
		return most
	}
	first := func(m int) int32 { return s.piece[m*12] }
	open, letter, hidden := edge(first(0), vec{-0.098, 0.05, 0.03}), edge(first(1), vec{0, 0.051, 0.001}), edge(first(0), vec{0.088, 0.05, 0.03})
	framed, level := edge(first(0), vec{-0.05, 0.05, 0.098}), edge(first(0), vec{-0.05, 0.05, -0.098})
	if open < 0.8 || letter > 0.3 || hidden > 0.05 || framed > 0.05 || level < 0.8 {
		t.Errorf("edge %.2f by the block's rim, want near 1; %.2f on the letter, want little; %.2f beside the cover and %.2f by the frame, want none; %.2f by the level block, want near 1", open, letter, hidden, framed, level)
	}
}

// TestRepeat checks that detail is as large as the real thing on everyday things, stays within a small one, and grows on a building, and that a given repeat wins.
func TestRepeat(t *testing.T) {
	var o Options
	for _, c := range []struct {
		s         Surface
		size      float64
		low, high float64
	}{{Paint, 0.25, 0.05, 0.125}, {Paint, 2, 0.3, 0.3}, {Wood, 1.2, 0.5, 0.5}, {planks, 0.6, 0.9, 0.9}, {Stone, 24, 1.9, 2.1}, {Cloth, 100, 2.5, 2.5}} {
		if got := o.repeat(c.s, c.size); got < c.low || got > c.high {
			t.Errorf("%s on a %g m model repeats every %g m, want %g to %g", c.s, c.size, got, c.low, c.high)
		}
	}
	o.Repeat = 0.7
	if got := o.repeat(Wood, 30); got != 0.7 {
		t.Errorf("a given repeat of 0.7 gives %g", got)
	}
}

// TestPlanksFollowPieces checks that of one wood material only the broad piece is drawn as planks and its boards keep grain along each, and that no triangle is lost.
func TestPlanksFollowPieces(t *testing.T) {
	top, leg := box(1, 0.04, 1.6), box(0.06, 0.7, 0.06)
	both := render3d.Mesh{Positions: slices.Concat(top.Positions, leg.Positions)}
	for i := range leg.Positions {
		both.Positions[len(top.Positions)+i].Y -= 0.5
	}
	b := model([]string{"oak"}, both)
	res := dress(t, b, Options{Strength: 1})
	if want := []Surface{Wood, planks}; len(res.Slots) != 2 || res.Slots[0].Surface != want[0] || res.Slots[1].Surface != want[1] {
		t.Fatalf("slots %+v, want the leg's wood and the top's planks", res.Slots)
	}
	n := 0
	for _, p := range b.Drawables[0].Parts {
		if len(p.Mesh.Indices) > 0 {
			n += len(p.Mesh.Indices)
		} else {
			n += len(p.Mesh.Positions)
		}
	}
	if len(b.Drawables[0].Parts) != 4 || n != len(both.Positions) {
		t.Errorf("%d parts of %d corners, want the leg, the top and the ends of each of %d", len(b.Drawables[0].Parts), n, len(both.Positions))
	}
}

// TestWearOnFlutes checks a fluted post is lighter on its ridges than in its channels, evenly: the light runs along a ridge and stops at no facet beside it.
func TestWearOnFlutes(t *testing.T) {
	const flutes, cuts, rows = 32, 4, 4
	var m render3d.Mesh
	n := uint32(flutes * cuts)
	for r := range rows + 1 {
		for i := range int(n) {
			// The flutes wind a little, so that the two triangles of a facet lie in two planes.
			a := 2*math.Pi*float64(i)/float64(n) + 0.03*float64(r)
			d := 0.1 - 0.003*math.Abs(math.Sin(math.Pi*float64(i)/cuts))
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(d * math.Sin(a)), Y: 0.08 * float32(r), Z: float32(d * math.Cos(a))})
		}
	}
	for r := range uint32(rows) {
		for i := range n {
			a, b := r*n+i, r*n+(i+1)%n
			m.Indices = append(m.Indices, a, b, b+n, a, b+n, a+n)
		}
	}
	for i := uint32(1); i+1 < n; i++ {
		top := uint32(rows) * n
		m.Indices = append(m.Indices, 0, i+1, i, top, top+i, top+i+1)
	}
	b := model([]string{"polished_steel"}, m)
	dress(t, b, Options{Strength: 1})
	p := b.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		t.Fatalf("%d colours for %d vertices", len(p.VertexColors), len(p.Mesh.Positions))
	}
	at := map[math3d.Vec3]float32{}
	var ridge, channel []float32
	for v, q := range p.Mesh.Positions {
		if q.Y < 0.04 || q.Y > 0.28 {
			continue
		}
		c := p.VertexColors[v].X
		if w, ok := at[q]; ok && math.Abs(float64(w-c)) > 1e-3 {
			t.Fatalf("the facets that meet at %v are %.3f and %.3f", q, w, c)
		}
		at[q] = c
		switch r := math.Hypot(float64(q.X), float64(q.Z)); {
		case r > 0.0999:
			ridge = append(ridge, c)
		case r < 0.0971:
			channel = append(channel, c)
		}
	}
	if len(ridge) == 0 || len(channel) == 0 {
		t.Fatalf("%d ridge and %d channel vertices", len(ridge), len(channel))
	}
	if lo, hi := slices.Min(ridge), slices.Max(channel); lo < hi+0.03 || slices.Max(ridge)-lo > 0.03 {
		t.Errorf("the ridges are %.3f to %.3f and the channels up to %.3f", lo, slices.Max(ridge), hi)
	}
}
