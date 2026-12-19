package cli

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHullCLI_ModesManifestAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "lwall.glb")
	writeHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 2.0, 1.0, 0.5},
		{0, 0, 0.5, 0.5, 1.0, 2.0},
	})

	modes := []struct {
		mode   string
		prefix string
	}{
		{"convex", "UCX_wall_"},
		{"boxes", "UBX_wall_"},
		{"box", "UBX_wall_"},
		{"capsule", "UCP_wall_"},
		{"sphere", "USP_wall_"},
	}

	for _, tc := range modes {
		t.Run(tc.mode, func(t *testing.T) {
			outGLB := filepath.Join(dir, tc.mode+".glb")
			outManifest := filepath.Join(dir, tc.mode+".json")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"hull", inPath,
				"-mode", tc.mode,
				"-resolution", "12",
				"-max-boxes", "16",
				"-margin", "0.01",
				"-name", "wall",
				"-manifest", outManifest,
				"-o", outGLB,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln hull -mode %s failed (code %d): stderr=%s stdout=%s", tc.mode, code, stderr.String(), stdout.String())
			}

			var rep hullCommandResult
			if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
				t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
			}
			if !rep.OK || rep.Command != "hull" {
				t.Fatalf("unexpected envelope: %+v", rep)
			}
			if rep.HullsCount < 1 || rep.ColliderTriangles < 4 || rep.Bytes == 0 {
				t.Fatalf("unexpected report metrics: %+v", rep)
			}
			if tc.mode == "boxes" && rep.HullsCount < 2 {
				t.Errorf("expected >= 2 boxes for L-wall, got %d", rep.HullsCount)
			}
			for _, h := range rep.Hulls {
				if !strings.HasPrefix(h.Name, tc.prefix) {
					t.Errorf("expected prefix %q, got %q", tc.prefix, h.Name)
				}
			}

			// Verify disk manifest JSON.
			mBytes, err := os.ReadFile(outManifest)
			if err != nil {
				t.Fatalf("read manifest: %v", err)
			}
			var diskRep authormeshchest.PhysicsHullReport
			if err := json.Unmarshal(mBytes, &diskRep); err != nil {
				t.Fatalf("unmarshal manifest: %v", err)
			}
			if diskRep.HullsCount != rep.HullsCount || diskRep.Mode != rep.Mode {
				t.Fatalf("manifest mismatch: disk=%+v stdout=%+v", diskRep, rep.PhysicsHullReport)
			}

			// Verify GLB loads cleanly.
			sc, ds, err := loadMeshInput(outGLB)
			if err != nil || sc == nil || sc.Built == nil {
				t.Fatalf("reload collider GLB: err=%v diags=%v", err, ds)
			}
			if len(sc.Built.Drawables) != rep.HullsCount {
				t.Fatalf("reloaded drawable count %d != %d", len(sc.Built.Drawables), rep.HullsCount)
			}
		})
	}
}

func TestHullCLI_PerPartAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "two_crates.glb")
	outGLB := filepath.Join(dir, "crates_hull.glb")
	writeHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 1, 1, 1},
		{4, 0, 0, 5, 1, 1},
	})

	var stdout, stderr bytes.Buffer
	code := Run([]string{"hull", inPath, "-mode", "convex", "-per-part", "-name", "crate", "-o", outGLB}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln hull -per-part failed (code %d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "hull convex: 2 collider(s)") {
		t.Errorf("unexpected stdout: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "UCX_crate_00") || !strings.Contains(stdout.String(), "UCX_crate_01") {
		t.Errorf("expected UCX_crate_00 and UCX_crate_01 in stdout: %q", stdout.String())
	}
}

func TestHullCLI_UsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	writeHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 1, 1, 1}})

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", []string{"hull"}},
		{"bad_mode", []string{"hull", inPath, "-mode", "invalid", "-o", filepath.Join(dir, "a.glb")}},
		{"bad_resolution", []string{"hull", inPath, "-resolution", "1", "-o", filepath.Join(dir, "a.glb")}},
		{"bad_max_boxes", []string{"hull", inPath, "-max-boxes", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad_margin", []string{"hull", inPath, "-margin", "-0.1", "-o", filepath.Join(dir, "a.glb")}},
		{"bad_output_ext", []string{"hull", inPath, "-o", filepath.Join(dir, "a.obj")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("expected ExitUsage (%d), got %d (stderr=%q)", ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json emits a valid failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"hull", inPath, "-mode", "bogus", "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var env result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected JSON failure envelope, got err=%v stdout=%q", err, stdout.String())
	}
	if env.OK || env.Command != "hull" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
