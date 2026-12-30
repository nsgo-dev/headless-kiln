package sceneparams

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestNormalLayersLeaveTheMeshAlone checks that `layer: normal` detail changes neither the field the mesh is sampled from, bit for bit, nor the extracted mesh, while the field the bake reads does move.
func TestNormalLayersLeaveTheMeshAlone(t *testing.T) {
	body := `version: 1
resolution: 40
mirror: x
groups:
  - name: g
%s
primitives:
  - shape: ellipsoid
    pos: [0.2, 0, 0]
    radii: [0.3, 0.2, 0.25]
    detail:
      - {type: fbm, amplitude: 0.01, scale: 0.1}
%s
  - shape: sphere
    pos: [0, 0.25, 0]
    radius: 0.12
    group: g
`
	with := detailSculpt(t, fmt.Sprintf(body, "    detail:\n      - {type: ridged, layer: normal, amplitude: 0.003, scale: 0.02}", "      - {type: stripes, layer: normal, amplitude: 0.002, scale: 0.01, dir: [0, 1, 0]}"), 0)
	without := detailSculpt(t, fmt.Sprintf(body, "", ""), 0)
	if !with.HasNormalLayers() || without.HasNormalLayers() {
		t.Fatal("HasNormalLayers does not see the normal layers")
	}
	rng := rand.New(rand.NewPCG(2, 7))
	full := *with
	full.NormalLayers = true
	moved := 0
	for range 20000 {
		x, y, z := rng.Float64()*1.2-0.6, rng.Float64()*1.2-0.6, rng.Float64()*1.2-0.6
		a, b := with.SDF(x, y, z), without.SDF(x, y, z)
		if math.Float64bits(a) != math.Float64bits(b) {
			t.Fatalf("SDF at (%v, %v, %v) is %v with normal layers and %v without", x, y, z, a, b)
		}
		if full.SDF(x, y, z) != a {
			moved++
		}
	}
	if moved < 1000 {
		t.Fatalf("the bake's field differs at only %d of 20000 points", moved)
	}
	mw, _, err := with.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	mo, _, err := without.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mw, mo) {
		t.Fatal("normal layers changed the extracted mesh")
	}
}

// lowBox is a 12-triangle box of half-size h about the origin, every face its own four vertices with the face's normal, laid out in a 3x2 grid of UV cells with a margin, the low mesh a normal bake projects onto.
func lowBox(h float32) render3d.Mesh {
	var m render3d.Mesh
	faces := []struct{ n, u, v math3d.Vec3 }{
		{math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Y: -1}},
		{math3d.Vec3{Z: -1}, math3d.Vec3{X: -1}, math3d.Vec3{Y: -1}},
		{math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}, math3d.Vec3{Y: -1}},
		{math3d.Vec3{X: -1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: -1}},
		{math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{Y: -1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}},
	}
	for fi, f := range faces {
		cu, cv := float32(fi%3)/3, float32(fi/3)/2
		base := uint32(len(m.Positions))
		for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := f.n.Scale(h).Add(f.u.Scale(c[0] * h)).Add(f.v.Scale(c[1] * h))
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: cu + (0.5+c[0]*0.4)/3, Y: cv + (0.5+c[1]*0.4)/2})
		}
		// Wound counter-clockwise seen from outside: u x v points along -n for these frames, so the corners go 0, 2, 1.
		if f.u.Cross(f.v).Dot(f.n) > 0 {
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		} else {
			m.Indices = append(m.Indices, base, base+2, base+1, base, base+3, base+2)
		}
	}
	return m
}

// TestBakeSculptNormalsStripes bakes stripes that exist only as a normal layer onto a 12-triangle box and checks that every interior texel of the +Z face decodes, through the tangent frame the bake wrote, to the stripes' analytic normal within 2/255 per component.
func TestBakeSculptNormalsStripes(t *testing.T) {
	const h, amp, scale = 0.2, 0.004, 0.08
	f := detailSculpt(t, fmt.Sprintf(`version: 1
resolution: 48
primitives:
  - shape: box
    size: [%v, %v, %v]
    detail:
      - {type: stripes, layer: normal, amplitude: %v, scale: %v, dir: [1, 0, 0]}
`, 2*h, 2*h, 2*h, amp, scale), 0)
	sc := sceneclothedit2.WrapSculptAsScene("box", []scenemodel.Part{{Mesh: lowBox(h), Material: f.BaseMaterial()}})
	const size = 64
	rep, err := scenepagoda.BakeSculptNormals(sc, f, math3d.Mat4Identity(), size)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Size != size || rep.Misses != 0 || rep.Coverage < 0.4 || rep.Cage <= 0 {
		t.Fatalf("report %+v, want size 64, no misses and the faces covered", rep)
	}
	p := &sc.Built.Drawables[0].Parts[0]
	tex := p.Material.NormalTexture
	if tex == nil || p.Material.NormalScale != 1 || len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
		t.Fatal("the part has no normal map, a NormalScale other than 1 or no tangents")
	}
	img := tex.Image
	// The +Z face is UV cell (0, 0); its tangent frame is the same at all four corners.
	tg, n := p.Mesh.Tangents[0], p.Mesh.Normals[0]
	tt := [3]float64{float64(tg.X), float64(tg.Y), float64(tg.Z)}
	nn := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
	bt := scenecore3.Cross3(nn, tt)
	if tg.W < 0 {
		bt = scenesculpt.Scale3(bt, -1)
	}
	checked := 0
	for y := range size {
		for x := range size {
			u, v := (float64(x)+0.5)/size, (float64(y)+0.5)/size
			// Interior: inside the face's UV quad (0.1 to 0.9 of the cell) with two texels to spare, and away from the box's edges.
			fu, fv := u*3, v*2
			if fu < 0.1+2.0/size*3 || fu > 0.9-2.0/size*3 || fv < 0.1+2.0/size*2 || fv > 0.9-2.0/size*2 {
				continue
			}
			px := ((fu - 0.5) / 0.4) * h
			if math.Abs(px) > 0.75*h || math.Abs(((fv-0.5)/0.4)*h) > 0.75*h {
				continue
			}
			r, g, b, _ := img.At(x, y).RGBA()
			dec := func(c uint32) float64 { return float64(c>>8)/255*2 - 1 }
			cx, cy, cz := dec(r), dec(g), dec(b)
			var got [3]float64
			for k := range 3 {
				got[k] = tt[k]*cx + bt[k]*cy + nn[k]*cz
			}
			// d = z - h - amp sin(2 pi x / scale), whose gradient is (-amp 2 pi / scale cos(2 pi x / scale), 0, 1).
			want := scenesculpt.Unit3([3]float64{-amp * 2 * math.Pi / scale * math.Cos(2*math.Pi*px/scale), 0, 1})
			for k := range 3 {
				if math.Abs(got[k]-want[k]) > 2.0/255 {
					t.Fatalf("texel (%d, %d) at x %.4f decodes to %v, want %v", x, y, px, got, want)
				}
			}
			checked++
		}
	}
	if checked < 200 {
		t.Fatalf("only %d interior texels checked", checked)
	}
}

// TestBakeSculptNormalsFineStripes bakes ridged stripes a map is too coarse for: at two texels from ridge to ridge or fewer the map leaves them out, flat instead of moiré, and reports the layer whether it is a normal or a mesh layer; a map four times as large carries them and shows their slopes.
func TestBakeSculptNormalsFineStripes(t *testing.T) {
	const h = 0.2
	for _, layer := range []string{"normal", "mesh"} {
		f := detailSculpt(t, fmt.Sprintf(`version: 1
resolution: 48
primitives:
  - shape: box
    size: [%v, %v, %v]
    detail:
      - {type: stripes, layer: %s, amplitude: 0.002, scale: 0.06, dir: [1, 0, 0], ridge: true}
`, 2*h, 2*h, 2*h, layer), 0)
		bake := func(size int) (tilt float64, layers []scenesculpt.SculptNormalLayer) {
			sc := sceneclothedit2.WrapSculptAsScene("box", []scenemodel.Part{{Mesh: lowBox(h), Material: f.BaseMaterial()}})
			rep, err := scenepagoda.BakeSculptNormals(sc, f, math3d.Mat4Identity(), size)
			if err != nil {
				t.Fatal(err)
			}
			img := sc.Built.Drawables[0].Parts[0].Material.NormalTexture.Image
			// The middle of the +Z face, UV cell (0, 0).
			for y := size * 3 / 16; y < size*5/16; y++ {
				for x := size / 8; x < size*5/24; x++ {
					r, g, _, _ := img.At(x, y).RGBA()
					tilt = max(tilt, math.Abs(float64(r>>8)/255*2-1), math.Abs(float64(g>>8)/255*2-1))
				}
			}
			return tilt, rep.Layers
		}
		tilt, layers := bake(64)
		if tilt > 0.02 {
			t.Errorf("%s: a 64-texel map tilts by %.3f, want the stripes left out", layer, tilt)
		}
		if len(layers) != 1 || layers[0].Finest != 0.03 || layers[0].Texels > 2 || layers[0].Need != scenesculpt.SculptStripeMinTexels {
			t.Errorf("%s: a 64-texel map reports %+v, want one layer of 0.03 m with at most 2 texels", layer, layers)
		}
		if tilt, layers = bake(256); tilt < 0.3 {
			t.Errorf("%s: a 256-texel map tilts by %.3f, want the stripes' slope", layer, tilt)
		}
		if want := map[string]int{"normal": 1, "mesh": 0}[layer]; len(layers) != want {
			t.Errorf("%s: a 256-texel map reports %+v, want %d layers", layer, layers, want)
		}
	}
}
