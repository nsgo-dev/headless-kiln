package authorcrowd

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

var (
	crowdTestSkin     = [3]float64{0.88, 0.67, 0.52}
	crowdTestShirt    = [3]float64{0.72, 0.13, 0.13}
	crowdTestShade    = [3]float64{0.50, 0.09, 0.09} // the shirt in shadow
	crowdTestTrousers = [3]float64{0.16, 0.25, 0.55}
)

// crowdColoredGLB is two meshes of 40 vertices each, "body" and "copy", with a white material of their own and one COLOR_0 accessor of skin, shirt, shaded shirt and trousers between them, in the given component type.
func crowdColoredGLB(t *testing.T, compType int) []byte {
	t.Helper()
	return crowdPaintedGLB(t, compType, 1, func(i int) [3]float64 {
		if i >= 20 && i < 26 {
			return crowdTestShade
		}
		return [][3]float64{crowdTestSkin, crowdTestShirt, crowdTestShirt, crowdTestTrousers}[i/10]
	})
}

// crowdPaintedGLB is crowdColoredGLB with the sRGB colour color gives vertex i, and red for the red of both base colour factors.
func crowdPaintedGLB(t *testing.T, compType int, red float64, color func(i int) [3]float64) []byte {
	t.Helper()
	const n = 40
	var bin []byte
	for i := range n {
		for _, v := range []float32{float32(i % 5), float32(i / 5), 0} {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
	}
	colors := len(bin)
	for i := range n {
		c := color(i)
		for k := range 4 {
			v := 1.0
			if k < 3 {
				v = SrgbToLinear(c[k])
			}
			switch compType {
			case 5121:
				bin = append(bin, uint8(math.Round(v*255)))
			case 5123:
				bin = binary.LittleEndian.AppendUint16(bin, uint16(math.Round(v*65535)))
			default:
				bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(float32(v)))
			}
		}
	}
	material := func(name string) map[string]any {
		return map[string]any{"name": name, "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{red, 1, 1, 1}, "roughnessFactor": 0.7, "metallicFactor": 0}}
	}
	mesh := func(name string, mat int) map[string]any {
		return map[string]any{"name": name, "primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "COLOR_0": 1}, "material": mat}}}
	}
	doc, err := json.Marshal(map[string]any{
		"asset":     map[string]any{"version": "2.0"},
		"scene":     0,
		"scenes":    []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes":     []any{map[string]any{"name": "body", "mesh": 0}, map[string]any{"name": "copy", "mesh": 1}},
		"meshes":    []any{mesh("body", 0), mesh("copy", 1)},
		"materials": []any{material("body"), material("copy")},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": n, "type": "VEC3", "min": []float64{0, 0, 0}, "max": []float64{4, 7, 0}},
			map[string]any{"bufferView": 1, "componentType": compType, "normalized": compType != 5126, "count": n, "type": "VEC4"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": colors},
			map[string]any{"buffer": 0, "byteOffset": colors, "byteLength": len(bin) - colors},
		},
		"buffers": []any{map[string]any{"byteLength": len(bin)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return authormeshislands.PackGLBBytes(doc, bin)
}

// crowdTestColors are the sRGB vertex colours of mesh mi and the factor its material multiplies them by.
func crowdTestColors(t *testing.T, glb []byte, mi int) ([]math3d.Vec3, math3d.Vec4) {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("the variant does not load: %v", err)
	}
	p := doc.Meshes[mi].Primitives[0]
	out := make([]math3d.Vec3, len(p.Colors0))
	for i, c := range p.Colors0 {
		out[i] = math3d.Vec3{X: float32(LinearToSRGB(float64(c.X))), Y: float32(LinearToSRGB(float64(c.Y))), Z: float32(LinearToSRGB(float64(c.Z)))}
	}
	return out, doc.Materials[p.Material].BaseColorFactor
}

func hsvOf(c math3d.Vec3) (h, s, v float64) {
	return srgbToHSV(float64(c.X), float64(c.Y), float64(c.Z))
}

// TestCrowdVariesVertexColors: a character with its skin and clothes in COLOR_0 gets a colour of its own for each of them in each variant, shading kept, and its white factor stays white.
func TestCrowdVariesVertexColors(t *testing.T) {
	for _, comp := range []int{5121, 5123, 5126} {
		src := crowdColoredGLB(t, comp)
		before := slices.Clone(src)
		man, arts, err := GenerateCrowdVariants(src, "man.glb", CrowdOptions{Count: 3, Seed: 5, HueJitterDeg: 90, SatJitter: 0.1, ValJitter: 0.1})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(src, before) {
			t.Fatal("the source's own bytes changed")
		}
		var shirts []float64
		for i, a := range arts {
			cols, factor := crowdTestColors(t, a.GLB, 0)
			if factor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
				t.Errorf("component %d variant %d: factor %v, want it left white", comp, i, factor)
			}
			rec := man.Variants[i].Materials[0]
			if len(rec.VertexColors) != 3 || !strings.HasPrefix(rec.VertexColors[0].From, "#b8") || rec.VertexColors[0].Share != 0.5 {
				t.Fatalf("component %d variant %d: vertex colours %+v, want the shirt (half the vertices), the skin and the trousers", comp, i, rec.VertexColors)
			}
			h, _, v := hsvOf(cols[10])
			shadeH, _, shadeV := hsvOf(cols[20])
			if math.Abs(math.Mod(h-shadeH+540, 360)-180) > 3 || shadeV >= v {
				t.Errorf("component %d variant %d: shirt hue %.0f value %.2f, its shaded part %.0f %.2f; want one hue, darker", comp, i, h, v, shadeH, shadeV)
			}
			shirts = append(shirts, h)
			// The two materials share the source's COLOR_0 and are varied each by itself.
			if other, _ := crowdTestColors(t, a.GLB, 1); slices.Equal(cols, other) {
				t.Errorf("component %d variant %d: both materials have the same colours", comp, i)
			}
		}
		if math.Abs(shirts[0]-shirts[1]) < 2 && math.Abs(shirts[1]-shirts[2]) < 2 {
			t.Errorf("component %d: the shirts' hues %v do not vary", comp, shirts)
		}
	}
}

// TestCrowdPaletteOnVertexColors: a palette gives each colour a swatch, no part turns black, and a colour named by -lock-materials keeps its own.
func TestCrowdPaletteOnVertexColors(t *testing.T) {
	man, arts, err := GenerateCrowdVariants(crowdColoredGLB(t, 5126), "man.glb", CrowdOptions{Count: 2, Seed: 1, Palette: CrowdPaletteMedieval, LockMaterials: []string{"#e0ab85"}})
	if err != nil {
		t.Fatal(err)
	}
	if u := man.UnmatchedColorLocks(); len(u) != 0 {
		t.Errorf("unmatched locks %v", u)
	}
	for i, a := range arts {
		cols, factor := crowdTestColors(t, a.GLB, 0)
		if factor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
			t.Errorf("variant %d: factor %v; it would tint skin and clothes alike", i, factor)
		}
		if d := cols[0].Sub(math3d.Vec3{X: float32(crowdTestSkin[0]), Y: float32(crowdTestSkin[1]), Z: float32(crowdTestSkin[2])}).Len(); d > 1e-3 {
			t.Errorf("variant %d: the locked skin moved by %v to %v", i, d, cols[0])
		}
		swatches := map[string]bool{}
		for _, c := range man.Variants[i].Materials[0].VertexColors {
			if c.Locked != (c.PaletteSwatch == "") {
				t.Errorf("variant %d: %+v", i, c)
			}
			swatches[c.PaletteSwatch] = true
		}
		if len(swatches) != 3 {
			t.Errorf("variant %d: swatches %v, want one each for the shirt and the trousers", i, swatches)
		}
		if _, _, v := hsvOf(cols[35]); v < 0.2 {
			t.Errorf("variant %d: the trousers are nearly black: %v", i, cols[35])
		}
	}
	man, _, err = GenerateCrowdVariants(crowdColoredGLB(t, 5126), "man.glb", CrowdOptions{Count: 1, Seed: 1, LockMaterials: []string{"#00ff00"}})
	if err != nil {
		t.Fatal(err)
	}
	if u := man.UnmatchedColorLocks(); !slices.Equal(u, []string{"#00ff00"}) {
		t.Errorf("unmatched locks %v, want #00ff00", u)
	}
}

// TestCrowdKeepsBakedOcclusion: grey vertex colours, such as baked ambient occlusion, only shade the material's colour, so the factor is varied and the shading stays as it is.
func TestCrowdKeepsBakedOcclusion(t *testing.T) {
	src := crowdPaintedGLB(t, 5126, 0.2, func(i int) [3]float64 {
		v := []float64{1, 0.8, 0.5, 0.2}[i/10]
		return [3]float64{v, v, v}
	})
	want, before := crowdTestColors(t, src, 0)
	for _, palette := range []CrowdPalette{"", CrowdPaletteMedieval} {
		man, arts, err := GenerateCrowdVariants(src, "man.glb", CrowdOptions{Count: 1, Seed: 3, HueJitterDeg: 90, SatJitter: 0.1, ValJitter: 0.1, Palette: palette})
		if err != nil {
			t.Fatal(err)
		}
		if got, factor := crowdTestColors(t, arts[0].GLB, 0); !slices.Equal(got, want) || factor == before {
			t.Errorf("palette %q: factor %v, was %v; vertex colours kept: %v", palette, factor, before, slices.Equal(got, want))
		}
		if rec := man.Variants[0].Materials[0]; len(rec.VertexColors) != 0 {
			t.Errorf("palette %q: occlusion is told as colours: %+v", palette, rec.VertexColors)
		}
	}
}
