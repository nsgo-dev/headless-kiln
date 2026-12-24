package cmdst

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestStairsCLIStraightWithCollisionAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "stairs_a.glb")
	colA := filepath.Join(dir, "stairs_a_col.glb")
	outB := filepath.Join(dir, "stairs_b.glb")
	colB := filepath.Join(dir, "stairs_b_col.glb")

	run := func(outPath, colPath string) stairsResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"stairs",
			"-type", "straight",
			"-finish", "concrete",
			"-height", "3.0",
			"-width", "1.6",
			"-step-height", "0.18",
			"-step-depth", "0.28",
			"-railings", "both",
			"-railing-height", "1.0",
			"-top-landing", "1.0",
			"-collision", colPath,
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("stairs exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc stairsResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA, colA)
	resB := run(outB, colB)
	if !resA.OK || resA.Command != "stairs" || resA.Type != "straight" || resA.Style != "concrete" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.StepCount != 17 || resA.RiserHeight > 0.18+1e-9 || math.Abs(resA.TreadDepth-0.28) > 1e-6 {
		t.Fatalf("unexpected step geometry: count=%d riser=%.4f tread=%.4f", resA.StepCount, resA.RiserHeight, resA.TreadDepth)
	}
	if resA.SlopeAngleDeg <= 25 || resA.SlopeAngleDeg >= 40 {
		t.Fatalf("unexpected slope angle: %.2f", resA.SlopeAngleDeg)
	}
	if math.Abs(resA.ExitAnchor[1]-3.0) > 1e-6 {
		t.Fatalf("unexpected exit anchor: %v", resA.ExitAnchor)
	}
	if resA.CollisionFile != colA || resA.CollisionBytes <= 0 || resA.CollisionTriangles <= 0 || resA.CollisionTriangles >= resA.Triangles {
		t.Fatalf("unexpected collision report: %+v", resA)
	}
	if resA.Bounds == nil || !resA.HasTangents {
		t.Fatalf("missing bounds or tangents: %+v", resA)
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds || resA.ExitAnchor != resB.ExitAnchor {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	visA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	visB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(visA, visB) {
		t.Fatalf("visual GLB outputs are not byte-identical")
	}

	cA, err := os.ReadFile(colA)
	if err != nil {
		t.Fatal(err)
	}
	cB, err := os.ReadFile(colB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cA, cB) {
		t.Fatalf("collision GLB outputs are not byte-identical")
	}
}

func TestStairsCLIAllTypesSmoke(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"l-shaped", []string{"stairs", "-type", "l-shaped", "-turn", "left", "-finish", "wood"}},
		{"u-shaped", []string{"stairs", "-type", "u-shaped", "-turn", "right", "-finish", "stone"}},
		{"spiral", []string{"stairs", "-type", "spiral", "-turns", "1.5", "-radius", "1.6", "-finish", "metal"}},
		{"ramp", []string{"stairs", "-type", "ramp", "-length", "12", "-finish", "scifi"}},
		{"ladder", []string{"stairs", "-type", "ladder", "-tilt", "10", "-finish", "metal"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			colPath := filepath.Join(dir, tc.name+"_col.glb")
			args := append(append([]string{}, tc.args...), "-o", outPath, "-collision", colPath, "-json")
			var out, errBuf bytes.Buffer
			code := Run(args, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitOK {
				t.Fatalf("%s exited %d: stderr=%s stdout=%s", tc.name, code, errBuf.String(), out.String())
			}
			var doc stairsResult
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\n%s", err, out.String())
			}
			if !doc.OK || doc.Bytes <= 0 || doc.CollisionBytes <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected result for %s: %+v", tc.name, doc)
			}
		})
	}
}

func TestStairsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"stairs"},
		{"stairs", "-o", filepath.Join(dir, "bad.obj")},
		{"stairs", "-o", filepath.Join(dir, "ok.glb"), "-collision", filepath.Join(dir, "bad.obj")},
		{"stairs", "extra.yaml", "-o", filepath.Join(dir, "ok.glb")},
		{"stairs", "-type", "unknown", "-o", filepath.Join(dir, "ok.glb")},
		{"stairs", "-finish", "unknown", "-o", filepath.Join(dir, "ok.glb")},
		{"stairs", "-railings", "invalid", "-o", filepath.Join(dir, "ok.glb")},
		{"stairs", "-height", "-1", "-o", filepath.Join(dir, "ok.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
