package cmdb

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBridgeCLISingleAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "arch_a.glb")
	outB := filepath.Join(dir, "arch_b.glb")

	run := func(outPath string) bridgeResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"bridge",
			"-style", "stone-arch",
			"-length", "14",
			"-width", "3.4",
			"-height", "3.0",
			"-arches", "3",
			"-arch-rise", "1.2",
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("bridge exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc bridgeResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "bridge" || resA.Style != "stone-arch" || resA.Arches != 3 || resA.Seed != 7 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	wantMats := []string{"deck", "structure", "railing", "metal"}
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

func TestBridgeCLIKitBatchExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bridge-kit")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"bridge",
		"-style", "kit",
		"-out-dir", dir,
		"-length", "10",
		"-width", "3",
		"-height", "2.5",
		"-arches", "2",
		"-sag", "0.6",
		"-seed", "3",
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("bridge kit exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc bridgeResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode kit json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "bridge" || doc.Style != "kit" || doc.OutDir != dir {
		t.Fatalf("unexpected kit envelope: %+v", doc)
	}

	wantStyles := sceneobject.BridgeKitStyles()
	if len(doc.Bridges) != len(wantStyles) {
		t.Fatalf("expected %d kit bridges, got %d", len(wantStyles), len(doc.Bridges))
	}
	for i, want := range wantStyles {
		got := doc.Bridges[i]
		if got.Style != want {
			t.Errorf("bridge[%d] = %q, want %q", i, got.Style, want)
		}
		wantFile := filepath.Join(dir, strings.ReplaceAll(want, "-", "_")+".glb")
		if got.File != wantFile {
			t.Errorf("bridge[%d].File = %q, want %q", i, got.File, wantFile)
		}
		info, err := os.Stat(wantFile)
		if err != nil {
			t.Errorf("missing exported GLB %s: %v", wantFile, err)
			continue
		}
		if info.Size() == 0 || int(info.Size()) != got.Bytes {
			t.Errorf("GLB %s size=%d, json bytes=%d", wantFile, info.Size(), got.Bytes)
		}
		if !got.HasTangents || got.Triangles <= 0 || got.Vertices <= 0 {
			t.Errorf("bridge %s missing tangents or geometry: %+v", want, got)
		}
	}
}

func TestBridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"bridge"},
		{"bridge", "-o", filepath.Join(dir, "bad.obj")},
		{"bridge", "extra.yaml", "-o", filepath.Join(dir, "b.glb")},
		{"bridge", "-style", "kit"},
		{"bridge", "-style", "kit", "-o", filepath.Join(dir, "kit.glb"), "-out-dir", dir},
		{"bridge", "-style", "timber", "-out-dir", dir},
		{"bridge", "-style", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"bridge", "-style", "stone-arch", "-arches", "6", "-o", filepath.Join(dir, "x.glb")},
		{"bridge", "-style", "suspension", "-sag", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"bridge", "-style", "catwalk", "-deck-color", "bad", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
