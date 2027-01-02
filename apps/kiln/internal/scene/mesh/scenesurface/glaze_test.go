package scenesurface

import (
	"bytes"
	"context"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestGlazeNames(t *testing.T) {
	for name, want := range map[string]Surface{"blue_glaze": Glaze, "CeramicWhite": Glaze, "porcelain": Glaze, "celadon-body": Glaze, "glazed clay": Glaze, "window_glass": Plain, "clay": Terracotta, "glazed_window_glass": Plain} {
		m := &scenemodel.Material{Name: name}
		m.BaseColor, m.Roughness = math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.5, W: 1}, 0.2
		if got := Classify(m); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

// tube is an upright round wall of radius r and height h around the origin, open at both ends.
func tube(r, h float64) render3d.Mesh { return pipe(r, h, 48, 24) }

// pipe is an upright tube of so many sides and rings.
func pipe(r, h float64, sides, rings int) render3d.Mesh {
	at := func(i, j int) math3d.Vec3 {
		s, c := math.Sincos(2 * math.Pi * float64(i%sides) / float64(sides))
		return math3d.Vec3{X: float32(r * c), Y: float32(h * (float64(j)/float64(rings) - 0.5)), Z: float32(-r * s)}
	}
	var m render3d.Mesh
	for i := range sides {
		for j := range rings {
			a, b, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			m.Positions = append(m.Positions, a, b, c, a, c, d)
		}
	}
	return m
}

// TestDressGlaze checks that a glazed part gets maps of its own that vary and hold its bare foot, twice the same, and that its neighbour keeps the material it had.
func TestDressGlaze(t *testing.T) {
	build := func() *scenemodel.Built {
		return model([]string{"blue_glaze", "putty"}, tube(0.1, 0.4), box(0.1, 0.1, 0.1))
	}
	b := build()
	before := b.Drawables[0].Parts[1].Material
	glaze := func(b *scenemodel.Built) *Result {
		t.Helper()
		res, err := Dress(context.Background(), b, Options{Strength: 1, Size: 512, Only: []string{"blue_glaze"}}, func(p *scenemodel.Part) string { return p.Material.Name })
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := glaze(b)
	pot, other := &b.Drawables[0].Parts[0], &b.Drawables[0].Parts[1]
	if other.Material.BaseColorTexture != before.BaseColorTexture || other.Material.BaseColor != before.BaseColor {
		t.Error("the glaze changed the material beside it")
	}
	if len(res.Slots) != 2 || res.Slots[0].Surface != Glaze || res.Slots[1].Surface != Kept {
		t.Fatalf("slots %+v, want a glaze and a kept one", res.Slots)
	}
	pixels := func(p *scenemodel.Part) (color, orm []uint8) {
		if p.Material.BaseColorTexture == nil || p.Material.MetallicRoughnessTexture == nil {
			t.Fatalf("the glazed part has no maps: %+v", p.Material)
		}
		return p.Material.BaseColorTexture.Image.(*image.NRGBA).Pix, p.Material.MetallicRoughnessTexture.Image.(*image.NRGBA).Pix
	}
	color, orm := pixels(pot)
	glossy, rough := 0, 0
	for i := 1; i < len(orm); i += 4 {
		switch r := float32(orm[i]) / 255 * pot.Material.Roughness; {
		case r < 0.35:
			glossy++
		case r > 0.75:
			rough++
		}
	}
	if glossy < 10*rough || rough == 0 {
		t.Errorf("%d texels of glaze and %d of bare clay, want a little of the latter", glossy, rough)
	}
	again := build()
	glaze(again)
	if c, o := pixels(&again.Drawables[0].Parts[0]); !bytes.Equal(color, c) || !bytes.Equal(orm, o) {
		t.Error("the same model is glazed differently the second time")
	}
}

// TestGlazeSize checks that a mug on a table gets a small atlas, which bakes fast, and a vase that is the whole model one as fine as before.
func TestGlazeSize(t *testing.T) {
	size := func(b *scenemodel.Built) int {
		res, err := Dress(context.Background(), b, Options{Strength: 1, Only: []string{"blue_glaze"}}, func(p *scenemodel.Part) string { return p.Material.Name })
		if err != nil {
			t.Fatal(err)
		}
		return res.Size
	}
	if got := size(model([]string{"blue_glaze", "putty"}, tube(0.04, 0.09), box(1.2, 0.03, 0.6))); got != 512 {
		t.Errorf("the mug's atlas is %d texels a side, want 512", got)
	}
	if got := size(model([]string{"blue_glaze"}, tube(0.15, 0.48))); got != 1024 {
		t.Errorf("the vase's atlas is %d texels a side, want 1024", got)
	}
}

// TestCreviceAlone checks that creviceAt finds what at does, in the corner of a round wall and a floor, under a shelf and out in the open.
func TestCreviceAlone(t *testing.T) {
	var tris [][3]vec
	wall, floor, shelf := tube(0.05, 0.1), box(0.3, 0.02, 0.3), box(0.02, 0.01, 0.3)
	for i, m := range []*render3d.Mesh{&wall, &floor, &shelf} {
		up := []float64{0, -0.06, 0.02}[i]
		idx := indices(m)
		for c := 0; c < len(idx); c += 3 {
			var q [3]vec
			for k := range q {
				p := m.Positions[idx[c+k]]
				q[k] = vec{float64(p.X), float64(p.Y) + up, float64(p.Z)}
			}
			tris = append(tris, q)
		}
	}
	s := newShape(tris, 0.01, 0.001)
	deep, open := 0, 0
	around := &near{s: s}
	for i := range tris {
		for _, bw := range []vec{{1. / 3, 1. / 3, 1. / 3}, {0.98, 0.01, 0.01}, {0.1, 0.8, 0.1}} {
			var p vec
			for k := range 3 {
				for a := range 3 {
					p[a] += bw[k] * tris[i][k][a]
				}
			}
			around.look(int32(i), p, p)
			want, got := around.at(p).crevice, around.creviceAt(p)
			if math.Abs(got-want) > 1e-9 {
				t.Fatalf("triangle %d at %v: a crevice of %g, at says %g", i, p, got, want)
			}
			if want > 0.5 {
				deep++
			} else if want == 0 {
				open++
			}
		}
	}
	if deep < 20 || open < 20 {
		t.Errorf("%d points deep in a crevice and %d in the open, want many of both", deep, open)
	}
}

// TestBends checks that a rim reads the same whether it is square, rounded in steps or finely faceted, that a square inner corner reads as its opposite, and that a gentle wall reads as flat.
func TestBends(t *testing.T) {
	// ridge is a long prism whose top is a quarter turn of the given radius in steps, around the Z axis from +X to +Y.
	ridge := func(radius float64, steps int) []vec {
		var line [][2]float64
		line = append(line, [2]float64{0, -1})
		for i := range steps + 1 {
			s, c := math.Sincos(math.Pi / 2 * float64(i) / float64(steps))
			line = append(line, [2]float64{radius * (c - 1), radius * (s - 1)})
		}
		line = append(line, [2]float64{-1, 0})
		var pos []vec
		for i := range len(line) - 1 {
			a, b := line[i], line[i+1]
			if a == b {
				continue
			}
			for j := range 40 {
				z0, z1 := float64(j)/20-1, float64(j+1)/20-1
				p, q, r, s := vec{a[0], a[1], z1}, vec{a[0], a[1], z0}, vec{b[0], b[1], z0}, vec{b[0], b[1], z1}
				pos = append(pos, p, q, r, p, r, s)
			}
		}
		return pos
	}
	n := unit(vec{1, 1, 0})
	const reach = 0.1
	square := newBends(ridge(0, 1)).at(vec{0, 0, 0}, n, reach)
	if square < 0.6 || square > 1 {
		t.Errorf("a square edge bends by %.2f, want about 1 or a little less", square)
	}
	mid := func(r float64) vec { return vec{r * (math.Sqrt2/2 - 1), r * (math.Sqrt2/2 - 1), 0} }
	for _, steps := range []int{2, 4, 16} {
		if got := newBends(ridge(0.02, steps)).at(mid(0.02), n, reach); math.Abs(got-square) > 0.2 {
			t.Errorf("an edge rounded in %d steps bends by %.2f, a square one by %.2f", steps, got, square)
		}
	}
	if got := newBends(ridge(0.9, 64)).at(mid(0.9), n, reach); got > 0.2 || got < 0 {
		t.Errorf("a wall nine times as wide as the reach bends by %.2f, want near 0", got)
	}
	inner := ridge(0, 1)
	for c := 0; c < len(inner); c += 3 {
		inner[c], inner[c+1] = inner[c+1], inner[c]
	}
	if got := newBends(inner).at(vec{0, 0, 0}, vec{-n[0], -n[1], 0}, reach); math.Abs(got+square) > 1e-9 {
		t.Errorf("a square inner corner bends by %.2f, want %.2f", got, -square)
	}
}
