package scenesurface

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestCrystalNames(t *testing.T) {
	for name, want := range map[string]Surface{"crystal": Crystal, "BlueCrystal": Crystal, "amethyst-tip": Crystal, "quartz_vein": Crystal, "stone": Stone} {
		m := &scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 0.2, Y: 0.1, Z: 0.5, W: 1}, Roughness: 0.2}
		if got := Classify(m); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	glowing := lit("crystal", 0.5, 0.1, 1)
	clear := &scenemodel.Material{Name: "crystal", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Transmission: 0.9}
	if a, b := Classify(glowing), Classify(clear); a != Crystal || b != Plain {
		t.Errorf("a crystal that glows is %s and one of clear glass %s", a, b)
	}
}

// prism is a pointed crystal of six faces, radius r and height h, whose root lies level with the origin and is twice as wide as its shoulder; it points up, or down when upside is set.
func prism(r, h float64, upside bool) render3d.Mesh {
	var m render3d.Mesh
	at := func(i int, r, y float64) math3d.Vec3 {
		s, c := math.Sincos(math.Pi / 3 * float64(i%6))
		v := math3d.Vec3{X: float32(r * c), Y: float32(y), Z: float32(-r * s)}
		if upside {
			// Beside the other, for what touches is one crystal.
			v.X, v.Y, v.Z = v.X+0.5, -v.Y, -v.Z
		}
		return v
	}
	for i := range 6 {
		a, b, c, d := at(i, r, 0), at(i+1, r, 0), at(i+1, r/2, 0.8*h), at(i, r/2, 0.8*h)
		m.Positions = append(m.Positions, a, b, c, a, c, d, d, c, at(0, 0, h), b, a, at(0, 0, 0))
	}
	return m
}

// TestDressCrystal checks that every piece of crystal is pale at its own root and deep at its own tip, whichever way it points, that what glows gives off its light through a map, and that the same model is drawn the same twice.
func TestDressCrystal(t *testing.T) {
	build := func() *scenemodel.Built {
		b := model([]string{"crystal", "crystal_lit", "putty"}, prism(0.1, 0.6, false), prism(0.1, 0.6, true), box(0.1, 0.1, 0.1))
		for i := range 2 {
			b.Drawables[0].Parts[i].Material.BaseColor = math3d.Vec4{X: 0.2, Y: 0.1, Z: 0.45, W: 1}
		}
		b.Drawables[0].Parts[1].Material.Emissive = math3d.Vec3{X: 0.2, Y: 0.1, Z: 0.5}
		return b
	}
	b := build()
	o := Options{Strength: 1, Size: 512, Only: []string{"crystal*"}}
	dressAt(t, b, o)
	parts := b.Drawables[0].Parts
	// The mean of a map over the faces of p whose height lies between two shares of its own.
	mean := func(p *scenemodel.Part, tex *scenemodel.Texture, lo, hi float64) (rgb vec) {
		t.Helper()
		if tex == nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
			t.Fatalf("%s has no maps of its own", p.Material.Name)
		}
		img, n := tex.Image.(*image.NRGBA), 0.0
		side := float64(img.Bounds().Dx())
		for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
			for s := range 400 {
				u, v := (float64(s%20)+0.5)/20, (float64(s/20)+0.5)/20
				if u+v > 1 {
					continue
				}
				w := [3]float64{1 - u - v, u, v}
				var y, tu, tv float64
				for c := range 3 {
					k := p.Mesh.Indices[i+c]
					y += w[c] * math.Abs(float64(p.Mesh.Positions[k].Y)) / 0.6
					tu += w[c] * float64(p.Mesh.UVs[k].X)
					tv += w[c] * float64(p.Mesh.UVs[k].Y)
				}
				if y < lo || y > hi {
					continue
				}
				c := img.NRGBAAt(int(tu*side), int(tv*side))
				rgb = vec{rgb[0] + float64(c.R), rgb[1] + float64(c.G), rgb[2] + float64(c.B)}
				n++
			}
		}
		return vec{rgb[0] / n, rgb[1] / n, rgb[2] / n}
	}
	for i := range 2 {
		p := &parts[i]
		root, tip := mean(p, p.Material.BaseColorTexture, 0.02, 0.2), mean(p, p.Material.BaseColorTexture, 0.75, 1)
		if root[1] < tip[1]+25 {
			t.Errorf("%s: the root is %.0f and the tip %.0f, want the root paler", p.Material.Name, root, tip)
		}
	}
	if m := &parts[0].Material; m.EmissiveTexture != nil || m.Emissive != (math3d.Vec3{}) {
		t.Error("the crystal without light glows")
	}
	lamp := &parts[1]
	if root, tip := mean(lamp, lamp.Material.EmissiveTexture, 0.02, 0.2), mean(lamp, lamp.Material.EmissiveTexture, 0.75, 1); root[2] < 1.1*tip[2] || root[2] < 1.5*root[1] {
		t.Errorf("the light is %.0f at the root and %.0f at the tip, want more of it at the root and in the material's hue", root, tip)
	}
	if parts[2].Material.BaseColorTexture != nil {
		t.Error("the putty beside the crystals got a map")
	}
	again := build()
	dressAt(t, again, o)
	for i := range 2 {
		if !bytes.Equal(parts[i].Material.BaseColorTexture.Image.(*image.NRGBA).Pix, again.Drawables[0].Parts[i].Material.BaseColorTexture.Image.(*image.NRGBA).Pix) {
			t.Errorf("crystal %d is drawn differently the second time", i)
		}
	}
}

// TestStemOfAHorn checks that the length of a piece that curls runs along it, from its wide end to its tip, with the middle of the bow halfway.
func TestStemOfAHorn(t *testing.T) {
	at := func(i, j int) vec {
		a, b := 1.6*math.Pi*float64(i)/40, 2*math.Pi*float64(j%12)/12
		r := 0.2 * (1 - 0.95*float64(i)/40)
		s, c := math.Sincos(a)
		return vec{(1 + r*math.Cos(b)) * c, (1 + r*math.Cos(b)) * s, r * math.Sin(b)}
	}
	var tris [][3]vec
	var list []int
	for i := range 40 {
		for j := range 12 {
			a, b, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			list = append(list, len(tris), len(tris)+1)
			tris = append(tris, [3]vec{a, b, c}, [3]vec{a, c, d})
		}
	}
	h := &crystals{tris: tris, along: make([][3]float64, len(tris))}
	g := h.stem(list, vec{})
	if !g.bent || g.long < 4 {
		t.Fatalf("the horn is %.2f long, bent %v", g.long, g.bent)
	}
	for _, c := range []struct {
		ring int
		want float64
	}{{0, 0}, {20, 0.5}, {39, 1}} {
		if got := h.along[2*12*c.ring][0]; math.Abs(got-c.want) > 0.12 {
			t.Errorf("ring %d lies at %.2f of the length, want %.2f", c.ring, got, c.want)
		}
	}
	h.of = make([]*gem, len(tris))
	for t := range h.of {
		h.of[t] = g
	}
	for _, flat := range []bool{false, true} {
		p := &scenemodel.Part{}
		for _, q := range tris {
			n := unit(cross(sub(q[1], q[0]), sub(q[2], q[0])))
			for _, v := range q {
				if !flat {
					// The middle of the ring v lies in is straight below it on the circle the horn curls about.
					r := math.Hypot(v[0], v[1])
					n = unit(vec{v[0] - v[0]/r, v[1] - v[1]/r, v[2]})
				}
				p.Mesh.Positions = append(p.Mesh.Positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
				p.Mesh.Normals = append(p.Mesh.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			}
		}
		if h.rounded(&baked{p: p, corners: 3 * len(tris)}); g.round == flat {
			t.Errorf("a horn with faces of its own %v counts as round %v", flat, g.round)
		}
	}
}
