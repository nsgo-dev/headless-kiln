package cmdg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"os"
	"path/filepath"
	"testing"
)

func TestGrassCLISingleAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tuft_a.glb")
	outB := filepath.Join(dir, "tuft_b.glb")

	run := func(outPath string) grassResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"grass",
			"-preset", "tuft",
			"-blades", "20",
			"-height", "0.5",
			"-width", "0.045",
			"-radius", "0.28",
			"-droop", "0.4",
			"-seed", "7",
			"-color", "#4b802c",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("grass exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc grassResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "grass" || resA.Preset != "tuft" || resA.Seed != 7 || resA.Blades != 20 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || !resA.HasWindColors || resA.Bounds == nil {
		t.Fatalf("expected valid geometry, tangents, wind colors and bounds: %+v", resA)
	}
	if len(resA.Materials) != 1 || resA.Materials[0] != "foliage" {
		t.Fatalf("expected [foliage] materials, got %v", resA.Materials)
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

func TestGrassCLIFlowerDualMaterial(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "flower.glb")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"grass",
		"-preset", "flower",
		"-seed", "11",
		"-color", "#3e7428",
		"-flower-color", "#ff6699",
		"-o", outPath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("flower grass exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc grassResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode flower json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Preset != "flower" || doc.Flowers < 3 || doc.Flowers > 5 {
		t.Fatalf("unexpected flower result: %+v", doc)
	}
	if len(doc.Materials) != 2 || doc.Materials[0] != "foliage" || doc.Materials[1] != "flower" {
		t.Fatalf("expected [foliage flower] materials, got %v", doc.Materials)
	}
}

func TestGrassCLIKitBatchExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "grass-kit")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"grass",
		"-preset", "kit",
		"-out-dir", dir,
		"-seed", "5",
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("grass kit exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc grassResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode kit json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "grass" || doc.Preset != "kit" || doc.OutDir != dir {
		t.Fatalf("unexpected kit envelope: %+v", doc)
	}

	wantPresets := scenevfx.GrassKitPresets()
	if len(doc.Clumps) != len(wantPresets) {
		t.Fatalf("expected %d kit clumps, got %d", len(wantPresets), len(doc.Clumps))
	}
	for i, want := range wantPresets {
		got := doc.Clumps[i]
		if got.Preset != want {
			t.Errorf("clump[%d] = %q, want %q", i, got.Preset, want)
		}
		wantFile := filepath.Join(dir, want+".glb")
		if got.File != wantFile {
			t.Errorf("clump[%d].File = %q, want %q", i, got.File, wantFile)
		}
		info, err := os.Stat(wantFile)
		if err != nil {
			t.Errorf("missing exported GLB %s: %v", wantFile, err)
			continue
		}
		if info.Size() == 0 || int(info.Size()) != got.Bytes {
			t.Errorf("GLB %s size=%d, json bytes=%d", wantFile, info.Size(), got.Bytes)
		}
		if !got.HasTangents || !got.HasWindColors || got.Triangles <= 0 || got.Vertices <= 0 {
			t.Errorf("clump %s missing tangents, wind colors, or geometry: %+v", want, got)
		}
	}
}

func TestGrassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"grass"},
		{"grass", "-o", filepath.Join(dir, "bad.obj")},
		{"grass", "extra.yaml", "-o", filepath.Join(dir, "tuft.glb")},
		{"grass", "-preset", "kit"},
		{"grass", "-preset", "kit", "-o", filepath.Join(dir, "kit.glb"), "-out-dir", dir},
		{"grass", "-preset", "tuft", "-out-dir", dir},
		{"grass", "-preset", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"grass", "-blades", "1", "-o", filepath.Join(dir, "x.glb")},
		{"grass", "-height", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"grass", "-droop", "-0.5", "-o", filepath.Join(dir, "x.glb")},
		{"grass", "-color", "bad", "-o", filepath.Join(dir, "x.glb")},
		{"grass", "-preset", "flower", "-flower-color", "bad", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
