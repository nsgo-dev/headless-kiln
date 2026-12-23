package sceneproject

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestDropPartsKeepsTheOthersInPlace(t *testing.T) {
	part := func(name string) scenemodel.Part {
		var p scenemodel.Part
		p.Material.Name = name
		return p
	}
	a := &scenemodel.Drawable{Parts: []scenemodel.Part{part("cloth"), part("skin"), part("face"), part("hair")}}
	c := &scenemodel.Drawable{Parts: []scenemodel.Part{part("body")}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{a, c}, Meshes: 5, Materials: 5}
	parts := []scenecore3.DrawablePart{{D: a, Pi: 0}, {D: a, Pi: 1}, {D: a, Pi: 2}, {D: a, Pi: 3}, {D: c, Pi: 0}}
	// The hair and a part the hair emptied, given out of order.
	dropParts(b, parts, []int{1, 3})
	var got []string
	for _, p := range a.Parts {
		got = append(got, p.Material.Name)
	}
	if len(got) != 2 || got[0] != "cloth" || got[1] != "face" || len(c.Parts) != 1 {
		t.Errorf("parts left = %v and %d, want cloth and face, and the other drawable's body", got, len(c.Parts))
	}
	if b.Meshes != 3 || b.Materials != 3 {
		t.Errorf("meshes %d, materials %d, want 3 and 3", b.Meshes, b.Materials)
	}
}

// testHairViews draws a bob of cool blue hair over a skin face on a red-shirted body, a millimetre a pixel, from in front with its face showing or from behind, as hairgen's own tests do.
func testHairViews(front bool) *image.RGBA {
	const w, h, cx = 400, 800, 200.0
	in := func(x, y, cx, cy, rx, ry float64) bool {
		dx, dy := (x-cx)/rx, (y-cy)/ry
		return dx*dx+dy*dy <= 1
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			c := color.RGBA{255, 255, 255, 255}
			switch {
			case fy > 260 && fx > 110 && fx < 290:
				c = color.RGBA{200, 40, 50, 255}
			case fy > 200 && fx > 165 && fx < 235:
				c = color.RGBA{245, 210, 190, 255}
			}
			if in(fx, fy, cx, 160, 62, 82) {
				c = color.RGBA{245, 210, 190, 255}
			}
			hem := 215 + 18*math.Sin(2*math.Pi*(fx-100)/45)
			if in(fx, fy, cx, 140, 100, 112) && fy < hem && !(front && fy > 100 && in(fx, fy, cx, 165, 60, 80)) {
				c = color.RGBA{110, 170, 205, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// testHair builds hair from testHairViews over an ellipsoid scalp, with a neck and a torso for the body.
func testHair(t *testing.T) *hairgen.Hair {
	t.Helper()
	ellipsoid := func(c, r hairgen.V3) []hairgen.Tri {
		const nu, nv = 32, 16
		p := func(i, j int) hairgen.V3 {
			th, ph := 2*math.Pi*float64(i)/nu, math.Pi*float64(j)/nv
			return hairgen.V3{c[0] + r[0]*math.Sin(ph)*math.Sin(th), c[1] + r[1]*math.Cos(ph), c[2] + r[2]*math.Sin(ph)*math.Cos(th)}
		}
		var out []hairgen.Tri
		for i := range nu {
			for j := range nv {
				out = append(out, hairgen.Tri{p(i, j), p(i, j+1), p(i+1, j+1)}, hairgen.Tri{p(i, j), p(i+1, j+1), p(i+1, j)})
			}
		}
		return out
	}
	var body []hairgen.Tri
	for i := range 32 {
		a, b := 2*math.Pi*float64(i)/32, 2*math.Pi*float64(i+1)/32
		pa := func(y float64) hairgen.V3 { return hairgen.V3{0.035 * math.Sin(a), y, 0.035 * math.Cos(a)} }
		pb := func(y float64) hairgen.V3 { return hairgen.V3{0.035 * math.Sin(b), y, 0.035 * math.Cos(b)} }
		body = append(body, hairgen.Tri{pa(1.30), pb(1.40), pa(1.40)}, hairgen.Tri{pa(1.30), pb(1.30), pb(1.40)})
	}
	body = append(body, ellipsoid(hairgen.V3{0, 1.12, 0}, hairgen.V3{0.09, 0.22, 0.06})...)
	sp := hairgen.Spec{
		Front: testHairViews(true), Back: testHairViews(false),
		Frame: hairgen.Frame{A: [6]float64{0.001, 0, -0.2, 0, -0.001, 1.6}}, Chin: 1.6 - 0.245,
		Scalp: ellipsoid(hairgen.V3{0, 1.45, 0}, hairgen.V3{0.082, 0.11, 0.095}), Body: body,
		MaxChains: 30,
		Joints: map[string]hairgen.V3{
			"Head": {0, 1.42, 0}, "Neck": {0, 1.36, 0}, "Chest": {0, 1.2, 0}, "UpperChest": {0, 1.27, 0},
			"LeftUpperArm": {0.08, 1.32, 0}, "RightUpperArm": {-0.08, 1.32, 0},
		},
	}
	h, err := hairgen.Build(sp)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A hood or collar of its own material round the neck stays when -hair-parts replaces the hair of a model of several materials, where only what is coloured like the model's hair goes; a generated model's one material, split into kiln mesh -toon's four parts, loses everything the hair now covers there, as before.
func TestRemoveHiddenByHairKeepsClothing(t *testing.T) {
	hair := testHair(t)
	// Points round the neck and the back of the head, where a hood or a collar lies, that the hair now covers.
	var at []hairgen.V3
	for deg := 0; deg < 360; deg += 10 {
		th := float64(deg) * math.Pi / 180
		for y := 1.26; y < 1.5; y += 0.02 {
			for _, r := range []float64{0.05, 0.07, 0.09, 0.11} {
				if q := (hairgen.V3{r * math.Sin(th), y, r * math.Cos(th)}); hair.Hides(q) {
					at = append(at, q)
				}
			}
		}
	}
	if len(at) < 12 {
		t.Fatalf("the hair covers %d points round the neck and head, want a ring of them", len(at))
	}
	srgb := func(r, g, b uint8) math3d.Vec4 {
		lin := func(c uint8) float32 { return float32(scenecore1.SrgbToLinear(float64(c) / 255)) }
		return math3d.Vec4{X: lin(r), Y: lin(g), Z: lin(b), W: 1}
	}
	// part makes a part of one small triangle at each point, with UV u, and their world positions.
	part := func(name string, id uint32, base math3d.Vec4, tex *scenemodel.Texture, us func(i int) float32) (scenemodel.Part, [][3]float64) {
		p := scenemodel.Part{MaterialID: id, MeshID: id}
		p.Material.Name, p.Material.BaseColor, p.Material.BaseColorTexture = name, base, tex
		var world [][3]float64
		for i, q := range at {
			for _, d := range [][3]float64{{-0.002, -0.001, 0}, {0.002, -0.001, 0}, {0, 0.002, 0}} {
				w := [3]float64{q[0] + d[0], q[1] + d[1], q[2] + d[2]}
				world = append(world, w)
				p.Mesh.Positions = append(p.Mesh.Positions, math3d.Vec3{X: float32(w[0]), Y: float32(w[1]), Z: float32(w[2])})
				p.Mesh.UVs = append(p.Mesh.UVs, math3d.Vec2{X: us(i), Y: 0.5})
				p.Mesh.Indices = append(p.Mesh.Indices, uint32(len(p.Mesh.Indices)))
			}
		}
		return p, world
	}
	// The shirt's texture is the hair's blue on its left and skin on its right: its triangles alternate, as the model's own hair left in a cloth part does among the cloth.
	shirtTex := image.NewRGBA(image.Rect(0, 0, 2, 1))
	shirtTex.SetRGBA(0, 0, color.RGBA{110, 170, 205, 255})
	shirtTex.SetRGBA(1, 0, color.RGBA{245, 210, 190, 255})
	strayU := func(i int) float32 { return [2]float32{0.25, 0.75}[i%2] }
	half := func(int) float32 { return 0.5 }
	build := func(names [3]string) (*sceneface.FaceMesh, *scenemodel.Drawable) {
		d := &scenemodel.Drawable{}
		m := &sceneface.FaceMesh{}
		for k, pc := range []struct {
			base math3d.Vec4
			tex  *scenemodel.Texture
			u    func(int) float32
		}{
			{srgb(110, 170, 205), nil, half},
			{srgb(230, 190, 40), nil, half},
			{srgb(255, 255, 255), &scenemodel.Texture{Image: shirtTex}, strayU},
		} {
			p, w := part(names[k], uint32(k+1), pc.base, pc.tex, pc.u)
			d.Parts = append(d.Parts, p)
			m.World = append(m.World, w)
		}
		for pi := range d.Parts {
			m.Parts = append(m.Parts, scenecore3.DrawablePart{D: d, Pi: pi})
		}
		return m, d
	}

	m, d := build([3]string{"Hair", "Hood", "Shirt"})
	removed, emptied := removeHiddenByHair(m, 0, hair)
	if got := len(d.Parts[1].Mesh.Indices) / 3; got != len(at) {
		t.Errorf("the hood kept %d of its %d triangles round the neck, want them all", got, len(at))
	}
	shirt := &d.Parts[2]
	for t3 := 0; t3+2 < len(shirt.Mesh.Indices); t3 += 3 {
		if u := shirt.Mesh.UVs[shirt.Mesh.Indices[t3]].X; u < 0.5 {
			t.Fatalf("the shirt kept a triangle coloured like the hair")
		}
	}
	if want := (len(at) + 1) / 2; removed != want || len(shirt.Mesh.Indices)/3 != len(at)-want || len(emptied) != 0 {
		t.Errorf("removed %d, the shirt kept %d of %d, emptied %v; want the %d hair-coloured triangles gone and the skin ones kept", removed, len(shirt.Mesh.Indices)/3, len(at), emptied, want)
	}

	m, d = build([3]string{"hair", "cloth", "skin"})
	if _, emptied := removeHiddenByHair(m, 0, hair); len(d.Parts[1].Mesh.Indices) != 0 || len(d.Parts[2].Mesh.Indices) != 0 || len(emptied) != 2 {
		t.Errorf("one split material: cloth kept %d and skin %d triangles, emptied %v, want everything the hair covers gone", len(d.Parts[1].Mesh.Indices)/3, len(d.Parts[2].Mesh.Indices)/3, emptied)
	}
}
