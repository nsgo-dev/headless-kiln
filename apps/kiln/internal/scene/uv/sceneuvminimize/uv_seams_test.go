package sceneuvminimize

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvfollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeWeldedCube is a unit cube [0, 1]^3 of 8 shared vertices, vertex i at (i&1, i>>1&1, i>>2&1), wound outward.
func makeWeldedCube() render3d.Mesh {
	var m render3d.Mesh
	for i := range 8 {
		p := math3d.Vec3{X: float32(i & 1), Y: float32(i >> 1 & 1), Z: float32(i >> 2 & 1)}
		m.Positions = append(m.Positions, p)
		m.Normals = append(m.Normals, p.Sub(math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}).Norm())
	}
	quads := [6][4]uint32{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}}
	for _, q := range quads {
		a, b, c := m.Positions[q[0]], m.Positions[q[1]], m.Positions[q[2]]
		mid := a.Add(c).Scale(0.5).Sub(math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5})
		if b.Sub(a).Cross(c.Sub(a)).Dot(mid) < 0 {
			q = [4]uint32{q[0], q[3], q[2], q[1]}
		}
		m.Indices = append(m.Indices, q[0], q[1], q[2], q[0], q[2], q[3])
	}
	return m
}

// cubeCrossSeams is a spanning tree of the cube's edges, which unfolds it into one flat cross.
var cubeCrossSeams = [][2]int{{2, 3}, {3, 7}, {6, 7}, {0, 2}, {1, 3}, {4, 6}, {5, 7}}

// makeSeamGrid is a flat cols x rows grid of unit quads in the XY plane starting at x0, with +Z normals.
func makeSeamGrid(x0 float32, cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: x0 + float32(c), Y: float32(r)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		}
	}
	stride := uint32(cols + 1)
	for r := range rows {
		for c := range cols {
			i0 := uint32(r)*stride + uint32(c)
			m.Indices = append(m.Indices, i0, i0+1, i0+stride+1, i0, i0+stride+1, i0+stride)
		}
	}
	return m
}

// seamKey names an edge by its two end positions rounded to 0.1 mm, lower end first.
func seamKey(a, b [3]float64) string {
	f := func(p [3]float64) string {
		return fmt.Sprintf("(%.4f %.4f %.4f)", p[0]+0, p[1]+0, p[2]+0)
	}
	sa, sb := f(a), f(b)
	if sb < sa {
		sa, sb = sb, sa
	}
	return sa + "-" + sb
}

// seamKeys turns the welded edges MarkUVSeams returns for m into sorted position keys.
func seamKeys(m render3d.Mesh, seams map[[2]int]bool) []string {
	pos, tri, _, _, _ := sceneuvproject.ExtractWeldedMesh(m, math3d.Mat4Identity())
	wpos := sceneuvlscm.BuildWeldedPositions(m, pos, tri)
	var out []string
	for e := range seams {
		out = append(out, seamKey(wpos[e[0]], wpos[e[1]]))
	}
	slices.Sort(out)
	return out
}

func vec3Key(a, b math3d.Vec3) string {
	return seamKey([3]float64{float64(a.X), float64(a.Y), float64(a.Z)}, [3]float64{float64(b.X), float64(b.Y), float64(b.Z)})
}

func mustSeams(t *testing.T, list string) sceneuvlscm.UVSeamSpec {
	t.Helper()
	spec, err := sceneuvlscm.ParseUVSeams(list, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func writeSeamFile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// partIslands counts the UV islands of one part's mesh by shared vertices.
func partIslands(m render3d.Mesh) int {
	_, n := sceneuvpack.UVIslands(m.UVs, m.Indices)
	return n
}

func assertLowStretch(t *testing.T, label string, m render3d.Mesh, limit float64) {
	t.Helper()
	s := sceneuvstretch.ComputeMeshUVStretch(m, math3d.Mat4Identity())
	if s.AngleDistortion > limit || s.AreaStretch > limit || math.IsNaN(s.AngleDistortion) || math.IsNaN(s.AreaStretch) {
		t.Errorf("%s: angle distortion %.4f, area stretch %.4f, want both <= %v", label, s.AngleDistortion, s.AreaStretch, limit)
	}
}

func TestUVSeamsEdgesCutExactlyTheListedCubeEdges(t *testing.T) {
	cube := makeWeldedCube()
	var idx, pos strings.Builder
	idx.WriteString(`{"edges": [`)
	var want []string
	for i, e := range cubeCrossSeams {
		if i > 0 {
			idx.WriteString(", ")
		}
		fmt.Fprintf(&idx, "[%d, %d]", e[0], e[1])
		a, b := cube.Positions[e[0]], cube.Positions[e[1]]
		fmt.Fprintf(&pos, "%g %g %g %g %g %g\n", a.X, a.Y, a.Z, b.X, b.Y, b.Z)
		want = append(want, vec3Key(a, b))
	}
	idx.WriteString("]}")
	slices.Sort(want)
	idxFile := writeSeamFile(t, "cube.json", idx.String())
	posFile := writeSeamFile(t, "cube.txt", "# cube cross, as positions\n"+pos.String())

	for _, file := range []string{idxFile, posFile} {
		spec := mustSeams(t, "edges:"+file)
		seams, found := sceneuvlscm.MarkUVSeams(cube, math3d.Mat4Identity(), spec, sceneuvlscm.UVSeamInputs{})
		if got := seamKeys(cube, seams); !slices.Equal(got, want) {
			t.Errorf("%s cut %v, want %v", filepath.Base(file), got, want)
		}
		if slices.Contains(found[0], false) {
			t.Errorf("%s: some entries found no edge: %v", filepath.Base(file), found)
		}
	}

	for _, mode := range []sceneuvproject.UVProjectMode{sceneuvproject.UVProjectLSCM, sceneuvproject.UVProjectABF} {
		b := makeBuiltSingle("cube", makeWeldedCube())
		rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: mode, Seams: scenecore.UVSeamMode("edges:" + idxFile), PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}})
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		m := b.Drawables[0].Parts[0].Mesh
		if rep.SeamEdges != 7 || rep.Charts != 1 || partIslands(m) != 1 {
			t.Errorf("%s with the cross seams: %d seam edges, %d charts, %d islands; want 7, 1, 1", mode, rep.SeamEdges, rep.Charts, partIslands(m))
		}
		// A cube cut along a spanning tree of its edges unfolds flat without distortion.
		assertLowStretch(t, string(mode)+" cube cross", m, 0.02)

		// keep cuts the same seven edges again from the split vertices the unwrap left.
		rep2, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: mode, Seams: "keep", PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}})
		if err != nil {
			t.Fatalf("%s keep: %v", mode, err)
		}
		if rep2.SeamEdges != 7 || rep2.Charts != 1 {
			t.Errorf("%s keep: %d seam edges, %d charts; want 7 and 1", mode, rep2.SeamEdges, rep2.Charts)
		}
	}

	// The angle mode still cuts beside the explicit edges.
	b := makeBuiltSingle("cube", makeWeldedCube())
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectLSCM, Seams: scenecore.UVSeamMode("sharp,edges:" + posFile), PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Charts != 6 {
		t.Errorf("sharp,edges: %d charts, want the cube's 6 faces", rep.Charts)
	}

	// An entry matching no edge, and seam sources on a projection that ignores them, are errors.
	miss := writeSeamFile(t, "miss.txt", "0 999\n")
	if _, err := sceneuvabf.ProjectBuiltUVs(makeBuiltSingle("cube", makeWeldedCube()), "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectLSCM, Seams: scenecore.UVSeamMode("edges:" + miss)}); err == nil || !strings.Contains(err.Error(), "edge 1") {
		t.Errorf("unmatched edge: err = %v", err)
	}
	if _, err := sceneuvabf.ProjectBuiltUVs(makeBuiltSingle("cube", makeWeldedCube()), "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectBox, Seams: "keep"}); err == nil {
		t.Error("keep with box projection was accepted")
	}
}

// makeStripCylinder is makeTestCylinderMesh(0.5, 1, 16) with segments 4 to 7 weighted 1 in the _STRIP attribute and in COLOR_0's red channel.
func makeStripCylinder() (render3d.Mesh, []math3d.Vec4) {
	m := makeTestCylinderMesh(0.5, 1, 16)
	w := make([]float32, len(m.Positions))
	cols := make([]math3d.Vec4, len(m.Positions))
	for v := range w {
		if seg := v / 4; seg >= 4 && seg <= 7 {
			w[v] = 1
		}
		cols[v] = math3d.Vec4{X: w[v], Y: 1, Z: 1, W: 1}
	}
	m.Custom = map[string]render3d.VertexAttribute{"_STRIP": {Format: render3d.VertexAttributeFloat, Components: 1, Data: w}}
	return m, cols
}

func TestUVSeamsVGroupCutsAroundTheCylinderStrip(t *testing.T) {
	m, cols := makeStripCylinder()
	var want []string
	for _, seg := range []int{4, 8} {
		a := 2 * math.Pi * float64(seg) / 16
		x, z := float32(0.5*math.Cos(a)), float32(0.5*math.Sin(a))
		want = append(want, vec3Key(math3d.Vec3{X: x, Y: -0.5, Z: z}, math3d.Vec3{X: x, Y: 0.5, Z: z}))
	}
	slices.Sort(want)

	for _, group := range []string{"_STRIP", "color:r"} {
		b := makeBuiltSingle("cyl", m)
		b.Drawables[0].Parts[0].VertexColors = cols
		d := b.Drawables[0]
		rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectLSCM, Seams: scenecore.UVSeamMode("vgroup:" + group), PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}})
		if err != nil {
			t.Fatalf("%s: %v", group, err)
		}
		out := d.Parts[0].Mesh
		if rep.SeamEdges != 2 || rep.Charts != 2 || partIslands(out) != 2 {
			t.Errorf("vgroup:%s: %d seam edges, %d charts, %d islands; want 2, 2, 2", group, rep.SeamEdges, rep.Charts, partIslands(out))
		}
		assertLowStretch(t, "cylinder strip "+group, out, 0.02)
	}

	// The edges cut are the strip's two sides.
	weights := make([]float64, len(m.Positions))
	for v, x := range m.Custom["_STRIP"].Data {
		weights[v] = float64(x)
	}
	seams, _ := sceneuvlscm.MarkUVSeams(m, math3d.Mat4Identity(), mustSeams(t, "vgroup:_STRIP"), sceneuvlscm.UVSeamInputs{GroupWeights: [][]float64{weights}})
	if got := seamKeys(m, seams); !slices.Equal(got, want) {
		t.Errorf("vgroup cut %v, want %v", got, want)
	}

	if _, err := sceneuvabf.ProjectBuiltUVs(makeBuiltSingle("cyl", m), "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectLSCM, Seams: "vgroup:_NOPE"}); err == nil || !strings.Contains(err.Error(), "_NOPE") {
		t.Errorf("missing vertex group: err = %v", err)
	}
}

// makeTwoPartPlane is one drawable of two 2x2 grids meeting along x = 0, drawing materials left and right.
func makeTwoPartPlane(left, right uint32) *scenemodel.Built {
	node := scene3d.NewNode("plane")
	d := &scenemodel.Drawable{Object: "plane", Node: node, Parts: []scenemodel.Part{
		{Mesh: makeSeamGrid(-2, 2, 2), MaterialID: left},
		{Mesh: makeSeamGrid(0, 2, 2), MaterialID: right},
	}}
	return &scenemodel.Built{Objects: map[string]*scene3d.Node{"plane": node}, Drawables: []*scenemodel.Drawable{d}}
}

func TestUVSeamsMaterialCutsWhereMaterialsMeet(t *testing.T) {
	opts := func(mode sceneuvproject.UVProjectMode, seams string) sceneuvproject.UVProjectOptions {
		return sceneuvproject.UVProjectOptions{Mode: mode, Seams: scenecore.UVSeamMode(seams), PairQuads: stripPairer, PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}}
	}
	for _, mode := range []sceneuvproject.UVProjectMode{sceneuvproject.UVProjectSmart, sceneuvproject.UVProjectLSCM, sceneuvproject.UVProjectABF, sceneuvproject.UVProjectFollowQuads} {
		// Two materials: the two halves stay apart, cut along the two edges of x = 0.
		rep, err := sceneuvabf.ProjectBuiltUVs(makeTwoPartPlane(0, 1), "", opts(mode, "material"))
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if rep.Charts != 2 || rep.SeamEdges != 2 {
			t.Errorf("%s two materials: %d charts, %d seam edges; want 2 and 2", mode, rep.Charts, rep.SeamEdges)
		}
		// One material: the two parts unwrap as one island, continuous across x = 0.
		b := makeTwoPartPlane(3, 3)
		rep, err = sceneuvabf.ProjectBuiltUVs(b, "", opts(mode, "material"))
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if rep.Charts != 1 || rep.SeamEdges != 0 {
			t.Errorf("%s one material: %d charts, %d seam edges; want 1 and 0", mode, rep.Charts, rep.SeamEdges)
		}
		uvAt := map[string]math3d.Vec2{}
		for pi, p := range b.Drawables[0].Parts {
			for v, q := range p.Mesh.Positions {
				if q.X != 0 {
					continue
				}
				k := fmt.Sprintf("%g", q.Y)
				if pi == 0 {
					uvAt[k] = p.Mesh.UVs[v]
				} else if u, ok := uvAt[k]; !ok || u.Sub(p.Mesh.UVs[v]).Len() > 1e-5 {
					t.Errorf("%s one material: UV at (0, %s) is %v in one part and %v in the other", mode, k, u, p.Mesh.UVs[v])
				}
			}
			assertLowStretch(t, string(mode)+" joined plane", p.Mesh, 0.02)
		}
		// Without material, each part still unwraps alone.
		rep, err = sceneuvabf.ProjectBuiltUVs(makeTwoPartPlane(3, 3), "", opts(mode, "auto"))
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if rep.Charts != 2 {
			t.Errorf("%s auto: %d charts, want 2", mode, rep.Charts)
		}
	}
}

func TestUVSeamsEdgesSplitSmartAndFollowQuads(t *testing.T) {
	cut := writeSeamFile(t, "cut.json", `[[[2, 0, 0], [2, 2, 0]]]`)
	b := makeBuiltSingle("grid", makeSeamGrid(0, 4, 2))
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectSmart, Seams: scenecore.UVSeamMode("edges:" + cut), PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}})
	if err != nil {
		t.Fatal(err)
	}
	// The cut runs from (2, 0) to (2, 2) along the two vertical edges between them.
	if rep.Charts != 2 || rep.SeamEdges != 2 {
		t.Errorf("smart with a cut: %d charts, %d seam edges; want 2 and 2", rep.Charts, rep.SeamEdges)
	}

	road := makeCurvedRoadMesh(7, 2)
	spec := mustSeams(t, "edges:"+writeSeamFile(t, "road.txt", "3 11\n11 19\n"))
	seams, _ := sceneuvlscm.MarkUVSeams(road, math3d.Mat4Identity(), spec, sceneuvlscm.UVSeamInputs{})
	if len(seams) != 2 {
		t.Fatalf("road cut %d edges, want 2", len(seams))
	}
	_, _, regions, quads := sceneuvabf.FollowQuadsProjectChartsSeams(road, math3d.Mat4Identity(), sceneuvfollow.UVEdgeLengthAverage, sceneuvproject.DefaultSmartAngleLimit, "", seams, stripPairer)
	if regions != 2 || quads != 14 {
		t.Errorf("follow-quads with a cut: %d regions of %d quads, want 2 of 14", regions, quads)
	}
}

func TestUVSeamsDeterministic(t *testing.T) {
	cut := writeSeamFile(t, "cut.txt", "0.5 -0.5 0 0.5 0.5 0\n")
	run := func() []math3d.Vec2 {
		m, _ := makeStripCylinder()
		b := makeBuiltSingle("cyl", m)
		if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectABF, Seams: scenecore.UVSeamMode("vgroup:_STRIP,edges:" + cut), PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}}); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].Mesh.UVs
	}
	first := run()
	for range 3 {
		if !slices.Equal(run(), first) {
			t.Fatal("UVs differ between runs")
		}
	}
}
