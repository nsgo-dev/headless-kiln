package clitests6

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lodAOGrid appends to m an n x n grid of quads spanning origin + u*[0,1] + v*[0,1], wound so its face normal is u x v, which nrm gives, leaving out the cells whose centre hole takes.
func lodAOGrid(m *render3d.Mesh, origin, u, v, nrm math3d.Vec3, n int, hole func(p math3d.Vec3) bool) {
	at := func(i, j int) math3d.Vec3 {
		return origin.Add(u.Scale(float32(i) / float32(n))).Add(v.Scale(float32(j) / float32(n)))
	}
	index := map[[2]int]uint32{}
	vert := func(i, j int) uint32 {
		k, ok := index[[2]int{i, j}]
		if !ok {
			k = uint32(len(m.Positions))
			index[[2]int{i, j}] = k
			m.Positions = append(m.Positions, at(i, j))
			m.Normals = append(m.Normals, nrm)
		}
		return k
	}
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			if hole != nil && hole(at(i, j).Add(at(i+1, j+1)).Scale(0.5)) {
				continue
			}
			a, b, c, d := vert(i, j), vert(i+1, j), vert(i+1, j+1), vert(i, j+1)
			m.Indices = append(m.Indices, a, b, c, a, c, d)
		}
	}
}

// writeBoxOnPlaneGLB writes a unit box standing on a 4 x 4 plane at y = 0, both finely gridded so the decimation has work to do, as two objects. The plane has a hole under the box, so the decimation keeps the plane's corners where they meet the box.
func writeBoxOnPlaneGLB(t *testing.T, path string) {
	t.Helper()
	var plane render3d.Mesh
	lodAOGrid(&plane, math3d.Vec3{X: -2, Z: -2}, math3d.Vec3{Z: 4}, math3d.Vec3{X: 4}, math3d.Vec3{Y: 1}, 16, func(p math3d.Vec3) bool {
		return math.Abs(float64(p.X)) < 0.5 && math.Abs(float64(p.Z)) < 0.5
	})
	var box render3d.Mesh
	const n = 8
	x, y, z := math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}
	o := math3d.Vec3{X: -0.5, Z: -0.5}
	lodAOGrid(&box, o.Add(x), y, z, x, n, nil)
	lodAOGrid(&box, o, z, y, x.Scale(-1), n, nil)
	lodAOGrid(&box, o.Add(z), x, y, z, n, nil)
	lodAOGrid(&box, o, y, x, z.Scale(-1), n, nil)
	lodAOGrid(&box, o.Add(y), z, x, y, n, nil)
	lodAOGrid(&box, o, x, z, y.Scale(-1), n, nil)
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}, Meshes: 2, Materials: 1}
	for i, part := range []struct {
		name string
		mesh render3d.Mesh
	}{{"plane", plane}, {"box", box}} {
		nd := scene3d.NewNode(part.name)
		_ = root.AddChild(nd)
		b.Objects[part.name] = nd
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: nd, Object: part.name, Parts: []scenemodel.Part{{
			Mesh: part.mesh, MeshID: uint32(i + 1), MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		}}})
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runLODGen(t *testing.T, args ...string) (cliuv.LodgenResult, []byte) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"lodgen"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("lodgen %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc cliuv.LodgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc, stdout.Bytes()
}

type lodAOVertex struct {
	pos, nrm [3]float64
	ao       float64
}

// lodAOVertices returns the world position, normal and COLOR_0 red of every vertex of the node named object in the GLB at path.
func lodAOVertices(t *testing.T, path, object string) []lodAOVertex {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	var out []lodAOVertex
	for _, d := range sc.Built.Drawables {
		if d.Node.Name != object {
			continue
		}
		for pi, p := range d.Parts {
			m, world := d.PosedMesh(pi)
			if len(p.VertexColors) != len(m.Positions) || len(m.Normals) != len(m.Positions) {
				t.Fatalf("%s %s: %d colors, %d normals for %d vertices", path, object, len(p.VertexColors), len(m.Normals), len(m.Positions))
			}
			for i, pos := range m.Positions {
				w := world.TransformPoint(pos)
				nm := m.Normals[i]
				out = append(out, lodAOVertex{
					pos: [3]float64{float64(w.X), float64(w.Y), float64(w.Z)},
					nrm: [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)},
					ao:  float64(p.VertexColors[i].X),
				})
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s has no %s vertices", path, object)
	}
	return out
}

// lodAONearest returns the vertex of vs facing along nrm closest to p, and its distance.
func lodAONearest(vs []lodAOVertex, p, nrm [3]float64) (lodAOVertex, float64) {
	best, bestD := lodAOVertex{}, math.Inf(1)
	for _, v := range vs {
		if v.nrm[0]*nrm[0]+v.nrm[1]*nrm[1]+v.nrm[2]*nrm[2] < 0.9 {
			continue
		}
		d := math.Sqrt((v.pos[0]-p[0])*(v.pos[0]-p[0]) + (v.pos[1]-p[1])*(v.pos[1]-p[1]) + (v.pos[2]-p[2])*(v.pos[2]-p[2]))
		if d < bestD {
			best, bestD = v, d
		}
	}
	return best, bestD
}

func TestLODGenVertexAOConsistentAcrossLevels(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "boxplane.glb")
	writeBoxOnPlaneGLB(t, in)
	for _, src := range []string{"lod0", "self"} {
		t.Run(src, func(t *testing.T) { checkLODGenVertexAO(t, in, filepath.Join(dir, src), src) })
	}
}

// checkLODGenVertexAO checks that AO baked with -ao-source src agrees between LOD0 and LOD2 where the box meets the plane.
func checkLODGenVertexAO(t *testing.T, in, out, src string) {
	doc, _ := runLODGen(t, in, "-out-dir", out, "-ratios", "1,0.4,0.1", "-vertex-ao", "-ao-source", src, "-ao-distance", "2")
	if doc.VertexAO == nil || doc.VertexAO.Source != src || doc.VertexAO.Attr != "COLOR_0" || doc.VertexAO.Samples != 32 || doc.VertexAO.MultipliedParts != 0 {
		t.Fatalf("vertexAO report = %+v", doc.VertexAO)
	}
	for _, lv := range doc.Levels {
		if lv.AOMean == nil || *lv.AOMean <= 0 || *lv.AOMean >= 1 {
			t.Fatalf("LOD%d aoMean = %v, want in (0, 1)", lv.Level, lv.AOMean)
		}
	}
	if doc.Levels[2].Triangles >= doc.Levels[0].Triangles/4 {
		t.Fatalf("LOD2 kept %d of LOD0's %d triangles; the test needs a real decimation", doc.Levels[2].Triangles, doc.Levels[0].Triangles)
	}

	// The plane's corner where it meets the box: the box shades a quarter of its sky.
	up := [3]float64{0, 1, 0}
	lod0 := lodAOVertices(t, filepath.Join(out, "boxplane_LOD0.glb"), "plane")
	lod2 := lodAOVertices(t, filepath.Join(out, "boxplane_LOD2.glb"), "plane")
	v2, d2 := lodAONearest(lod2, [3]float64{0.5, 0, 0.5}, up)
	if d2 > 1e-3 {
		t.Fatalf("LOD2 lost the contact corner: nearest plane vertex %v is %g away", v2.pos, d2)
	}
	v0, d0 := lodAONearest(lod0, v2.pos, up)
	if d0 > 1e-4 {
		t.Fatalf("LOD0 has no plane vertex at %v (nearest %g away)", v2.pos, d0)
	}
	if v0.ao > 0.9 {
		t.Fatalf("LOD0 contact corner AO = %g, want it occluded by the box", v0.ao)
	}
	if math.Abs(v2.ao-v0.ao) > 0.05 {
		t.Fatalf("contact corner AO: LOD2 %g, LOD0 %g; want within 0.05", v2.ao, v0.ao)
	}
	box2 := lodAOVertices(t, filepath.Join(out, "boxplane_LOD2.glb"), "box")
	// The box's top stays open.
	if top, _ := lodAONearest(box2, [3]float64{0, 1, 0}, up); top.ao < 0.95 {
		t.Fatalf("LOD2 box top AO = %g, want unoccluded", top.ao)
	}
}

func TestLODGenVertexAODeterministic(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "boxplane.glb")
	writeBoxOnPlaneGLB(t, in)
	for _, src := range []string{"lod0", "self"} {
		var files [2][][]byte
		var docs [2][]byte
		for run := range 2 {
			out := filepath.Join(dir, src, string(rune('a'+run)))
			doc, raw := runLODGen(t, in, "-out-dir", out, "-ratios", "1,0.4,0.1", "-vertex-ao", "-ao-source", src, "-ao-samples", "16")
			for i := range doc.Levels {
				data, err := os.ReadFile(doc.Levels[i].File)
				if err != nil {
					t.Fatal(err)
				}
				files[run] = append(files[run], data)
			}
			// The report carries the paths JSON-encoded, which escapes the backslashes of Windows paths, so the output directory is removed in that form.
			quoted, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			docs[run] = bytes.ReplaceAll(raw, quoted[1:len(quoted)-1], nil)
		}
		if !bytes.Equal(docs[0], docs[1]) {
			t.Fatalf("-ao-source %s: JSON differs between runs:\n%s\n%s", src, docs[0], docs[1])
		}
		for i := range files[0] {
			if !bytes.Equal(files[0][i], files[1][i]) {
				t.Fatalf("-ao-source %s: LOD%d differs between runs", src, i)
			}
		}
	}
}

// glbJSON returns the JSON chunk of a GLB.
func glbJSON(t *testing.T, data []byte) map[string]json.RawMessage {
	t.Helper()
	if len(data) < 20 || string(data[16:20]) != "JSON" {
		t.Fatal("not a GLB")
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestLODGenVertexAOAttrAndNoFlag(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "boxplane.glb")
	writeBoxOnPlaneGLB(t, in)

	combined := filepath.Join(dir, "ao.glb")
	runLODGen(t, in, "-o", combined, "-ratios", "1,0.4,0.1", "-vertex-ao", "-ao-attr", "_AO", "-ao-samples", "8")
	data, err := os.ReadFile(combined)
	if err != nil {
		t.Fatal(err)
	}
	var meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
		} `json:"primitives"`
	}
	if err := json.Unmarshal(glbJSON(t, data)["meshes"], &meshes); err != nil {
		t.Fatal(err)
	}
	if len(meshes) != 6 {
		t.Fatalf("combined file has %d meshes, want 2 objects x 3 levels", len(meshes))
	}
	for mi, m := range meshes {
		for _, p := range m.Primitives {
			if _, ok := p.Attributes["_AO"]; !ok {
				t.Fatalf("mesh %d has no _AO attribute: %v", mi, p.Attributes)
			}
			if _, ok := p.Attributes["COLOR_0"]; ok {
				t.Fatalf("mesh %d gained COLOR_0 with -ao-attr _AO", mi)
			}
		}
	}

	// Without -vertex-ao the output is what lodgen wrote before it existed: the same bytes every run, no colors and no AO in the report.
	var plain [2][]byte
	for run := range 2 {
		p := filepath.Join(dir, string(rune('a'+run))+".glb")
		_, raw := runLODGen(t, in, "-o", p, "-ratios", "1,0.4,0.1")
		if bytes.Contains(raw, []byte("aoMean")) || bytes.Contains(raw, []byte("vertexAO")) {
			t.Fatalf("report without -vertex-ao mentions AO:\n%s", raw)
		}
		if plain[run], err = os.ReadFile(p); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(plain[run], []byte("COLOR_0")) {
			t.Fatal("output without -vertex-ao has COLOR_0")
		}
	}
	if !bytes.Equal(plain[0], plain[1]) {
		t.Fatal("output without -vertex-ao differs between runs")
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"lodgen", in, "-o", combined, "-ao-source", "self"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("-ao-source without -vertex-ao: exit %d, want usage", code)
	}
}

func TestLODGenVertexAOMultipliesExistingColors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "orb.glb")
	m := clitest2.MakeCLILODSphereMesh(12, 16, 1)
	vc := make([]math3d.Vec4, len(m.Positions))
	for i := range vc {
		vc[i] = math3d.Vec4{X: 0.5, Y: 0.25, Z: 1, W: 1}
	}
	clitest3.WriteTestGLB(t, in, "orb", m, vc)
	out := filepath.Join(dir, "lods")
	doc, _ := runLODGen(t, in, "-out-dir", out, "-ratios", "1,0.5,0.25", "-vertex-ao", "-ao-samples", "8")
	if doc.VertexAO == nil || doc.VertexAO.MultipliedParts != 3 {
		t.Fatalf("vertexAO = %+v, want the AO multiplied into the colors of 3 level parts", doc.VertexAO)
	}
	// A sphere occludes nothing of itself, so the colors stay as painted.
	for _, v := range lodAOVertices(t, filepath.Join(out, "orb_LOD2.glb"), "orb") {
		if math.Abs(v.ao-0.5) > 1e-3 {
			t.Fatalf("LOD2 vertex at %v has red %g, want the painted 0.5 times AO 1", v.pos, v.ao)
		}
	}
}
