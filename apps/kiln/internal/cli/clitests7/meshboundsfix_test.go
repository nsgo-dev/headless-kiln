package clitests7

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// mbfxCorruptPositionBounds rewrites the JSON chunk of a GLB so the first POSITION accessor
// has a deliberately stale max [99, 99, 99] while keeping the BIN chunk untouched.
func mbfxCorruptPositionBounds(t *testing.T, glb []byte) []byte {
	t.Helper()
	if len(glb) < 20 {
		t.Fatalf("glb too short")
	}
	jsonLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	jsonEnd := 20 + jsonLen
	var doc map[string]any
	if err := json.Unmarshal(glb[20:jsonEnd], &doc); err != nil {
		t.Fatalf("unmarshal glb json: %v", err)
	}
	meshes := doc["meshes"].([]any)
	prim0 := meshes[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	posIdx := int(prim0["attributes"].(map[string]any)["POSITION"].(float64))
	accs := doc["accessors"].([]any)
	accs[posIdx].(map[string]any)["max"] = []float64{99, 99, 99}

	newJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal mutated json: %v", err)
	}
	for len(newJSON)%4 != 0 {
		newJSON = append(newJSON, 0x20)
	}
	rest := glb[jsonEnd:]
	total := 12 + 8 + len(newJSON) + len(rest)
	out := make([]byte, total)
	copy(out[0:8], glb[0:8])
	binary.LittleEndian.PutUint32(out[8:12], uint32(total))
	binary.LittleEndian.PutUint32(out[12:16], uint32(len(newJSON)))
	binary.LittleEndian.PutUint32(out[16:20], 0x4E4F534A)
	copy(out[20:20+len(newJSON)], newJSON)
	copy(out[20+len(newJSON):], rest)
	return out
}

func TestMeshBoundsFixCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	cleanPath := filepath.Join(dir, "clean.glb")
	clitest2.MbndWriteTestBoxGLB(t, cleanPath, math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 4, Z: 1})

	cleanBytes, err := os.ReadFile(cleanPath)
	if err != nil {
		t.Fatalf("read clean glb: %v", err)
	}
	corruptPath := filepath.Join(dir, "corrupt.glb")
	if err := os.WriteFile(corruptPath, mbfxCorruptPositionBounds(t, cleanBytes), 0o644); err != nil {
		t.Fatalf("write corrupt glb: %v", err)
	}

	// 1. -check-only on corrupted GLB fails (human output).
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"meshboundsfix", "-check-only", corruptPath}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Fatalf("check-only corrupt exit=%d, want %d; stdout=%s stderr=%s", code, clicore.ExitFailed, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "FAIL") {
		t.Fatalf("expected FAIL in stdout, got:\n%s", stdout.String())
	}

	// 2. -check-only -json on corrupted GLB fails with JSON report.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"meshboundsfix", "-check-only", "-json", corruptPath}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Fatalf("check-only json corrupt exit=%d, want %d", code, clicore.ExitFailed)
	}
	var checkDoc clipose.MbfxResult
	if err := json.Unmarshal(stdout.Bytes(), &checkDoc); err != nil {
		t.Fatalf("unmarshal check json: %v\n%s", err, stdout.String())
	}
	if checkDoc.OK || checkDoc.Pass || checkDoc.Command != "meshboundsfix" || checkDoc.StaleBefore != 1 || checkDoc.FixedCount != 1 {
		t.Fatalf("unexpected check-only json doc: %+v", checkDoc)
	}

	// 3. Repair corrupted GLB with -o and -json.
	fixedPath := filepath.Join(dir, "fixed.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"meshboundsfix", "-o", fixedPath, "-json", corruptPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("repair exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var fixDoc clipose.MbfxResult
	if err := json.Unmarshal(stdout.Bytes(), &fixDoc); err != nil {
		t.Fatalf("unmarshal fix json: %v\n%s", err, stdout.String())
	}
	if !fixDoc.OK || !fixDoc.Pass || fixDoc.FixedCount != 1 || fixDoc.Output != fixedPath {
		t.Fatalf("unexpected fix json doc: %+v", fixDoc)
	}
	fixedBytes, err := os.ReadFile(fixedPath)
	if err != nil {
		t.Fatalf("read fixed glb: %v", err)
	}
	if _, err := gltf.Load(fixedBytes, nil); err != nil {
		t.Fatalf("gltf.Load on fixed glb failed: %v", err)
	}

	// 4. -check-only on repaired GLB passes.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"meshboundsfix", "-check-only", fixedPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("check-only fixed exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "PASS") {
		t.Fatalf("expected PASS in stdout, got:\n%s", stdout.String())
	}

	// 5. -pad 0.5 expands POSITION bounds.
	paddedPath := filepath.Join(dir, "padded.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"meshboundsfix", "-o", paddedPath, "-pad", "0.5", "-json", fixedPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("pad exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var padDoc clipose.MbfxResult
	if err := json.Unmarshal(stdout.Bytes(), &padDoc); err != nil {
		t.Fatalf("unmarshal pad json: %v\n%s", err, stdout.String())
	}
	if !padDoc.OK || padDoc.Pad != 0.5 || len(padDoc.Accessors) < 1 {
		t.Fatalf("unexpected pad doc: %+v", padDoc)
	}
	acc0 := padDoc.Accessors[0]
	if !acc0.Padded || math.Abs(acc0.AfterMin[0]-(-1.5)) > 1e-5 || math.Abs(acc0.AfterMax[1]-4.5) > 1e-5 {
		t.Fatalf("unexpected padded bounds: %+v", acc0)
	}

	// 6. -all inspects every numeric accessor.
	allPath := filepath.Join(dir, "all.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"meshboundsfix", "-o", allPath, "-all", "-json", fixedPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("all exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var allDoc clipose.MbfxResult
	if err := json.Unmarshal(stdout.Bytes(), &allDoc); err != nil {
		t.Fatalf("unmarshal all json: %v\n%s", err, stdout.String())
	}
	if allDoc.InspectedCount != allDoc.TotalAccessors || allDoc.InspectedCount <= 1 {
		t.Fatalf("expected all accessors inspected (%d/%d)", allDoc.InspectedCount, allDoc.TotalAccessors)
	}
}

func TestMeshBoundsFixCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	clitest2.MbndWriteTestBoxGLB(t, inPath, math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})

	cases := [][]string{
		{"meshboundsfix"},
		{"meshboundsfix", inPath},
		{"meshboundsfix", "-o", filepath.Join(dir, "out.glb"), "-pad", "-0.5", inPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("Run(%v) exit=%d, want %d; stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
