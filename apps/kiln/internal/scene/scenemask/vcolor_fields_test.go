package scenemask

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// texturedQuad is a quad whose four vertices sit on the texel centres of a 2x2 base colour texture: red, green / blue, 50% grey (sRGB 128).
func texturedQuad() *scenemodel.Built {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	img.Set(1, 0, color.NRGBA{0, 255, 0, 255})
	img.Set(0, 1, color.NRGBA{0, 0, 255, 255})
	img.Set(1, 1, color.NRGBA{128, 128, 128, 128})
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}},
		UVs:       []math3d.Vec2{{X: 0.25, Y: 0.25}, {X: 0.75, Y: 0.25}, {X: 0.25, Y: 0.75}, {X: 0.75, Y: 0.75}},
		Indices:   []uint32{0, 1, 3, 0, 3, 2},
	}
	b := makeTestBuilt("quad", m, nil)
	p := &b.Drawables[0].Parts[0]
	p.Material.BaseColor = math3d.Vec4{X: 0.5, Y: 1, Z: 1, W: 1}
	p.Material.BaseColorTexture = &scenemodel.Texture{Name: "quad.png", Image: img}
	p.Material.UVTransform.Scale = [2]float32{1, 1}
	return b
}

func TestVertexColorBaseColorBakesTextureAndClearsMaterial(t *testing.T) {
	b := texturedQuad()
	rep, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorBaseColor})
	if err != nil {
		t.Fatalf("bake basecolor: %v", err)
	}
	if rep.MaterialsBaked != 1 {
		t.Fatalf("materialsBaked = %d, want 1", rep.MaterialsBaked)
	}
	p := b.Drawables[0].Parts[0]
	grey := float64(scenesculpt.SrgbByteToLinear(128))
	want := [][4]float64{
		{0.5, 0, 0, 1},
		{0, 1, 0, 1},
		{0, 0, 1, 1},
		{0.5 * grey, grey, grey, 128.0 / 255},
	}
	for vi, w := range want {
		c := p.VertexColors[vi]
		got := [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
		for k := range 4 {
			if math.Abs(got[k]-w[k]) > 1e-5 {
				t.Errorf("vertex %d = %v, want %v", vi, got, w)
				break
			}
		}
	}
	if p.Material.BaseColorTexture != nil || p.Material.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("material not cleared: factor %v, texture %v", p.Material.BaseColor, p.Material.BaseColorTexture)
	}
}

func TestVertexColorBaseColorChannelKeepsMaterial(t *testing.T) {
	b := texturedQuad()
	rep, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Channels: scenevetclinic.VColorChannels{R: scenevetclinic.VColorBaseColor, A: scenevetclinic.VColorBaseColor}})
	if err != nil {
		t.Fatalf("pack basecolor: %v", err)
	}
	p := b.Drawables[0].Parts[0]
	if rep.MaterialsBaked != 0 || p.Material.BaseColorTexture == nil {
		t.Fatalf("channel packing must leave the material alone: %+v", rep)
	}
	if c := p.VertexColors[3]; math.Abs(float64(c.W)-128.0/255) > 1e-5 || math.Abs(float64(c.X)-0.5*float64(scenesculpt.SrgbByteToLinear(128))) > 1e-5 {
		t.Errorf("vertex 3 = %v, want R = half grey and A = texture alpha", c)
	}
	if c := p.VertexColors[0]; c.Y != 0 || c.Z != 0 {
		t.Errorf("unpacked G, B of vertex 0 = %v, want 0 (no existing COLOR_0)", c)
	}
}

func TestVertexColorBaseColorRejectsTriplanarTexture(t *testing.T) {
	b := texturedQuad()
	b.Drawables[0].Parts[0].Material.Triplanar = true
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorBaseColor}); err == nil || !strings.Contains(err.Error(), "triplanar") {
		t.Fatalf("err = %v, want a triplanar refusal", err)
	}
}

// twoIslands is a hard-edged cube (24 split vertices, one island once welded) plus a separate triangle.
func twoIslands() *scenemodel.Built {
	m := makeHardEdgedCubeMesh()
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{X: 5}, math3d.Vec3{X: 6}, math3d.Vec3{X: 5, Y: 1})
	m.Normals = append(m.Normals, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1})
	m.Indices = append(m.Indices, base, base+1, base+2)
	return makeTestBuilt("islands", m, nil)
}

func TestVertexColorRandomPerIsland(t *testing.T) {
	bake := func(seed int64, opts scenevetclinic.VColorOptions) ([]math3d.Vec4, scenevetclinic.VColorReport) {
		b := twoIslands()
		opts.Seed = seed
		rep, err := sceneproject.BakeVertexColors(b, opts)
		if err != nil {
			t.Fatalf("bake random: %v", err)
		}
		return b.Drawables[0].Parts[0].VertexColors, rep
	}
	vc, rep := bake(7, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorRandom})
	if rep.Islands != 2 {
		t.Fatalf("islands = %d, want 2", rep.Islands)
	}
	for vi := 1; vi < 24; vi++ {
		if vc[vi] != vc[0] {
			t.Fatalf("cube vertex %d = %v, want its island's %v", vi, vc[vi], vc[0])
		}
	}
	if vc[24] != vc[25] || vc[24] != vc[26] || vc[24] == vc[0] {
		t.Fatalf("triangle colours %v %v %v must match each other and differ from the cube's %v", vc[24], vc[25], vc[26], vc[0])
	}
	// The cube is island 0 of part 0: its values are the splitmix64 hashes of the seed.
	for k, got := range []float32{vc[0].X, vc[0].Y, vc[0].Z} {
		want := float32(float64(scenevetclinic.VcolorSplitMix64(uint64(7)^uint64(k))>>11) / (1 << 53))
		if got != want {
			t.Errorf("cube channel %d = %v, want %v", k, got, want)
		}
	}
	if vc[0].W != 1 {
		t.Errorf("alpha = %v, want 1", vc[0].W)
	}

	again, _ := bake(7, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorRandom})
	for vi := range vc {
		if again[vi] != vc[vi] {
			t.Fatalf("vertex %d not deterministic: %v vs %v", vi, again[vi], vc[vi])
		}
	}
	if other, _ := bake(8, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorRandom}); other[0] == vc[0] {
		t.Errorf("seed 8 gave the same cube colour as seed 7")
	}

	// Packed into one channel, the island's scalar is its red value.
	packed, _ := bake(7, scenevetclinic.VColorOptions{Channels: scenevetclinic.VColorChannels{A: scenevetclinic.VColorRandom, G: scenevetclinic.VColorHeight}})
	if packed[0].W != vc[0].X || packed[24].W != vc[24].X {
		t.Errorf("packed A = %v / %v, want %v / %v", packed[0].W, packed[24].W, vc[0].X, vc[24].X)
	}
}

// rampTri is one triangle whose vertices sit at heights 0, 0.5 and 1 and at radial distances 1, 1 and 0 from the vertical axis through its bounds' centre.
func rampTri() *scenemodel.Built {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0}, {X: 2, Y: 0.5}, {X: 1, Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	return makeTestBuilt("tri", m, nil)
}

func vcolorNear(t *testing.T, label string, got math3d.Vec4, want [4]float64) {
	t.Helper()
	g := [4]float64{float64(got.X), float64(got.Y), float64(got.Z), float64(got.W)}
	for k := range 4 {
		if math.Abs(g[k]-want[k]) > 1e-5 {
			t.Fatalf("%s = %v, want %v", label, g, want)
		}
	}
}

// TestVertexColorRadialAndAOHeight covers the fields that came from the former kiln vcol -mode wind and kiln meshcolorbake -mode ao-height.
func TestVertexColorRadialAndAOHeight(t *testing.T) {
	b := rampTri()
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorRadial}); err != nil {
		t.Fatal(err)
	}
	for vi, want := range []float64{1, 1, 0} {
		vcolorNear(t, "radial", b.Drawables[0].Parts[0].VertexColors[vi], [4]float64{want, want, want, 1})
	}

	b = rampTri()
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Channels: scenevetclinic.VColorChannels{R: scenevetclinic.VColorHeight, G: scenevetclinic.VColorRadial, B: scenevetclinic.VColorAOHeight}}); err != nil {
		t.Fatal(err)
	}
	vc := b.Drawables[0].Parts[0].VertexColors
	vcolorNear(t, "packed vertex 0", vc[0], [4]float64{0, 1, 0, 1})
	if ao := float64(vc[2].Z); ao <= 0.5 || ao > 1 {
		t.Fatalf("ao-height at the top of an unoccluded triangle = %v, want its AO", ao)
	}
	if aoMid, aoTop := float64(vc[1].Z), float64(vc[2].Z); math.Abs(aoMid-0.5*aoTop) > 0.1 {
		t.Fatalf("ao-height halfway up = %v, want about half of %v", aoMid, aoTop)
	}
}

// TestVertexColorGammaRampAndMix covers the post-ops that came from the former kiln meshcolorbake (-contrast as a power, -color-a/-color-b, -mix) and kiln vcol's two-colour height tint.
func TestVertexColorGammaRampAndMix(t *testing.T) {
	b := rampTri()
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Gamma: 2}); err != nil {
		t.Fatal(err)
	}
	vcolorNear(t, "gamma 2 at height 0.5", b.Drawables[0].Parts[0].VertexColors[1], [4]float64{0.25, 0.25, 0.25, 1})

	ramp := [2]math3d.Vec4{{X: 0, Y: 0, Z: 1, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}}
	b = rampTri()
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Ramp: &ramp}); err != nil {
		t.Fatal(err)
	}
	vcolorNear(t, "ramp at height 0.5", b.Drawables[0].Parts[0].VertexColors[1], [4]float64{0.5, 0, 0.5, 1})

	b = rampTri()
	if _, err := sceneproject.BakeVertexColors(b, scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Mix: 0.25, HasMix: true}); err != nil {
		t.Fatal(err)
	}
	vcolorNear(t, "mix 0.25 over white at height 0", b.Drawables[0].Parts[0].VertexColors[0], [4]float64{0.75, 0.75, 0.75, 1})

	for _, opts := range []scenevetclinic.VColorOptions{
		{Bake: scenevetclinic.VColorNormal, Ramp: &ramp},
		{Channels: scenevetclinic.VColorChannels{R: scenevetclinic.VColorHeight}, Ramp: &ramp},
		{Bake: scenevetclinic.VColorHeight, Gamma: -1},
		{Bake: scenevetclinic.VColorHeight, Mix: 2, HasMix: true},
	} {
		if _, err := sceneproject.BakeVertexColors(rampTri(), opts); err == nil {
			t.Errorf("BakeVertexColors(%+v) succeeded, want an error", opts)
		}
	}
}

// TestVertexColorPaintFields covers what came from the former kiln vtxcolor and kiln meshvcolor: the noise, checker and material-id fields, -axis, -contrast and the multiply and add blends.
func TestVertexColorPaintFields(t *testing.T) {
	bake := func(opts scenevetclinic.VColorOptions) []math3d.Vec4 {
		t.Helper()
		b := rampTri()
		if _, err := sceneproject.BakeVertexColors(b, opts); err != nil {
			t.Fatalf("BakeVertexColors(%+v): %v", opts, err)
		}
		return b.Drawables[0].Parts[0].VertexColors
	}

	// rampTri's vertices sit at x 0, 2 and 1: cells (0,0,0) and (2,0,0) are even, (1,1,0) even too, and at scale 0.5 vertex 1 lands in (1,0,0), an odd cell.
	vc := bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorChecker})
	for vi, want := range []float64{1, 1, 1} {
		vcolorNear(t, "checker", vc[vi], [4]float64{want, want, want, 1})
	}
	vc = bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorChecker, Scale: 0.5})
	vcolorNear(t, "checker at scale 0.5", vc[1], [4]float64{0, 0, 0, 1})

	a := bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorNoise, Seed: 1})
	b := bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorNoise, Seed: 1})
	c := bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorNoise, Seed: 2, Scale: 3.3})
	for vi := range a {
		if a[vi] != b[vi] {
			t.Fatalf("noise is not deterministic at vertex %d: %v and %v", vi, a[vi], b[vi])
		}
		if a[vi].X < 0 || a[vi].X > 1 || a[vi].X != a[vi].Y {
			t.Fatalf("noise at vertex %d = %v, want one grey value in [0, 1]", vi, a[vi])
		}
	}
	if a[1] == c[1] && a[2] == c[2] {
		t.Errorf("noise ignores -seed and -scale: %v", c)
	}

	vc = bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorMaterialID})
	red := vcolorSRGB(0.90)
	vcolorNear(t, "material-id of the first part", vc[0], [4]float64{red, vcolorSRGB(0.15), vcolorSRGB(0.15), 1})

	// Along x the triangle spans 0..2, so vertex 2 at x 1 sits halfway.
	vc = bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Axis: "x"})
	vcolorNear(t, "height along x", vc[2], [4]float64{0.5, 0.5, 0.5, 1})

	vc = bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Contrast: 2, HasContrast: true})
	vcolorNear(t, "contrast 2 at height 0", vc[0], [4]float64{0, 0, 0, 1})
	vcolorNear(t, "contrast 2 at height 0.5", vc[1], [4]float64{0.5, 0.5, 0.5, 1})

	// Over the white of a mesh without colours, multiply keeps the field and add saturates it.
	vc = bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Blend: scenevetclinic.VColorBlendMultiply, Mix: 0.5, HasMix: true})
	vcolorNear(t, "multiply at mix 0.5", vc[1], [4]float64{0.75, 0.75, 0.75, 1})
	vc = bake(scenevetclinic.VColorOptions{Bake: scenevetclinic.VColorHeight, Blend: scenevetclinic.VColorBlendAdd})
	vcolorNear(t, "add", vc[0], [4]float64{1, 1, 1, 1})

	for _, opts := range []scenevetclinic.VColorOptions{
		{Bake: scenevetclinic.VColorHeight, Axis: "w"},
		{Bake: scenevetclinic.VColorHeight, Blend: "screen"},
		{Bake: scenevetclinic.VColorNoise, Scale: -1},
		{Bake: scenevetclinic.VColorHeight, Contrast: -1, HasContrast: true},
	} {
		if _, err := sceneproject.BakeVertexColors(rampTri(), opts); err == nil {
			t.Errorf("BakeVertexColors(%+v) succeeded, want an error", opts)
		}
	}
}

func vcolorSRGB(s float64) float64 {
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}
