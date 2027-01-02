package sceneparams

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculptgrid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// compileShellDoc parses and compiles the sculpt src.
func compileShellDoc(t *testing.T, src string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := ParseSculpt("shell.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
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
	if gap := 0.022 - 2*0.008; gap > fused.InternalVoxel {
		t.Fatalf("the ribbons are %.4g m apart, more than the fused voxel of %.4g m", gap, fused.InternalVoxel)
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
	if b, nm := scenesculpt.CountOpenEdges(m.Indices); b > 0 || nm > 0 {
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
		pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		if len(pieces) != 2 || pieces[0].Tag != 0 || pieces[1].Tag != 1 {
			t.Fatalf("resolution %d: got %d surfaces, want the main one and the feather's shell", res, len(pieces))
		}
		if !meshesEqual(pieces[0].Mesh, body) {
			t.Errorf("resolution %d: the main surface differs from the body sculpted alone", res)
		}
		sh := f.Shells[0].Field
		if sh.Res != res {
			t.Errorf("the shell samples at resolution %d, want %d", sh.Res, res)
		}
		// The feather is 0.3 m long, padded by about a tenth on each side.
		if want := 0.3 / float64(res); sh.InternalVoxel < want || sh.InternalVoxel > 1.5*want {
			t.Errorf("resolution %d: the shell's voxel is %.4g m, want about %.4g", res, sh.InternalVoxel, want)
		}
		tris[k] = len(pieces[1].Mesh.Indices) / 3
	}
	if tris[1] < 3*tris[0] {
		t.Errorf("the feather has %d triangles at resolution 128 and %d at 64, want about four times as many", tris[1], tris[0])
	}

	// Mirrored, the shell samples the feather on one side only and reflects it: the same voxel and twice the triangles.
	mf := compileShellDoc(t, featherDoc(64, true))
	pieces, _, err := mf.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	one := compileShellDoc(t, featherDoc(64, false)).Shells[0].Field.InternalVoxel
	if v := mf.Shells[0].Field.InternalVoxel; v != one {
		t.Errorf("the mirrored feather's voxel is %.4g m, want the one side's %.4g", v, one)
	}
	if got := len(pieces[1].Mesh.Indices) / 3; got != 2*tris[0] {
		t.Errorf("the mirrored feather has %d triangles, want twice %d", got, tris[0])
	}
	if n := meshComponents(pieces[1].Mesh); n != 2 {
		t.Errorf("the mirrored feather has %d surfaces, want 2", n)
	}
	if b, nm := scenesculpt.CountOpenEdges(pieces[1].Mesh.Indices); b > 0 || nm > 0 {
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
func buildShellScene(t *testing.T, src string) (*sceneclothedit1.Scene, *sceneclothedit2.SculptField) {
	t.Helper()
	f := compileShellDoc(t, src)
	sc, _, err := scenefloristry.BuildSculptShellScene("wing", f, scenesculpt.SculptSurfaceOptions{Smooth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{UnwrapUV: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := sceneclinic.PaintSculpt(sc, f, math3d.Mat4Identity(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := scenesubway.SkinSculpt(sc, f, math3d.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	return sc, f
}

// TestSculptShellColoursAndBones checks that a shell's vertices take colour and bone weights from its own members and the paints that touch it only, so the feather stays blue (or the green of its painted tip) and bound to its bone all the way into the body, and the body stays red and bound to its own, while the fused feather blends with the body where they meet.
func TestSculptShellColoursAndBones(t *testing.T) {
	red := float32(scenesculpt.SrgbByteToLinear(0xc0))
	low := float32(scenesculpt.SrgbByteToLinear(0x20))
	sc, _ := buildShellScene(t, wingDoc(", surface: separate, resolution: 96"))
	d := sc.Built.Drawables[0]
	if len(d.Parts) != 1 || len(sc.SculptShellTags) != 1 {
		t.Fatalf("got %d parts and %d tag lists, want one of each", len(d.Parts), len(sc.SculptShellTags))
	}
	p := &d.Parts[0]
	tags := sc.SculptShellTags[0]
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
		if c := f.BlendColorAt(w, float64(v.X), float64(v.Y), float64(v.Z)); c[0] > float64(low)+1e-3 && c[0] < float64(red)-1e-3 {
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
	if len(a.Shells) != 0 || len(b.Shells) != 0 {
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

// TestSculptShellTriangleBudget checks that the triangles budget is shared by the surfaces by their ShareWeight, each decimated on its own, and that a separate shell is smoothed only by its group's smooth.
func TestSculptShellTriangleBudget(t *testing.T) {
	f := compileShellDoc(t, featherDoc(96, false))
	pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	sampled := [2]int{len(pieces[0].Mesh.Indices) / 3, len(pieces[1].Mesh.Indices) / 3}
	total := sampled[0] + sampled[1]
	sc, surf, err := scenefloristry.BuildSculptShellScene("feather", f, scenesculpt.SculptSurfaceOptions{Smooth: 2, TargetTriangles: total / 4})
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
	weights := [2]float64{scenefloristry.ShareWeight(pieces[0].Mesh), scenefloristry.ShareWeight(pieces[1].Mesh)}
	want := int(float64(total/4) * weights[1] / (weights[0] + weights[1]))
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
	if b, nm := scenesculpt.CountOpenEdges(m.Indices); b > 0 || nm > 0 {
		t.Errorf("the decimated mesh has %d boundary and %d non-manifold edges", b, nm)
	}
	if n := meshComponents(m); n != 2 {
		t.Errorf("the decimated mesh has %d surfaces, want the body and the feather", n)
	}

	// Without a budget, the shell keeps the vertices it was extracted with unless its group smooths it.
	sc, _, err = scenefloristry.BuildSculptShellScene("feather", f, scenesculpt.SculptSurfaceOptions{Smooth: 2})
	if err != nil {
		t.Fatal(err)
	}
	m = sc.Built.Drawables[0].Parts[0].Mesh
	shell := m.Positions[len(m.Positions)-len(pieces[1].Mesh.Positions):]
	for i, v := range pieces[1].Mesh.Positions {
		if shell[i] != v {
			t.Fatalf("the unsmoothed shell's vertex %d moved from %v to %v", i, v, shell[i])
		}
	}
	smoothed := compileShellDoc(t, strings.Replace(featherDoc(96, false), "resolution: 96}", "resolution: 96, smooth: 3}", 1))
	sc, _, err = scenefloristry.BuildSculptShellScene("feather", smoothed, scenesculpt.SculptSurfaceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	m = sc.Built.Drawables[0].Parts[0].Mesh
	shell = m.Positions[len(m.Positions)-len(pieces[1].Mesh.Positions):]
	moved := 0
	for i, v := range pieces[1].Mesh.Positions {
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
		for _, d := range sceneclothedit2.SculptThinDiagnostics("f.sculpt.yaml", []byte(tc.src), f) {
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
	sc, surf, err := scenefloristry.BuildSculptShellScene("hole", f, scenesculpt.SculptSurfaceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Built.Drawables[0].Parts[0].Mesh.Indices) == 0 {
		t.Fatal("the body was not built")
	}
	ds := scenesculpt.SculptShellDiagnostics("f.sculpt.yaml", []byte(src), surf.Shells)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptShellEmpty || ds[0].Field != "groups[0]" || ds[0].Line != 4 {
		t.Fatalf("got %+v, want one sculpt-shell-empty on groups[0] at line 4", ds)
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
	shell := sep.SurfaceField(1)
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

// TestSculptShellBudgetSmallShells checks that many small shells sampled finely do not starve the main surface of the triangles budget: the body keeps about its share, where a split by sampled triangles would leave it a fraction of that.
func TestSculptShellBudgetSmallShells(t *testing.T) {
	var b strings.Builder
	b.WriteString("version: 1\nresolution: 48\ngroups:\n  - {name: scales, surface: separate, shells: member, resolution: 96}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n")
	for k := range 12 {
		a := float64(k) * math.Pi / 6
		fmt.Fprintf(&b, "  - {shape: sphere, pos: [%g, 0.32, %g], radius: 0.02, group: scales}\n", 0.1*math.Cos(a), 0.1*math.Sin(a))
	}
	f := compileShellDoc(t, b.String())
	pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	total, weight := 0, 0.0
	for _, pc := range pieces {
		total += len(pc.Mesh.Indices) / 3
		weight += scenefloristry.ShareWeight(pc.Mesh)
	}
	mainTris := len(pieces[0].Mesh.Indices) / 3
	if mainTris*2 > total {
		t.Fatalf("the body samples %d of %d triangles; the scales should sample most", mainTris, total)
	}
	budget := mainTris / 2
	_, surf, err := scenefloristry.BuildSculptShellScene("scaly", f, scenesculpt.SculptSurfaceOptions{TargetTriangles: budget})
	if err != nil {
		t.Fatal(err)
	}
	want := float64(budget) * scenefloristry.ShareWeight(pieces[0].Mesh) / weight
	if got := float64(surf.Main.Triangles); math.Abs(got-want) > 0.1*want {
		t.Errorf("the body keeps %v triangles, want about %v, its share of the budget", got, want)
	}
	for _, sh := range surf.Shells {
		if sh.Triangles < scenesculpt.SculptMinShellTriangles || sh.Triangles > sh.SampledTriangles {
			t.Errorf("shell %s keeps %d of %d triangles", sh.Member, sh.Triangles, sh.SampledTriangles)
		}
		if sh.Area <= 0 {
			t.Errorf("shell %s reports area %v", sh.Member, sh.Area)
		}
	}
}

// TestSculptShellBudgetRoundParts checks that a small ring gets more of the triangles budget than its area alone gives it, without starving the body.
func TestSculptShellBudgetRoundParts(t *testing.T) {
	f := compileShellDoc(t, `version: 1
resolution: 64
groups:
  - {name: ring, surface: separate, resolution: 48}
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}
  - {shape: torus, pos: [0, 0.4, 0], radius: 0.03, tubeRadius: 0.006, group: ring}
`)
	pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	const budget = 4000
	_, surf, err := scenefloristry.BuildSculptShellScene("ring", f, scenesculpt.SculptSurfaceOptions{TargetTriangles: budget})
	if err != nil {
		t.Fatal(err)
	}
	a := [2]float64{scenesculpt.MeshArea(pieces[0].Mesh), scenesculpt.MeshArea(pieces[1].Mesh)}
	byArea := budget * a[1] / (a[0] + a[1])
	if got := float64(surf.Shells[0].Triangles); got < 3*byArea || got > 0.2*budget {
		t.Errorf("the ring keeps %v triangles, want at least three times the %.0f its area gives it and at most a fifth of the budget", got, byArea)
	}
}

// serialShells is polygonizeShells as it ran before it went parallel: each surface extracted in turn with what the ones before it left.
func serialShells(f *sceneclothedit2.SculptField, maxTris int) ([]scenesculpt.SculptPiece, scenesculpt.SculptExtraction, error) {
	var out []scenesculpt.SculptPiece
	ext := scenesculpt.SculptExtraction{SharpFeatures: make([]int, len(f.Sharp))}
	used := 0
	if !f.NoMain {
		m, _, e, err := f.Extract(maxTris)
		if err != nil {
			return nil, ext, err
		}
		ext.Add(e)
		out = append(out, scenesculpt.SculptPiece{Tag: 0, Mesh: m})
		used += len(m.Indices) / 3
	}
	for k := range f.Shells {
		sh := &f.Shells[k]
		budget := maxTris - used
		if sh.Mirror >= 0 {
			budget /= 2
		}
		if est := scenesculptgrid.NewSculptGrid(sh.Field).SampledTriangles(); est > budget && used > 0 {
			return nil, ext, f.SharedLimitErr(int32(k+1), est, sh.Mirror >= 0, maxTris, out)
		}
		m, _, e, err := sh.Field.Extract(budget)
		if errors.Is(err, scenesculpt.ErrSculptEmpty) || errors.Is(err, scenesculpt.ErrSculptNoTriangles) {
			m, e, err = render3d.Mesh{}, scenesculpt.SculptExtraction{}, nil
		}
		if err != nil {
			return nil, ext, err
		}
		if sh.Mirror >= 0 && len(m.Indices) > 0 {
			m = scenesculpt.WithReflection(m, sh.Mirror)
			ext.Add(e)
		}
		ext.Add(e)
		out = append(out, scenesculpt.SculptPiece{Tag: int32(k + 1), Mesh: m})
		used += len(m.Indices) / 3
	}
	if used == 0 {
		return nil, ext, scenesculpt.ErrSculptEmpty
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
	want, wantExt, err := serialShells(f, scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		got, gotExt, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) || fmt.Sprint(gotExt) != fmt.Sprint(wantExt) {
			t.Fatalf("%d pieces and %+v, serial %d and %+v", len(got), gotExt, len(want), wantExt)
		}
		for k := range got {
			if got[k].Tag != want[k].Tag || !meshesEqual(got[k].Mesh, want[k].Mesh) {
				t.Fatalf("piece %d (tag %d) differs from the serial extraction", k, got[k].Tag)
			}
		}
	}
	total := 0
	for _, pc := range want {
		total += len(pc.Mesh.Indices) / 3
	}
	// A limit that runs out at the main surface, within the shells, and just short of the last one each fails where the serial extraction does, with its message.
	for _, limit := range []int{100, len(want[0].Mesh.Indices)/3 + 50, total - 10, total - 1} {
		_, _, gotErr := f.PolygonizeShells(limit)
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
	pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	n := func(k int) int { return len(pieces[k].Mesh.Indices) / 3 }
	limit := n(0) + n(1) + n(2)/2
	_, _, err = f.PolygonizeShells(limit)
	fe, ok := err.(*scenesculpt.SculptFieldError)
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
	if _, _, err := later.PolygonizeShells(limit); fmt.Sprint(err) != fmt.Sprint(fe) {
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
	if _, _, err := compileShellDoc(t, src(fit, false)).PolygonizeShells(limit); err != nil {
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
		wing := compileShellDoc(t, doc(", surface: separate, resolution: 96")).Shells[0].Field
		for _, blend := range []bool{true, false} {
			group := ", surface: separate, resolution: 96"
			if blend {
				group += ", blend: true"
			}
			f := compileShellDoc(t, doc(group))
			if got := f.Shells[0].Field.Clip != 0; got != blend {
				t.Fatalf("%sblend %v: the shell is cut: %v", mirror, blend, got)
			}
			pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
			if err != nil {
				t.Fatalf("%sblend %v: %v", mirror, blend, err)
			}
			shell := pieces[1].Mesh
			if len(shell.Indices) == 0 {
				t.Fatalf("%sblend %v: the shell extracted no surface", mirror, blend)
			}
			tol := 0.3 * f.Shells[0].Field.InternalVoxel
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

// TestSweptTubes checks that a lock whose end is thinner than its group's grid comes out in one piece with no holes, out to a point at its end and close to the tube's surface all along, and that a tube the grid holds and a ribbon that stays wide to its end stay as they were.
func TestSweptTubes(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
resolution: 32
groups:
  - {name: hair, surface: separate, shells: member, resolution: 48}
  - {name: rope, surface: separate, shells: member, resolution: 48}
  - {name: bow, surface: separate, shells: member, resolution: 48}
  - {name: claw, surface: separate, shells: member, resolution: 48}
primitives:
  - {shape: sphere, radius: 0.1}
  - {name: thin, shape: tube, group: hair, points: [{pos: [0.3, 0.5, 0], radius: 0.02, width: 0.03}, {pos: [0.34, 0.2, 0.03], radius: 0.012, width: 0.02}, {pos: [0.4, 0, 0.1], radius: 0.002, width: 0.004}]}
  - {name: thick, shape: tube, group: rope, points: [{pos: [-0.3, 0.5, 0], radius: 0.03}, {pos: [-0.3, 0, 0], radius: 0.03}]}
  - {name: ribbon, shape: tube, group: bow, points: [{pos: [0, 0.5, 0.3], radius: 0.002, width: 0.03}, {pos: [0.03, 0, 0.33], radius: 0.002, width: 0.03}]}
  - {name: hook, shape: tube, group: claw, points: [{pos: [0, 0.5, -0.3], radius: 0.06}, {pos: [0, 0.3, -0.3], radius: 0.06}, {pos: [0.02, 0.29, -0.3], radius: 0.05}, {pos: [0.05, 0.5, -0.3], radius: 0.012}, {pos: [0.3, 0.9, -0.2], radius: 0.003}, {pos: [0.5, 1.1, -0.1], radius: 0.002}]}
`)
	pieces, _, err := f.PolygonizeFittedShellsCtx(t.Context(), scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	count := func(m render3d.Mesh) (shells, euler int, low float32) {
		ids := map[math3d.Vec3]int32{}
		var pos [][3]float64
		var tris [][3]int32
		low = 1
		for i := 0; i < len(m.Indices); i += 3 {
			var tri [3]int32
			for k := range 3 {
				p := m.Positions[m.Indices[i+k]]
				id, ok := ids[p]
				if !ok {
					id = int32(len(pos))
					ids[p], pos = id, append(pos, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
				}
				tri[k], low = id, min(low, p.Y)
			}
			tris = append(tris, tri)
		}
		all, _ := scenetopology.WeldShells(pos, tris)
		return len(all), len(pos) - len(tris)/2, low
	}
	grid, _, _, err := f.Shells[0].Field.Extract(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	if n, e, _ := count(grid); n == 1 && e == 2 {
		t.Fatal("the thin end does not break at the group's resolution, so this tests nothing")
	}
	for k, want := range []bool{false, true, false, false, false} {
		if got := pieces[k].Gridded > 0; got != want {
			t.Errorf("piece %d is swept: %v, want %v", k, got, want)
		}
	}
	if n, want := pieces[1].Gridded, len(grid.Indices)/3; n < want*3/4 || n > want*4/3 {
		t.Errorf("a grid would take %d triangles for the thin tube, want about %d", n, want)
	}
	// The sweep cuts the corner of a tube that folds back on itself, so the grid draws that one, and its thin end breaks there.
	swept, err := f.BrokenTubesCtx(t.Context(), pieces)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(swept, []bool{false, false, false, false, true}) {
		t.Fatalf("the broken tubes are %v, want the folded one", swept)
	}
	for _, tris := range []int{150, 300, 1000} {
		m := f.SweepTube(&pieces[1], tris)
		if got := len(m.Indices) / 3; got > tris || got < tris/2 {
			t.Errorf("%d triangles for %d", got, tris)
		}
		if n, e, low := count(m); n != 1 || e != 2 || low > 0.005 {
			t.Errorf("the thin tube has %d pieces and Euler number %d and ends at height %.3f, want one whole piece to 0", n, e, low)
		}
		if scenesculpt.MeshArea(m) <= 0 || volume(m) <= 0 {
			t.Error("the thin tube is inside out")
		}
		// Its end is a point, not a peg.
		lowest := slices.MinFunc(m.Positions, func(a, b math3d.Vec3) int { return cmp.Compare(a.Y, b.Y) })
		tube := &f.Prims[f.Shells[pieces[1].Tag-1].Member]
		for _, p := range m.Positions {
			if d := p.Sub(lowest); d.Y < 0.0005 && d.X*d.X+d.Z*d.Z > 0.003*0.003 {
				t.Errorf("the thin tube is %.4f m wide at its very end", math.Hypot(float64(d.X), float64(d.Z)))
			}
			if d := scenesculpt.EvalPrim(tube, float64(p.X), float64(p.Y), float64(p.Z)); d > 0.002 || d < -0.002 && p.Y > 0.15 {
				t.Errorf("a corner of the thin tube at %v lies %.4f m off its surface", p, d)
			}
		}
	}
}

// TestSweptLocksHoldTheirShape checks that locks swept in the few triangles they ship in lie about as close to their own surface as the grid's mesh decimated to as many, and look the same beside a neighbour that takes most of what a sculpt may sample.
func TestSweptLocksHoldTheirShape(t *testing.T) {
	const head = `version: 1
resolution: 32
groups:
  - {name: hair, surface: separate, shells: member, resolution: 192}
primitives:
  - {shape: sphere, radius: 0.1}
`
	for _, c := range []struct{ name, tube string }{
		{"crescent", "section: crescent, edge: .4, points: [{pos: [.3,1.68,-.54], radius: .03, width: .06}, {pos: [.418,1.489,-.56], radius: .028, width: .055}, {pos: [.477,1.262,-.646], radius: .018, width: .035}, {pos: [.482,1,-.638], radius: .003, width: .003}]"},
		{"round", "points: [{pos: [.3,.6,0], radius: .03}, {pos: [.36,.4,.05], radius: .024}, {pos: [.3,.2,.1], radius: .014}, {pos: [.4,0,.1], radius: .002}]"},
		{"lens", "section: lens, edge: .3, points: [{pos: [.3,.6,0], radius: .012, width: .05}, {pos: [.4,.3,.1], radius: .01, width: .04}, {pos: [.3,0,.2], radius: .002, width: .004}]"},
		{"thin", "points: [{pos: [.3,1,0], radius: .012, width: .02}, {pos: [.34,.6,.05], radius: .008, width: .014}, {pos: [.3,.3,.1], radius: .003, width: .004}, {pos: [.4,0,.1], radius: .0008}]"},
		{"curl", "points: [{pos: [.3,.6,0], radius: .025}, {pos: [.3,.4,0], radius: .024}, {pos: [.38,.3,0], radius: .02}, {pos: [.46,.38,0], radius: .014}, {pos: [.4,.46,0], radius: .004}]"},
	} {
		f := compileSculptYAML(t, head+"  - {name: lock, shape: tube, group: hair, "+c.tube+"}\n")
		tube, field := &f.Prims[f.Shells[0].Member], f.Shells[0].Field
		grid, _, _, err := field.Extract(scenesculpt.SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		at := func(p math3d.Vec3) float64 {
			return scenesculpt.EvalPrim(tube, float64(p.X), float64(p.Y), float64(p.Z))
		}
		// off is how far the middles of m's triangles lie off the tube, by area, and at most.
		off := func(m render3d.Mesh) (mean, worst float64) {
			var area float64
			for i := 0; i < len(m.Indices); i += 3 {
				a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
				mid, face := a.Add(b).Add(c).Scale(1.0/3), b.Sub(a).Cross(c.Sub(a))
				w, d := float64(face.Len()), math.Abs(at(mid))
				mean, area, worst = mean+w*d, area+w, max(worst, d)
			}
			return mean / area, worst
		}
		pieces, _, err := f.PolygonizeFittedShellsCtx(t.Context(), scenesculpt.SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		if pieces[1].Gridded == 0 {
			_, off := tube.Skin()
			t.Errorf("%s: takes the grid of %.2g m, its skin is %.2g m off", c.name, field.InternalVoxel, off)
			continue
		}
		t.Logf("%s: %d turned in the skin", c.name, f.TurnedOver(1, pieces[1].Mesh))
		for i, m := 0, pieces[1].Mesh; i < len(m.Indices); i += 3 {
			if t3 := m.Indices[i : i+3]; f.TurnedOver(1, render3d.Mesh{Positions: m.Positions, Indices: t3}) > 0 {
				t.Logf("sculpt_shell_test.go DBGT %d of %d: %v of %d at %.5f %.5f %.5f", i/3, len(m.Indices)/3, t3, len(m.Positions), m.Positions[t3[0]], m.Positions[t3[1]], m.Positions[t3[2]])
			}
		}
		// cut is how deep a notch m has in the two lines along the tube that are its outline, short of its ends.
		var rim []math3d.Vec3
		first := 0
		if len(pieces[1].Mesh.Positions)%40 == 2 {
			// The middles of both ends are corners here, the first of them before the rings; a bent section has none at its first end.
			first = 1
		}
		rings := len(pieces[1].Mesh.Positions) / 40
		for i := rings / 10; i < rings*9/10; i++ {
			rim = append(rim, pieces[1].Mesh.Positions[first+40*i], pieces[1].Mesh.Positions[first+40*i+20])
		}
		cut := func(m render3d.Mesh) float64 {
			vec := func(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
			worst := 0.0
			for _, r := range rim {
				near := math.Inf(1)
				for i := 0; i < len(m.Indices); i += 3 {
					near = min(near, scenelod.PointTriangleDist(vec(r), vec(m.Positions[m.Indices[i]]), vec(m.Positions[m.Indices[i+1]]), vec(m.Positions[m.Indices[i+2]])))
				}
				worst = max(worst, near)
			}
			return worst
		}
		for _, tris := range []int{140, 300, 1000, 4000} {
			ws := sceneclothedit2.WrapSculptAsScene("lock", []scenemodel.Part{{Mesh: grid}})
			if _, err := scenemeshops.ApplyMeshModifiersCtx(t.Context(), ws.Built, scenemesh.MeshProcessOptions{TargetTriangles: tris}); err != nil {
				t.Fatal(err)
			}
			mine := scenefloristry.ThinSkin(f, &pieces[1], tris)
			if n := len(mine.Indices) / 3; n > tris || n < tris*3/4 {
				t.Errorf("%s: %d triangles for %d", c.name, n, tris)
			}
			mean, worst := off(mine)
			turned := f.TurnedOver(1, mine)
			laid := ws.Built.Drawables[0].Parts[0].Mesh
			gridMean, gridWorst := off(laid)
			gridTurned := f.TurnedOver(1, laid)
			dark, gridDark := litFromBehind(mine), litFromBehind(laid)
			notch, gridNotch := cut(mine), cut(laid)
			t.Logf("%s in %d triangles: its rims are cut by %.2g m, the grid's by %.2g", c.name, tris, notch, gridNotch)
			if notch > max(gridNotch, 2e-4) {
				t.Errorf("%s in %d triangles: its rims are cut by %.2g m, the grid's by %.2g", c.name, tris, notch, gridNotch)
			}
			t.Logf("%s in %d triangles: %.2g m off, %.2g at most, %d turned, %d lit from behind; the grid's %.2g, %.2g, %d and %d", c.name, tris, mean, worst, turned, dark, gridMean, gridWorst, gridTurned, gridDark)
			// Where a thin end comes down to a sheet of a few triangles, no normal suits both of its sides.
			if 4*dark > gridDark {
				t.Errorf("%s in %d triangles: %d of them are lit from behind, %d of the grid's", c.name, tris, dark, gridDark)
			}
			// What is left of a few thousand triangles is a fraction of a millimetre either way.
			if mean > max(1.1*gridMean, 1.5e-4) || worst > 1.1*gridWorst || turned > gridTurned {
				t.Errorf("%s in %d triangles lies %.2g m off its surface, %.2g at most, with %d triangles turned over; the grid's mesh %.2g, %.2g and %d", c.name, tris, mean, worst, turned, gridMean, gridWorst, gridTurned)
			}
		}
	}
}

// litFromBehind is how many triangles of m a normal at one of their corners faces away from.
func litFromBehind(m render3d.Mesh) int {
	n := 0
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		face := m.Positions[b].Sub(m.Positions[a]).Cross(m.Positions[c].Sub(m.Positions[a]))
		if min(face.Dot(m.Normals[a]), face.Dot(m.Normals[b]), face.Dot(m.Normals[c])) < 0 {
			n++
		}
	}
	return n
}

// volume is six times the signed volume of m.
func volume(m render3d.Mesh) float64 {
	v := 0.0
	for i := 0; i < len(m.Indices); i += 3 {
		v += float64(m.Positions[m.Indices[i]].Dot(m.Positions[m.Indices[i+1]].Cross(m.Positions[m.Indices[i+2]])))
	}
	return v
}
