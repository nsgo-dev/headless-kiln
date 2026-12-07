package scene

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// colorQuad is a two-triangle quad over UV [0.25, 0.5] x [0.25, 0.5] whose linear colours vary affinely with its UVs (red with u, green with v, blue fixed), so both triangles interpolate the same function and every texel centre has one exact expected colour.
func colorQuad() (render3d.Mesh, []math3d.Vec4, func(u, v float64) [3]float64) {
	lin := func(u, v float64) [3]float64 { return [3]float64{(u - 0.25) / 0.25, (v - 0.25) / 0.25, 0.5} }
	uvs := []math3d.Vec2{{X: 0.25, Y: 0.25}, {X: 0.5, Y: 0.25}, {X: 0.5, Y: 0.5}, {X: 0.25, Y: 0.5}}
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		UVs:       uvs,
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	vc := make([]math3d.Vec4, len(uvs))
	for i, uv := range uvs {
		c := lin(float64(uv.X), float64(uv.Y))
		vc[i] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
	}
	return m, vc, lin
}

// TestBakeVertexColorAtlasQuad checks the rasteriser on a two-triangle quad: every texel whose centre the quad covers holds the interpolated colour in sRGB within 1/255, the gutter four texels around the chart is filled with the colours at the chart's edge, the texels beyond it hold the mean colour of the covered texels, and coverage counts the covered texels.
func TestBakeVertexColorAtlasQuad(t *testing.T) {
	const size = 32
	m, vc, lin := colorQuad()
	img, covered := bakeVertexColorAtlas(size, []render3d.Mesh{m}, [][]math3d.Vec4{vc})
	if covered != 8*8 {
		t.Fatalf("covered %d texels, want 64 (texels 8 to 15 on both axes)", covered)
	}
	near := func(got, want [3]uint8, tol int) bool {
		for c := range 3 {
			if d := int(got[c]) - int(want[c]); d > tol || d < -tol {
				return false
			}
		}
		return true
	}
	at := func(x, y int) [3]uint8 {
		o := img.PixOffset(x, y)
		if img.Pix[o+3] != 255 {
			t.Fatalf("texel %d,%d has alpha %d, want opaque", x, y, img.Pix[o+3])
		}
		return [3]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2]}
	}
	srgb := func(c [3]float64) [3]uint8 {
		return [3]uint8{linearToSRGBByte(c[0]), linearToSRGBByte(c[1]), linearToSRGBByte(c[2])}
	}
	var mean [3]float64
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			c := lin((float64(x)+0.5)/size, (float64(y)+0.5)/size)
			for k := range 3 {
				mean[k] += c[k] / 64
			}
			if got, want := at(x, y), srgb(c); !near(got, want, 1) {
				t.Errorf("texel %d,%d = %v, want %v", x, y, got, want)
			}
		}
	}
	// Each gutter texel straight out from an edge takes the colour of the edge texel it continues: the colours vary affinely, so the averages of covered neighbours dilation takes stay on the edge's value.
	for d := 1; d <= colorTextureDilation; d++ {
		for _, c := range []struct{ gx, gy, ex, ey int }{
			{8 - d, 11, 8, 11}, {15 + d, 12, 15, 12}, {10, 8 - d, 10, 8}, {13, 15 + d, 13, 15},
		} {
			if got, want := at(c.gx, c.gy), at(c.ex, c.ey); !near(got, want, 2) {
				t.Errorf("gutter texel %d,%d = %v, want the edge texel %d,%d's %v", c.gx, c.gy, got, c.ex, c.ey, want)
			}
		}
	}
	for _, p := range [][2]int{{0, 0}, {31, 31}, {2, 12}, {12, 22}, {25, 3}} {
		if got, want := at(p[0], p[1]), srgb(mean); !near(got, want, 1) {
			t.Errorf("untouched texel %v = %v, want the mean colour %v", p, got, want)
		}
	}

	again, _ := bakeVertexColorAtlas(size, []render3d.Mesh{m}, [][]math3d.Vec4{vc})
	if !bytes.Equal(img.Pix, again.Pix) {
		t.Error("two bakes of the same quad differ")
	}
}

// TestBakeSculptColorsParts checks that BakeSculptColors gives every part one shared, mipmapped, clamped base-colour texture with a white base colour and drops their vertex colours, and rejects a part without UVs.
func TestBakeSculptColorsParts(t *testing.T) {
	m, vc, _ := colorQuad()
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	sc := WrapSculptAsScene("blob", []scenemodel.Part{{Mesh: m, VertexColors: vc, Material: mat}, {Mesh: cloneMesh(m), VertexColors: vc, Material: mat}})
	rep, err := BakeSculptColors(sc, 64)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Size != 64 || rep.Coverage <= 0 || rep.Coverage >= 1 {
		t.Errorf("report = %+v, want size 64 and a coverage in (0, 1)", rep)
	}
	parts := sc.Built.Drawables[0].Parts
	tex := parts[0].Material.BaseColorTexture
	if tex == nil || tex.Image == nil || !tex.Mipmaps || tex.Sampler != render3d.SamplerLinearClamp() || tex.Image.Bounds().Dx() != 64 {
		t.Fatalf("texture = %+v, want a 64x64 mipmapped image with a linear clamped sampler", tex)
	}
	for i, p := range parts {
		if p.Material.BaseColorTexture != tex || p.VertexColors != nil || p.Material.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) || p.Material.Roughness != 0.5 {
			t.Errorf("part %d: texture %p (want %p), %d vertex colours, material %+v", i, p.Material.BaseColorTexture, tex, len(p.VertexColors), p.Material)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, tex.Image); err != nil {
		t.Fatal(err)
	}

	bad := WrapSculptAsScene("blob", []scenemodel.Part{{Mesh: render3d.Mesh{Positions: m.Positions, Indices: m.Indices}, VertexColors: vc, Material: mat}})
	if _, err := BakeSculptColors(bad, 64); err == nil {
		t.Error("baking a part without UVs succeeded")
	}
}
