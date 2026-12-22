package meshdi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDivingBellAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		defFinish string
		minMats   int
	}{
		{"bathysphere", "iron", 6},
		{"saturation", "yellow", 7},
		{"victorian", "copper", 6},
		{"artdeco", "artdeco", 6},
		{"wrecked", "rusted", 7},
		{"gantry", "yellow", 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "divingbell",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshdivingbell %s exit %d: stdout=%s stderr=%s", tc.name, code, stdout.String(), stderr.String())
			}

			var doc mdblBellResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Finish != tc.defFinish {
				t.Fatalf("preset %s default finish = %q, want %q", tc.name, doc.Finish, tc.defFinish)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("preset %s expected >= %d submeshes and non-empty geometry, got verts=%d tris=%d submeshes=%d",
					tc.name, tc.minMats, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s degenerate height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("preset %s gltf materials = %d, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}
		})
	}
}

func TestMeshDivingBellFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Test scale, lit=false, tanks=true, cage=false, and explicit finishes.
	finishes := []string{"yellow", "iron", "copper", "artdeco", "rusted"}
	for _, fin := range finishes {
		outPath := filepath.Join(dir, "finish_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "divingbell",
			"-preset", "bathysphere",
			"-finish", fin,
			"-scale", "2.0",
			"-lit=false",
			"-tanks=true",
			"-cage=false",
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d: stderr=%s", fin, code, stderr.String())
		}
		var doc mdblBellResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if doc.Finish != fin || doc.Scale != 2.0 || doc.Lit || !doc.Tanks || doc.Cage {
			t.Fatalf("unexpected flag reflection for %s: %+v", fin, doc)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-4 {
			t.Fatalf("scaled bell not grounded: boundsMin=%v", doc.BoundsMin)
		}
		// Ensure bell_tanks is present and bell_light is omitted when lit=false.
		hasTanks := false
		hasLight := false
		for _, m := range doc.Materials {
			if m == "bell_tanks" {
				hasTanks = true
			}
			if m == "bell_light" {
				hasLight = true
			}
		}
		if !hasTanks {
			t.Fatalf("expected bell_tanks material when -tanks=true, got %v", doc.Materials)
		}
		if hasLight {
			t.Fatalf("did not expect bell_light material when -lit=false, got %v", doc.Materials)
		}
	}

	// Plain text summary without -json.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "divingbell",
		"-preset", "gantry",
		"-tanks=true",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=gantry") ||
		!strings.Contains(stdout.String(), "tanks=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDivingBellDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "divingbell",
			"-preset", "wrecked",
			"-seed", seed,
			"-tanks=true",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s exit %d: stderr=%s", seed, code, stderr.String())
		}
	}

	run(outA, "99")
	run(outB, "99")
	run(outC, "100")

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seed produced non-deterministic GLB bytes")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds on wrecked preset produced identical GLB bytes")
	}

	// Validate mesh invariants across all presets directly via mdblBuild.
	for _, preset := range []string{"bathysphere", "saturation", "victorian", "artdeco", "wrecked", "gantry"} {
		built, rep, err := mdblBuild(mdblOptions{
			preset: preset,
			finish: mdblDefaultFinish(preset),
			scale:  1.0,
			lit:    true,
			tanks:  true,
			cage:   true,
			seed:   7,
		})
		if err != nil {
			t.Fatalf("mdblBuild(%s): %v", preset, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
			t.Fatalf("mdblBuild(%s): unexpected drawables/parts", preset)
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("preset %s part %s invalid counts: verts=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("preset %s part %s mismatched attribute lengths", preset, part.Material.Name)
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("preset %s part %s non-finite position at %d: %v", preset, part.Material.Name, i, p)
				}
			}
			for i, n := range m.Normals {
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
					t.Fatalf("preset %s part %s non-unit normal at %d: %v (len=%v)", preset, part.Material.Name, i, n, nl)
				}
			}
			for i, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("preset %s part %s index %d out of range (%d >= %d)", preset, part.Material.Name, i, idx, len(m.Positions))
				}
			}
		}
	}
}

func TestMeshDivingBellUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bell.glb")

	cases := [][]string{
		{"gen", "mesh", "divingbell"},
		{"gen", "mesh", "divingbell", "extra.glb", "-out", outPath},
		{"gen", "mesh", "divingbell", "-out", filepath.Join(dir, "bell.obj")},
		{"gen", "mesh", "divingbell", "-preset", "submarine", "-out", outPath},
		{"gen", "mesh", "divingbell", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "divingbell", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "divingbell", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
