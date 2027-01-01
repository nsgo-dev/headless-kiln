package authormorph

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rgnTestGridBox is a closed box from -h to h on each axis whose six sides are each cut into s by s unit quads, with each side's vertices split from its neighbours' as an imported mesh with hard edges has them.
func rgnTestGridBox(s int) render3d.Mesh {
	h := float32(s) / 2
	type side struct{ o, u, v, n math3d.Vec3 }
	sides := []side{
		{math3d.Vec3{X: -h, Y: h, Z: h}, math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{X: -h, Y: -h, Z: -h}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: -1}},
		{math3d.Vec3{X: -h, Y: -h, Z: h}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{X: h, Y: -h, Z: -h}, math3d.Vec3{X: -1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: -1}},
		{math3d.Vec3{X: h, Y: -h, Z: h}, math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}},
		{math3d.Vec3{X: -h, Y: -h, Z: -h}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{X: -1}},
	}
	var m render3d.Mesh
	for _, sd := range sides {
		base := uint32(len(m.Positions))
		for j := 0; j <= s; j++ {
			for i := 0; i <= s; i++ {
				m.Positions = append(m.Positions, sd.o.Add(sd.u.Scale(float32(i))).Add(sd.v.Scale(float32(j))))
				m.Normals = append(m.Normals, sd.n)
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(i) / float32(s), Y: float32(j) / float32(s)})
			}
		}
		row := uint32(s + 1)
		for j := range uint32(s) {
			for i := range uint32(s) {
				a := base + j*row + i
				m.Indices = append(m.Indices, a, a+1, a+row+1, a, a+row+1, a+row)
			}
		}
	}
	return m
}

func rgnTestBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	d := &scenemodel.Drawable{Node: node, Object: "box"}
	for i, m := range meshes {
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: m, MeshID: uint32(i), MaterialID: uint32(i), Material: scenemodel.Material{Name: "m", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}}})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(meshes),
		Materials: len(meshes),
	}
}

// rgnTestOpenEdges welds the mesh by position and counts edges that are not closed: used a different number of times in each direction, or, when manifold is set, more than once in a direction.
func rgnTestOpenEdges(t *testing.T, m render3d.Mesh, manifold bool) int {
	t.Helper()
	type key [3]int64
	ids := map[key]int{}
	id := func(v math3d.Vec3) int {
		k := key{int64(math.Round(float64(v.X) * 1e5)), int64(math.Round(float64(v.Y) * 1e5)), int64(math.Round(float64(v.Z) * 1e5))}
		if i, ok := ids[k]; ok {
			return i
		}
		ids[k] = len(ids)
		return ids[k]
	}
	directed := map[[2]int]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		w := [3]int{id(m.Positions[m.Indices[i]]), id(m.Positions[m.Indices[i+1]]), id(m.Positions[m.Indices[i+2]])}
		for e := range 3 {
			directed[[2]int{w[e], w[(e+1)%3]}]++
		}
	}
	open := 0
	for e, n := range directed {
		if n != directed[[2]int{e[1], e[0]}] || (manifold && n != 1) {
			open++
		}
	}
	return open
}

func rgnTestSelect(t *testing.T, m render3d.Mesh, spec string) []bool {
	t.Helper()
	sel, err := ParseFaceSelector(spec)
	if err != nil {
		t.Fatalf("parse %q: %v", spec, err)
	}
	p := rgnNewPart(rgnTestBuilt(m).Drawables[0], 0, &m, nil, nil, 0, false)
	topo, err := rgnBuildTopo([]*rgnPart{p}, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1})
	if err != nil {
		t.Fatalf("select %q: %v", spec, err)
	}
	out := make([]bool, len(topo.comp))
	for i, c := range topo.comp {
		out[i] = c >= 0
	}
	return out
}

func rgnTestCount(sel []bool) int {
	n := 0
	for _, v := range sel {
		if v {
			n++
		}
	}
	return n
}

const rgnTestPatch = "box:-1.5,2.4,-1.5,1.5,2.6,1.5"

func TestFaceSelectorsPickExpectedFaces(t *testing.T) {
	m := rgnTestGridBox(5)
	cases := []struct {
		spec string
		want int
	}{
		{"all", 300},
		{"normal:0,1,0", 50},
		{"normal:0,1,0,100", 250},
		{"!normal:0,1,0", 250},
		{"normal:0,1,0|normal:0,-1,0", 100},
		{"normal:0,1,0 & " + rgnTestPatch, 18},
		{rgnTestPatch, 18},
		{"sphere:0,2.5,0,0.8", 2},
		{"connected:0.2,2.5,0.1", 50},
		{"connected:0.2,2.5,0.1,95", 300},
		{"material:0", 300},
		{"material:1", 0},
	}
	for _, c := range cases {
		if got := rgnTestCount(rgnTestSelect(t, m, c.spec)); got != c.want {
			t.Errorf("%s: selected %d faces, want %d", c.spec, got, c.want)
		}
	}
	tris := minsExtractTriangles(&m)
	sel := rgnTestSelect(t, m, rgnTestPatch)
	for i, on := range sel {
		if !on {
			continue
		}
		for _, v := range tris[i] {
			p := m.Positions[v]
			if p.Y != 2.5 || math.Abs(float64(p.X)) > 1.5 || math.Abs(float64(p.Z)) > 1.5 {
				t.Fatalf("box selector picked triangle %d with corner %v outside the patch", i, p)
			}
		}
	}
}

func TestFaceSelectorGroupAndErrors(t *testing.T) {
	m := rgnTestGridBox(4)
	b := rgnTestBuilt(m)
	vc := make([]math3d.Vec4, len(m.Positions))
	for i, p := range m.Positions {
		if p.X > 0 {
			vc[i] = math3d.Vec4{X: 1, W: 1}
		} else {
			vc[i] = math3d.Vec4{W: 1}
		}
	}
	b.Drawables[0].Parts[0].VertexColors = vc
	sel, err := ParseFaceSelector("color:r")
	if err != nil {
		t.Fatal(err)
	}
	p := &b.Drawables[0].Parts[0]
	rp := rgnNewPart(b.Drawables[0], 0, &p.Mesh, &p.VertexColors, &p.Skin, 0, false)
	topo, err := rgnBuildTopo([]*rgnPart{rp}, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for i, tri := range rp.tris {
		on := 0
		for _, v := range tri {
			if m.Positions[v].X > 0 {
				on++
			}
		}
		exp := on >= 2
		if exp {
			want++
		}
		if (topo.comp[i] >= 0) != exp {
			t.Fatalf("triangle %d: selected %v, want %v", i, topo.comp[i] >= 0, exp)
		}
	}
	if want == 0 {
		t.Fatal("test mesh has no group faces")
	}
	sel, _ = ParseFaceSelector("joint:Spine")
	if _, err := rgnBuildTopo([]*rgnPart{rp}, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1}); err == nil {
		t.Fatal("missing joint group: want an error")
	}
	for _, bad := range []string{"", "normal:0,0,0", "normal:0,1", "box:1,0,0,0,1,1", "sphere:0,0,0,0", "material:-1", "group:joint:Spine", "joint:", "color:x", "connected:0,0,0,200", "cone:1", "all:1", "normal:0,1,0&"} {
		if _, err := ParseFaceSelector(bad); err == nil {
			t.Errorf("ParseFaceSelector(%q): want an error", bad)
		}
	}
}

func TestRegionExtrudePatchAddsOnlyOutlineWalls(t *testing.T) {
	sel, _ := ParseFaceSelector(rgnTestPatch)
	b := rgnTestBuilt(rgnTestGridBox(5))
	if open := rgnTestOpenEdges(t, b.Drawables[0].Parts[0].Mesh, true); open != 0 {
		t.Fatalf("test box has %d open edges", open)
	}
	rep, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.FacesSelected != 18 || rep.Regions != 1 || rep.BoundaryEdges != 12 {
		t.Fatalf("report %+v: want 18 faces in 1 region with 12 outline edges", rep)
	}
	if rep.TrianglesBefore != 300 || rep.TrianglesAfter != 300+12*2 {
		t.Fatalf("triangles %d -> %d, want 300 -> 324", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	m := b.Drawables[0].Parts[0].Mesh
	if open := rgnTestOpenEdges(t, m, true); open != 0 {
		t.Fatalf("extruded box has %d open edges, want watertight", open)
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	if math.Abs(rep.BoundsMax[1]-3.5) > 1e-5 {
		t.Fatalf("bounds max y %v, want 3.5", rep.BoundsMax[1])
	}
	raised := 0
	for _, p := range m.Positions {
		if math.Abs(float64(p.Y)-3.5) < 1e-5 {
			raised++
			if math.Abs(float64(p.X)) > 1.5+1e-5 || math.Abs(float64(p.Z)) > 1.5+1e-5 {
				t.Fatalf("raised vertex %v outside the patch", p)
			}
		}
	}
	if raised == 0 {
		t.Fatal("no vertex was raised")
	}

	ind := rgnTestBuilt(rgnTestGridBox(5))
	irep, err := RegionEditBuilt(ind, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1, Individual: true})
	if err != nil {
		t.Fatal(err)
	}
	if irep.Regions != 18 || irep.BoundaryEdges != 54 || irep.TrianglesAfter != 300+54*2 {
		t.Fatalf("individual report %+v: want 18 regions, 54 walls, 408 triangles", irep)
	}
	if open := rgnTestOpenEdges(t, ind.Drawables[0].Parts[0].Mesh, false); open != 0 {
		t.Fatalf("individually extruded box has %d open edges", open)
	}
}

func TestRegionExtrudeClosedSelectionInflates(t *testing.T) {
	b := rgnTestBuilt(rgnTestGridBox(2))
	rep, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionExtrude, Depth: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BoundaryEdges != 0 || rep.TrianglesAfter != rep.TrianglesBefore {
		t.Fatalf("closed selection report %+v: want no walls", rep)
	}
	if open := rgnTestOpenEdges(t, b.Drawables[0].Parts[0].Mesh, true); open != 0 {
		t.Fatalf("inflated box has %d open edges", open)
	}
	if rep.BoundsMax[1] <= 1 {
		t.Fatalf("bounds max y %v: want the box to grow", rep.BoundsMax[1])
	}
}

func TestRegionInsetKeepsOuterBoundary(t *testing.T) {
	sel, _ := ParseFaceSelector(rgnTestPatch)
	for _, depth := range []float64{0, -0.3} {
		b := rgnTestBuilt(rgnTestGridBox(5))
		rep, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionInset, Faces: sel, Width: 0.25, Depth: depth})
		if err != nil {
			t.Fatal(err)
		}
		if rep.BoundaryEdges != 12 || rep.TrianglesAfter != 300+24 {
			t.Fatalf("depth %v: report %+v: want 12 ring quads, 324 triangles", depth, rep)
		}
		m := b.Drawables[0].Parts[0].Mesh
		if open := rgnTestOpenEdges(t, m, true); open != 0 {
			t.Fatalf("depth %v: inset box has %d open edges", depth, open)
		}
		// The outer outline corners stay where they were and the inner patch shrinks to 1.25.
		var outer, inner int
		for _, p := range m.Positions {
			ax, az := math.Abs(float64(p.X)), math.Abs(float64(p.Z))
			if math.Abs(float64(p.Y)-2.5) < 1e-5 && math.Abs(ax-1.5) < 1e-5 && math.Abs(az-1.5) < 1e-5 {
				outer++
			}
			if math.Abs(float64(p.Y)-(2.5+depth)) < 1e-5 && math.Abs(ax-1.25) < 1e-5 && math.Abs(az-1.25) < 1e-5 {
				inner++
			}
		}
		if outer == 0 || inner == 0 {
			t.Fatalf("depth %v: outer corners %d, inner corners %d: want both", depth, outer, inner)
		}
		top := 0
		for _, p := range m.Positions {
			if math.Abs(float64(p.Y)-(2.5+depth)) < 1e-5 && depth != 0 {
				top++
				if math.Abs(float64(p.X)) > 1.25+1e-5 || math.Abs(float64(p.Z)) > 1.25+1e-5 {
					t.Fatalf("depth %v: inset vertex %v outside the shrunk patch", depth, p)
				}
			}
		}
		if depth != 0 && top == 0 {
			t.Fatalf("depth %v: no vertex moved to the inset depth", depth)
		}
	}
	open := rgnTestBuilt(rgnTestGridBox(5))
	rep, err := RegionEditBuilt(open, RegionEditOptions{Operation: RegionInset, Faces: sel, Width: 0.25, OpenInner: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesAfter != 300-18+24 {
		t.Fatalf("open inner triangles %d, want %d", rep.TrianglesAfter, 300-18+24)
	}
}

func TestRegionEditDeterministic(t *testing.T) {
	sel, _ := ParseFaceSelector("connected:0,2,0|" + rgnTestPatch)
	run := func(opts RegionEditOptions) []render3d.Mesh {
		b := rgnTestBuilt(rgnTestGridBox(4), rgnTestGridBox(3))
		opts.Faces = sel
		if _, err := RegionEditBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		return []render3d.Mesh{b.Drawables[0].Parts[0].Mesh, b.Drawables[0].Parts[1].Mesh}
	}
	for _, opts := range []RegionEditOptions{
		{Operation: RegionExtrude, Depth: 0.4},
		{Operation: RegionExtrude, Depth: 0.4, Individual: true},
		{Operation: RegionInset, Depth: -0.1, Width: 0.2},
	} {
		a, c := run(opts), run(opts)
		for i := range a {
			if !slices.Equal(a[i].Indices, c[i].Indices) || !slices.Equal(a[i].Positions, c[i].Positions) || !slices.Equal(a[i].Normals, c[i].Normals) || !slices.Equal(a[i].UVs, c[i].UVs) {
				t.Fatalf("%+v: part %d differs between two runs", opts, i)
			}
		}
	}
	for _, bad := range []RegionEditOptions{
		{Operation: RegionExtrude},
		{Operation: RegionExtrude, Depth: 1, Width: 0.2},
		{Operation: RegionInset, Width: 0},
		{Operation: "bevel", Depth: 1},
		{Operation: RegionExtrude, Depth: 1, Faces: FaceSelector{Kind: FaceSelectMaterial, Material: 7}},
	} {
		if _, err := RegionEditBuilt(rgnTestBuilt(rgnTestGridBox(2)), bad); err == nil {
			t.Errorf("%+v: want an error", bad)
		}
	}
}

func TestRegionEditTransformedNode(t *testing.T) {
	sel, _ := ParseFaceSelector("normal:0,1,0")
	b := rgnTestBuilt(rgnTestGridBox(3))
	b.Drawables[0].Node.SetScale(math3d.Vec3{X: -2, Y: 1, Z: 1})
	rep, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.FacesSelected != 18 || math.Abs(rep.BoundsMax[1]-2.5) > 1e-5 {
		t.Fatalf("mirrored node report %+v: want the 18 top faces raised to y 2.5", rep)
	}
	if open := rgnTestOpenEdges(t, b.Drawables[0].Parts[0].Mesh, true); open != 0 {
		t.Fatalf("mirrored extrude has %d open edges", open)
	}
}

func TestRegionEditCarriesMorphTargets(t *testing.T) {
	sel, _ := ParseFaceSelector(rgnTestPatch)
	for _, opts := range []RegionEditOptions{
		{Operation: RegionExtrude, Faces: sel, Depth: 1},
		{Operation: RegionInset, Faces: sel, Width: 0.25, Depth: -0.3},
	} {
		b := rgnTestBuilt(rgnTestGridBox(5))
		d := b.Drawables[0]
		lift := make([]math3d.Vec3, len(d.Parts[0].Mesh.Positions))
		for i, p := range d.Parts[0].Mesh.Positions {
			lift[i] = math3d.Vec3{Z: p.X}
		}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "lift", Positions: lift}}); err != nil {
			t.Fatal(err)
		}
		if err := d.SetMorphWeights([]float32{0.5}); err != nil {
			t.Fatal(err)
		}
		before := len(d.Parts[0].Mesh.Positions)
		if _, err := RegionEditBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		m := d.Parts[0].Mesh
		if len(m.Positions) == before {
			t.Fatalf("%s: vertex count unchanged, the test needs an edit that adds vertices", opts.Operation)
		}
		targets := d.MorphTargets(0)
		if len(targets) != 1 || targets[0].Name != "lift" || len(targets[0].Positions) != len(m.Positions) {
			t.Fatalf("%s: morph targets %d, want lift with %d deltas", opts.Operation, len(targets), len(m.Positions))
		}
		// The inset moves outline corners inward in x, so compare against the vertex's source x: a moved or wall vertex keeps its corner's delta, and every corner of this patch has |x| <= 1.5.
		for i, p := range m.Positions {
			dz := float64(targets[0].Positions[i].Z)
			if opts.Operation == RegionExtrude && math.Abs(dz-float64(p.X)) > 1e-6 {
				t.Fatalf("%s: vertex %d at x=%v has morph delta %v", opts.Operation, i, p.X, dz)
			}
			if opts.Operation == RegionInset && math.Abs(dz-float64(p.X)) > 0.25*math.Sqrt2+1e-6 {
				t.Fatalf("%s: vertex %d at x=%v has morph delta %v, not its source corner's", opts.Operation, i, p.X, dz)
			}
		}
		if w := d.MorphWeights(); len(w) != 1 || w[0] != 0.5 {
			t.Fatalf("%s: morph weights %v, want [0.5]", opts.Operation, w)
		}
	}
}

// TestRegionEditRebuildsDetailLevelMorphTargets checks that a coarser detail level's own morph targets are rebuilt on its edited mesh, each new vertex taking its source vertex's delta, as the part's are.
func TestRegionEditRebuildsDetailLevelMorphTargets(t *testing.T) {
	sel, _ := ParseFaceSelector(rgnTestPatch)
	b := rgnTestBuilt(rgnTestGridBox(5))
	d := b.Drawables[0]
	p := &d.Parts[0]
	lift := func(m render3d.Mesh) []scenemodel.MorphTarget {
		dz := make([]math3d.Vec3, len(m.Positions))
		for i, v := range m.Positions {
			dz[i] = math3d.Vec3{Z: v.X}
		}
		return []scenemodel.MorphTarget{{Name: "lift", Positions: dz}}
	}
	for range 2 {
		lm := p.Mesh
		lm.Positions, lm.Normals, lm.Indices = slices.Clone(p.Mesh.Positions), slices.Clone(p.Mesh.Normals), slices.Clone(p.Mesh.Indices)
		p.LODs = append(p.LODs, scenemodel.PartLOD{Mesh: lm})
	}
	if err := d.SetMorphTargets(0, lift(p.Mesh)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLODMorphTargets(0, 1, lift(p.LODs[1].Mesh)); err != nil {
		t.Fatal(err)
	}
	before := len(p.LODs[1].Mesh.Positions)
	if _, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1}); err != nil {
		t.Fatal(err)
	}
	m := d.Parts[0].LODs[1].Mesh
	if len(m.Positions) == before {
		t.Fatal("detail level 1 vertex count unchanged, the test needs an edit that adds vertices")
	}
	targets := d.LODMorphTargets(0, 1)
	if len(targets) != 1 || targets[0].Name != "lift" || len(targets[0].Positions) != len(m.Positions) {
		t.Fatalf("detail level 1 morph targets %+v, want lift with %d deltas", targets, len(m.Positions))
	}
	for i, v := range m.Positions {
		if dz := float64(targets[0].Positions[i].Z); math.Abs(dz-float64(v.X)) > 1e-6 {
			t.Fatalf("detail level 1 vertex %d at x=%v has morph delta %v", i, v.X, dz)
		}
	}
}

func TestRegionEditGLBKeepsDefaultMorphWeights(t *testing.T) {
	b := rgnTestBuilt(rgnTestGridBox(5))
	d := b.Drawables[0]
	drop := make([]math3d.Vec3, len(d.Parts[0].Mesh.Positions))
	tilt := make([]math3d.Vec3, len(drop))
	for i := range drop {
		drop[i] = math3d.Vec3{Y: -1}
		tilt[i] = math3d.Vec3{X: 0.5}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "drop", Positions: drop, Normals: tilt}}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights([]float32{0.5}); err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	load := func(path string) (render3d.Mesh, []float32) {
		t.Helper()
		sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), filepath.Base(path), scenecore2.ImportOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range sc.Built.Drawables {
			if len(d.Parts) > 0 {
				return d.Parts[0].Mesh, d.MorphWeights()
			}
		}
		t.Fatalf("%s has no mesh", path)
		return render3d.Mesh{}, nil
	}
	yRange := func(m render3d.Mesh) (float32, float32) {
		lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
		for _, p := range m.Positions {
			lo, hi = min(lo, p.Y), max(hi, p.Y)
		}
		return lo, hi
	}
	inMesh, inW := load(in)
	if lo, hi := yRange(inMesh); lo != -3 || hi != 2 || !slices.Equal(inW, []float32{0.5}) {
		t.Fatalf("input y %v..%v weights %v, want -3..2 at [0.5]", lo, hi, inW)
	}
	sel, _ := ParseFaceSelector("box:-1.5,1.9,-1.5,1.5,2.1,1.5")
	rep, err := RegionEditGLB(in, out, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.FacesSelected != 9 {
		t.Fatalf("selected %d faces, want the 9 quads of the top patch", rep.FacesSelected)
	}
	// The unselected bottom stays where the default weight put it, and the patch rises by the depth from there; applying the weight a second time would drop both by 0.5.
	outMesh, outW := load(out)
	if lo, hi := yRange(outMesh); math.Abs(float64(lo+3)) > 1e-5 || math.Abs(float64(hi-3)) > 1e-5 || !slices.Equal(outW, []float32{0.5}) {
		t.Fatalf("output y %v..%v weights %v, want -3..3 at [0.5]", lo, hi, outW)
	}
	if math.Abs(rep.BoundsMin[1]+3) > 1e-5 || math.Abs(rep.BoundsMax[1]-3) > 1e-5 {
		t.Fatalf("report bounds y %v..%v, want -3..3", rep.BoundsMin[1], rep.BoundsMax[1])
	}
	for i, n := range outMesh.Normals {
		if math.Abs(float64(n.Len())-1) > 1e-4 {
			t.Fatalf("normal %d has length %v", i, n.Len())
		}
	}
}

func TestRegionEditLeavesUnselectedPartsAlone(t *testing.T) {
	other := rgnTestGridBox(3)
	for i := range other.Positions {
		other.Positions[i] = other.Positions[i].Add(math3d.Vec3{X: 10})
	}
	// Authored tangents and a vertex no triangle uses: rebuilding the part would regenerate the first and drop the second.
	other.Positions = append(other.Positions, math3d.Vec3{X: 20})
	other.Normals = append(other.Normals, math3d.Vec3{Y: 1})
	other.UVs = append(other.UVs, math3d.Vec2{})
	other.Tangents = make([]math3d.Vec4, len(other.Positions))
	for i := range other.Tangents {
		other.Tangents[i] = math3d.Vec4{X: 0.6, Y: 0.8, W: -1}
	}
	want := other
	want.Positions = slices.Clone(other.Positions)
	want.Indices = slices.Clone(other.Indices)
	want.Tangents = slices.Clone(other.Tangents)
	sel, err := ParseFaceSelector("material:0")
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []RegionEditOptions{
		{Operation: RegionExtrude, Faces: sel, Depth: 0.5},
		{Operation: RegionInset, Faces: sel, Width: 0.1},
	} {
		b := rgnTestBuilt(rgnTestGridBox(4), other)
		rep, err := RegionEditBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		got := b.Drawables[0].Parts[1].Mesh
		if !slices.Equal(got.Positions, want.Positions) || !slices.Equal(got.Indices, want.Indices) || !slices.Equal(got.Tangents, want.Tangents) {
			t.Fatalf("%s: the unselected part changed", opts.Operation)
		}
		if rep.VerticesAfter != len(b.Drawables[0].Parts[0].Mesh.Positions)+len(want.Positions) || rep.TrianglesBefore != 6*16*2+6*9*2 {
			t.Fatalf("%s: report %+v does not count the unselected part", opts.Operation, rep)
		}
	}
}

// rgnTestStrip is a flat strip from x0 to x1 on the y = 0 plane, one unit deep, made of one quad facing up.
func rgnTestStrip(x0, x1 float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: x0}, {X: x1}, {X: x1, Z: -1}, {X: x0, Z: -1}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
}

func TestRegionEditWeldsSeamsOneFloatStepApart(t *testing.T) {
	sel, err := ParseFaceSelector("all")
	if err != nil {
		t.Fatal(err)
	}
	for _, offset := range []float32{0, 1000} {
		for k := range 64 {
			seam := 1 + float32(k)*0.0137
			// The second part's seam vertices sit one float32 step past the first part's, as two node transforms of the same point can leave them.
			b := rgnTestBuilt(rgnTestStrip(0, seam), rgnTestStrip(math.Nextafter32(seam, 3), 3))
			b.Drawables[0].Node.SetPosition(math3d.Vec3{X: offset})
			rep, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 0.5})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Regions != 1 || rep.BoundaryEdges != 6 {
				t.Fatalf("offset %v seam %v: %d regions with %d outline edges, want 1 region with 6", offset, seam, rep.Regions, rep.BoundaryEdges)
			}
		}
	}
}

// rgnTestScaled is m with every position scaled by s.
func rgnTestScaled(m render3d.Mesh, s float32) render3d.Mesh {
	m.Positions = slices.Clone(m.Positions)
	for i := range m.Positions {
		m.Positions[i] = m.Positions[i].Scale(s)
	}
	return m
}

func TestRegionEditWeldIgnoresFarAndNonFiniteVertices(t *testing.T) {
	sel, err := ParseFaceSelector("normal:0,1,0&sphere:0,0,0,1")
	if err != nil {
		t.Fatal(err)
	}
	opts := RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 0.001}
	// A 1 cm box of 2 mm quads.
	small := rgnTestScaled(rgnTestGridBox(5), 0.002)
	alone, err := RegionEditBuilt(rgnTestBuilt(small), opts)
	if err != nil {
		t.Fatal(err)
	}
	if alone.FacesSelected != 50 || alone.Regions != 1 || alone.BoundaryEdges != 20 {
		t.Fatalf("small box alone: report %+v, want 50 faces in 1 region with 20 outline edges", alone)
	}
	far := render3d.Mesh{Positions: []math3d.Vec3{{X: 20000}, {X: 20001}, {X: 20000, Z: -1}}, Indices: []uint32{0, 1, 2}}
	withFar, err := RegionEditBuilt(rgnTestBuilt(small, far), opts)
	if err != nil {
		t.Fatal(err)
	}
	if withFar.FacesSelected != alone.FacesSelected || withFar.Regions != alone.Regions || withFar.BoundaryEdges != alone.BoundaryEdges {
		t.Fatalf("a triangle 20 km away changed the small box's edit: %+v, want %+v", withFar, alone)
	}
	nan := rgnTestGridBox(2)
	nan.Positions = append(slices.Clone(nan.Positions), math3d.Vec3{X: float32(math.NaN())})
	sel, _ = ParseFaceSelector("normal:0,1,0")
	rep, err := RegionEditBuilt(rgnTestBuilt(nan), RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 0.5})
	if err != nil {
		t.Fatalf("unreferenced NaN vertex: %v", err)
	}
	if rep.FacesSelected != 8 || rep.Regions != 1 || rep.BoundaryEdges != 8 {
		t.Fatalf("unreferenced NaN vertex: report %+v, want 8 faces in 1 region with 8 outline edges", rep)
	}
}

func TestRegionInsetRefusesFoldingWidth(t *testing.T) {
	sel, err := ParseFaceSelector("normal:0,1,0")
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []RegionEditOptions{
		// The unit quads' triangles have an inradius of about 0.29 m.
		{Operation: RegionInset, Faces: sel, Width: 0.5, Individual: true},
		// Only the outline moves, so it crosses the 1 m quads along it.
		{Operation: RegionInset, Faces: sel, Width: 2},
		// A closed box pushed in further than its half size.
		{Operation: RegionExtrude, Depth: -3},
	} {
		b := rgnTestBuilt(rgnTestGridBox(5))
		before := slices.Clone(b.Drawables[0].Parts[0].Mesh.Positions)
		if _, err := RegionEditBuilt(b, opts); err == nil || !strings.Contains(err.Error(), "inside out") {
			t.Fatalf("%+v: error %v, want an inside-out error", opts, err)
		}
		if !slices.Equal(before, b.Drawables[0].Parts[0].Mesh.Positions) {
			t.Fatalf("%+v: the failed edit changed the mesh", opts)
		}
	}
	for _, opts := range []RegionEditOptions{
		{Operation: RegionInset, Faces: sel, Width: 0.1, Individual: true},
		{Operation: RegionInset, Faces: sel, Width: 0.9},
	} {
		if _, err := RegionEditBuilt(rgnTestBuilt(rgnTestGridBox(5)), opts); err != nil {
			t.Fatalf("%+v: %v", opts, err)
		}
	}
}

func TestRegionEditWeldsDetailLevelsAcrossParts(t *testing.T) {
	a, c := rgnTestStrip(0, 1), rgnTestStrip(1, 2)
	b := rgnTestBuilt(a, c)
	for pi, m := range []render3d.Mesh{a, c} {
		p := &b.Drawables[0].Parts[pi]
		for range 2 {
			lm := m
			lm.Positions, lm.Indices = slices.Clone(m.Positions), slices.Clone(m.Indices)
			p.LODs = append(p.LODs, scenemodel.PartLOD{Mesh: lm})
		}
	}
	sel, err := ParseFaceSelector("all")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := RegionEditBuilt(b, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Regions != 1 || rep.BoundaryEdges != 6 {
		t.Fatalf("report %+v: want 1 region with 6 outline edges", rep)
	}
	// Each half keeps its 2 faces and gets walls on its 3 outline edges only, none along the seam, on every level.
	for pi, p := range b.Drawables[0].Parts {
		if n := len(p.Mesh.Indices) / 3; n != 8 {
			t.Fatalf("part %d has %d triangles, want 8", pi, n)
		}
		for li, l := range p.LODs {
			if n := len(l.Mesh.Indices) / 3; n != 8 || l.Triangles != 8 {
				t.Fatalf("part %d level %d has %d triangles (recorded %d), want 8 with no seam wall", pi, li, n, l.Triangles)
			}
		}
	}
}

func TestRegionEditGLBReportsDroppedDetailLevels(t *testing.T) {
	b := rgnTestBuilt(rgnTestGridBox(3))
	p := &b.Drawables[0].Parts[0]
	for range 2 {
		lm := p.Mesh
		lm.Positions, lm.Indices = slices.Clone(lm.Positions), slices.Clone(lm.Indices)
		p.LODs = append(p.LODs, scenemodel.PartLOD{Mesh: lm, MeshID: uint32(len(p.LODs) + 1)})
	}
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{LODs: true}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
	if err := os.WriteFile(in, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sel, _ := ParseFaceSelector("normal:0,1,0")
	rep, err := RegionEditGLB(in, out, RegionEditOptions{Operation: RegionExtrude, Faces: sel, Depth: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range rep.Warnings {
		if w.Severity == diag.Warning && w.Code == diag.CodeModelDroppedContent && strings.Contains(w.Message, "leaves out lod") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings %+v: want the omitted detail levels reported", rep.Warnings)
	}
}
