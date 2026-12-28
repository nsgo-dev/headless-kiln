package cmda

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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

// TestArchCLIUVScale checks -uv-scale, which arch took over from kiln meshwall: -uv-scale 1 changes nothing, and -uv-scale 2 halves every UV so one repeat spans two metres.
func TestArchCLIUVScale(t *testing.T) {
	dir := t.TempDir()
	run := func(name string, args ...string) []byte {
		t.Helper()
		out := filepath.Join(dir, name)
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"arch", "-piece", "wall-window", "-o", out}, args...), bytes.NewReader(nil), &stdout, &stderr); code != ExitOK {
			t.Fatalf("arch %v exited %d: %s", args, code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	plain := run("plain.glb")
	if !bytes.Equal(plain, run("one.glb", "-uv-scale", "1")) {
		t.Error("-uv-scale 1 changed the output")
	}
	run("two.glb", "-uv-scale", "2")
	// Turning a face's UVs the right way round moves them by whole repeats of the texture, so the scale is that of the steps along its edges.
	steps := func(name string) []math3d.Vec2 {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		var all []math3d.Vec2
		for _, m := range doc.Meshes {
			for _, p := range m.Primitives {
				for i := range p.Indices {
					all = append(all, p.TexCoords0[p.Indices[i/3*3+(i+1)%3]].Sub(p.TexCoords0[p.Indices[i]]))
				}
			}
		}
		return all
	}
	a, b := steps("plain.glb"), steps("two.glb")
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("edge counts %d and %d", len(a), len(b))
	}
	for i := range a {
		if math.Abs(float64(a[i].X/2-b[i].X)) > 1e-5 || math.Abs(float64(a[i].Y/2-b[i].Y)) > 1e-5 {
			t.Fatalf("edge %d steps %v in UV with -uv-scale 2, want half of %v", i, b[i], a[i])
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"arch", "-uv-scale", "0", "-o", filepath.Join(dir, "bad.glb")}, bytes.NewReader(nil), &stdout, &stderr); code != ExitUsage {
		t.Errorf("-uv-scale 0 exited %d, want %d", code, ExitUsage)
	}
}
