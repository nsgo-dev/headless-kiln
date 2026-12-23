package meshcoc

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

func TestMeshCockpitStylesAndValidity(t *testing.T) {
	styles := []struct {
		name           string
		hud            string
		canopy         bool
		wantMinSubmesh int
	}{
		{"fighter", "cyan", true, 7},
		{"fighter", "green", false, 7},
		{"mech", "amber", true, 6},
		{"mech", "cyan", false, 6},
		{"shuttle", "green", true, 6},
		{"shuttle", "amber", false, 6},
	}

	for _, tc := range styles {
		name := tc.name + "_" + tc.hud
		if !tc.canopy {
			name += "_nocanopy"
		}
		t.Run(name, func(t *testing.T) {
			opts := mckpOptions{
				Style:  tc.name,
				HUD:    tc.hud,
				Canopy: tc.canopy,
				Seed:   42,
			}
			built, rep, err := mckpBuild(opts)
			if err != nil {
				t.Fatalf("mckpBuild(%s) failed: %v", name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.HUD != tc.hud {
				t.Fatalf("hud = %q, want %q", rep.HUD, tc.hud)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for %s", name)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("cockpit not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("cockpit height too small: BoundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mckpIsFinite(float64(p.X)) || !mckpIsFinite(float64(p.Y)) || !mckpIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshCockpitDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "cockpit",
			"-style", "fighter",
			"-hud", "cyan",
			"-width", "1.4",
			"-depth", "2.4",
			"-height", "1.5",
			"-seed", "77",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshCockpitCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFighter := filepath.Join(dir, "fighter.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cockpit",
		"-style", "fighter",
		"-hud", "amber",
		"-width", "1.45",
		"-depth", "2.40",
		"-height", "1.50",
		"-seed", "19",
		"-json",
		"-o", outFighter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cockpit fighter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mckpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFighter ||
		doc.Style != "fighter" || doc.HUD != "amber" || !doc.Canopy || !doc.HasEmissive ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outFighter)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for shuttle flight deck.
	outShuttle := filepath.Join(dir, "shuttle.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cockpit",
		"-style", "shuttle",
		"-hud", "green",
		"-canopy=false",
		"-o", outShuttle,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cockpit shuttle exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outShuttle) || !strings.Contains(plain, "style=shuttle") ||
		!strings.Contains(plain, "hud=green") || !strings.Contains(plain, "canopy=false") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshCockpitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cockpit"},
		{"gen", "mesh", "cockpit", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cockpit", "-style", "submarine", "-o", outPath},
		{"gen", "mesh", "cockpit", "-hud", "purple", "-o", outPath},
		{"gen", "mesh", "cockpit", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "cockpit", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "cockpit", "-width", "12.0", "-o", outPath},
		{"gen", "mesh", "cockpit", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "cockpit", "-depth", "9.0", "-o", outPath},
		{"gen", "mesh", "cockpit", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "cockpit", "-height", "8.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
