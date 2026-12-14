package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLIUnitBox() render3d.Mesh {
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: -0.5, Z: 0.5}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}}},
	}
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	uv := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(pos))
		for k := range 4 {
			pos = append(pos, f.v[k])
			nrm = append(nrm, f.n)
			uvs = append(uvs, uv[k])
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestArrayCLILinearMergeAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box-linear.glb")
	outPath2 := filepath.Join(dir, "box-linear-2.glb")

	writeTransformedTestGLB(t, inPath, "box", makeCLIUnitBox(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"array", inPath,
		"-mode", "linear",
		"-count", "3",
		"-relative", "1,0,0",
		"-uv-offset", "1,0",
		"-merge", "0.001",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln array linear exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc arrayResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "array" || doc.Mode != "linear" {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Copies != 3 || doc.MergedVertices == 0 || doc.Vertices >= 72 {
		t.Fatalf("expected merged seam vertices to reduce vertex count below 72, got %+v", doc.MeshArrayReport)
	}
	if doc.Bounds == nil || math.Abs(doc.Bounds.Size[0]-3.0) > 1e-3 {
		t.Fatalf("expected width=3.0, got bounds=%+v", doc.Bounds)
	}

	// Verify determinism: identical second run produces byte-identical GLB.
	var stdout2, stderr2 bytes.Buffer
	code = Run([]string{
		"array", inPath,
		"-mode", "linear",
		"-count", "3",
		"-relative", "1,0,0",
		"-uv-offset", "1,0",
		"-merge", "0.001",
		"-o", outPath2,
		"-json",
	}, nil, &stdout2, &stderr2)
	if code != ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr2.String())
	}
	b1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}

	// GLB round-trip reload check.
	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload arrayed GLB failed: err=%v ds=%v", err, ds)
	}
}

func TestArrayCLIRadialGridSpiralAndSeparateNodes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	writeTransformedTestGLB(t, inPath, "box", makeCLIUnitBox(), math3d.TransformIdentity())

	// 1. Radial with -separate-nodes -> verify named glTF nodes copy_000..copy_005 after round-trip.
	radialOut := filepath.Join(dir, "radial.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"array", inPath,
		"-mode", "radial",
		"-count", "6",
		"-axis", "y",
		"-radius", "3",
		"-sweep", "360",
		"-separate-nodes",
		"-o", radialOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("radial exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var radialDoc arrayResult
	if err := json.Unmarshal(stdout.Bytes(), &radialDoc); err != nil {
		t.Fatal(err)
	}
	if radialDoc.Copies != 6 || radialDoc.Nodes != 6 || !radialDoc.SeparateNodes {
		t.Fatalf("unexpected radial report: %+v", radialDoc.MeshArrayReport)
	}
	reloaded, ds, err := loadMeshInput(radialOut)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload radial GLB failed: err=%v ds=%v", err, ds)
	}
	if len(reloaded.Built.Drawables) != 6 {
		t.Fatalf("reloaded radial drawables = %d, want 6", len(reloaded.Built.Drawables))
	}
	for i, d := range reloaded.Built.Drawables {
		wantName := "copy_00" + string(rune('0'+i))
		if d.Node == nil || d.Node.Name != wantName {
			t.Errorf("drawable %d node name = %q, want %q", i, d.Node.Name, wantName)
		}
	}

	// 2. Grid 2,1,3 = 6 copies with text output.
	gridOut := filepath.Join(dir, "grid.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"array", inPath,
		"-mode", "grid",
		"-grid", "2,1,3",
		"-jitter", "0.05",
		"-seed", "7",
		"-o", gridOut,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("grid exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "mode=grid, copies=6") {
		t.Errorf("unexpected grid text output: %q", stdout.String())
	}

	// 3. Spiral with height and turns.
	spiralOut := filepath.Join(dir, "spiral.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"array", inPath,
		"-mode", "spiral",
		"-count", "8",
		"-radius", "2",
		"-turns", "1.5",
		"-height", "3.5",
		"-o", spiralOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("spiral exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var spiralDoc arrayResult
	if err := json.Unmarshal(stdout.Bytes(), &spiralDoc); err != nil {
		t.Fatal(err)
	}
	if spiralDoc.Copies != 8 || spiralDoc.Bounds == nil || math.Abs(spiralDoc.Bounds.Size[1]-4.5) > 1e-2 {
		t.Fatalf("unexpected spiral report (unit box + 3.5 height = 4.5): %+v", spiralDoc.MeshArrayReport)
	}
}

func TestArrayCLIUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"array"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage with no args, got %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"array", "in.glb", "-mode", "bogus"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for invalid mode, got %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"array", "in.glb", "-mode", "grid", "-grid", "0,1,2"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for invalid grid, got %d", code)
	}
}
