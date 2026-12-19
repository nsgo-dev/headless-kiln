package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestWireCLICubeJSONRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "cube-wire-1.glb")
	out2 := filepath.Join(dir, "cube-wire-2.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"wire", inPath, "-thickness", "0.02", "-sides", "6", "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln wire exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitexpack.WireResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "wire" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Parts != 1 || doc.Struts != 12 || doc.SkippedDiagonals != 6 || doc.Joints != 8 {
		t.Fatalf("unexpected wire report: %+v", doc.WireframeReport)
	}

	reloaded, ds, err := climesh.LoadMeshInput(out1)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload wireframe GLB failed: err=%v ds=%v", err, ds)
	}

	// Determinism: second run produces byte-identical GLB and clean text summary.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"wire", inPath, "-thickness", "0.02", "-sides", "6", "-o", out2}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "struts 12") || !strings.Contains(stdout.String(), "joints 8") {
		t.Fatalf("unexpected text summary:\n%s", stdout.String())
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestWireCLISkipDiagonalsFalseAndMinAngle(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outAll := filepath.Join(dir, "cube-all.glb")
	outCrease := filepath.Join(dir, "cube-crease.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"wire", inPath, "-skip-diagonals=false", "-joints=false", "-sides", "4", "-o", outAll, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("skip-diagonals=false exit=%d stderr=%s", code, stderr.String())
	}
	var docAll clitexpack.WireResult
	if err := json.Unmarshal(stdout.Bytes(), &docAll); err != nil {
		t.Fatalf("unmarshal all: %v", err)
	}
	if docAll.Struts != 18 || docAll.SkippedDiagonals != 0 || docAll.Joints != 0 {
		t.Fatalf("unexpected all-edges report: %+v", docAll.WireframeReport)
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"wire", inPath, "-skip-diagonals=false", "-min-angle", "15", "-o", outCrease, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("min-angle 15 exit=%d stderr=%s", code, stderr.String())
	}
	var docCrease clitexpack.WireResult
	if err := json.Unmarshal(stdout.Bytes(), &docCrease); err != nil {
		t.Fatalf("unmarshal crease: %v", err)
	}
	if docCrease.Struts != 12 || docCrease.FilteredEdges != 6 {
		t.Fatalf("unexpected crease report: %+v", docCrease.WireframeReport)
	}
}

func TestWireCLIReplaceFalseHologramOverlay(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-holo.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"wire", inPath,
		"-replace=false",
		"-color", "#00e5ff",
		"-metallic", "0.1",
		"-roughness", "0.2",
		"-emissive", "2.0",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("replace=false exit=%d stderr=%s", code, stderr.String())
	}
	var doc clitexpack.WireResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal holo: %v", err)
	}
	if !doc.OK || doc.Struts != 12 {
		t.Fatalf("unexpected holo result: %+v", doc)
	}

	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload holo GLB failed: err=%v ds=%v", err, ds)
	}
	var partCount int
	var hasEmissiveWire bool
	matIDs := make(map[uint32]bool)
	for _, d := range reloaded.Built.Drawables {
		for _, p := range d.Parts {
			partCount++
			matIDs[p.MaterialID] = true
			if p.Material.Emissive.Z > 0.5 && p.Material.Emissive.Y > 0.5 {
				hasEmissiveWire = true
			}
		}
	}
	if partCount != 2 {
		t.Fatalf("expected 2 parts (original + overlay), got %d", partCount)
	}
	if len(matIDs) != 2 {
		t.Fatalf("expected 2 distinct material slots, got %d", len(matIDs))
	}
	if !hasEmissiveWire {
		t.Fatal("expected glowing cyan emissive wireframe material after GLB round-trip")
	}
}

func TestWireCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"wire"}},
		{"zero thickness", []string{"wire", "a.glb", "-thickness", "0"}},
		{"negative thickness", []string{"wire", "a.glb", "-thickness", "-0.01"}},
		{"sides too low", []string{"wire", "a.glb", "-sides", "2"}},
		{"sides too high", []string{"wire", "a.glb", "-sides", "64"}},
		{"min-angle out of range", []string{"wire", "a.glb", "-min-angle", "200"}},
		{"metallic out of range", []string{"wire", "a.glb", "-metallic", "1.5"}},
		{"roughness out of range", []string{"wire", "a.glb", "-roughness", "-0.1"}},
		{"negative emissive", []string{"wire", "a.glb", "-emissive", "-0.5"}},
		{"bad color", []string{"wire", "a.glb", "-color", "notacolor"}},
		{"bad output ext", []string{"wire", "a.glb", "-o", "out.png"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("args=%v: exit=%d, want %d (stderr=%s)", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}
