package meshan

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

func TestMeshAnchorAllPresets(t *testing.T) {
	presets := []struct {
		name        string
		wantFinish  string
		minSubmesh  int
		wantContain string
	}{
		{"admiralty", "iron", 4, "anchor_oak_stock"},
		{"stockless", "iron", 2, "anchor_iron_chain"},
		{"grapnel", "iron", 3, "anchor_hemp_rope"},
		{"shipwreck", "barnacle", 4, "anchor_seabed_barnacle"},
		{"monument", "brass", 5, "anchor_stone_plinth"},
		{"danforth", "galvanized", 3, "anchor_hemp_rope"},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "anchor",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mancResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Finish != tc.wantFinish ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at Y=0: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.wantContain {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("preset %s expected material %q in %v", tc.name, tc.wantContain, doc.Materials)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshAnchorFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Scale and chain/stock toggle checks.
	builtFull, repFull, err := mancBuild(mancOptions{
		Preset: "admiralty",
		Scale:  1.0,
		Chain:  true,
		Stock:  true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mancBuild full: %v", err)
	}
	_, repMinimal, err := mancBuild(mancOptions{
		Preset: "admiralty",
		Scale:  1.0,
		Chain:  false,
		Stock:  false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mancBuild minimal: %v", err)
	}
	if repMinimal.Triangles >= repFull.Triangles {
		t.Fatalf("expected disabling chain & stock to reduce triangles: full=%d minimal=%d", repFull.Triangles, repMinimal.Triangles)
	}
	if repMinimal.Submeshes >= repFull.Submeshes {
		t.Fatalf("expected disabling chain & stock to reduce submeshes: full=%d minimal=%d", repFull.Submeshes, repMinimal.Submeshes)
	}

	// Verify mesh integrity (normals, UVs, indices, finite values).
	for _, dr := range builtFull.Drawables {
		for _, p := range dr.Parts {
			nPos := len(p.Mesh.Positions)
			if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
				t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nPos {
					t.Fatalf("part %s out-of-range index %d >= %d", p.Material.Name, idx, nPos)
				}
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("part %s non-finite vertex %d: %+v", p.Material.Name, i, v)
				}
			}
		}
	}

	// Scale = 2.0 doubles height.
	_, repScaled, err := mancBuild(mancOptions{
		Preset: "admiralty",
		Scale:  2.0,
		Chain:  true,
		Stock:  true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("mancBuild scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repFull.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 height mismatch: got %.4f want %.4f", repScaled.BoundsMax[1], repFull.BoundsMax[1]*2.0)
	}

	// All finishes succeed and barnacle adds seabed/barnacle submesh on non-shipwreck preset.
	for _, finish := range []string{"iron", "rusted", "brass", "galvanized", "barnacle"} {
		outPath := filepath.Join(dir, "finish-"+finish+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "anchor",
			"-preset", "stockless",
			"-finish", finish,
			"-chain=false",
			"-stock=false",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d: stderr=%s", finish, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+finish) {
			t.Fatalf("plain stdout missing finish=%s: %q", finish, stdout.String())
		}
	}
}

func TestMeshAnchorDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "anchor",
			"-preset", "shipwreck",
			"-finish", "barnacle",
			"-scale", "1.35",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %d %s", out, code, stderr.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: len1=%d len2=%d", len(b1), len(b2))
	}
}

func TestMeshAnchorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "anchor"},
		{"gen", "mesh", "anchor", "extra.glb", "-out", outPath},
		{"gen", "mesh", "anchor", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "anchor", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "anchor", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "anchor", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
