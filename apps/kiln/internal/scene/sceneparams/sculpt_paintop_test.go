package sceneparams

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// paintOpSrc is a white ball of radius 0.5 with a red paint sphere of radius 0.2 centred on its surface at +x, so the paint half-overlaps the ball.
const paintOpSrc = `version: 1
name: blush
resolution: 40
smoothness: 0.05
color: '#ffffff'
materials:
  - name: mark
    color: '#00ff00'
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.5
  - shape: ellipsoid
    op: paint
    pos: [0.5, 0, 0]
    radii: [0.2, 0.2, 0.2]
    color: '#ff2000'
`

// compilePaintSrc parses and compiles a sculpt source, failing the test on any problem.
func compilePaintSrc(t *testing.T, src string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := ParseSculpt("blush.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// paintLineOf is the 1-based line of the first line of src containing sub.
func paintLineOf(t *testing.T, src, sub string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, sub) {
			return i + 1
		}
	}
	t.Fatalf("%q not in source", sub)
	return 0
}

// TestSculptPaintKeepsShape checks that a paint primitive moves no vertex: the mesh with a paint ellipsoid half-overlapping the ball is bitwise the mesh without it, on the same grid.
func TestSculptPaintKeepsShape(t *testing.T) {
	with := compilePaintSrc(t, strings.Replace(paintOpSrc, "    color: '#ff2000'\n", "    color: '#ff2000'\n    colorBlend: 0.05\n    mirror: false\n", 1))
	without := compilePaintSrc(t, paintOpSrc[:strings.Index(paintOpSrc, "  - shape: ellipsoid")])
	if with.InternalVoxel != without.InternalVoxel || with.MinB != without.MinB || [3]int{with.Nx, with.Ny, with.Nz} != [3]int{without.Nx, without.Ny, without.Nz} {
		t.Fatalf("the paint changed the grid: voxel %v/%v, origin %v/%v", with.InternalVoxel, without.InternalVoxel, with.MinB, without.MinB)
	}
	a, _, err := with.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := without.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Positions, b.Positions) || !slices.Equal(a.Indices, b.Indices) || !slices.Equal(a.Normals, b.Normals) {
		t.Fatal("the paint moved the surface: positions, indices or normals differ")
	}
	rng := rand.New(rand.NewPCG(3, 5))
	for range 2000 {
		x, y, z := rng.Float64()*1.6-0.8, rng.Float64()*1.6-0.8, rng.Float64()*1.6-0.8
		if a, b := with.SDF(x, y, z), without.SDF(x, y, z); a != b {
			t.Fatalf("SDF at (%v, %v, %v) is %v with the paint, %v without", x, y, z, a, b)
		}
	}
	if ds := sceneclothedit2.SculptThinDiagnostics("blush.sculpt.yaml", []byte(paintOpSrc), with); len(ds) != 0 {
		t.Errorf("thin-feature diagnostics on a paint: %v", ds)
	}
}

// TestSculptPaintBlend checks the paint's colour share: a vertex deep in the paint takes all of it, one outside keeps the base colour, and one where the paint's shape crosses the surface is half of each, with a ramp over colorBlend.
func TestSculptPaintBlend(t *testing.T) {
	src := strings.Replace(paintOpSrc, "    color: '#ff2000'\n", "    color: '#ff2000'\n    colorBlend: 0.04\n", 1)
	f := compilePaintSrc(t, src)
	w := make([]float64, f.Primitives())
	// The ball's surface point at distance 0.2 from the paint's centre lies on the paint's own surface: cos θ = 0.92.
	edge := [3]float64{0.46, 0.5 * math.Sqrt(1-0.92*0.92), 0}
	for _, c := range []struct {
		name string
		p    [3]float64
		lo   float64
		hi   float64
	}{
		{"deep", [3]float64{0.5, 0, 0}, 1, 1},
		{"outside", [3]float64{-0.5, 0, 0}, 0, 0},
		{"edge", edge, 0.5 - 1e-9, 0.5 + 1e-9},
	} {
		f.Blend(c.p[0], c.p[1], c.p[2], 0, w, nil, false)
		if w[1] < c.lo || w[1] > c.hi || math.Abs(w[0]+w[1]-1) > 1e-12 {
			t.Errorf("%s: weights %v, want the paint's in [%v, %v] and a sum of 1", c.name, w, c.lo, c.hi)
		}
	}
	f.Blend(0.5, 0, 0, 0, w, nil, false)
	if got, want := f.BlendColorAt(w, 0.5, 0, 0), f.Prims[1].Color; float32(got[0]) != want.X || float32(got[1]) != want.Y || float32(got[2]) != want.Z {
		t.Errorf("deep in the paint the colour is %v, want the paint's %v", got, want)
	}
	// Inside the band but off its middle, the share is strictly between 0 and 1.
	if s := scenesculpt.PaintShare(0.01, 0.04); s <= 0 || s >= 0.5 {
		t.Errorf("paintShare(0.01, 0.04) = %v, want in (0, 0.5)", s)
	}
	if s := scenesculpt.PaintShare(-0.02, 0.04); s != 1 {
		t.Errorf("paintShare(-0.02, 0.04) = %v, want 1", s)
	}
	if s := scenesculpt.PaintShare(0, 0); s != 1 {
		t.Errorf("a hard paint at dp = 0 has share %v, want 1", s)
	}
	if ds := sceneclothedit2.SculptColorBlendDiagnostics("blush.sculpt.yaml", []byte(src), f); len(ds) != 0 {
		t.Errorf("a paint's colorBlend gives %v, want no sculpt-color-blend-ignored", ds)
	}
}

// TestSculptPaintOrder checks that a later paint overrides an earlier one and that a later union repaints the painted area under the usual rules.
func TestSculptPaintOrder(t *testing.T) {
	src := strings.Replace(paintOpSrc, "radii: [0.2, 0.2, 0.2]", "radii: [0.4, 0.4, 0.4]", 1) + `  - shape: sphere
    op: paint
    pos: [0.5, 0, 0]
    radius: 0.4
    color: '#0000ff'
`
	f := compilePaintSrc(t, src)
	w := make([]float64, f.Primitives())
	f.Blend(0.5, 0, 0, 0, w, nil, false)
	if !slices.Equal(w, []float64{0, 0, 1}) {
		t.Errorf("two paints: weights %v, want the later paint's alone", w)
	}
	src += `  - shape: sphere
    pos: [0.6, 0, 0]
    radius: 0.15
    k: 0
    colorBlend: 0
    color: '#00ff00'
`
	f = compilePaintSrc(t, src)
	w = make([]float64, f.Primitives())
	f.Blend(0.75, 0, 0, 0, w, nil, false)
	if !slices.Equal(w, []float64{0, 0, 0, 1}) {
		t.Errorf("a union after the paints: weights %v, want the union's alone", w)
	}
}

// TestSculptPaintMirror checks that a mirrored paint colours both sides.
func TestSculptPaintMirror(t *testing.T) {
	f := compilePaintSrc(t, strings.Replace(paintOpSrc, "color: '#ffffff'\n", "color: '#ffffff'\nmirror: x\n", 1))
	w := make([]float64, f.Primitives())
	for _, x := range []float64{0.5, -0.5} {
		f.Blend(x, 0, 0, 0, w, nil, false)
		if w[1] != 1 {
			t.Errorf("at x = %v the paint's weight is %v, want 1", x, w[1])
		}
	}
	f.Blend(0, 0.5, 0, 0, w, nil, false)
	if w[1] != 0 {
		t.Errorf("at the top the paint's weight is %v, want 0", w[1])
	}
}

// TestSculptPaintMaterial checks that a paint with a material splits the mesh: the triangles whose centre lies in the paint's sphere go to its material.
func TestSculptPaintMaterial(t *testing.T) {
	src := strings.Replace(paintOpSrc, "    color: '#ff2000'\n", "    material: mark\n", 1)
	doc, ds := ParseSculpt("blush.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{}
	for t3 := 0; t3+2 < len(mesh.Indices); t3 += 3 {
		c := mesh.Positions[mesh.Indices[t3]].Add(mesh.Positions[mesh.Indices[t3+1]]).Add(mesh.Positions[mesh.Indices[t3+2]]).Scale(1.0 / 3)
		if c.Sub(math3d.Vec3{X: 0.5}).Len() <= 0.2 {
			want["mark"]++
		} else {
			want[scenesculpt.SculptDefaultMaterialName]++
		}
	}
	sc := sceneclothedit2.WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	paint, err := sceneclinic.PaintSculpt(sc, f, math3d.Mat4Identity(), true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, m := range paint.Materials {
		got[m.Name] = m.Triangles
	}
	t.Logf("material triangles %v", got)
	if len(got) != 2 || got["mark"] != want["mark"] || got[scenesculpt.SculptDefaultMaterialName] != want[scenesculpt.SculptDefaultMaterialName] || want["mark"] == 0 {
		t.Errorf("material triangles %v, want %v", got, want)
	}
	if n := len(sc.Built.Drawables[0].Parts); n != 2 {
		t.Errorf("%d parts, want 2", n)
	}
	if len(paint.Paints) != 1 || paint.Paints[0].Primitive != 1 || paint.Paints[0].Vertices == 0 {
		t.Errorf("paints %+v, want primitive 1 with some vertices", paint.Paints)
	}
}

// mixedPaintSrc is paintOpSrc mirrored, with a soft box and a tube of paint and a capsule below the ball.
var mixedPaintSrc = strings.Replace(paintOpSrc, "color: '#ffffff'\n", "color: '#ffffff'\nmirror: x\n", 1) + `  - shape: box
    op: paint
    pos: [0, 0.45, 0]
    size: [0.3, 0.1, 0.6]
    rot: [0.3, 0, 0]
    colorBlend: 0.5
    color: '#202020'
  - shape: tube
    op: paint
    mirror: false
    points:
      - pos: [-0.5, -0.3, 0.3]
        radius: 0.05
      - pos: [0, -0.5, 0.3]
        radius: 0.08
      - pos: [0.5, -0.3, 0.3]
        radius: 0.05
    colorBlend: 0.02
    color: '#ffff00'
  - shape: capsule
    a: [0, -0.4, 0]
    b: [0, -0.7, 0]
    radius: 0.1
    color: '#804020'
`

// TestSculptPaintCoverage checks that the vertices counted for each paint are those a look at every vertex finds, on a plain sculpt and under a deform, which moves the paint with the surface.
func TestSculptPaintCoverage(t *testing.T) {
	coverage := func(src string) (*sceneclothedit2.SculptField, []math3d.Vec3, []scenesculpt.SculptPaintUse) {
		f := compilePaintSrc(t, src)
		mesh, _, err := f.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.PaintCoverage(t.Context(), mesh.Positions, math3d.Mat4Identity())
		if err != nil {
			t.Fatal(err)
		}
		return f, mesh.Positions, got
	}
	f, positions, got := coverage(mixedPaintSrc)
	var want []int
	for i := range f.Prims {
		if f.Prims[i].Op != "paint" {
			continue
		}
		n := 0
		for _, v := range positions {
			if d, _ := f.PrimDistance(i, float64(v.X), float64(v.Y), float64(v.Z)); scenesculpt.PaintShare(d, f.Prims[i].Cb) > 0 {
				n++
			}
		}
		want = append(want, n)
	}
	if len(got) != len(want) || len(want) != 3 {
		t.Fatalf("counted %d paints; want %d, 3 of them", len(got), len(want))
	}
	for i, n := range want {
		if n == 0 || got[i].Vertices != n {
			t.Errorf("paint %d counted on %d vertices; want %d, more than 0", i, got[i].Vertices, n)
		}
	}

	f, positions, got = coverage(strings.Replace(paintOpSrc, "primitives:\n", "deform:\n  - {type: bend, axis: x, angle: 1.2}\nprimitives:\n", 1))
	w := make([]float64, f.Primitives())
	n := 0
	for _, v := range positions {
		f.Blend(float64(v.X), float64(v.Y), float64(v.Z), 0, w, nil, false)
		if w[1] > 0 {
			n++
		}
	}
	if len(got) != 1 || n == 0 || got[0].Vertices != n {
		t.Errorf("under a deform counted %+v; want the %d vertices it colours", got, n)
	}
}

// TestSculptPaintColorBound checks that the colour weights over colorBound's keep equal Blend's exactly with paints, hard and soft, mirrored and a tube among them, near the surface and anywhere in the box, and that the bricks drop paints that cannot reach them.
func TestSculptPaintColorBound(t *testing.T) {
	f := compilePaintSrc(t, mixedPaintSrc)
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(7, 11))
	w := make([]float64, f.Primitives())
	full := make([]float64, f.Primitives())
	side := scenesculpt.SculptBrick * f.InternalVoxel
	reach := (scenesculpt.SculptBrickReach*math.Sqrt(3) + 0.01) * f.InternalVoxel
	dims := [3]int{f.Nx, f.Ny, f.Nz}
	var keep scenesculpt.SculptKeep
	paintsKept, paintsTotal := 0, 0
	for n := range 20000 {
		var p [3]float64
		near := n%2 == 0
		for a := range 3 {
			if near {
				v := mesh.Positions[rng.IntN(len(mesh.Positions))]
				p[a] = float64([3]float32{v.X, v.Y, v.Z}[a]) + (rng.Float64()*4-2)*f.InternalVoxel
			} else {
				p[a] = f.MinB[a] - 2*side + rng.Float64()*(float64(dims[a])*f.InternalVoxel+4*side)
			}
		}
		// Most samples use the brick holding the point, as the bake does; every third one a ball about the point of random radius, down to nearly 0, which holds the bound to its exact edge.
		var c [3]float64
		r := reach
		if n%3 == 2 {
			c, r = p, reach*rng.Float64()
		} else {
			for a := range 3 {
				c[a] = f.MinB[a] + (math.Floor((p[a]-f.MinB[a])/side)+0.5)*side
			}
		}
		keep.Reset()
		f.ColorBound(c[0], c[1], c[2], r, &keep)
		f.BlendOf(&keep, p[0], p[1], p[2], 0, w, nil, scenesculpt.BlendColour)
		f.Blend(p[0], p[1], p[2], 0, full, nil, false)
		if !slices.Equal(w, full) {
			t.Fatalf("at %v the colour weights over the brick's candidates %v are %v, Blend's %v", p, keep.Prims, w, full)
		}
		for _, i := range keep.Prims {
			if f.Prims[i].Op == "paint" {
				paintsKept++
			}
		}
		paintsTotal += 3
	}
	t.Logf("bricks kept %d of %d paint evaluations", paintsKept, paintsTotal)
	if paintsKept*2 > paintsTotal {
		t.Errorf("bricks kept %d of %d paint evaluations; want most dropped", paintsKept, paintsTotal)
	}
	// The plain bound keeps no paint: they never change the field.
	keep.Reset()
	f.Bound(0.5, 0, 0, reach, &keep)
	for _, i := range keep.Prims {
		if f.Prims[i].Op == "paint" {
			t.Errorf("bound kept paint primitive %d", i)
		}
	}
}

// TestSculptPaintGroup checks that a paint in a group stands in the group's frame and otherwise colours as one outside any group does.
func TestSculptPaintGroup(t *testing.T) {
	head := func(groups string) string {
		return strings.Replace(paintOpSrc, "primitives:\n", "frames:\n  - {name: up, pos: [0, 0.1, 0]}\n"+groups+"primitives:\n", 1)
	}
	_, want := paintSculptSrc(t, head("")+"    frame: up\n")
	_, got := paintSculptSrc(t, head("groups:\n  - {name: g, frame: up}\n")+"    group: g\n")
	// Only the name of the paint tells the group from the frame.
	for i := range got.Paints {
		got.Paints[i].Tag = want.Paints[i].Tag
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a paint in a group with a frame gave %+v, want what one in the frame gives, %+v", got, want)
	}
}

// TestSculptPaintErrors checks that a group with a deform, a paint with neither color nor material and a first paint are each an error on the line at fault with a fix, and that a paint which colours no vertex is a sculpt-paint-unused warning on its line.
func TestSculptPaintErrors(t *testing.T) {
	withGroups := strings.Replace(paintOpSrc, "primitives:\n", "groups:\n  - name: g\n    deform: [{type: twist, axis: y, angle: 0.5}]\nprimitives:\n", 1)
	for _, c := range []struct {
		name, src, field, line string
	}{
		{"group", withGroups + "    group: g\n", "primitives[1].group", "    group: g"},
		{"no colour", strings.Replace(paintOpSrc, "    color: '#ff2000'\n", "", 1), "primitives[1].op", "    op: paint"},
		{"first", strings.Replace(paintOpSrc, "  - shape: sphere\n", "  - shape: sphere\n    op: paint\n    color: '#ff0000'\n", 1), "primitives[0].op", "    op: paint"},
	} {
		doc, ds := ParseSculpt("blush.sculpt.yaml", []byte(c.src))
		if len(ds) > 0 {
			t.Fatalf("%s: %v", c.name, ds)
		}
		_, err := sceneclothedit2.CompileSculpt(doc, 0)
		if err == nil {
			t.Errorf("%s: compiled", c.name)
			continue
		}
		d := scenesculpt.SculptDiagnostic("blush.sculpt.yaml", []byte(c.src), err)
		if want := paintLineOf(t, c.src, c.line); d.Field != c.field || d.Line != want || d.Severity != diag.Error {
			t.Errorf("%s: %s diagnostic on %s line %d (%s), want an error on %s line %d", c.name, d.Severity, d.Field, d.Line, d.Message, c.field, want)
		}
		if c.name != "first" && d.Fix == "" {
			t.Errorf("%s: no fix in %+v", c.name, d)
		}
	}

	// Keys that only a shape has are left out of a paint with a warning, and change nothing.
	src := paintOpSrc + "    k: 0.01\n    detail: [{type: fbm, amplitude: 0.01, scale: 0.1}]\n"
	doc, ds := ParseSculpt("blush.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	notes := sceneclothedit2.SculptNoteDiagnostics("blush.sculpt.yaml", []byte(src), f)
	if len(notes) != 2 || notes[0].Field != "primitives[1].k" || notes[0].Line != paintLineOf(t, src, "    k: 0.01") || notes[1].Field != "primitives[1].detail" || notes[0].Code != diag.CodeSculptKeyIgnored || notes[0].Fix == "" {
		t.Errorf("k and detail on a paint warn %+v", notes)
	}
	plain, _ := paintSculptSrc(t, paintOpSrc)
	if extra, _ := paintSculptSrc(t, src); !reflect.DeepEqual(extra.Built.Drawables[0].Parts, plain.Built.Drawables[0].Parts) {
		t.Error("k and detail on a paint change the sculpt")
	}

	for _, c := range []struct{ name, src string }{
		{"misses", strings.Replace(paintOpSrc, "pos: [0.5, 0, 0]", "pos: [2, 0, 0]", 1)},
		{"buried", strings.Replace(paintOpSrc, "pos: [0.5, 0, 0]", "pos: [0, 0, 0]", 1)},
		{"buried soft", strings.Replace(paintOpSrc, "    pos: [0.5, 0, 0]\n    radii: [0.2, 0.2, 0.2]\n", "    pos: [0, 0, 0]\n    radii: [0.2, 0.2, 0.2]\n    colorBlend: 0.4\n", 1)},
	} {
		_, paint := paintSculptSrc(t, c.src)
		ds := scenesculpt.SculptPaintDiagnostics("blush.sculpt.yaml", []byte(c.src), paint)
		if c.name == "buried soft" {
			// A band 0.4 wide reaches 0.2 beyond the paint's surface, which is 0.3 inside the ball: still nothing.
			if len(ds) != 1 {
				t.Errorf("%s: %v, want one warning", c.name, ds)
			}
			continue
		}
		want := paintLineOf(t, c.src, "  - shape: ellipsoid")
		if len(ds) != 1 || ds[0].Code != diag.CodeSculptPaintUnused || ds[0].Severity != diag.Warning || ds[0].Line != want || ds[0].Field != "primitives[1]" || ds[0].Fix == "" {
			t.Errorf("%s: %v, want one sculpt-paint-unused warning on primitives[1], line %d", c.name, ds, want)
		}
	}
	reaching := strings.Replace(paintOpSrc, "    pos: [0.5, 0, 0]\n    radii: [0.2, 0.2, 0.2]\n", "    pos: [0, 0, 0]\n    radii: [0.2, 0.2, 0.2]\n    colorBlend: 0.8\n", 1)
	if _, paint := paintSculptSrc(t, reaching); len(scenesculpt.SculptPaintDiagnostics("blush.sculpt.yaml", []byte(reaching), paint)) != 0 || paint.Paints[0].Vertices == 0 {
		t.Errorf("a buried paint whose band reaches the surface: %+v, want it to colour vertices", paint.Paints)
	}
	if _, paint := paintSculptSrc(t, paintOpSrc); len(scenesculpt.SculptPaintDiagnostics("blush.sculpt.yaml", []byte(paintOpSrc), paint)) != 0 {
		t.Errorf("a paint on the surface is reported unused: %+v", paint.Paints)
	}
}

// paintSculptSrc is paintSculpt for a source text.
func paintSculptSrc(t *testing.T, src string) (*sceneclothedit1.Scene, scenesculpt.SculptPaint) {
	t.Helper()
	doc, ds := ParseSculpt("blush.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	return paintSculpt(t, doc, 0)
}

// TestSculptPaintBones checks that a paint with a bone takes its share of the bone weights over max(colorBlend, skinBlend), and one without leaves them as they are.
func TestSculptPaintBones(t *testing.T) {
	boned := strings.Replace(paintOpSrc, "primitives:\n", `bones:
  - name: body
    head: [0, -0.5, 0]
    tail: [0, 0.5, 0]
  - name: cheek
    head: [0.5, 0, 0]
    tail: [0.7, 0, 0]
primitives:
`, 1)
	boned = strings.Replace(boned, "    radius: 0.5\n", "    radius: 0.5\n    bone: body\n", 1)
	plain := compilePaintSrc(t, boned)
	bound := compilePaintSrc(t, boned+"    bone: cheek\n")
	if plain.Prims[1].Weighs || !bound.Prims[1].Weighs {
		t.Fatalf("weighs: unbound %v, bound %v; want false, true", plain.Prims[1].Weighs, bound.Prims[1].Weighs)
	}
	without := compilePaintSrc(t, boned[:strings.Index(boned, "  - shape: ellipsoid")])
	w := make([]float64, plain.Primitives())
	wb := make([]float64, bound.Primitives())
	w0 := make([]float64, without.Primitives())
	for _, p := range [][3]float64{{0.5, 0, 0}, {0.46, 0.196, 0}, {0, 0.5, 0}, {-0.5, 0, 0}} {
		plain.Blend(p[0], p[1], p[2], plain.SkinBlend, w, nil, true)
		without.Blend(p[0], p[1], p[2], without.SkinBlend, w0, nil, true)
		if w[0] != w0[0] || w[1] != 0 {
			t.Errorf("at %v an unbound paint changed the bone weights: %v, want %v", p, w, w0)
		}
		ia, wa := plain.BoneWeights(p[0], p[1], p[2], scenesubway.NewSculptWeightScratch(plain))
		ib, wbn := without.BoneWeights(p[0], p[1], p[2], scenesubway.NewSculptWeightScratch(without))
		if ia != ib || wa != wbn {
			t.Errorf("at %v an unbound paint changed the vertex's bones: %v %v, want %v %v", p, ia, wa, ib, wbn)
		}
	}
	bound.Blend(0.5, 0, 0, bound.SkinBlend, wb, nil, true)
	if wb[1] != 1 {
		t.Errorf("deep in a bound paint its bone weight share is %v, want 1", wb[1])
	}
	idx, ws := bound.BoneWeights(0.5, 0, 0, scenesubway.NewSculptWeightScratch(bound))
	if idx[0] != 1 || ws.X != 1 {
		t.Errorf("deep in a bound paint the vertex's bones are %v %v, want cheek alone", idx, ws)
	}
	bound.Blend(-0.5, 0, 0, bound.SkinBlend, wb, nil, true)
	if wb[1] != 0 {
		t.Errorf("away from a bound paint its bone weight share is %v, want 0", wb[1])
	}
}
