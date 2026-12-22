package meshpa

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

func TestMeshPatrolBoatStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		material       string
		lit            bool
		wantMinSubmesh int
	}{
		{"gunboat", "", true, 11},
		{"gunboat", "olive", false, 11},
		{"coastguard", "", true, 11},
		{"coastguard", "arctic", false, 11},
		{"stealth", "", true, 11},
		{"stealth", "naval", false, 11},
	}

	for _, tc := range cases {
		name := tc.style
		if tc.material != "" {
			name += "_" + tc.material
		}
		if tc.lit {
			name += "_lit"
		} else {
			name += "_unlit"
		}
		t.Run(name, func(t *testing.T) {
			opts := mptrbOptions{
				Style:    tc.style,
				Material: tc.material,
				Lit:      tc.lit,
				Seed:     42,
			}
			built, rep, err := mptrbBuild(opts)
			if err != nil {
				t.Fatalf("mptrbBuild(%s) failed: %v", name, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if tc.material != "" && rep.Material != tc.material {
				t.Fatalf("material = %q, want %q", rep.Material, tc.material)
			}
			if rep.Lit != tc.lit {
				t.Fatalf("lit = %t, want %t", rep.Lit, tc.lit)
			}
			if rep.HasEmissive != tc.lit {
				t.Fatalf("HasEmissive = %t, want %t", rep.HasEmissive, tc.lit)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("patrol boat not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("patrol boat height too small: BoundsMax=%v", rep.BoundsMax)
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
					if !mptrbIsFinite(float64(p.X)) || !mptrbIsFinite(float64(p.Y)) || !mptrbIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mptrbIsFinite(float64(n.X)) || !mptrbIsFinite(float64(n.Y)) || !mptrbIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mptrbIsFinite(float64(uv.X)) || !mptrbIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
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

func TestMeshPatrolBoatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	mptrbArgs := func(out string) []string {
		return []string{
			"gen", "mesh", "patrolboat",
			"-style", "stealth",
			"-length", "14.5",
			"-beam", "4.1",
			"-height", "3.9",
			"-material", "stealth",
			"-lit",
			"-seed", "77",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(mptrbArgs(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(mptrbArgs(outB), nil, &stdout, &stderr); code != ExitOK {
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

func TestMeshPatrolBoatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGunboat := filepath.Join(dir, "gunboat.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "patrolboat",
		"-style", "gunboat",
		"-length", "12.4",
		"-beam", "3.6",
		"-height", "4.1",
		"-material", "olive",
		"-lit",
		"-seed", "19",
		"-json",
		"-out", outGunboat,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpatrolboat gunboat exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mptrbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGunboat ||
		doc.Style != "gunboat" || doc.Material != "olive" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 11 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boat, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outGunboat)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 11 {
		t.Fatalf("expected >= 11 materials in GLB, got %d", len(g.Materials))
	}

	// Plain-text run for coastguard RIB.
	outRIB := filepath.Join(dir, "coastguard.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "patrolboat",
		"-style", "coastguard",
		"-out", outRIB,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpatrolboat coastguard exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRIB) ||
		!strings.Contains(stdout.String(), "style=coastguard") ||
		!strings.Contains(stdout.String(), "material=coastguard") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPatrolBoatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "patrolboat"},
		{"gen", "mesh", "patrolboat", "extra.glb", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-material", "wood", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-length", "2.0", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-length", "40.0", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-beam", "0.5", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-beam", "12.0", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-height", "0.8", "-out", outPath},
		{"gen", "mesh", "patrolboat", "-height", "12.0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
