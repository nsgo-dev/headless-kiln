package meshri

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

func TestMeshRiflePresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name           string
		wantFinish     string
		wantScope      bool
		wantBipod      bool
		wantSuppressor bool
		minMats        int
	}{
		{"carbine", "tactical", true, false, false, 5},
		{"sniper", "tactical", true, true, true, 5},
		{"lever", "wood", false, false, false, 4},
		{"bullpup", "tactical", true, false, false, 5},
		{"scifi", "scifi", true, false, false, 6},
		{"rack", "tactical", true, false, false, 5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mrflBuild(mrflOptions{
				Preset: tc.name,
				Scale:  1.0,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mrflBuild(%s) error: %v", tc.name, err)
			}
			if rep.Preset != tc.name || rep.Finish != tc.wantFinish {
				t.Fatalf("preset/finish mismatch: got %s/%s, want %s/%s", rep.Preset, rep.Finish, tc.name, tc.wantFinish)
			}
			if rep.Scope != tc.wantScope || rep.Bipod != tc.wantBipod || rep.Suppressor != tc.wantSuppressor {
				t.Fatalf("defaults mismatch for %s: scope=%v bipod=%v suppressor=%v", tc.name, rep.Scope, rep.Bipod, rep.Suppressor)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMats {
				t.Fatalf("expected >= %d material submeshes for %s, got %d (%v)", tc.minMats, tc.name, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("expected positive height for %s, got maxY=%v", tc.name, rep.BoundsMax[1])
			}

			// Validate all mesh buffers, normals, and triangle indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("%s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nVerts || int(b) >= nVerts || int(c) >= nVerts {
							t.Fatalf("%s part %s out-of-range index (%d,%d,%d) >= %d", tc.name, p.Material.Name, a, b, c, nVerts)
						}
						if a == b || b == c || a == c {
							t.Fatalf("%s part %s degenerate triangle (%d,%d,%d)", tc.name, p.Material.Name, a, b, c)
						}
					}
				}
			}
		})
	}
}

func TestMeshRifleDeterminismAndAttachments(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mrflOptions{
		Preset:        "carbine",
		Scale:         1.25,
		Scope:         true,
		ScopeSet:      true,
		Bipod:         true,
		BipodSet:      true,
		Suppressor:    true,
		SuppressorSet: true,
		Finish:        "tan",
		Seed:          42,
	}

	if _, err := mrflWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mrflWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for identical options")
	}

	// Verify toggling attachments changes geometry counts cleanly.
	_, bareRep, err := mrflBuild(mrflOptions{
		Preset:        "carbine",
		Scale:         1.0,
		Scope:         false,
		ScopeSet:      true,
		Bipod:         false,
		BipodSet:      true,
		Suppressor:    false,
		SuppressorSet: true,
		Seed:          1,
	})
	if err != nil {
		t.Fatalf("bare carbine: %v", err)
	}
	_, kittedRep, err := mrflBuild(mrflOptions{
		Preset:        "carbine",
		Scale:         1.0,
		Scope:         true,
		ScopeSet:      true,
		Bipod:         true,
		BipodSet:      true,
		Suppressor:    true,
		SuppressorSet: true,
		Seed:          1,
	})
	if err != nil {
		t.Fatalf("kitted carbine: %v", err)
	}
	if kittedRep.Triangles <= bareRep.Triangles {
		t.Fatalf("expected kitted carbine to have more triangles than bare (%d <= %d)", kittedRep.Triangles, bareRep.Triangles)
	}
	if kittedRep.BoundsMax[0]-kittedRep.BoundsMin[0] <= bareRep.BoundsMax[0]-bareRep.BoundsMin[0] {
		t.Fatalf("expected suppressor to increase carbine length")
	}
}

func TestMeshRifleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSniper := filepath.Join(dir, "sniper.glb")

	// JSON run with explicit finish, scale, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "rifle",
		"-preset", "sniper",
		"-finish", "arctic",
		"-scale", "1.5",
		"-scope=true",
		"-bipod=true",
		"-suppressor=true",
		"-seed", "99",
		"-json",
		"-out", outSniper,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrifle sniper exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrflResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSniper ||
		doc.Preset != "sniper" || doc.Finish != "arctic" || doc.Scale != 1.5 ||
		!doc.Scope || !doc.Bipod || !doc.Suppressor || doc.Seed != 99 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outSniper)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material sniper GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for armory rack.
	outRack := filepath.Join(dir, "rack.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "rifle",
		"-preset", "rack",
		"-finish", "wood",
		"-out", outRack,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrifle rack exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRack) ||
		!strings.Contains(stdout.String(), "preset=rack") ||
		!strings.Contains(stdout.String(), "finish=wood") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify all finishes execute cleanly via CLI.
	for _, fin := range []string{"tactical", "tan", "wood", "arctic", "scifi"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "rifle",
			"-preset", "scifi",
			"-finish", fin,
			"-out", outFin,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshrifle finish=%s exit %d, stderr=%s", fin, code, stderr.String())
		}
	}
}

func TestMeshRifleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "rifle"}},
		{"extra positional arg", []string{"gen", "mesh", "rifle", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "rifle", "-preset", "shotgun", "-out", out}},
		{"bad finish", []string{"gen", "mesh", "rifle", "-finish", "neon", "-out", out}},
		{"zero scale", []string{"gen", "mesh", "rifle", "-scale", "0", "-out", out}},
		{"negative scale", []string{"gen", "mesh", "rifle", "-scale", "-1", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
