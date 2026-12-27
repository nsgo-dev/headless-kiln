package clitests2

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// arrayRun runs kiln array on a unit box and returns its report and the nodes of the .glb it wrote that hold a mesh.
func arrayRun(t *testing.T, in, out string, flags ...string) (cliassetgraph.ArrayResult, *gltf.Document) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"array", in, "-o", out, "-json"}, flags...)...)
	if code != clicore.ExitOK {
		t.Fatalf("array %v: exit %d\n%s%s", flags, code, stdout, stderr)
	}
	var doc cliassetgraph.ArrayResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(out) != ".glb" {
		return doc, nil
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc, g
}

// TestArrayTransforms places copies by a JSON and a CSV file: each is a named node over the one mesh of the input, in every output format, and the jitters move them.
func TestArrayTransforms(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "box.glb"), filepath.Join(dir, "out.glb")
	clitest2.WriteTransformedTestGLB(t, in, "box", clitest1.MakeCLIUnitBox(), math3d.TransformIdentity())
	write := func(name, text string) string {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	csv := write("placements.csv", "tx,ty,tz,rx,ry,rz,sx,sy,sz,name\n0,0,0,0,0,0,1,1,1,first\n5,0,0,0,90,0,2,2,2,second\n")
	list := write("placements.json", `[{"name":"first"},{"name":"second","translate":[5,0,0],"rotate":[0,90,0],"scale":[2,2,2]}]`)
	for _, file := range []string{csv, list} {
		doc, g := arrayRun(t, in, out, "-transforms", file)
		if doc.Mode != "transforms" || doc.Copies != 2 || len(g.Meshes) != 1 || doc.Bounds == nil || math.Abs(doc.Bounds.Max[0]-6) > 1e-3 {
			t.Fatalf("%s: %+v with %d meshes", file, doc.MeshArrayReport, len(g.Meshes))
		}
		found := false
		for _, n := range g.Nodes {
			found = found || n.Name == "second" && n.Translation.X == 5 && n.Scale.X == 2
		}
		if !found {
			t.Fatalf("%s: no node second at x=5 with scale 2 in %+v", file, g.Nodes)
		}
	}
	doc, _ := arrayRun(t, in, filepath.Join(dir, "out.obj"), "-transforms", csv)
	sc, _, err := climesh.LoadMeshInput(filepath.Join(dir, "out.obj"))
	if err != nil || doc.Format != "obj" || doc.Triangles != 24 || len(sc.Built.Drawables) == 0 {
		t.Fatalf("obj: %v, %+v", err, doc.MeshArrayReport)
	}
	if doc, _ := arrayRun(t, in, out, "-transforms", csv, "-jitter", "0.5", "-seed", "3"); doc.Bounds.Max[0] == 6 {
		t.Fatalf("-jitter moved nothing: %+v", doc.Bounds)
	}
	for _, flags := range []string{"-mode grid", "-count 3", "-merge 0.1"} {
		args := append([]string{"array", in, "-o", out, "-transforms", csv}, strings.Fields(flags)...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage || !strings.Contains(stderr, "-transforms") {
			t.Errorf("%s: exit %d, %s", flags, code, stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "array", in, "-o", out, "-transforms", filepath.Join(dir, "none.csv")); code != clicore.ExitFailed || !strings.Contains(stderr, "none.csv") {
		t.Errorf("missing file: exit %d, %s", code, stderr)
	}
}

// TestArrayCenterAndFaceCenter lays a grid out around the origin, and turns the copies of a ring so their fronts face its middle.
func TestArrayCenterAndFaceCenter(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "box.glb"), filepath.Join(dir, "out.glb")
	clitest2.WriteTransformedTestGLB(t, in, "box", clitest1.MakeCLIUnitBox(), math3d.TransformIdentity())
	doc, _ := arrayRun(t, in, out, "-mode", "grid", "-grid", "3,1,2", "-offset", "2.5,0,4", "-center", "-separate-nodes")
	if c := doc.Bounds.Center; doc.Copies != 6 || math.Abs(c[0]) > 1e-3 || math.Abs(c[2]) > 1e-3 || math.Abs(doc.Bounds.Size[0]-6) > 1e-3 {
		t.Fatalf("grid %+v, want it 6 wide around the origin", doc.Bounds)
	}
	_, g := arrayRun(t, in, out, "-mode", "radial", "-count", "6", "-radius", "3", "-face-center", "-separate-nodes")
	seen := 0
	for _, n := range g.Nodes {
		if n.Mesh < 0 || math.Hypot(float64(n.Translation.X), float64(n.Translation.Z)) < 1 {
			continue
		}
		seen++
		front := n.Rotation.RotateVec3(math3d.Vec3{Z: 1})
		if x, z := n.Translation.X/-3, n.Translation.Z/-3; math.Abs(float64(front.X-x)) > 1e-4 || math.Abs(float64(front.Z-z)) > 1e-4 {
			t.Errorf("copy at %v faces %v, want the middle", n.Translation, front)
		}
	}
	if seen != 6 {
		t.Fatalf("%d copies around the axis, want 6", seen)
	}
	for _, flags := range []string{"-center", "-face-center", "-mode radial -axis x -face-center", "-mode radial -align=false -face-center"} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"array", in, "-o", out}, strings.Fields(flags)...)...); code != clicore.ExitUsage {
			t.Errorf("%s: exit %d, %s", flags, code, stderr)
		}
	}
}

// TestArrayKeepsMaterialNames repeats a model, joined and as nodes, and closes its ends with another: every material keeps its name.
func TestArrayKeepsMaterialNames(t *testing.T) {
	dir := t.TempDir()
	in, lid, out := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "lid.glb"), filepath.Join(dir, "out.glb")
	clitest2.WriteMergeTestCubeGLB(t, in, "crate", math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1})
	clitest2.WriteMergeTestCubeGLB(t, lid, "lid", math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.6, W: 1})
	for flags, want := range map[string]string{
		"-mode grid -grid 2,1,2":                   "crate_mat",
		"-mode grid -grid 2,1,2 -separate-nodes":   "crate_mat",
		"-count 3 -start-cap " + lid:               "crate_mat lid_mat",
		"-count 3 -separate-nodes -end-cap " + lid: "crate_mat lid_mat",
	} {
		_, g := arrayRun(t, in, out, strings.Fields(flags)...)
		var names []string
		for _, m := range g.Materials {
			names = append(names, m.Name)
		}
		slices.Sort(names)
		if got := strings.Join(names, " "); got != want {
			t.Errorf("array %s: materials %q, want %q", flags, got, want)
		}
	}
}
