package cmdst

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestStreetCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "streetlight_a.glb")
	outB := filepath.Join(dir, "streetlight_b.glb")

	run := func(outPath string) streetResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"street",
			"-piece", "streetlight",
			"-theme", "vintage",
			"-lit=true",
			"-scale", "1.0",
			"-seed", "17",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("street exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc streetResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "street" || resA.Piece != "streetlight" || resA.Theme != "vintage" || !resA.Lit {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if !slices.Contains(resA.Sockets, "socket_light") {
		t.Fatalf("expected socket_light in street streetlight result: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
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

func TestStreetCLIAllPiecesThemesAndUnlit(t *testing.T) {
	dir := t.TempDir()
	themes := scenewaterbody.StreetThemes()

	for i, piece := range scenewaterbody.StreetPieces() {
		theme := themes[i%len(themes)]
		outPath := filepath.Join(dir, piece+"_"+theme+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"street",
			"-piece", piece,
			"-theme", theme,
			"-seed", "5",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("street %s/%s exited %d: stderr=%s", piece, theme, code, errBuf.String())
		}
		var doc streetResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s/%s): %v", piece, theme, err)
		}
		if !doc.OK || doc.Piece != piece || doc.Theme != theme || !doc.Lit || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s/%s: %+v", piece, theme, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Errorf("expected floor-grounded bounds for %s/%s: %+v", piece, theme, doc.Bounds)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}

	// Verify -lit=false toggles Lit in JSON output and produces a distinct GLB.
	litOut := filepath.Join(dir, "traffic_lit.glb")
	unlitOut := filepath.Join(dir, "traffic_unlit.glb")
	var outLit, errLit, outUnlit, errUnlit bytes.Buffer
	if code := Run([]string{"street", "-piece", "traffic-light", "-theme", "modern", "-lit=true", "-o", litOut, "-json"}, bytes.NewReader(nil), &outLit, &errLit); code != ExitOK {
		t.Fatalf("lit traffic-light failed: %s", errLit.String())
	}
	if code := Run([]string{"street", "-piece", "traffic-light", "-theme", "modern", "-lit=false", "-o", unlitOut, "-json"}, bytes.NewReader(nil), &outUnlit, &errUnlit); code != ExitOK {
		t.Fatalf("unlit traffic-light failed: %s", errUnlit.String())
	}
	var docUnlit streetResult
	if err := json.Unmarshal(outUnlit.Bytes(), &docUnlit); err != nil {
		t.Fatalf("decode unlit json: %v", err)
	}
	if docUnlit.Lit {
		t.Fatalf("expected Lit=false when -lit=false, got true")
	}
	bLit, _ := os.ReadFile(litOut)
	bUnlit, _ := os.ReadFile(unlitOut)
	if bytes.Equal(bLit, bUnlit) {
		t.Errorf("expected -lit=true and -lit=false traffic-light GLBs to differ")
	}
}

func TestStreetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"street"},
		{"street", "-o", filepath.Join(dir, "bad.obj")},
		{"street", "extra.yaml", "-o", filepath.Join(dir, "bench.glb")},
		{"street", "-piece", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"street", "-piece", "bench", "-theme", "baroque", "-o", filepath.Join(dir, "x.glb")},
		{"street", "-piece", "bollard", "-scale", "-1", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
