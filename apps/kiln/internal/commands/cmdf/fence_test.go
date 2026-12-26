package cmdf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFenceCLIRectGateAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "fence_a.glb")
	outB := filepath.Join(dir, "fence_b.glb")

	run := func(outPath string) fenceResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"fence",
			"-style", "scifi-barrier",
			"-rect", "12,8",
			"-height", "1.6",
			"-segment-len", "2.0",
			"-thickness", "0.3",
			"-gate-at", "0.25",
			"-gate-width", "2.5",
			"-damage", "0.2",
			"-seed", "11",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("fence exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc fenceResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "fence" || resA.Style != scenewaterbody.FenceStyleSciFiBarrier || !resA.Closed || !resA.HasGate {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil {
		t.Fatalf("invalid geometry stats: %+v", resA)
	}
	wantMats := []string{"metal", "concrete", "emissive"}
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

func TestFenceCLIPointsAndCircle(t *testing.T) {
	dir := t.TempDir()

	// Open polyline via -points.
	outPts := filepath.Join(dir, "pts.glb")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"fence",
		"-style", "palisade",
		"-points", "0,0;4,0;4,4;8,4",
		"-height", "2.2",
		"-o", outPts,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("fence -points exited %d: stderr=%s", code, errBuf.String())
	}
	var ptsDoc fenceResult
	if err := json.Unmarshal(out.Bytes(), &ptsDoc); err != nil {
		t.Fatalf("decode pts json: %v", err)
	}
	if ptsDoc.Closed || ptsDoc.CornerPosts != 4 || ptsDoc.Perimeter < 11.9 {
		t.Errorf("unexpected -points result: %+v", ptsDoc)
	}

	// Closed circle via -circle.
	outCirc := filepath.Join(dir, "circ.glb")
	out.Reset()
	errBuf.Reset()
	code = Run([]string{
		"fence",
		"-style", "hedge",
		"-circle", "4.5",
		"-o", outCirc,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("fence -circle exited %d: stderr=%s", code, errBuf.String())
	}
	var circDoc fenceResult
	if err := json.Unmarshal(out.Bytes(), &circDoc); err != nil {
		t.Fatalf("decode circ json: %v", err)
	}
	if !circDoc.Closed || circDoc.Triangles <= 0 {
		t.Errorf("unexpected -circle result: %+v", circDoc)
	}
}

func TestFenceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "x.glb")
	cases := [][]string{
		{"fence"},
		{"fence", "-rect", "8,8"},
		{"fence", "-rect", "8,8", "-o", filepath.Join(dir, "x.obj")},
		{"fence", "extra", "-rect", "8,8", "-o", glb},
		{"fence", "-style", "stone-wall", "-o", glb},
		{"fence", "-rect", "8,8", "-circle", "4", "-o", glb},
		{"fence", "-points", "0,0;5,0", "-rect", "8,8", "-o", glb},
		{"fence", "-rect", "bad", "-o", glb},
		{"fence", "-circle", "-2", "-o", glb},
		{"fence", "-rect", "8,8", "-gate-width", "2", "-o", glb},
		{"fence", "-rect", "8,8", "-gate-at", "1.5", "-o", glb},
		{"fence", "-rect", "8,8", "-damage", "2", "-o", glb},
		{"fence", "-rect", "8,8", "-style", "unknown", "-o", glb},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
