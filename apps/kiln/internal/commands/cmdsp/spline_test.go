package cmdsp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"os"
	"path/filepath"
	"testing"
)

func TestSplineCLIAllProfiles(t *testing.T) {
	dir := t.TempDir()
	pts := "0,0,0;5,0.5,2;10,0,-1;15,0,0"

	for _, prof := range scenespline.SplineProfiles() {
		t.Run(prof, func(t *testing.T) {
			outPath := filepath.Join(dir, prof+".glb")
			args := []string{
				"spline",
				"-profile", prof,
				"-points", pts,
				"-subdiv", "8",
				"-uv-scale", "1.2",
				"-o", outPath,
				"-json",
			}
			if prof == scenespline.SplineProfileCustom {
				args = append(args, "-profile-points", "-0.3,0;0.3,0;0.2,0.5;-0.2,0.5")
			}

			var out, errBuf bytes.Buffer
			code := Run(args, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitOK {
				t.Fatalf("spline %s exited %d: stderr=%s stdout=%s", prof, code, errBuf.String(), out.String())
			}
			var doc splineResult
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\n%s", err, out.String())
			}
			if !doc.OK || doc.Command != "spline" || doc.Profile != prof {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || !doc.HasTangents || doc.Bounds == nil || doc.Bytes <= 0 {
				t.Fatalf("invalid geometry stats: %+v", doc)
			}
			if !doc.Capped {
				t.Errorf("expected open spline to be capped")
			}
			if _, err := os.Stat(outPath); err != nil {
				t.Fatalf("expected output GLB at %s: %v", outPath, err)
			}
		})
	}
}

func TestSplineCLIClosedBankingAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "track_a.glb")
	outB := filepath.Join(dir, "track_b.glb")

	run := func(outPath string) splineResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"spline",
			"-profile", "track",
			"-points", "0,0,0;10,0,0;16,0,8;10,0,16;0,0,16;-6,0,8",
			"-closed",
			"-subdiv", "10",
			"-width", "3.6",
			"-height", "0.5",
			"-bank", "22",
			"-uv-scale", "1.5",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("spline exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc splineResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.Closed || resA.Capped {
		t.Fatalf("expected Closed=true Capped=false, got %+v", resA)
	}
	if resA.MaxBankDeg < 21.5 || resA.MaxBankDeg > 22.5 {
		t.Errorf("MaxBankDeg = %v, want ~22", resA.MaxBankDeg)
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestSplineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"spline", "-points", "0,0,0;5,0,0"}},
		{"non-glb output", []string{"spline", "-points", "0,0,0;5,0,0", "-o", filepath.Join(dir, "out.obj")}},
		{"missing points", []string{"spline", "-o", outPath}},
		{"custom without profile-points", []string{"spline", "-profile", "custom", "-points", "0,0,0;5,0,0", "-o", outPath}},
		{"profile-points on non-custom", []string{"spline", "-profile", "curb", "-profile-points", "0,0;1,0", "-points", "0,0,0;5,0,0", "-o", outPath}},
		{"positional arg", []string{"spline", "extra.glb", "-points", "0,0,0;5,0,0", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := Run(tc.args, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitUsage {
				t.Errorf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, errBuf.String())
			}
		})
	}
}
