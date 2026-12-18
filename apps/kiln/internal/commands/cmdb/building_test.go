package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBuildingCLISingleAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "medieval_a.glb")
	outB := filepath.Join(dir, "medieval_b.glb")

	run := func(outPath string) buildingResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"building",
			"-style", "medieval",
			"-floors", "3",
			"-width", "7.5",
			"-depth", "5.5",
			"-floor-height", "3.0",
			"-roof", "gable",
			"-seed", "7",
			"-facade-color", "#e3d7c3",
			"-trim-color", "#5c3d28",
			"-roof-color", "#8b3e2f",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("building exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc buildingResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "building" || resA.Style != "medieval" || resA.Roof != "gable" || resA.Floors != 3 || resA.Seed != 7 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	wantMats := []string{"facade", "trim", "glass", "roof", "emissive"}
	if !slices.Equal(resA.Materials, wantMats) {
		t.Fatalf("materials = %v, want %v", resA.Materials, wantMats)
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestBuildingCLICityBlockCombinedAndOutDir(t *testing.T) {
	dir := t.TempDir()
	blockGLB := filepath.Join(dir, "city_block.glb")
	outDir := filepath.Join(dir, "lots")

	// Combined city block GLB.
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"building",
		"-style", "mixed",
		"-block", "2x2",
		"-spacing", "2.5",
		"-floors", "4",
		"-width", "8",
		"-depth", "6",
		"-seed", "9",
		"-o", blockGLB,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("building combined block exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var doc buildingResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode block json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "building" || doc.Block != "2x2" || doc.File != blockGLB || len(doc.Buildings) != 4 {
		t.Fatalf("unexpected combined block envelope: %+v", doc)
	}
	if info, err := os.Stat(blockGLB); err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
		t.Fatalf("combined block GLB stat err=%v size=%v doc.Bytes=%d", err, info, doc.Bytes)
	}

	// Individual building GLBs via -out-dir.
	out.Reset()
	errBuf.Reset()
	code = Run([]string{
		"building",
		"-style", "modern",
		"-block", "2x3",
		"-spacing", "2.0",
		"-seed", "5",
		"-out-dir", outDir,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("building out-dir block exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var dirDoc buildingResult
	if err := json.Unmarshal(out.Bytes(), &dirDoc); err != nil {
		t.Fatalf("decode out-dir json: %v\n%s", err, out.String())
	}
	if !dirDoc.OK || dirDoc.Block != "2x3" || dirDoc.OutDir != outDir || len(dirDoc.Buildings) != 6 {
		t.Fatalf("unexpected out-dir envelope: %+v", dirDoc)
	}
	for i, item := range dirDoc.Buildings {
		info, err := os.Stat(item.File)
		if err != nil {
			t.Errorf("building[%d] missing GLB %s: %v", i, item.File, err)
			continue
		}
		if info.Size() == 0 || int(info.Size()) != item.Bytes {
			t.Errorf("building[%d] GLB size=%d, json bytes=%d", i, info.Size(), item.Bytes)
		}
		if !item.HasTangents || item.Triangles <= 0 || item.Vertices <= 0 {
			t.Errorf("building[%d] invalid stats: %+v", i, item)
		}
	}
}

func TestBuildingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"building"},
		{"building", "-o", filepath.Join(dir, "bad.obj")},
		{"building", "extra.yaml", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-style", "mixed", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-style", "unknown", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-roof", "dome", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-floors", "15", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-out-dir", dir},
		{"building", "-block", "2x2"},
		{"building", "-block", "2x2", "-o", filepath.Join(dir, "b.glb"), "-out-dir", dir},
		{"building", "-block", "3x0", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-block", "bad", "-o", filepath.Join(dir, "b.glb")},
		{"building", "-facade-color", "invalid", "-o", filepath.Join(dir, "b.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
