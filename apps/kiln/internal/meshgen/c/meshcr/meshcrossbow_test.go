package meshcr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCrossbowPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		minHeight     float64
	}{
		{"arbalest", "medieval", 0.10},
		{"repeating", "medieval", 0.15},
		{"tactical", "tactical", 0.12},
		{"pistol", "hunter", 0.08},
		{"gothic", "gothic", 0.12},
		{"mounted", "medieval", 0.85},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := mxcbDefaultOptions()
			opts.Preset = tc.name
			opts.Bolt = true
			opts.Scope = true

			built, rep, err := mxcbBuildScene(opts)
			if err != nil {
				t.Fatalf("mxcbBuildScene(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name || rep.Finish != tc.defaultFinish {
				t.Fatalf("preset/finish = (%q, %q), want (%q, %q)", rep.Preset, rep.Finish, tc.name, tc.defaultFinish)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 8 {
				t.Fatalf("unexpected stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: BoundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: maxY=%v, want >= %v", tc.name, rep.BoundsMax[1], tc.minHeight)
			}

			// Verify every vertex, normal, UV, and triangle index across all parts.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch: pos=%d nrm=%d uv=%d",
							tc.name, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid index count: %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite vertex %d: %v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.5 || l > 1.5 {
							t.Fatalf("%s part %s invalid normal %d: %v (len=%v)", tc.name, p.Material.Name, i, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}

			// Write and verify GLB parses cleanly.
			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := mxcbWriteGLB(outPath, opts)
			if err != nil {
				t.Fatalf("mxcbWriteGLB(%s): %v", tc.name, err)
			}
			data, err := os.ReadFile(wrep.Output)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != 8 {
				t.Fatalf("%s GLB materials = %d, want 8", tc.name, len(g.Materials))
			}
		})
	}
}

func TestMeshCrossbowFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical builds produce byte-identical GLBs.
	opts := mxcbDefaultOptions()
	opts.Preset = "gothic"
	opts.Finish = "gothic"
	opts.Bolt = true
	opts.Scope = true
	opts.Drawn = true
	opts.Seed = 1234

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	if _, err := mxcbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mxcbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLBs for same seed, sizes %d vs %d", len(bytesA), len(bytesB))
	}

	// Bolt toggle removes bolt material slots on arbalest.
	noBolt := mxcbDefaultOptions()
	noBolt.Preset = "arbalest"
	noBolt.Bolt = false
	noBolt.Scope = false
	_, repNoBolt, err := mxcbBuildScene(noBolt)
	if err != nil {
		t.Fatalf("noBolt build: %v", err)
	}
	if slices.Contains(repNoBolt.Materials, "crossbow_bolt_head") || slices.Contains(repNoBolt.Materials, "crossbow_scope_glass") {
		t.Fatalf("unexpected bolt/scope materials when disabled: %v", repNoBolt.Materials)
	}

	// Scope toggle adds optical glass material slot.
	withScope := noBolt
	withScope.Scope = true
	_, repScope, err := mxcbBuildScene(withScope)
	if err != nil {
		t.Fatalf("withScope build: %v", err)
	}
	if !slices.Contains(repScope.Materials, "crossbow_scope_glass") {
		t.Fatalf("expected crossbow_scope_glass in %v", repScope.Materials)
	}
	if repScope.Triangles <= repNoBolt.Triangles {
		t.Fatalf("expected more triangles with scope (%d <= %d)", repScope.Triangles, repNoBolt.Triangles)
	}

	// Scale multiplies bounds proportionally while remaining grounded at y=0.
	scaled := noBolt
	scaled.Scale = 2.0
	_, repScaled, err := mxcbBuildScene(scaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: minY=%v", repScaled.BoundsMin[1])
	}
	if math.Abs(repScaled.BoundsMax[1]-repNoBolt.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scaled maxY = %v, want %v", repScaled.BoundsMax[1], repNoBolt.BoundsMax[1]*2.0)
	}

	// Drawn vs braced produces distinct GLB geometry.
	bracedOpts := mxcbDefaultOptions()
	bracedOpts.Preset = "tactical"
	bracedOpts.Drawn = false
	drawnOpts := bracedOpts
	drawnOpts.Drawn = true

	bracedPath := filepath.Join(dir, "braced.glb")
	drawnPath := filepath.Join(dir, "drawn.glb")
	if _, err := mxcbWriteGLB(bracedPath, bracedOpts); err != nil {
		t.Fatalf("write braced: %v", err)
	}
	if _, err := mxcbWriteGLB(drawnPath, drawnOpts); err != nil {
		t.Fatalf("write drawn: %v", err)
	}
	bracedBytes, _ := os.ReadFile(bracedPath)
	drawnBytes, _ := os.ReadFile(drawnPath)
	if bytes.Equal(bracedBytes, drawnBytes) {
		t.Fatalf("expected drawn and braced poses to produce distinct GLB bytes")
	}

	// All finishes succeed.
	for _, fin := range []string{"medieval", "tactical", "gothic", "hunter"} {
		fo := mxcbDefaultOptions()
		fo.Finish = fin
		_, rep, err := mxcbBuildScene(fo)
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("finish = %q, want %q", rep.Finish, fin)
		}
	}
}

func TestMeshCrossbowCLIExecution(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "tactical.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "crossbow",
		"-out", outJSON,
		"-preset", "tactical",
		"-finish", "hunter",
		"-scale", "1.25",
		"-bolt=true",
		"-scope=true",
		"-drawn=true",
		"-seed", "99",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run JSON exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mxcbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "tactical" || doc.Finish != "hunter" || !doc.Bolt || !doc.Scope || !doc.Drawn || doc.Seed != 99 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.Scale-1.25) > 1e-6 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 8 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	// Plain text run.
	outText := filepath.Join(dir, "arbalest.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "crossbow", "-out", outText, "-preset", "arbalest"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outText) || !strings.Contains(stdout.String(), "preset=arbalest") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCrossbowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "crossbow"},
		{"gen", "mesh", "crossbow", "extra.glb", "-out", outPath},
		{"gen", "mesh", "crossbow", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "crossbow", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "crossbow", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "crossbow", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// JSON error envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "crossbow", "-preset", "nope", "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json usage error exit %d, want ExitUsage", code)
	}
	var env struct {
		OK      bool   `json:"ok"`
		Command string `json:"command"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("invalid json error envelope: %v\nraw: %s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected json error envelope: %+v", env)
	}
}
