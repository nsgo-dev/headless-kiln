package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// runEdgeMarkCLI runs kiln with args plus -json and decodes the result into doc.
func runEdgeMarkCLI(t *testing.T, doc any, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append(args, "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), doc); err != nil {
		t.Fatalf("kiln %v: %v\n%s", args, err, stdout.String())
	}
}

func readEdgeMarks(t *testing.T, model string) []edgemarks.Edge {
	t.Helper()
	f, err := edgemarks.Read(edgemarks.Path(model))
	if err != nil {
		t.Fatal(err)
	}
	return f.Edges
}

func TestEdgeMarkPipelineCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	// Moved off the origin, so the sidecar's world-space positions differ from the mesh's own.
	xform := math3d.TransformIdentity()
	xform.Pos = math3d.Vec3{X: 2}
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIEsplitWeldedCube(), xform)

	// 1. Crease every cube edge by angle range.
	creased := filepath.Join(dir, "creased.glb")
	var mark climatops.EdgemarkResult
	runEdgeMarkCLI(t, &mark, "edgemark", inPath, "-select", "angle:80-100", "-crease", "1", "-o", creased)
	if mark.SelectedEdges != 12 || mark.CreaseEdges != 12 || mark.SharpEdges != 0 {
		t.Fatalf("crease marking = %+v", mark.Report)
	}
	if len(mark.Sidecars) != 1 || mark.Sidecars[0] != edgemarks.Path(creased) {
		t.Fatalf("sidecars = %v, want %s", mark.Sidecars, edgemarks.Path(creased))
	}

	// 2. Mark the four top edges sharp from an edges file in world space; the creases carry over from the input's sidecar.
	edgesFile := filepath.Join(dir, "top.txt")
	top := "1.5 0.5 -0.5 2.5 0.5 -0.5\n2.5 0.5 -0.5 2.5 0.5 0.5\n2.5 0.5 0.5 1.5 0.5 0.5\n1.5 0.5 0.5 1.5 0.5 -0.5\n"
	if err := os.WriteFile(edgesFile, []byte(top), 0o644); err != nil {
		t.Fatal(err)
	}
	marked := filepath.Join(dir, "marked.glb")
	runEdgeMarkCLI(t, &mark, "edgemark", creased, "-select", "edges:"+edgesFile, "-sharp", "-o", marked)
	if mark.SelectedEdges != 4 || mark.CreaseEdges != 12 || mark.SharpEdges != 4 {
		t.Fatalf("sharp marking = %+v", mark.Report)
	}

	// 3. Catmull-Clark keeps the fully creased cube a cube and hands each mark to the child edges.
	sub := filepath.Join(dir, "sub.glb")
	var sd clitintmask.SubdivResult
	runEdgeMarkCLI(t, &sd, "subdiv", marked, "-scheme", "catmull", "-levels", "2", "-o", sub)
	if sd.MarkedEdges != 12 || sd.CreaseEdgeCount != 12 {
		t.Fatalf("subdiv report = %+v", sd.SubdivReport)
	}
	if sd.Bounds.Min != [3]float64{1.5, -0.5, -0.5} || sd.Bounds.Max != [3]float64{2.5, 0.5, 0.5} {
		t.Fatalf("creased cube bounds = %v..%v, want the cube's", sd.Bounds.Min, sd.Bounds.Max)
	}
	sc, ds, err := climesh.LoadMeshInput(sub)
	if err != nil || len(ds) > 0 {
		t.Fatalf("reload %s: %v %v", sub, err, ds)
	}
	for _, p := range sc.Built.Drawables[0].Parts[0].Mesh.Positions {
		if d := max(math.Abs(float64(p.X)), math.Abs(float64(p.Y)), math.Abs(float64(p.Z))); math.Abs(d-0.5) > 1e-5 {
			t.Fatalf("subdivided vertex %v left the cube's surface", p)
		}
	}
	subMarks := readEdgeMarks(t, sub)
	sharp := 0
	for _, e := range subMarks {
		if e.Sharp {
			sharp++
		}
	}
	if len(subMarks) != 48 || sharp != 16 {
		t.Fatalf("subdivided sidecar has %d edges, %d sharp; want 48 and 16", len(subMarks), sharp)
	}

	// 4. Edge split splits exactly the sharp-marked edges when no edge is sharp by angle.
	split := filepath.Join(dir, "split.glb")
	var es climatops.EdgesplitResult
	runEdgeMarkCLI(t, &es, "edgesplit", sub, "-angle", "180", "-o", split)
	if es.SharpEdges != 16 || es.MarkedEdges != 48 {
		t.Fatalf("edgesplit report = %+v", es.EdgeSplitReport)
	}
	if got := readEdgeMarks(t, split); len(got) != 48 {
		t.Fatalf("split sidecar has %d edges, want 48", len(got))
	}
	var plain climatops.EdgesplitResult
	runEdgeMarkCLI(t, &plain, "edgesplit", sub, "-angle", "180", "-edge-marks", "none", "-o", filepath.Join(dir, "plain.glb"))
	if plain.SharpEdges != 0 || plain.MarkedEdges != 0 || len(plain.Sidecars) != 0 {
		t.Fatalf("edgesplit -edge-marks none report = %+v sidecars %v", plain.EdgeSplitReport, plain.Sidecars)
	}

	// 5. Output is deterministic, sidecar included.
	sub2 := filepath.Join(dir, "sub2.glb")
	runEdgeMarkCLI(t, &sd, "subdiv", marked, "-scheme", "catmull", "-levels", "2", "-o", sub2)
	for _, pair := range [][2]string{{sub, sub2}, {edgemarks.Path(sub), edgemarks.Path(sub2)}} {
		a, errA := os.ReadFile(pair[0])
		b, errB := os.ReadFile(pair[1])
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Fatalf("%s and %s differ", pair[0], pair[1])
		}
	}
}

func TestEdgeMarkBevelWeightsCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIEsplitWeldedCube(), math3d.TransformIdentity())

	edgesFile := filepath.Join(dir, "edge.json")
	if err := os.WriteFile(edgesFile, []byte(`{"edges": [[[-0.5, 0.5, 0.5], [0.5, 0.5, 0.5]]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	weighted := filepath.Join(dir, "weighted.glb")
	var mark climatops.EdgemarkResult
	runEdgeMarkCLI(t, &mark, "edgemark", inPath, "-select", "edges:"+edgesFile, "-bevel-weight", "1", "-o", weighted)
	if mark.SelectedEdges != 1 || mark.BevelEdges != 1 {
		t.Fatalf("bevel weight marking = %+v", mark.Report)
	}

	var bv struct {
		clicore.JSONResult
		BeveledEdges int `json:"beveledEdges"`
		MarkedEdges  int `json:"markedEdges"`
	}
	runEdgeMarkCLI(t, &bv, "bevel", weighted, "-weights", "-width", "0.1", "-o", filepath.Join(dir, "beveled.glb"))
	if bv.BeveledEdges != 1 || bv.MarkedEdges != 1 {
		t.Fatalf("bevel -weights beveled %d edges (%d marked), want 1", bv.BeveledEdges, bv.MarkedEdges)
	}
	runEdgeMarkCLI(t, &bv, "bevel", weighted, "-width", "0.1", "-o", filepath.Join(dir, "angle.glb"))
	if bv.BeveledEdges != 12 {
		t.Fatalf("bevel by angle beveled %d edges, want all 12", bv.BeveledEdges)
	}
}

func TestEdgeMarkUsageErrorsCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIEsplitWeldedCube(), math3d.TransformIdentity())
	missing := filepath.Join(dir, "missing.txt")
	if err := os.WriteFile(missing, []byte("9 9 9 8 8 8\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.glb")
	for name, args := range map[string][]string{
		"no mark":         {"edgemark", inPath, "-select", "angle:80", "-o", out},
		"no select":       {"edgemark", inPath, "-crease", "1", "-o", out},
		"unknown source":  {"edgemark", inPath, "-select", "uv", "-crease", "1", "-o", out},
		"crease range":    {"edgemark", inPath, "-select", "angle:80", "-crease", "2", "-o", out},
		"angle range":     {"edgemark", inPath, "-select", "angle:100-80", "-crease", "1", "-o", out},
		"unmatched edge":  {"edgemark", inPath, "-select", "edges:" + missing, "-crease", "1", "-o", out},
		"missing group":   {"edgemark", inPath, "-select", "vgroup:Spine", "-crease", "1", "-o", out},
		"nothing picked":  {"edgemark", inPath, "-select", "material", "-crease", "1", "-o", out},
		"weights no mark": {"bevel", inPath, "-weights", "-o", out},
		"weights vertex":  {"bevel", inPath, "-weights", "-affect", "vertices", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%s: exit=%d, want usage error; stderr=%s", name, code, stderr.String())
		}
	}
	for _, cmd := range []string{"subdiv", "bevel", "edgesplit"} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{cmd, inPath, "-edge-marks", missing + ".json", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), "-edge-marks: ") {
			t.Errorf("%s with missing marks: exit=%d, want %d; stderr=%s", cmd, code, clicore.ExitFailed, stderr.String())
		}
	}
}
