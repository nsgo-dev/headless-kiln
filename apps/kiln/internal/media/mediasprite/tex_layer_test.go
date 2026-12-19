package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func texlF(v float64) *float64 { return &v }

func texlPix(img *image.NRGBA, x, y int) color.NRGBA { return img.NRGBAAt(x, y) }

func texlNear(t *testing.T, what string, got, want uint8) {
	t.Helper()
	d := int(got) - int(want)
	if d < -1 || d > 1 {
		t.Fatalf("%s = %d, want %d", what, got, want)
	}
}

// texlPlateau writes a height map with a raised square in the middle of a size x size tile.
func texlPlateau(t *testing.T, dir string, size int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			v := uint8(40)
			if x >= size/4 && x < 3*size/4 && y >= size/4 && y < 3*size/4 {
				v = 220
			}
			img.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	p := filepath.Join(dir, "plateau.png")
	if err := mediaexr.WritePNG(p, img); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTexLayerConstantBase(t *testing.T) {
	spec := &TexLayerSpec{Version: 1, Size: 16, Base: TexLayerMaterial{Color: "#336699", Roughness: texlF(0.25), Metallic: texlF(1), Alpha: texlF(0.5)}}
	res, err := TexLayerBake(spec, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := texlPix(res.Albedo, 3, 7)
	if c != (color.NRGBA{0x33, 0x66, 0x99, 128}) {
		t.Fatalf("albedo %v, want #336699 at alpha 128", c)
	}
	o := texlPix(res.ORM, 5, 5)
	if o.R != 255 || o.G != 64 || o.B != 255 {
		t.Fatalf("orm %v, want ao 255, roughness 64, metallic 255", o)
	}
	if n := texlPix(res.Normal, 0, 0); n.R != 128 || n.G != 128 || n.B != 255 {
		t.Fatalf("flat normal %v", n)
	}
	if res.Emissive != nil || res.Report.Emissive {
		t.Fatal("a surface with no emission wrote an emissive map")
	}
}

func TestTexLayerMixModesAndOpacity(t *testing.T) {
	spec := &TexLayerSpec{Version: 1, Size: 16,
		Base: TexLayerMaterial{Color: "#808080", Roughness: texlF(0.2)},
		Layers: []TexLayerLayer{
			{Name: "half", Material: TexLayerMaterial{Color: "#ffffff", Roughness: texlF(1)}, Opacity: texlF(0.5)},
		},
	}
	res, err := TexLayerBake(spec, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Linear mix of sRGB 128 (0.2159 linear) and white at 0.5 is 0.608 linear, sRGB 204.
	texlNear(t, "half-mixed albedo", texlPix(res.Albedo, 0, 0).R, 204)
	texlNear(t, "half-mixed roughness", texlPix(res.ORM, 0, 0).G, 153)
	if got := res.Report.Layers[0].Coverage; got != 0.5 {
		t.Fatalf("coverage %v, want 0.5", got)
	}
	spec.Layers[0] = TexLayerLayer{Material: TexLayerMaterial{Color: "#808080"}, Blend: "multiply"}
	res, err = TexLayerBake(spec, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Multiply in linear: 0.2159^2 = 0.0466 linear, sRGB 61.
	texlNear(t, "multiplied albedo", texlPix(res.Albedo, 0, 0).R, 61)
}

// An edge-wear layer masked by convex curvature lands on the rim of a bumped plateau and nowhere on its flat top or the flat ground; a dirt layer masked by cavity lands at the plateau's foot.
func TestTexLayerCurvatureAndCavityMasks(t *testing.T) {
	dir := t.TempDir()
	const size = 32
	texlPlateau(t, dir, size)
	spec := &TexLayerSpec{Version: 1, Size: size,
		Base: TexLayerMaterial{Color: "#802020", HeightMap: "plateau.png", Bump: &TexBump{Distance: texlF(1)}},
		Layers: []TexLayerLayer{
			{Name: "edge wear", Material: TexLayerMaterial{Color: "#c0c0c0", Metallic: texlF(1)}, Normal: "rnm", Mask: TexLayerMask{From: "curvature", Ramp: []float64{0.02, 0.1}}},
			{Name: "dirt", Material: TexLayerMaterial{Color: "#302010", Roughness: texlF(1)}, Mask: TexLayerMask{From: "cavity", Ramp: []float64{0.02, 0.1}}},
		},
	}
	res, err := TexLayerBake(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if c := texlPix(res.ORM, size/2, size/2); c.B != 0 {
		t.Fatalf("plateau centre metallic %d, want 0", c.B)
	}
	if c := texlPix(res.ORM, 2, 2); c.B != 0 {
		t.Fatalf("ground metallic %d, want 0", c.B)
	}
	if c := texlPix(res.ORM, size/2, size/4); c.B < 200 {
		t.Fatalf("plateau rim metallic %d, want worn metal", c.B)
	}
	if c := texlPix(res.ORM, size/2, size/4-2); c.G < 200 {
		t.Fatalf("plateau foot roughness %d, want dirt", c.G)
	}
	for i, l := range res.Report.Layers {
		if l.Coverage <= 0 || l.Coverage >= 0.5 {
			t.Fatalf("layer %d coverage %v, want a thin band", i, l.Coverage)
		}
	}
	if res.Report.Layers[0].From != "curvature" || res.Report.Layers[1].From != "cavity" {
		t.Fatalf("report sources %+v", res.Report.Layers)
	}
	if n := texlPix(res.Normal, size/2, size/4); n.G <= 140 {
		t.Fatalf("bumped rim normal %v should tilt toward +Y where the height rises toward lower rows", n)
	}
}

// A height-aware mix keeps the layer only where it stands above the stack's height.
func TestTexLayerHeightBlend(t *testing.T) {
	dir := t.TempDir()
	const size = 32
	texlPlateau(t, dir, size)
	spec := &TexLayerSpec{Version: 1, Size: size,
		Base: TexLayerMaterial{Color: "#000000", HeightMap: "plateau.png"},
		Layers: []TexLayerLayer{
			{Name: "sand", Material: TexLayerMaterial{Color: "#ffffff", Height: texlF(0.5)}, Mask: TexLayerMask{Value: texlF(0.5)}, HeightBlend: 0.05},
		},
	}
	res, err := TexLayerBake(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if c := texlPix(res.Albedo, 2, 2); c.R != 255 {
		t.Fatalf("sand over the low ground %v, want white", c)
	}
	if c := texlPix(res.Albedo, size/2, size/2); c.R != 0 {
		t.Fatalf("plateau top %v, want the base showing through", c)
	}
}

func TestTexLayerNormalStrengthAndEmission(t *testing.T) {
	dir := t.TempDir()
	nimg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(nimg.Pix); i += 4 {
		copy(nimg.Pix[i:], []uint8{200, 60, 200, 255})
	}
	if err := mediaexr.WritePNG(filepath.Join(dir, "n.png"), nimg); err != nil {
		t.Fatal(err)
	}
	spec := &TexLayerSpec{Version: 1, Base: TexLayerMaterial{NormalMap: "n.png", NormalStrength: texlF(0), Emissive: "#ff8000", EmissiveStrength: texlF(4)}}
	res, err := TexLayerBake(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Report.Size != 16 {
		t.Fatalf("size %d, want the normal map's 16", res.Report.Size)
	}
	if n := texlPix(res.Normal, 1, 1); n.R != 128 || n.G != 128 || n.B != 255 {
		t.Fatalf("strength 0 normal %v, want flat", n)
	}
	spec.Base.NormalStrength, spec.Base.DirectX = nil, true
	res, err = TexLayerBake(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := texlPix(res.Normal, 1, 1); n.G <= 128 {
		t.Fatalf("DirectX normal %v, want green flipped up", n)
	}
	if res.EmissiveScale != 4 || res.Emissive == nil {
		t.Fatalf("emissive scale %v, want 4", res.EmissiveScale)
	}
	if e := texlPix(res.Emissive, 0, 0); e.R != 255 || e.B != 0 {
		t.Fatalf("emissive %v, want #ff8000", e)
	}
}

func TestTexLayerRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		spec TexLayerSpec
		want string
	}{
		{"version", TexLayerSpec{Version: 2}, "version"},
		{"cutoff", TexLayerSpec{Version: 1, AlphaCutoff: texlF(0.5)}, "alphaCutoff needs alphaMode: cutout"},
		{"alpha mode", TexLayerSpec{Version: 1, AlphaMode: "clip"}, "alphaMode"},
		{"from", TexLayerSpec{Version: 1, Size: 16, Layers: []TexLayerLayer{{Mask: TexLayerMask{From: "pointy"}}}}, "layers[0].mask.from"},
		{"ramp", TexLayerSpec{Version: 1, Size: 16, Layers: []TexLayerLayer{{Mask: TexLayerMask{Ramp: []float64{0.8, 0.2}}}}}, "ramp"},
		{"blend", TexLayerSpec{Version: 1, Size: 16, Layers: []TexLayerLayer{{Blend: "normal-rnm"}}}, "blend"},
		{"both colors", TexLayerSpec{Version: 1, Size: 16, Base: TexLayerMaterial{Color: "#ffffff", ColorMap: "a.png"}}, "not both"},
		{"size", TexLayerSpec{Version: 1, Size: 8}, "size"},
	} {
		_, err := TexLayerBake(&tc.spec, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err %v, want %q", tc.name, err, tc.want)
		}
	}
}

// texlGoldenSpec is a painted plate: worn to metal on its bumped rim with noise breakup, dirt in the AO-dark foot, and a glowing decal from a noise mask through a constant ramp.
func texlGoldenSpec(t *testing.T, dir string) *TexLayerSpec {
	texlPlateau(t, dir, 32)
	return &TexLayerSpec{Version: 1, Size: 32,
		Base: TexLayerMaterial{Color: "#7a1f1a", Roughness: texlF(0.45), HeightMap: "plateau.png", Bump: &TexBump{Strength: texlF(0.8), Distance: texlF(1)}},
		Layers: []TexLayerLayer{
			{Name: "edge wear", Material: TexLayerMaterial{Color: "#b8b8b8", Metallic: texlF(1), Roughness: texlF(0.3)},
				Mask: TexLayerMask{From: "curvature", Breakup: &TexMaskBreakup{Scale: 4, Seed: 3, Amount: 0.6}, Ramp: []float64{0.05, 0.25}, Interp: "smooth"}},
			{Name: "dirt", Material: TexLayerMaterial{Color: "#3a2a1a", Roughness: texlF(0.95)}, Blend: "multiply",
				Mask: TexLayerMask{From: "ao", Radius: 6, Invert: true, Ramp: []float64{0.1, 0.4}}},
			{Name: "glow", Material: TexLayerMaterial{Color: "#20ffd0", Emissive: "#20ffd0", EmissiveStrength: texlF(2)}, Normal: "rnm",
				Mask: TexLayerMask{From: "noise", Type: "voronoi-f1", Scale: 2, Seed: 9, Ramp: []float64{0.85, 0.85}, Interp: "constant"}},
		},
	}
}

func TestTexLayerDeterministicGolden(t *testing.T) {
	dir := t.TempDir()
	spec := texlGoldenSpec(t, dir)
	a, err := TexLayerBake(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := TexLayerBake(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][2]*image.NRGBA{{a.Albedo, b.Albedo}, {a.Normal, b.Normal}, {a.ORM, b.ORM}, {a.Height, b.Height}, {a.Emissive, b.Emissive}} {
		if !bytes.Equal(p[0].Pix, p[1].Pix) {
			t.Fatal("two bakes of one spec differ")
		}
	}
	// One 64x32 golden: albedo on the left, ORM on the right.
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		copy(sheet.Pix[y*sheet.Stride:], a.Albedo.Pix[y*a.Albedo.Stride:(y+1)*a.Albedo.Stride])
		copy(sheet.Pix[y*sheet.Stride+32*4:], a.ORM.Pix[y*a.ORM.Stride:(y+1)*a.ORM.Stride])
	}
	for i := 3; i < len(sheet.Pix); i += 4 {
		sheet.Pix[i] = 255
	}
	path := filepath.Join("testdata", "golden", "texlayer.png")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(path, sheet); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, sheet, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
