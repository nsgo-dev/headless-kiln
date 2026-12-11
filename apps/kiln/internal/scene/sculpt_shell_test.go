package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// compileShellDoc parses and compiles the sculpt src.
func compileShellDoc(t *testing.T, src string) *SculptField {
	t.Helper()
	doc, ds := ParseSculpt("shell.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// meshComponents is the number of connected components of m's triangles, joined through shared vertex indices.
func meshComponents(m render3d.Mesh) int {
	parent := make([]int, len(m.Positions))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	used := make([]bool, len(m.Positions))
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a := find(int(m.Indices[t]))
		for k := 1; k < 3; k++ {
			b := find(int(m.Indices[t+k]))
			parent[b] = a
		}
		for k := range 3 {
			used[m.Indices[t+k]] = true
		}
	}
	n := 0
	for i, u := range used {
		if u && find(i) == i {
			n++
		}
	}
	return n
}

// ribbonsDoc is two flat ribbons stacked 6 mm apart, less than one voxel of the fused sculpt, in one blend group whose surface key is surface.
func ribbonsDoc(surface string) string {
	return fmt.Sprintf(`version: 1
resolution: 64
smoothness: 0.02
groups:
  - name: vanes
%s
primitives:
  - {shape: tube, group: vanes, up: [0, 1, 0], points: [{pos: [0, 0, 0], radius: 0.008, width: 0.05}, {pos: [0, 0, 0.3], radius: 0.008, width: 0.05}]}
  - {shape: tube, group: vanes, up: [0, 1, 0], points: [{pos: [0, 0.022, 0], radius: 0.008, width: 0.05}, {pos: [0, 0.022, 0.3], radius: 0.008, width: 0.05}]}
`, surface)
}

// TestSculptShellsKeepLayersApart checks that two ribbons a voxel apart weld into one surface in a fused group, and come out as two closed surfaces when the group makes a shell of each member.
func TestSculptShellsKeepLayersApart(t *testing.T) {
	fused := compileShellDoc(t, ribbonsDoc(""))
	if gap := 0.022 - 2*0.008; gap > fused.voxel {
		t.Fatalf("the ribbons are %.4g m apart, more than the fused voxel of %.4g m", gap, fused.voxel)
	}
	m, _, err := fused.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if n := meshComponents(m); n != 1 {
		t.Errorf("the fused ribbons give %d surfaces, want 1", n)
	}
	sep := compileShellDoc(t, ribbonsDoc("    surface: separate\n    shells: member"))
	m, _, err = sep.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if n := meshComponents(m); n != 2 {
		t.Errorf("the separate ribbons give %d surfaces, want 2", n)
	}
	if b, nm := countOpenEdges(m.Indices); b > 0 || nm > 0 {
		t.Errorf("the separate ribbons have %d boundary and %d non-manifold edges, want closed surfaces", b, nm)
	}
	// One shell of the whole group keeps the group's own field, so the ribbons weld as in the fused group.
	grp := compileShellDoc(t, ribbonsDoc("    surface: separate"))
	m, _, err = grp.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if n := meshComponents(m); n != 1 {
		t.Errorf("one shell of the whole group gives %d surfaces, want 1", n)
	}
}

// featherDoc is a body sphere with a thin feather in a separate group sampled at resolution res, mirrored across x when mirror is set.
func featherDoc(res int, mirror bool) string {
	m := ""
	if mirror {
		m = "mirror: x\n"
	}
	return fmt.Sprintf(`version: 1
resolution: 48
%sgroups:
  - {name: feather, surface: separate, resolution: %d}
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, mirror: false}
  - {shape: ellipsoid, pos: [0.4, 0.2, 0], radii: [0.15, 0.006, 0.04], group: feather}
`, m, res)
}

// TestSculptShellResolution checks that a separate group's resolution changes only its own shell: the main surface is the one the file gives without the feather, and the feather's shell samples its own bounds, so its voxel follows the feather's size and not the body's.
func TestSculptShellResolution(t *testing.T) {
	alone := compileShellDoc(t, "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n")
	body, _, err := alone.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	var tris [2]int
	for k, res := range []int{64, 128} {
		f := compileShellDoc(t, featherDoc(res, false))
		pieces, _, err := f.polygonizeShells(SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		if len(pieces) != 2 || pieces[0].tag != 0 || pieces[1].tag != 1 {
			t.Fatalf("resolution %d: got %d surfaces, want the main one and the feather's shell", res, len(pieces))
		}
		if !meshesEqual(pieces[0].mesh, body) {
			t.Errorf("resolution %d: the main surface differs from the body sculpted alone", res)
		}
		sh := f.shells[0].field
		if sh.res != res {
			t.Errorf("the shell samples at resolution %d, want %d", sh.res, res)
		}
		// The feather is 0.3 m long, padded by about a tenth on each side.
		if want := 0.3 / float64(res); sh.voxel < want || sh.voxel > 1.5*want {
			t.Errorf("resolution %d: the shell's voxel is %.4g m, want about %.4g", res, sh.voxel, want)
		}
		tris[k] = len(pieces[1].mesh.Indices) / 3
	}
	if tris[1] < 3*tris[0] {
		t.Errorf("the feather has %d triangles at resolution 128 and %d at 64, want about four times as many", tris[1], tris[0])
	}

	// Mirrored, the shell samples the feather on one side only and reflects it: the same voxel and twice the triangles.
	mf := compileShellDoc(t, featherDoc(64, true))
	pieces, _, err := mf.polygonizeShells(SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	one := compileShellDoc(t, featherDoc(64, false)).shells[0].field.voxel
	if v := mf.shells[0].field.voxel; v != one {
		t.Errorf("the mirrored feather's voxel is %.4g m, want the one side's %.4g", v, one)
	}
	if got := len(pieces[1].mesh.Indices) / 3; got != 2*tris[0] {
		t.Errorf("the mirrored feather has %d triangles, want twice %d", got, tris[0])
	}
	if n := meshComponents(pieces[1].mesh); n != 2 {
		t.Errorf("the mirrored feather has %d surfaces, want 2", n)
	}
	if b, nm := countOpenEdges(pieces[1].mesh.Indices); b > 0 || nm > 0 {
		t.Errorf("the mirrored feather has %d boundary and %d non-manifold edges", b, nm)
	}
}

// meshesEqual reports whether a and b have bit for bit the same positions, normals and indices.
func meshesEqual(a, b render3d.Mesh) bool {
	if len(a.Positions) != len(b.Positions) || len(a.Indices) != len(b.Indices) || len(a.Normals) != len(b.Normals) {
		return false
	}
	for i := range a.Positions {
		if a.Positions[i] != b.Positions[i] {
			return false
		}
	}
	for i := range a.Normals {
		if a.Normals[i] != b.Normals[i] {
			return false
		}
	}
	for i := range a.Indices {
		if a.Indices[i] != b.Indices[i] {
			return false
		}
	}
	return true
}

// wingDoc is a red body bound to one bone and a blue feather bound to another, whose root lies inside the body, in a group whose surface key is surface, with a green paint on the feather's tip.
func wingDoc(surface string) string {
	return fmt.Sprintf(`version: 1
resolution: 48
smoothness: 0.05
color: '#c03020'
bones:
  - {name: body, head: [0, -0.3, 0], tail: [0, 0.3, 0]}
  - {name: wing, parent: body, head: [0.2, 0.1, 0], tail: [0.6, 0.1, 0]}
groups:
  - {name: wing%s}
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.3, 0.3], bone: body}
  - {shape: ellipsoid, pos: [0.4, 0.1, 0], radii: [0.25, 0.015, 0.08], color: '#2050c0', bone: wing, group: wing}
  - {shape: sphere, op: paint, pos: [0.64, 0.1, 0], radius: 0.04, color: '#20c040'}
`, surface)
}

// buildShellScene runs src through kiln sculpt's steps: compile, extract and process every surface, unwrap the UVs, paint and skin.
func buildShellScene(t *testing.T, src string) (*Scene, *SculptField) {
	t.Helper()
	f := compileShellDoc(t, src)
	sc, _, err := BuildSculptShellScene("wing", f, SculptSurfaceOptions{Smooth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyMeshModifiers(sc.Built, MeshProcessOptions{UnwrapUV: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := PaintSculpt(sc, f, math3d.Mat4Identity(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := SkinSculpt(sc, f, math3d.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	return sc, f
}

// TestSculptShellColoursAndBones checks that a shell's vertices take colour and bone weights from its own members and the paints that touch it only, so the feather stays blue (or the green of its painted tip) and bound to its bone all the way into the body, and the body stays red and bound to its own, while the fused feather blends with the body where they meet.
func TestSculptShellColoursAndBones(t *testing.T) {
	red := float32(srgbByteToLinear(0xc0))
	low := float32(srgbByteToLinear(0x20))
	sc, _ := buildShellScene(t, wingDoc(", surface: separate, resolution: 96"))
	d := sc.Built.Drawables[0]
	if len(d.Parts) != 1 || len(sc.sculptShellTags) != 1 {
		t.Fatalf("got %d parts and %d tag lists, want one of each", len(d.Parts), len(sc.sculptShellTags))
	}
	p := &d.Parts[0]
	tags := sc.sculptShellTags[0]
	var shellVerts, mainVerts, green int
	for v, c := range p.VertexColors {
		w := p.Skin.Weights[v]
		j := p.Skin.Joints[v]
		switch tags[v] {
		case 0:
			mainVerts++
			if c.X != red || c.Z != low {
				t.Fatalf("body vertex %d has colour %v, want the body's red", v, c)
			}
			if j[0] != 0 || w.X != 1 {
				t.Fatalf("body vertex %d is weighted %v to %v, want all to the body bone", v, w, j)
			}
		case 1:
			shellVerts++
			// Blue and green share their red channel, which the body's red does not.
			if c.X != low {
				t.Fatalf("feather vertex %d has colour %v, want the feather's blue or the paint's green", v, c)
			}
			if c.Y > c.Z {
				green++
			}
			if j[0] != 1 || w.X != 1 {
				t.Fatalf("feather vertex %d is weighted %v to %v, want all to the wing bone", v, w, j)
			}
		default:
			t.Fatalf("vertex %d has shell tag %d", v, tags[v])
		}
	}
	if shellVerts == 0 || mainVerts == 0 || green == 0 {
		t.Errorf("got %d feather, %d body and %d green vertices, want some of each", shellVerts, mainVerts, green)
	}
	if p.VertexColors == nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
		t.Errorf("the part lost its colours or UVs")
	}

	// Fused, the feather's colour blends into the body's where they meet.
	f := compileShellDoc(t, wingDoc(""))
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	mixed := 0
	w := make([]float64, f.Primitives())
	for _, v := range mesh.Positions {
		f.Blend(float64(v.X), float64(v.Y), float64(v.Z), 0, w, nil, false)
		if c := f.blendColorAt(w, float64(v.X), float64(v.Y), float64(v.Z)); c[0] > float64(low)+1e-3 && c[0] < float64(red)-1e-3 {
			mixed++
		}
	}
	if mixed == 0 {
		t.Errorf("no fused vertex mixes the body's and the feather's colours")
	}
}

// TestSculptShellsDeterministic checks that two runs give bit for bit the same parts, colours and weights.
func TestSculptShellsDeterministic(t *testing.T) {
	src := wingDoc(", surface: separate, shells: member, resolution: 96")
	a, _ := buildShellScene(t, src)
	b, _ := buildShellScene(t, src)
	pa, pb := &a.Built.Drawables[0].Parts[0], &b.Built.Drawables[0].Parts[0]
	if !meshesEqual(pa.Mesh, pb.Mesh) {
		t.Fatal("two runs give different meshes")
	}
	for v := range pa.VertexColors {
		if pa.VertexColors[v] != pb.VertexColors[v] || pa.Skin.Weights[v] != pb.Skin.Weights[v] || pa.Skin.Joints[v] != pb.Skin.Joints[v] || pa.Mesh.UVs[v] != pb.Mesh.UVs[v] {
			t.Fatalf("vertex %d differs between two runs", v)
		}
	}
}

// TestSculptSurfaceFusedIsDefault checks that surface: fused gives bit for bit the field and mesh of a group without the key.
func TestSculptSurfaceFusedIsDefault(t *testing.T) {
	a := compileShellDoc(t, wingDoc(""))
	b := compileShellDoc(t, wingDoc(", surface: fused"))
	if len(a.shells) != 0 || len(b.shells) != 0 {
		t.Fatal("a fused group makes a shell")
	}
	ma, _, err := a.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	mb, _, err := b.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if !meshesEqual(ma, mb) {
		t.Error("surface: fused changes the mesh")
	}
}

// TestSculptShellTriangleBudget checks that the triangles budget is shared by the surfaces in proportion to their areas, each decimated on its own, and that a separate shell is smoothed only by its group's smooth.
func TestSculptShellTriangleBudget(t *testing.T) {
	f := compileShellDoc(t, featherDoc(96, false))
	pieces, _, err := f.polygonizeShells(SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	sampled := [2]int{len(pieces[0].mesh.Indices) / 3, len(pieces[1].mesh.Indices) / 3}
	total := sampled[0] + sampled[1]
	sc, surf, err := BuildSculptShellScene("feather", f, SculptSurfaceOptions{Smooth: 2, TargetTriangles: total / 4})
	if err != nil {
		t.Fatal(err)
	}
	shells := surf.Shells
	if surf.SampledTriangles != total {
		t.Errorf("the surfaces sampled %d triangles, want %d", surf.SampledTriangles, total)
	}
	if len(shells) != 1 || shells[0].Group != "feather" || shells[0].SampledTriangles != sampled[1] {
		t.Fatalf("got shells %+v, want the feather's with %d sampled triangles", shells, sampled[1])
	}
	areas := [2]float64{meshArea(pieces[0].mesh), meshArea(pieces[1].mesh)}
	want := int(float64(total/4) * areas[1] / (areas[0] + areas[1]))
	if got := shells[0].Triangles; math.Abs(float64(got-want)) > 0.1*float64(want) {
		t.Errorf("the feather keeps %d triangles, want about %d", got, want)
	}
	if surf.Main == nil || surf.Main.SampledTriangles != sampled[0] || surf.Main.Triangles+shells[0].Triangles != len(sc.Built.Drawables[0].Parts[0].Mesh.Indices)/3 {
		t.Errorf("main surface %+v, want %d sampled and the rest of the mesh's triangles", surf.Main, sampled[0])
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	if got := len(m.Indices) / 3; math.Abs(float64(got-total/4)) > 0.1*float64(total/4) {
		t.Errorf("the mesh has %d triangles, want about %d", got, total/4)
	}
	if b, nm := countOpenEdges(m.Indices); b > 0 || nm > 0 {
		t.Errorf("the decimated mesh has %d boundary and %d non-manifold edges", b, nm)
	}
	if n := meshComponents(m); n != 2 {
		t.Errorf("the decimated mesh has %d surfaces, want the body and the feather", n)
	}

	// Without a budget, the shell keeps the vertices it was extracted with unless its group smooths it.
	sc, _, err = BuildSculptShellScene("feather", f, SculptSurfaceOptions{Smooth: 2})
	if err != nil {
		t.Fatal(err)
	}
	m = sc.Built.Drawables[0].Parts[0].Mesh
	shell := m.Positions[len(m.Positions)-len(pieces[1].mesh.Positions):]
	for i, v := range pieces[1].mesh.Positions {
		if shell[i] != v {
			t.Fatalf("the unsmoothed shell's vertex %d moved from %v to %v", i, v, shell[i])
		}
	}
	smoothed := compileShellDoc(t, strings.Replace(featherDoc(96, false), "resolution: 96}", "resolution: 96, smooth: 3}", 1))
	sc, _, err = BuildSculptShellScene("feather", smoothed, SculptSurfaceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	m = sc.Built.Drawables[0].Parts[0].Mesh
	shell = m.Positions[len(m.Positions)-len(pieces[1].mesh.Positions):]
	moved := 0
	for i, v := range pieces[1].mesh.Positions {
		if shell[i] != v {
			moved++
		}
	}
	if moved == 0 {
		t.Error("smooth: 3 on the group leaves its shell as extracted")
	}
}

// TestSculptShellDiagnostics checks that sculpt-thin-feature measures a shell's primitive against the shell's own voxel, and that a shell that extracts no surface is a sculpt-shell-empty warning on its group while the rest is built.
func TestSculptShellDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		src  string
		thin bool
	}{{featherDoc(96, false), false}, {strings.Replace(featherDoc(96, false), ", surface: separate, resolution: 96", "", 1), true}} {
		f := compileShellDoc(t, tc.src)
		thin := false
		for _, d := range SculptThinDiagnostics("f.sculpt.yaml", []byte(tc.src), f) {
			if d.Field == "primitives[1]" && d.Severity == diag.Warning {
				thin = true
			}
		}
		if thin != tc.thin {
			t.Errorf("the 12 mm feather is thin %v, want %v (%s)", thin, tc.thin, tc.src)
		}
	}

	src := `version: 1
resolution: 48
groups:
  - name: hole
    surface: separate
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}
  - {shape: sphere, pos: [0.5, 0, 0], radius: 0.05, group: hole}
  - {shape: sphere, op: subtract, pos: [0.5, 0, 0], radius: 0.1, group: hole}
`
	f := compileShellDoc(t, src)
	sc, surf, err := BuildSculptShellScene("hole", f, SculptSurfaceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Built.Drawables[0].Parts[0].Mesh.Indices) == 0 {
		t.Fatal("the body was not built")
	}
	ds := SculptShellDiagnostics("f.sculpt.yaml", []byte(src), surf.Shells)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptShellEmpty || ds[0].Field != "groups[0]" || ds[0].Line != 4 {
		t.Fatalf("got %+v, want one sculpt-shell-empty on groups[0] at line 4", ds)
	}
}

// TestSculptShellErrors checks the values a separate group refuses.
func TestSculptShellErrors(t *testing.T) {
	base := "version: 1\ngroups:\n  - {name: g%s}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n  - {shape: sphere, pos: [0.3, 0, 0], radius: 0.1, group: g}\n%s"
	for _, tc := range []struct {
		group, extra, field, want string
	}{
		{", surface: separate, op: subtract", "", "groups[0].surface", "subtract"},
		{", surface: separate, op: intersect", "", "groups[0].surface", "intersect"},
		{", surface: glued", "", "groups[0].surface", "fused or separate"},
		{", surface: separate, resolution: 8", "", "groups[0].resolution", "between 12 and 1024"},
		{", surface: separate, resolution: 2048", "", "groups[0].resolution", "between 12 and 1024"},
		{", resolution: 64", "", "groups[0].resolution", "surface: separate"},
		{", shells: member", "", "groups[0].shells", "surface: separate"},
		{", blend: true", "", "groups[0].blend", "surface: separate"},
		{", surface: separate, shells: each", "", "groups[0].shells", "group or member"},
		{", surface: separate, smooth: 60", "", "groups[0].smooth", "between 0 and 50"},
		{", smooth: 2", "", "groups[0].smooth", "surface: separate"},
		{", surface: separate, shells: member", "  - {shape: sphere, op: subtract, pos: [0.35, 0, 0], radius: 0.05, group: g}\n", "primitives[2].op", "shells: member"},
	} {
		src := fmt.Sprintf(base, tc.group, tc.extra)
		doc, ds := ParseSculpt("e.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("%s: parse: %v", tc.group, ds)
		}
		_, err := CompileSculpt(doc, 0)
		var fe *SculptFieldError
		if !errors.As(err, &fe) || fe.Field != tc.field || !strings.Contains(fe.Msg, tc.want) {
			t.Errorf("%s%s: got %v, want an error on %s mentioning %q", tc.group, tc.extra, err, tc.field, tc.want)
		}
	}
	// The main solid starts with its first primitive outside a separate group, which must be a union.
	src := "version: 1\ngroups:\n  - {name: g, surface: separate}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, group: g}\n  - {shape: sphere, op: subtract, pos: [0.3, 0, 0], radius: 0.1}\n"
	doc, _ := ParseSculpt("e.sculpt.yaml", []byte(src))
	_, err := CompileSculpt(doc, 0)
	var fe *SculptFieldError
	if !errors.As(err, &fe) || fe.Field != "primitives[1].op" {
		t.Errorf("got %v, want an error on primitives[1].op", err)
	}
}

// TestSculptShellPaintOrder checks that a separate group's shell folds the paints in file order around the group, as the fused fold does: a paint declared before the group is painted over by the group's member, and one declared after it paints over the member, so making a group separate leaves the colours on it as they were.
func TestSculptShellPaintOrder(t *testing.T) {
	doc := func(surface string) string {
		return fmt.Sprintf(`version: 1
resolution: 48
smoothness: 0.05
color: '#c03020'
groups:
  - {name: wing%s}
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.3, 0.3]}
  - {shape: sphere, op: paint, pos: [0.4, 0.1, 0], radius: 0.5, color: '#20c040'}
  - {shape: ellipsoid, pos: [0.4, 0.1, 0], radii: [0.25, 0.015, 0.08], color: '#2050c0', group: wing}
  - {shape: sphere, op: paint, pos: [0.64, 0.1, 0], radius: 0.04, color: '#e0e020'}
`, surface)
	}
	fused := compileShellDoc(t, doc(""))
	sep := compileShellDoc(t, doc(", surface: separate"))
	if !sep.HasShells() {
		t.Fatal("the separate group made no shell")
	}
	shell := sep.surfaceField(1)
	wf := make([]float64, fused.Primitives())
	ws := make([]float64, sep.Primitives())
	for _, c := range []struct {
		name string
		p    [3]float64
		want int
	}{
		{"wing tip under the earlier paint", [3]float64{0.5, 0.115, 0}, 2},
		{"wing tip under the later paint", [3]float64{0.64, 0.115, 0}, 3},
	} {
		fused.Blend(c.p[0], c.p[1], c.p[2], 0, wf, nil, false)
		shell.Blend(c.p[0], c.p[1], c.p[2], 0, ws, nil, false)
		if wf[c.want] < 0.99 {
			t.Fatalf("%s: fused weights %v, want primitive %d to own it", c.name, wf, c.want)
		}
		for i := range wf {
			if math.Abs(wf[i]-ws[i]) > 1e-9 {
				t.Errorf("%s: separate weights %v, want the fused %v", c.name, ws, wf)
				break
			}
		}
	}
}

// TestSculptShareTriangles checks the area split of a triangles budget: in proportion to area, a surface whose share covers it kept whole and its leftover shared by the rest, none below the floor, and no budget keeping every surface.
func TestSculptShareTriangles(t *testing.T) {
	for _, tc := range []struct {
		budget int
		tris   []int
		areas  []float64
		want   []int
	}{
		{0, []int{100, 100}, []float64{1, 1}, []int{0, 0}},
		{100, []int{1000, 1000}, []float64{3, 1}, []int{75, 32}},
		{1000, []int{2000, 2000}, []float64{3, 1}, []int{750, 250}},
		// The small surface's share, 400, is more than its 100 triangles, so it keeps them and the large one takes the other 900.
		{1000, []int{5000, 100}, []float64{3, 2}, []int{900, 0}},
		{1000, []int{5000, 0, 2000}, []float64{1, 0, 1}, []int{500, 0, 500}},
		{100000, []int{50, 60}, []float64{1, 1}, []int{0, 0}},
	} {
		if got := shareTriangles(tc.budget, tc.tris, tc.areas); !slices.Equal(got, tc.want) {
			t.Errorf("shareTriangles(%d, %v, %v) = %v, want %v", tc.budget, tc.tris, tc.areas, got, tc.want)
		}
	}
}

// TestSculptShellBudgetSmallShells checks that many small shells sampled finely do not starve the main surface of the triangles budget: the body keeps about its share by area, where a split by sampled triangles would leave it a fraction of that.
func TestSculptShellBudgetSmallShells(t *testing.T) {
	var b strings.Builder
	b.WriteString("version: 1\nresolution: 48\ngroups:\n  - {name: scales, surface: separate, shells: member, resolution: 96}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n")
	for k := range 12 {
		a := float64(k) * math.Pi / 6
		fmt.Fprintf(&b, "  - {shape: sphere, pos: [%g, 0.32, %g], radius: 0.02, group: scales}\n", 0.1*math.Cos(a), 0.1*math.Sin(a))
	}
	f := compileShellDoc(t, b.String())
	pieces, _, err := f.polygonizeShells(SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	total, area := 0, 0.0
	for _, pc := range pieces {
		total += len(pc.mesh.Indices) / 3
		area += meshArea(pc.mesh)
	}
	mainTris := len(pieces[0].mesh.Indices) / 3
	if mainTris*2 > total {
		t.Fatalf("the body samples %d of %d triangles; the scales should sample most", mainTris, total)
	}
	budget := mainTris / 2
	_, surf, err := BuildSculptShellScene("scaly", f, SculptSurfaceOptions{TargetTriangles: budget})
	if err != nil {
		t.Fatal(err)
	}
	want := float64(budget) * meshArea(pieces[0].mesh) / area
	if got := float64(surf.Main.Triangles); math.Abs(got-want) > 0.1*want {
		t.Errorf("the body keeps %v triangles, want about %v, its share of the budget by area", got, want)
	}
	for _, sh := range surf.Shells {
		if sh.Triangles < sculptMinShellTriangles || sh.Triangles > sh.SampledTriangles {
			t.Errorf("shell %s keeps %d of %d triangles", sh.Member, sh.Triangles, sh.SampledTriangles)
		}
		if sh.Area <= 0 {
			t.Errorf("shell %s reports area %v", sh.Member, sh.Area)
		}
	}
}

// serialShells is polygonizeShells as it ran before it went parallel: each surface extracted in turn with what the ones before it left.
func serialShells(f *SculptField, maxTris int) ([]sculptPiece, SculptExtraction, error) {
	var out []sculptPiece
	ext := SculptExtraction{SharpFeatures: make([]int, len(f.sharp))}
	used := 0
	if !f.noMain {
		m, _, e, err := f.extract(maxTris)
		if err != nil {
			return nil, ext, err
		}
		ext.add(e)
		out = append(out, sculptPiece{tag: 0, mesh: m})
		used += len(m.Indices) / 3
	}
	for k := range f.shells {
		sh := &f.shells[k]
		budget := maxTris - used
		if sh.mirror >= 0 {
			budget /= 2
		}
		if est := newSculptGrid(sh.field).sampledTriangles(); est > budget && used > 0 {
			return nil, ext, f.sharedLimitErr(int32(k+1), est, sh.mirror >= 0, maxTris, out)
		}
		m, _, e, err := sh.field.extract(budget)
		if errors.Is(err, errSculptEmpty) || errors.Is(err, errSculptNoTriangles) {
			m, e, err = render3d.Mesh{}, SculptExtraction{}, nil
		}
		if err != nil {
			return nil, ext, err
		}
		if sh.mirror >= 0 && len(m.Indices) > 0 {
			m = withReflection(m, sh.mirror)
			ext.add(e)
		}
		ext.add(e)
		out = append(out, sculptPiece{tag: int32(k + 1), mesh: m})
		used += len(m.Indices) / 3
	}
	if used == 0 {
		return nil, ext, errSculptEmpty
	}
	return out, ext, nil
}

// TestSculptShellsParallelMatchSerial checks that extracting the surfaces in parallel gives byte for byte the meshes, feature counts and errors of extracting them one after another, with mirrored, sharp and empty shells, and with limits that stop it at each surface.
func TestSculptShellsParallelMatchSerial(t *testing.T) {
	var b strings.Builder
	b.WriteString("version: 1\nresolution: 40\nmirror: x\ngroups:\n  - {name: scales, surface: separate, shells: member, resolution: 48}\n  - {name: plate, surface: separate, resolution: 40}\n  - {name: gone, surface: separate}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n")
	for k := range 6 {
		fmt.Fprintf(&b, "  - {shape: ellipsoid, pos: [%g, 0.3, %g], radii: [0.05, 0.01, 0.04], group: scales}\n", 0.05+0.04*float64(k), -0.1+0.04*float64(k))
	}
	b.WriteString("  - {shape: box, pos: [0, -0.32, 0], size: [0.2, 0.02, 0.2], sharp: true, k: 0, mirror: false, group: plate}\n")
	b.WriteString("  - {shape: sphere, pos: [0, 0.6, 0], radius: 0.05, mirror: false, group: gone}\n  - {shape: sphere, op: subtract, pos: [0, 0.6, 0], radius: 0.08, k: 0, mirror: false, group: gone}\n")
	f := compileShellDoc(t, b.String())
	want, wantExt, err := serialShells(f, SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		got, gotExt, err := f.polygonizeShells(SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) || fmt.Sprint(gotExt) != fmt.Sprint(wantExt) {
			t.Fatalf("%d pieces and %+v, serial %d and %+v", len(got), gotExt, len(want), wantExt)
		}
		for k := range got {
			if got[k].tag != want[k].tag || !meshesEqual(got[k].mesh, want[k].mesh) {
				t.Fatalf("piece %d (tag %d) differs from the serial extraction", k, got[k].tag)
			}
		}
	}
	total := 0
	for _, pc := range want {
		total += len(pc.mesh.Indices) / 3
	}
	// A limit that runs out at the main surface, within the shells, and just short of the last one each fails where the serial extraction does, with its message.
	for _, limit := range []int{100, len(want[0].mesh.Indices)/3 + 50, total - 10, total - 1} {
		_, _, gotErr := f.polygonizeShells(limit)
		_, _, wantErr := serialShells(f, limit)
		if wantErr == nil {
			t.Errorf("limit %d of %d: the serial extraction fits", limit, total)
		}
		if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Errorf("limit %d: error %v, serial %v", limit, gotErr, wantErr)
		}
	}
}

// TestSculptShellSharedLimitError checks that a separate group running out of the sampled triangles the surfaces share names the shared limit, what each earlier surface took and the group that ran over, that its message does not change with a later group, and that the resolution it suggests fits.
func TestSculptShellSharedLimitError(t *testing.T) {
	src := func(res int, ears bool) string {
		group, prim := "", ""
		if ears {
			group, prim = "  - {name: ears, surface: separate, resolution: 96}\n", "  - {shape: sphere, pos: [0, 0.6, 0], radius: 0.1, group: ears}\n"
		}
		return fmt.Sprintf("version: 1\nresolution: 40\ngroups:\n  - {name: skirt, surface: separate, resolution: 40}\n  - {name: hair, surface: separate, resolution: %d}\n%sprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n  - {shape: ellipsoid, pos: [0, -0.3, 0], radii: [0.35, 0.1, 0.35], group: skirt}\n  - {shape: ellipsoid, pos: [0, 0.3, 0], radii: [0.25, 0.08, 0.25], group: hair}\n%s", res, group, prim)
	}
	f := compileShellDoc(t, src(64, false))
	pieces, _, err := f.polygonizeShells(SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	n := func(k int) int { return len(pieces[k].mesh.Indices) / 3 }
	limit := n(0) + n(1) + n(2)/2
	_, _, err = f.polygonizeShells(limit)
	fe, ok := err.(*SculptFieldError)
	if !ok || fe.Field != "groups[1].resolution" {
		t.Fatalf("error %v, want one on groups[1].resolution", err)
	}
	for _, want := range []string{
		"groups[1] (hair) at resolution 64",
		fmt.Sprintf("more than the %d left of the %d", limit-n(0)-n(1), limit),
		fmt.Sprintf("the main solid %d, groups[0] (skirt) %d", n(0), n(1)),
	} {
		if !strings.Contains(fe.Msg, want) {
			t.Errorf("message %q lacks %q", fe.Msg, want)
		}
	}
	later := compileShellDoc(t, src(64, true))
	if _, _, err := later.polygonizeShells(limit); fmt.Sprint(err) != fmt.Sprint(fe) {
		t.Errorf("with a later group the error is %v, want %v", err, fe)
	}
	var fit int
	i := strings.Index(fe.Msg, "set resolution to about ")
	if i < 0 {
		t.Fatalf("message %q names no resolution", fe.Msg)
	}
	if _, err := fmt.Sscanf(fe.Msg[i+len("set resolution to about "):], "%d", &fit); err != nil {
		t.Fatalf("message %q: %v", fe.Msg, err)
	}
	if _, _, err := compileShellDoc(t, src(fit, false)).polygonizeShells(limit); err != nil {
		t.Errorf("at resolution %d, which the message names: %v", fit, err)
	}
}

// TestSculptBlendShell checks that a separate group with blend meets the main solid on the fused surface, mirrored or not: every vertex of its shell lies on the surface the fused group makes or inside the main solid, some lie on the fillet between the two, and the same group without blend has vertices off the fused surface outside the main solid, along the crease where it cuts the body.
func TestSculptBlendShell(t *testing.T) {
	const body = "primitives:\n  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.2, 0.3, 0.15]}\n  - {shape: ellipsoid, pos: [0.25, 0.1, 0], radii: [0.15, 0.03, 0.08], rot: [0, 0, 0.3], group: wing}\n"
	for _, mirror := range []string{"", "mirror: x\n"} {
		doc := func(group string) string {
			return "version: 1\nresolution: 48\n" + mirror + "groups:\n  - {name: wing, k: 0.05" + group + "}\n" + body
		}
		fused := compileShellDoc(t, doc(""))
		// wing is the group's own field, the shell of the group without blend.
		wing := compileShellDoc(t, doc(", surface: separate, resolution: 96")).shells[0].field
		for _, blend := range []bool{true, false} {
			group := ", surface: separate, resolution: 96"
			if blend {
				group += ", blend: true"
			}
			f := compileShellDoc(t, doc(group))
			if got := f.shells[0].field.clip != 0; got != blend {
				t.Fatalf("%sblend %v: the shell is cut: %v", mirror, blend, got)
			}
			pieces, _, err := f.polygonizeShells(SculptMaxSampledTriangles)
			if err != nil {
				t.Fatalf("%sblend %v: %v", mirror, blend, err)
			}
			shell := pieces[1].mesh
			if len(shell.Indices) == 0 {
				t.Fatalf("%sblend %v: the shell extracted no surface", mirror, blend)
			}
			tol := 0.3 * f.shells[0].field.voxel
			var off, fillet int
			for _, p := range shell.Positions {
				x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
				onFused, inBody := math.Abs(fused.SDF(x, y, z)) <= tol, f.SDF(x, y, z) <= tol
				if !onFused && !inBody {
					off++
				}
				if onFused && !inBody && wing.SDF(x, y, z) > tol {
					fillet++
				}
			}
			if blend && (off > 0 || fillet == 0) {
				t.Errorf("%sblend: %d of %d shell vertices lie off the fused surface outside the body, %d on the fillet", mirror, off, len(shell.Positions), fillet)
			}
			if !blend && off == 0 {
				t.Errorf("%swithout blend every shell vertex lies on the fused surface or in the body", mirror)
			}
		}
	}
}
