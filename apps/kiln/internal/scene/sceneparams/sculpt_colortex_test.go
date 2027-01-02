package sceneparams

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetoyshop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

// bakeVertexColorAtlas is the vertex-colour bake kiln used before it sampled the field per texel, kept as the reference the field bake is measured against: every covered texel takes the barycentric interpolation of its triangle's linear vertex colours, and finishAtlas dilates, fills and encodes the image.
func bakeVertexColorAtlas(size int, meshes []render3d.Mesh, colors [][]math3d.Vec4) (*image.NRGBA, int) {
	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)
	lin := make([]float32, size*size*3)
	for y := range size {
		for x := range size {
			o := y*size + x
			bw, t, ok := scenesculpt.AtlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			for c := range 3 {
				v := 0.0
				for k, vi := range t.Idx {
					vc := colors[t.Mesh][vi]
					v += bw[k] * float64([3]float32{vc.X, vc.Y, vc.Z}[c])
				}
				lin[3*o+c] = float32(v)
			}
		}
	}
	return scenesculpt.FinishAtlas(size, lin, owner)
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
		return [3]uint8{scenesculpt.LinearToSRGBByte(c[0]), scenesculpt.LinearToSRGBByte(c[1]), scenesculpt.LinearToSRGBByte(c[2])}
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
	for d := 1; d <= scenesculpt.ColorTextureDilation; d++ {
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

// TestBakeSculptColorsParts checks that BakeSculptColors gives every part of a sculpt split by material one shared, mipmapped, clamped base-colour texture with a white base colour, keeps each part's own roughness, drops their vertex colours, reports field sampling, and rejects a part without UVs.
func TestBakeSculptColorsParts(t *testing.T) {
	sc, f, rep := paintForBake(t, paintedSculpt(), scenemesh.MeshProcessOptions{UnwrapAtlasSize: 128, UnwrapAtlasMax: 2048})
	parts := sc.Built.Drawables[0].Parts
	if len(parts) < 2 {
		t.Fatalf("%d parts, want the sculpt split by material", len(parts))
	}
	rough := make([]float32, len(parts))
	for i, p := range parts {
		rough[i] = p.Material.Roughness
	}
	ct, err := scenetoyshop.BakeSculptColors(sc, f, rep.Transform, rep.UVAtlasSize)
	if err != nil {
		t.Fatal(err)
	}
	if ct.Size != rep.UVAtlasSize || ct.Coverage <= 0 || ct.Coverage >= 1 || ct.Sampling != "field" {
		t.Errorf("report = %+v, want size %d, a coverage in (0, 1) and field sampling", ct, rep.UVAtlasSize)
	}
	tex := parts[0].Material.BaseColorTexture
	if tex == nil || tex.Image == nil || !tex.Mipmaps || tex.Sampler != render3d.SamplerLinearClamp() || tex.Image.Bounds().Dx() != rep.UVAtlasSize {
		t.Fatalf("texture = %+v, want a %d-texel mipmapped image with a linear clamped sampler", tex, rep.UVAtlasSize)
	}
	for i, p := range parts {
		if p.Material.BaseColorTexture != tex || p.VertexColors != nil || p.Material.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) || p.Material.Roughness != rough[i] {
			t.Errorf("part %d: texture %p (want %p), %d vertex colours, material %+v (want roughness %v)", i, p.Material.BaseColorTexture, tex, len(p.VertexColors), p.Material, rough[i])
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, tex.Image); err != nil {
		t.Fatal(err)
	}

	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	bad := sceneclothedit2.WrapSculptAsScene("blob", []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	if _, err := scenetoyshop.BakeSculptColors(bad, f, math3d.Mat4Identity(), 64); err == nil {
		t.Error("baking a part without UVs succeeded")
	}
}

// ringBlobYAML is 48 spheres on a ring in four rows, each a different colour from its neighbours, which a smooth surface unwraps into a few hundred small charts.
func ringBlobYAML() string {
	var b strings.Builder
	b.WriteString("version: 1\nname: blob\nresolution: 48\nsmoothness: 0.08\nprimitives:\n")
	colors := []string{"#ff0000", "#00ff00", "#0000ff", "#ffff00"}
	for i := range 12 {
		a := float64(i) * math.Pi / 6
		for row := range 4 {
			fmt.Fprintf(&b, "  - shape: sphere\n    pos: [%.3f, %.3f, %.3f]\n    radius: 0.14\n    color: '%s'\n", 0.4*math.Cos(a), 0.25*float64(row), 0.4*math.Sin(a), colors[(i+row)%4])
		}
	}
	return b.String()
}

// sampleBilinear samples img, a size x size sRGB texture, bilinearly at uv with texel (x, y) centred on ((x + 0.5) / size, (y + 0.5) / size) and clamped edges, and returns the linear colour.
func sampleBilinear(img *image.NRGBA, uv math3d.Vec2) [3]float64 {
	size := img.Bounds().Dx()
	fx, fy := float64(uv.X)*float64(size)-0.5, float64(uv.Y)*float64(size)-0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	at := func(x, y int) [3]float64 {
		x, y = min(max(x, 0), size-1), min(max(y, 0), size-1)
		o := img.PixOffset(x, y)
		return [3]float64{float64(scenesculpt.SrgbByteToLinear(img.Pix[o])), float64(scenesculpt.SrgbByteToLinear(img.Pix[o+1])), float64(scenesculpt.SrgbByteToLinear(img.Pix[o+2]))}
	}
	var out [3]float64
	c00, c10, c01, c11 := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
	for k := range 3 {
		out[k] = (c00[k]*(1-tx)+c10[k]*tx)*(1-ty) + (c01[k]*(1-tx)+c11[k]*tx)*ty
	}
	return out
}

// TestBakeSculptColorsSmallAtlas bakes a many-chart sculpt normalized to 40 m, whose default 16-texel-per-metre unwrap needs a 1024-texel grid, into textures smaller than that grid. The charts are packed for the texture, so every vertex's bilinear sample of the texture stays within the colours of the triangles around it, where a chart squeezed against its neighbours samples their colours; and a texture its charts cannot fit with room for the dilation is refused with an *AtlasTooSmallError rather than baked with charts bleeding into each other.
func TestBakeSculptColorsSmallAtlas(t *testing.T) {
	parsed, diags := ParseSculpt("blob.sculpt.yaml", []byte(ringBlobYAML()))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	field, err := sceneclothedit2.CompileSculpt(parsed, 0)
	if err != nil {
		t.Fatal(err)
	}
	mesh, _, err := field.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ size, max int }{{64, 64}, {128, 128}, {64, 2048}, {512, 512}} {
		sc := sceneclothedit2.WrapSculptAsScene("blob", []scenemodel.Part{{Mesh: scenecore2.CloneMesh(mesh), Material: field.BaseMaterial()}})
		rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: c.size, UnwrapAtlasMax: c.max, NormalizeSize: 40, Center: true, Ground: true})
		if ae, ok := errors.AsType[*scenemesh.AtlasTooSmallError](err); ok {
			if c.max > c.size || ae.Size != c.max || ae.Charts == 0 || ae.Object != "blob" {
				t.Errorf("size %d up to %d: %v", c.size, c.max, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("size %d: %v", c.size, err)
		}
		if rep.UVAtlasSize < c.size || rep.UVAtlasSize > c.max {
			t.Fatalf("size %d up to %d: packed for %d", c.size, c.max, rep.UVAtlasSize)
		}
		if _, err := sceneclinic.PaintSculpt(sc, field, rep.Transform, true); err != nil {
			t.Fatal(err)
		}
		// lo and hi bound, per UV point, the linear colours within four triangles of it, walking only between corners that share a UV. The unwrap gives every triangle corner its own vertex, and corners share a UV only inside one chart, so these bound the colours a bilinear sample blurred within the point's chart can take.
		type point struct{ lo, hi [3]float64 }
		var pts []point
		var uvs []math3d.Vec2
		var tris [][3]int
		ids := map[math3d.Vec2]int{}
		for _, p := range sc.Built.Drawables[0].Parts {
			for t3 := 0; t3+2 < len(p.Mesh.Indices); t3 += 3 {
				var tri [3]int
				for k, vi := range p.Mesh.Indices[t3 : t3+3] {
					uv, c := p.Mesh.UVs[vi], p.VertexColors[vi]
					id, ok := ids[uv]
					if !ok {
						id = len(pts)
						ids[uv] = id
						pts = append(pts, point{lo: [3]float64{2, 2, 2}, hi: [3]float64{-1, -1, -1}})
						uvs = append(uvs, uv)
					}
					for k, ch := range [3]float32{c.X, c.Y, c.Z} {
						pts[id].lo[k], pts[id].hi[k] = min(pts[id].lo[k], float64(ch)), max(pts[id].hi[k], float64(ch))
					}
					tri[k] = id
				}
				tris = append(tris, tri)
			}
		}
		for range 4 {
			prev := slices.Clone(pts)
			for _, tri := range tris {
				for _, a := range tri {
					for _, b := range tri {
						for k := range 3 {
							pts[a].lo[k], pts[a].hi[k] = min(pts[a].lo[k], prev[b].lo[k]), max(pts[a].hi[k], prev[b].hi[k])
						}
					}
				}
			}
		}
		if _, err := scenetoyshop.BakeSculptColors(sc, field, rep.Transform, rep.UVAtlasSize); err != nil {
			t.Fatal(err)
		}
		img := sc.Built.Drawables[0].Parts[0].Material.BaseColorTexture.Image.(*image.NRGBA)
		off, worst := 0, 0.0
		for i, uv := range uvs {
			v := pts[i]
			s := sampleBilinear(img, uv)
			d := 0.0
			for k := range 3 {
				d = max(d, v.lo[k]-s[k], s[k]-v.hi[k])
			}
			worst = max(worst, d)
			if d > 0.1 {
				off++
			}
		}
		t.Logf("size %d up to %d: packed for %d, %d of %d UV points off, worst %.3f", c.size, c.max, rep.UVAtlasSize, off, len(uvs), worst)
		if off > 0 {
			t.Errorf("size %d up to %d (packed for %d): %d of %d UV points sample a colour more than 0.1 outside the colours around them in their chart, worst %.3f", c.size, c.max, rep.UVAtlasSize, off, len(uvs), worst)
		}
	}
}

// TestDilateRows checks the margins of charts that lie apart, touch or fill a corner against passes that each look at every texel.
func TestDilateRows(t *testing.T) {
	const w, h = 61, 47
	rnd := rand.New(rand.NewPCG(9, 10))
	for _, charts := range []int{0, 1, 7, 40} {
		owner := make([]int32, w*h)
		for o := range owner {
			owner[o] = scenesculpt.AtlasUncovered
		}
		for range charts {
			x0, y0, dx, dy := rnd.IntN(w), rnd.IntN(h), 1+rnd.IntN(6), 1+rnd.IntN(6)
			for y := y0; y < min(y0+dy, h); y++ {
				for x := x0; x < min(x0+dx, w); x++ {
					owner[y*w+x] = 0
				}
			}
		}
		for _, passes := range []int{0, 1, 2, 5, 80} {
			got := make([]float32, 3*w*h)
			for i := range got {
				got[i] = rnd.Float32()
			}
			want, cov := slices.Clone(got), make([]bool, w*h)
			for o := range cov {
				cov[o] = owner[o] != scenesculpt.AtlasUncovered
			}
			for range passes {
				was, old := slices.Clone(cov), slices.Clone(want)
				for o := range cov {
					var sum [3]float64
					n := 0
					for d := range 9 {
						x, y := o%w+d%3-1, o/w+d/3-1
						if x < 0 || x >= w || y < 0 || y >= h || !was[y*w+x] {
							continue
						}
						n++
						for k := range sum {
							sum[k] += float64(old[3*(y*w+x)+k])
						}
					}
					if was[o] || n == 0 {
						continue
					}
					cov[o] = true
					for k := range sum {
						want[3*o+k] = float32(sum[k] / float64(n))
					}
				}
			}
			if c := scenesculpt.DilateRows(w, h, got, owner, passes); !slices.Equal(c, cov) || !slices.Equal(got, want) {
				t.Errorf("%d charts grown %d texels differ from passes over every texel", charts, passes)
			}
		}
	}
}
