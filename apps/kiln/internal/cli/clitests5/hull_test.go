package clitests5

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestHullCLI_ModesManifestAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "lwall.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{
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
			code := cliassetgraph.Run([]string{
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
			if code != clicore.ExitOK {
				t.Fatalf("kiln hull -mode %s failed (code %d): stderr=%s stdout=%s", tc.mode, code, stderr.String(), stdout.String())
			}

			var rep clirestored.HullCommandResult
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
			sc, ds, err := climesh.LoadMeshInput(outGLB)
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
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 1, 1, 1},
		{4, 0, 0, 5, 1, 1},
	})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"hull", inPath, "-mode", "convex", "-per-part", "-name", "crate", "-o", outGLB}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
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
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 1, 1, 1}})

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
		{"bad_axis", []string{"hull", inPath, "-mode", "capsule", "-axis", "w", "-o", filepath.Join(dir, "a.glb")}},
		{"axis_without_capsule_or_cylinder", []string{"hull", inPath, "-mode", "box", "-axis", "x", "-o", filepath.Join(dir, "a.glb")}},
		{"segments_too_few", []string{"hull", inPath, "-mode", "cylinder", "-segments", "3", "-o", filepath.Join(dir, "a.glb")}},
		{"segments_too_many", []string{"hull", inPath, "-mode", "sphere", "-segments", "129", "-o", filepath.Join(dir, "a.glb")}},
		{"segments_without_round_mode", []string{"hull", inPath, "-mode", "convex", "-segments", "8", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Errorf("expected ExitUsage (%d), got %d (stderr=%q)", clicore.ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json emits a valid failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"hull", inPath, "-mode", "bogus", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var env clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected JSON failure envelope, got err=%v stdout=%q", err, stdout.String())
	}
	if env.OK || env.Command != "hull" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}

// TestHullCLI_ColliderModes covers what kiln hull took over from kiln collider and kiln meshcollider: oriented boxes with their rotation, cylinders and capsules along a chosen axis, the tessellation of round colliders, and the mesh volume and tightness of the fit.
func TestHullCLI_ColliderModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 2, 1, 1}})

	run := func(args ...string) clirestored.HullCommandResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args = append([]string{"hull", inPath, "-json"}, args...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v failed (code %d): stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var rep clirestored.HullCommandResult
		if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
			t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
		}
		return rep
	}

	box := run("-mode", "box", "-margin", "0.05", "-o", filepath.Join(dir, "box.glb"))
	if h := box.Hulls[0]; math.Abs(h.Extents[1]-1.1) > 1e-4 || math.Abs(box.MeshVolume-2) > 1e-4 || box.Tightness <= 0 || box.Tightness >= 1 {
		t.Fatalf("box with margin: extents %v, mesh volume %g, tightness %g", h.Extents, box.MeshVolume, box.Tightness)
	}

	manifest := filepath.Join(dir, "obb.json")
	obb := run("-mode", "obb", "-manifest", manifest, "-o", filepath.Join(dir, "obb.glb"))
	if h := obb.Hulls[0]; h.Type != "obb" || !strings.HasPrefix(h.Name, "UBX_") || len(h.Rotation) != 4 || math.Abs(h.Volume-2) > 1e-4 {
		t.Fatalf("unexpected obb collider: %+v", h)
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var disk authormeshchest.PhysicsHullReport
	if err := json.Unmarshal(data, &disk); err != nil || len(disk.Hulls) != 1 || len(disk.Hulls[0].Rotation) != 4 {
		t.Fatalf("manifest lacks the obb rotation: err=%v %s", err, data)
	}

	cyl := run("-mode", "cylinder", "-axis", "x", "-segments", "12", "-name", "crate", "-o", filepath.Join(dir, "cyl.glb"))
	if h := cyl.Hulls[0]; h.Type != "cylinder" || h.Name != "UCX_crate_00" || h.Axis != [3]float64{1, 0, 0} || h.Vertices != 26 || math.Abs(h.Height-2) > 1e-4 {
		t.Fatalf("unexpected cylinder collider: %+v", h)
	}

	capsule := run("-mode", "capsule", "-axis", "z", "-segments", "12", "-o", filepath.Join(dir, "cap.glb"))
	if h := capsule.Hulls[0]; h.Type != "capsule" || h.Axis != [3]float64{0, 0, 1} {
		t.Fatalf("unexpected capsule collider: %+v", h)
	}

	sphere := run("-mode", "sphere", "-segments", "8", "-o", filepath.Join(dir, "sphere.glb"))
	if h := sphere.Hulls[0]; h.Vertices != 2+3*8 {
		t.Fatalf("8-segment sphere has %d vertices, want %d", h.Vertices, 2+3*8)
	}
	sc, ds, err := climesh.LoadMeshInput(filepath.Join(dir, "sphere.glb"))
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload sphere GLB: err=%v diags=%v", err, ds)
	}
}
