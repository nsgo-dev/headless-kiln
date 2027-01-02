package scenetemple

import (
	"context"
	"image"
	"image/draw"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const surfaceSrc = `version: 1
resolution: 40
smoothness: 0.02
mirror: x
seed: 3
materials:
  - {name: rock, surface: mossy-stone}
  - {name: horn, surface: horn}
  - {name: eye, color: '#ffffff', roughness: 0.1}
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.5, 0.35, 0.4], material: rock}
  - {shape: tube, points: [{pos: [0.3, 0.2, 0], radius: 0.07}, {pos: [0.5, 0.5, 0], radius: 0.07}, {pos: [0.45, 0.8, 0.1], radius: 0.07}], material: horn}
  - {shape: sphere, pos: [0.15, 0.1, 0.37], radius: 0.06, material: eye, k: 0, colorBlend: 0}
  - {shape: sphere, op: paint, pos: [0, -0.35, 0], radius: 0.2, color: '#ff0000', colorBlend: 0}
`

// shadeAt draws the surface of f where the ray from p along dir leaves the solid.
func shadeAt(t *testing.T, f *sceneclothedit2.SculptField, sh *sceneclothedit2.SurfaceShader, p, dir [3]float64) (sceneclothedit2.ShadedTexel, bool) {
	t.Helper()
	lo, hi := 0.0, 2.0
	for range 60 {
		m := (lo + hi) / 2
		if f.SDF(p[0]+m*dir[0], p[1]+m*dir[1], p[2]+m*dir[2]) < 0 {
			lo = m
		} else {
			hi = m
		}
	}
	q := [3]float64{p[0] + lo*dir[0], p[1] + lo*dir[1], p[2] + lo*dir[2]}
	var n [3]float64
	const e = 1e-5
	for a := range 3 {
		b, c := q, q
		b[a] += e
		c[a] -= e
		n[a] = f.SDF(b[0], b[1], b[2]) - f.SDF(c[0], c[1], c[2])
	}
	n = scenesculpt.Scale3(n, 1/scenesculpt.Norm3(n))
	w := make([]float64, len(f.Prims))
	ground := make([]float64, len(f.Prims))
	f.Blend(q[0], q[1], q[2], 0, w, nil, false)
	f.BlendOf(nil, q[0], q[1], q[2], 0, ground, nil, scenesculpt.BlendGround)
	if ground[3] != 0 {
		t.Fatal("the paint is part of its own ground")
	}
	return sh.Shade(w, ground, q, n, 1, 0, nil)
}

// TestSurfaceShader checks that a horn's rings mirror with it, that a paint naming only a colour tints the rock under it without covering its cracks, and that a material without a surface keeps the plain bake.
func TestSurfaceShader(t *testing.T) {
	f := compilePBRSculpt(t, surfaceSrc)
	// One triangle of 1 m² over half of a 512-texel map gives texels of about 3 mm.
	mesh := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, UVs: []math3d.Vec2{{}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	sh := f.NewSurfaceShader([]render3d.Mesh{mesh}, math3d.Mat4Identity(), 512)
	if sh == nil {
		t.Fatal("no shader for a sculpt with surfaces")
	}
	for _, dir := range [][3]float64{{0, 0, 1}, {0, 0, -1}, {0.8, 0, 0.6}} {
		r, ok := shadeAt(t, f, sh, [3]float64{0.5, 0.5, 0}, dir)
		l, _ := shadeAt(t, f, sh, [3]float64{-0.5, 0.5, 0}, [3]float64{-dir[0], dir[1], dir[2]})
		if !ok {
			t.Fatal("the horn has no surface")
		}
		if d := math.Abs(r.Color[0]-l.Color[0]) + math.Abs(r.Rough-l.Rough) + math.Abs(r.Normal[0]+l.Normal[0]) + math.Abs(r.Normal[1]-l.Normal[1]); d > 1e-3 {
			t.Errorf("toward %v the horn is %+v and its reflection %+v", dir, r, l)
		}
	}
	// Under the paint the red channel leads everywhere, and still varies as the rock does.
	var reds []float64
	for i := range 40 {
		a := (float64(i)/40 - 0.5) * 0.5
		s, ok := shadeAt(t, f, sh, [3]float64{}, [3]float64{math.Sin(a), -math.Cos(a), 0})
		if !ok || s.Color[0] < 3*s.Color[1] {
			t.Fatalf("painted rock is %+v", s)
		}
		reds = append(reds, s.Color[0])
	}
	if lo, hi := slices.Min(reds), slices.Max(reds); hi < 1.3*lo {
		t.Errorf("under the paint the rock's brightness runs from %.3f to %.3f only", lo, hi)
	}
	if _, ok := shadeAt(t, f, sh, [3]float64{0.15, 0.1, 0.37}, [3]float64{0, 0, 1}); ok {
		t.Error("the eye, a material without a surface, was drawn by the shader")
	}
	if compilePBRSculpt(t, "version: 1\nprimitives:\n  - {shape: sphere, radius: 1}\n").NewSurfaceShader(nil, math3d.Mat4Identity(), 512) != nil {
		t.Error("a sculpt without surfaces has a shader")
	}
}

// TestSurfaceShaderPieces checks that the plates of a cover each draw the rock their own way, darker in the joint between two and paler on a rim: at one place the pattern of a plate tells nothing of that of the next, while two primitives without a cover share it.
func TestSurfaceShaderPieces(t *testing.T) {
	const src = "version: 1\nresolution: 40\nmaterials: [{name: rock, surface: stone, variation: 0}]\nprimitives:\n- {name: ball, shape: sphere, radius: .5, material: rock}\n- {shape: box, pos: [0, 2, 0], size: [1, 1, 1], material: rock}\n- {shape: panel, thickness: .06, material: rock, cover: {on: ball, size: .3}}\n"
	f := compilePBRSculpt(t, src)
	mesh := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, UVs: []math3d.Vec2{{}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	sh := f.NewSurfaceShader([]render3d.Mesh{mesh}, math3d.Mat4Identity(), 512)
	w := make([]float64, len(f.Prims))
	shade := func(i int, p, n [3]float64) sceneclothedit2.ShadedTexel {
		clear(w)
		w[i] = 1
		s, ok := sh.Shade(w, w, p, n, 1, 0, nil)
		if !ok {
			t.Fatalf("%s has no surface", f.Paths[i])
		}
		return s
	}
	// The same points, far from every joint, drawn as if they lay on one primitive and on the other.
	alike := func(i, j int) float64 {
		var a, b []float64
		for k := range 900 {
			p := [3]float64{3 + .03*float64(k%30), .03 * float64(k/30), 4}
			a = append(a, shade(i, p, [3]float64{0, 0, 1}).Color[1])
			b = append(b, shade(j, p, [3]float64{0, 0, 1}).Color[1])
		}
		mean := func(v []float64) float64 {
			s := 0.0
			for _, x := range v {
				s += x
			}
			return s / float64(len(v))
		}
		ma, mb := mean(a), mean(b)
		var ab, aa, bb float64
		for k := range a {
			ab += (a[k] - ma) * (b[k] - mb)
			aa += (a[k] - ma) * (a[k] - ma)
			bb += (b[k] - mb) * (b[k] - mb)
		}
		return ab / math.Sqrt(aa*bb)
	}
	if c := alike(0, 1); c < .999 {
		t.Errorf("the ball and the box, no pieces, agree by %.3f, want one pattern", c)
	}
	for i := 2; i+1 < len(f.Prims); i++ {
		if c := alike(i, i+1); math.Abs(c) > .35 {
			t.Errorf("%s and %s agree by %.2f: one goes on with the pattern of the other", f.Paths[i], f.Paths[i+1], c)
		}
	}
}

// TestBakeSculptSurfaces checks that a bake draws the surfaces into the colour, roughness and normal maps together, the same bytes on every run and whichever of the maps bake.
func TestBakeSculptSurfaces(t *testing.T) {
	pix := func(img image.Image) []byte {
		b := img.Bounds()
		out := image.NewNRGBA(b)
		draw.Draw(out, b, img, b.Min, draw.Src)
		return out.Pix
	}
	bake := func(o scenesculpt.SculptPBRBakeOptions) (color, orm, normal []byte) {
		f := compilePBRSculpt(t, surfaceSrc)
		sc, xf := prepSculptForBake(t, f, 128)
		o.Size = 128
		if _, err := BakeSculptPBRCtx(context.Background(), sc, f, xf, o); err != nil {
			t.Fatal(err)
		}
		m := &sc.Built.Drawables[0].Parts[0].Material
		if m.BaseColorTexture != nil {
			color = pix(m.BaseColorTexture.Image)
		}
		if m.MetallicRoughnessTexture != nil {
			orm = pix(m.MetallicRoughnessTexture.Image)
		}
		if m.NormalTexture != nil {
			normal = pix(m.NormalTexture.Image)
		}
		return
	}
	all := scenesculpt.SculptPBRBakeOptions{BakeAO: true, BakeORM: true, ModulateBaseColor: true, BakeNormals: true}
	c, o, n := bake(all)
	c2, o2, n2 := bake(all)
	if !slices.Equal(c, c2) || !slices.Equal(o, o2) || !slices.Equal(n, n2) {
		t.Error("two bakes of one sculpt differ")
	}
	if alone, _, _ := bake(scenesculpt.SculptPBRBakeOptions{ModulateBaseColor: true}); !slices.Equal(alone, c) {
		t.Error("the colours differ when the other maps do not bake")
	}
	if _, _, alone := bake(scenesculpt.SculptPBRBakeOptions{BakeNormals: true}); !slices.Equal(alone, n) {
		t.Error("the normal map differs when the other maps do not bake")
	}
	shades := map[[3]byte]bool{}
	for i := 0; i+3 < len(c); i += 4 {
		shades[[3]byte{c[i] / 8, c[i+1] / 8, c[i+2] / 8}] = true
	}
	if len(shades) < 60 {
		t.Errorf("the colour map holds %d shades", len(shades))
	}
}

// TestCutColourStaysInside checks that the colour of a hollow starts behind the edge of what it is cut from, where the mesh cuts the corner, and holds further in.
func TestCutColourStaysInside(t *testing.T) {
	f := compilePBRSculpt(t, "version: 1\nresolution: 50\nsmoothness: 0\nprimitives:\n- {shape: box, size: [1, 1, 1], color: '#ffffff'}\n- {op: subtract, shape: box, pos: [0, .5, 0], size: [.5, .8, .5], color: '#000000'}\n")
	voxel, w := f.Voxel(), make([]float64, 2)
	for _, c := range []struct {
		deep float64
		mode scenesculpt.BlendMode
		cut  float64
	}{{0.4, scenesculpt.BlendTexel, 1}, {0.4, scenesculpt.BlendLook, 0}, {1.5, scenesculpt.BlendLook, 1}} {
		// On the wall of the hollow, so many voxels below its edge.
		f.BlendOf(nil, 0.25, 0.5-c.deep*voxel, 0, 0, w, nil, c.mode)
		if w[1] != c.cut {
			t.Errorf("%g voxels below the edge the hollow has %g of the colour by mode %d, want %g", c.deep, w[1], c.mode, c.cut)
		}
	}
	for _, c := range []struct {
		faces [3]float64
		cut   float64
	}{{[3]float64{-1, 0, 0}, 1}, {[3]float64{0, 1, 0}, 0}, {[3]float64{1, 0, 0}, 0}} {
		if f.BlendLook(nil, [3]float64{0.25, 0.5 - 1.5*voxel, 0}, c.faces, 0, w); w[1] != c.cut {
			t.Errorf("a triangle on the wall of the hollow that faces %v has %g of its colour, want %g", c.faces, w[1], c.cut)
		}
	}
}
