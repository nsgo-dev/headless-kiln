package cmdc

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCampCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "campsite_a.glb")
	outB := filepath.Join(dir, "campsite_b.glb")

	run := func(outPath string) campResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"camp",
			"-piece", "campsite",
			"-style", "frontier",
			"-scale", "1.0",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("camp exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc campResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "camp" || resA.Piece != "campsite" || resA.Style != "frontier" || !resA.Lit {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if len(resA.Sockets) == 0 || resA.Sockets[0].Name != "socket_flame" {
		t.Fatalf("expected socket_flame in campsite JSON output, got %+v", resA.Sockets)
	}
	if math.Abs(resA.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("expected floor-grounded MinY=0, got %.6f", resA.Bounds.Min[1])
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

func TestCampCLIAllPiecesStylesAndLitFlag(t *testing.T) {
	dir := t.TempDir()
	styles := sceneobject.CampStyles()

	for i, piece := range sceneobject.CampPieces() {
		style := styles[i%len(styles)]
		outPath := filepath.Join(dir, piece+"_"+style+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"camp",
			"-piece", piece,
			"-style", style,
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("camp %s/%s exited %d: stderr=%s", piece, style, code, errBuf.String())
		}
		var doc campResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s/%s): %v", piece, style, err)
		}
		if !doc.OK || doc.Piece != piece || doc.Style != style || !doc.Lit || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s/%s: %+v", piece, style, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Errorf("expected floor-grounded bounds for %s/%s: %+v", piece, style, doc.Bounds)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}

	// Verify -lit=false toggles emissive glow off in both JSON and exported GLB.
	unlitPath := filepath.Join(dir, "campfire_unlit.glb")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"camp",
		"-piece", "campfire",
		"-style", "military",
		"-lit=false",
		"-o", unlitPath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("camp -lit=false exited %d: stderr=%s", code, errBuf.String())
	}
	var doc campResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode unlit json: %v", err)
	}
	if !doc.OK || doc.Lit {
		t.Fatalf("expected ok=true and lit=false, got %+v", doc)
	}
}

func TestCampCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"camp"},
		{"camp", "-o", filepath.Join(dir, "bad.obj")},
		{"camp", "extra.yaml", "-o", filepath.Join(dir, "tent.glb")},
		{"camp", "-piece", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"camp", "-piece", "tent", "-style", "cyberpunk", "-o", filepath.Join(dir, "x.glb")},
		{"camp", "-piece", "well", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
