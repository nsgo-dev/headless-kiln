package scenelighting

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// tintIslands are four UV islands, one per quadrant, with 0.2 of padding between them.
var tintIslands = [4][4]float32{
	{0.05, 0.05, 0.40, 0.40},
	{0.60, 0.05, 0.95, 0.40},
	{0.05, 0.60, 0.40, 0.95},
	{0.60, 0.60, 0.95, 0.95},
}

// tintColors are the islands' flat sRGB base colours.
var tintColors = [4]color.NRGBA{
	{R: 180, G: 40, B: 30, A: 255},
	{R: 220, G: 200, B: 60, A: 255},
	{R: 40, G: 90, B: 170, A: 255},
	{R: 90, G: 200, B: 120, A: 255},
}

// tintQuad appends a flat quad at height z whose UVs cover rect.
func tintQuad(m *render3d.Mesh, rect [4]float32, z float32) {
	base := uint32(len(m.Positions))
	for _, c := range [4][2]float32{{rect[0], rect[1]}, {rect[2], rect[1]}, {rect[2], rect[3]}, {rect[0], rect[3]}} {
		m.Positions = append(m.Positions, math3d.Vec3{X: c[0], Y: z, Z: c[1]})
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: c[0], Y: c[1]})
	}
	m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
}

func tintLinear(c color.NRGBA) math3d.Vec4 {
	return math3d.Vec4{X: float32(SRGBToLinear(float64(c.R) / 255)), Y: float32(SRGBToLinear(float64(c.G) / 255)), Z: float32(SRGBToLinear(float64(c.B) / 255)), W: 1}
}

// tintSlotsBuilt is a panel of four parts, each on its own node (body, trim, visor, glow) with its own material slot (Body, Trim, Visor, Glow) and UV island.
func tintSlotsBuilt() *scenemodel.Built {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	for i, name := range []string{"body", "trim", "visor", "glow"} {
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		b.Objects[name] = n
		var m render3d.Mesh
		tintQuad(&m, tintIslands[i], 0)
		mat := scenemodel.Material{Name: []string{"Body", "Trim", "Visor", "Glow"}[i], BaseColor: tintLinear(tintColors[i]), Roughness: 0.5}
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{Mesh: m, MeshID: uint32(i), Material: mat, MaterialID: uint32(i)}}})
	}
	b.Meshes, b.Materials = 4, 4
	return b
}

func tintTexel(img *image.NRGBA, x, y int) [4]uint8 {
	o := img.PixOffset(x, y)
	return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
}

// tintIslandTexel is a texel in the middle of island i of a size-texel atlas.
func tintIslandTexel(i, size int) (int, int) {
	r := tintIslands[i]
	return int(float32(size) * (r[0] + r[2]) / 2), int(float32(size) * (r[1] + r[3]) / 2)
}

func tintBake(t *testing.T, b *scenemodel.Built, opts TintMaskOptions) TintMaskResult {
	t.Helper()
	if opts.Size == 0 {
		opts.Size = 64
	}
	res, err := BakeTintMasks(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestTintMaskHardRegions checks that material slots and named parts give hard masks: 1 inside a channel's UV island, 0 in the others and beyond the margin, with the margin filled from the island.
func TestTintMaskHardRegions(t *testing.T) {
	for _, src := range []TintSource{TintSourceMaterial, TintSourcePart} {
		res := tintBake(t, tintSlotsBuilt(), TintMaskOptions{Source: src, Margin: 2})
		if len(res.Channels) != 4 || len(res.Diagnostics) != 0 {
			t.Fatalf("%s: channels %+v diagnostics %+v", src, res.Channels, res.Diagnostics)
		}
		for i := range 4 {
			x, y := tintIslandTexel(i, 64)
			px := tintTexel(res.Mask, x, y)
			for k := range 4 {
				if want := map[bool]uint8{true: 255}[k == i]; px[k] != want {
					t.Errorf("%s: island %d texel (%d,%d) channel %d = %d, want %d", src, i, x, y, k, px[k], want)
				}
			}
		}
		// The body island ends at texel 25 (u 0.40 * 64 = 25.6); a 2-texel margin fills 26 and 27 and leaves 28 on.
		for x, want := range map[int]uint8{25: 255, 26: 255, 27: 255, 28: 0, 31: 0} {
			if got := tintTexel(res.Mask, x, 12)[0]; got != want {
				t.Errorf("%s: texel (%d,12) red %d, want %d", src, x, got, want)
			}
		}
		if px := tintTexel(res.Mask, 32, 32); px != [4]uint8{} {
			t.Errorf("%s: the padding between islands has mask %v, want 0", src, px)
		}
	}
}

// TestTintMaskDefaultPaletteRoundTrip checks that the default palette is each region's colour and that the tintable base multiplied by it gives back the original base colour.
func TestTintMaskDefaultPaletteRoundTrip(t *testing.T) {
	res := tintBake(t, tintSlotsBuilt(), TintMaskOptions{Source: TintSourceMaterial, Margin: 2})
	if res.MaxError > 1e-5 || res.Clipped != 0 {
		t.Fatalf("flat regions reconstruct with error %v and %v clipped", res.MaxError, res.Clipped)
	}
	recolored := ApplyTintPalette(res.Base, res.Mask, res.Palette())
	for i, c := range tintColors {
		if got := res.Channels[i].Default; got != tintHex([3]float64{SRGBToLinear(float64(c.R) / 255), SRGBToLinear(float64(c.G) / 255), SRGBToLinear(float64(c.B) / 255)}) {
			t.Errorf("channel %d default %s, want the colour of island %d %v", i, got, i, c)
		}
		x, y := tintIslandTexel(i, 64)
		b := tintTexel(res.Base, x, y)
		if b[0] != b[1] || b[1] != b[2] {
			t.Errorf("island %d base %v is not grey", i, b)
		}
		got := tintTexel(recolored, x, y)
		for k, want := range []uint8{c.R, c.G, c.B, c.A} {
			if d := int(got[k]) - int(want); d < -3 || d > 3 {
				t.Errorf("island %d recoloured %v, want %v within 3", i, got, c)
				break
			}
		}
	}
}

// TestTintMaskExplicitChannels checks named channel assignments and that untinted regions keep their original colour in the base.
func TestTintMaskExplicitChannels(t *testing.T) {
	res := tintBake(t, tintSlotsBuilt(), TintMaskOptions{Source: TintSourceMaterial, Channels: [4][]string{{"Body"}, {"Tr*"}}})
	if len(res.Channels) != 2 || res.Channels[1].Regions[0] != "Trim" {
		t.Fatalf("channels %+v", res.Channels)
	}
	x, y := tintIslandTexel(2, 64)
	if m := tintTexel(res.Mask, x, y); m != [4]uint8{} {
		t.Fatalf("untinted Visor island has mask %v", m)
	}
	if b, c := tintTexel(res.Base, x, y), tintColors[2]; b != [4]uint8{c.R, c.G, c.B, c.A} {
		t.Fatalf("untinted Visor base %v, want its own colour %v", b, c)
	}
	if _, err := BakeTintMasks(tintSlotsBuilt(), TintMaskOptions{Source: TintSourceMaterial, Size: 64, Channels: [4][]string{{"Hull"}}}); err == nil {
		t.Fatal("a channel naming no material must fail")
	}
}

// TestTintMaskVertexColorIDs checks that COLOR_0 IDs give the same hard mask as the material slots, and that the IDs do not tint the base.
func TestTintMaskVertexColorIDs(t *testing.T) {
	b := tintSlotsBuilt()
	ids := []string{"#ff0000", "#00ff00", "#0000ff", "#ffffff"}
	for i, d := range b.Drawables {
		c, _ := sceneproctex.ParseHexColorRGB(ids[i])
		id := math3d.Vec4{X: float32(SRGBToLinear(c[0])), Y: float32(SRGBToLinear(c[1])), Z: float32(SRGBToLinear(c[2])), W: 1}
		p := &d.Parts[0]
		p.VertexColors = []math3d.Vec4{id, id, id, id}
	}
	res := tintBake(t, b, TintMaskOptions{Source: TintSourceVColor, Margin: 2, Channels: [4][]string{{ids[0]}, {ids[1]}, {ids[2]}, {ids[3]}}})
	ref := tintBake(t, tintSlotsBuilt(), TintMaskOptions{Source: TintSourceMaterial, Margin: 2})
	if !bytes.Equal(res.Mask.Pix, ref.Mask.Pix) || !bytes.Equal(res.Base.Pix, ref.Base.Pix) {
		t.Fatal("vertex colour IDs bake a different mask or base than the matching material slots")
	}
}

// tintIDMap is a 64x64 ID map: black (no channel) in the top 8 rows, then red left of x 28 and green from x 36, blending linearly between them.
func tintIDMap() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := color.NRGBA{A: 255}
			if y >= 8 {
				t := min(max(float64(x-28)/8, 0), 1)
				c.R, c.G = uint8(255*(1-t)+0.5), uint8(255*t+0.5)
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// TestTintMaskIDMapKeepsSoftEdges checks that an ID map's anti-aliased border stays soft in the mask, with weights summing to one, while its hard border to the background stays hard.
func TestTintMaskIDMapKeepsSoftEdges(t *testing.T) {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("sheet")
	_ = root.AddChild(n)
	var m render3d.Mesh
	tintQuad(&m, [4]float32{0, 0, 1, 1}, 0)
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"sheet": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "sheet", Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}}}}}}}
	res := tintBake(t, b, TintMaskOptions{Source: TintSourceIDMap, IDMap: tintIDMap(), Channels: [4][]string{{"#ff0000"}, {"#00ff00"}}, None: []string{"#000000"}})
	if res.Unmatched != 0 {
		t.Fatalf("%d texels unmatched", res.Unmatched)
	}
	soft := 0
	for x := range 64 {
		px := tintTexel(res.Mask, x, 20)
		if s := int(px[0]) + int(px[1]); s < 254 || s > 255 {
			t.Errorf("texel (%d,20) weights %v sum to %d, want 255", x, px, s)
		}
		if px[0] > 0 && px[0] < 255 {
			soft++
		}
		if x < 28 && px[0] != 255 || x > 36 && px[1] != 255 {
			t.Errorf("texel (%d,20) %v is not hard outside the blend", x, px)
		}
	}
	if soft < 6 {
		t.Fatalf("only %d texels of the 8-texel blend stayed soft", soft)
	}
	for x := range 64 {
		if a, b := tintTexel(res.Mask, x, 7), tintTexel(res.Mask, x, 8); a != [4]uint8{} || a == b {
			t.Fatalf("background border at x %d is not hard: %v above %v", x, a, b)
		}
	}
}

// TestTintMaskDeterministic checks that two bakes give identical bytes.
func TestTintMaskDeterministic(t *testing.T) {
	opts := TintMaskOptions{Source: TintSourceMaterial, Margin: 4, Size: 128}
	a := tintBake(t, tintSlotsBuilt(), opts)
	b := tintBake(t, tintSlotsBuilt(), opts)
	if !bytes.Equal(a.Mask.Pix, b.Mask.Pix) || !bytes.Equal(a.Base.Pix, b.Base.Pix) {
		t.Fatal("tint mask bakes differ between runs")
	}
}
