package cmda

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchCLISinglePieceDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "wall_door_a.glb")
	outB := filepath.Join(dir, "wall_door_b.glb")

	run := func(outPath string) archResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"arch",
			"-piece", "wall-door",
			"-grid", "2",
			"-height", "3",
			"-thickness", "0.25",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("arch exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc archResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "arch" || resA.Piece != "wall-door" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if len(resA.Materials) != 2 || resA.Materials[0] != "wall" || resA.Materials[1] != "trim" {
		t.Fatalf("expected wall+trim materials, got %v", resA.Materials)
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

func TestArchCLIKitBatchExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kit")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"arch",
		"-piece", "kit",
		"-out-dir", dir,
		"-grid", "2",
		"-height", "3",
		"-thickness", "0.25",
		"-wall-color", "#d8d2c6",
		"-trim-color", "#7a6a58",
		"-floor-color", "#8f8a82",
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("arch kit exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc archResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode kit json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "arch" || doc.Piece != "kit" || doc.OutDir != dir {
		t.Fatalf("unexpected kit envelope: %+v", doc)
	}

	wantPieces := sceneprop.ArchKitPieces()
	if len(doc.Pieces) != len(wantPieces) {
		t.Fatalf("expected %d kit pieces, got %d", len(wantPieces), len(doc.Pieces))
	}
	for i, want := range wantPieces {
		got := doc.Pieces[i]
		if got.Piece != want {
			t.Errorf("piece[%d] = %q, want %q", i, got.Piece, want)
		}
		wantFile := filepath.Join(dir, strings.ReplaceAll(want, "-", "_")+".glb")
		if got.File != wantFile {
			t.Errorf("piece[%d].File = %q, want %q", i, got.File, wantFile)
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
			t.Errorf("piece %s missing tangents or geometry: %+v", want, got)
		}
	}
}

func TestArchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"arch"},
		{"arch", "-o", filepath.Join(dir, "bad.obj")},
		{"arch", "extra.yaml", "-o", filepath.Join(dir, "wall.glb")},
		{"arch", "-piece", "kit"},
		{"arch", "-piece", "kit", "-o", filepath.Join(dir, "kit.glb"), "-out-dir", dir},
		{"arch", "-piece", "wall", "-out-dir", dir},
		{"arch", "-piece", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"arch", "-piece", "wall", "-wall-color", "bad", "-o", filepath.Join(dir, "x.glb")},
		{"arch", "-piece", "stairs", "-steps", "1", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
