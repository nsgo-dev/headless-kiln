package meshte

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

func TestMeshTeleporterAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name         string
		wantFinish   string
		minMaterials int
	}{
		{"pad", "titanium", 5},
		{"chamber", "titanium", 6},
		{"arch", "titanium", 6},
		{"tesla", "brass", 7},
		{"alien", "obsidian", 5},
		{"pod", "titanium", 7},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "teleporter",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtlpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if !doc.Active || !doc.HasEmissive || doc.Finish != tc.wantFinish || doc.Color != "cyan" || doc.Pylons != 3 {
				t.Fatalf("unexpected defaults for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-3 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid vertical bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("preset %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}
		})
	}
}

func TestMeshTeleporterMeshValidity(t *testing.T) {
	presets := []string{"pad", "chamber", "arch", "tesla", "alien", "pod"}
	colors := []string{"cyan", "amber", "violet", "emerald", "crimson"}
	finishes := []string{"titanium", "white", "dark", "brass", "obsidian"}

	for idx, preset := range presets {
		opts := mtlpOptions{
			preset: preset,
			scale:  1.25,
			active: true,
			pylons: 3 + (idx % 4),
			color:  colors[idx%len(colors)],
			finish: finishes[idx%len(finishes)],
			seed:   int64(idx + 7),
		}
		built, rep, err := mtlpBuildScene(opts)
		if err != nil {
			t.Fatalf("mtlpBuildScene(%s): %v", preset, err)
		}
		if rep.vertices == 0 || rep.triangles == 0 || !rep.hasEmissive {
			t.Fatalf("preset %s invalid report: %+v", preset, rep)
		}
		if math.Abs(rep.boundsMin[1]) > 1e-4 {
			t.Fatalf("preset %s minY=%.6f, want 0", preset, rep.boundsMin[1])
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("preset %s part %d mismatched attribute lengths", preset, p.MeshID)
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %d indices not multiple of 3: %d", preset, p.MeshID, len(m.Indices))
				}
				for i, v := range m.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("preset %s part %d non-finite position at %d: %v", preset, p.MeshID, i, v)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("preset %s part %d non-unit normal at %d: %v (len=%v)", preset, p.MeshID, i, n, l)
					}
				}
				nVerts := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("preset %s part %d index %d out of range [0,%d)", preset, p.MeshID, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshTeleporterFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "arch_a.glb")
	outB := filepath.Join(dir, "arch_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "teleporter",
			"-preset", "arch",
			"-scale", "1.5",
			"-pylons", "5",
			"-color", "violet",
			"-finish", "white",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed (%s): %d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=arch") || !strings.Contains(stdout.String(), "pylons=5") || !strings.Contains(stdout.String(), "color=violet") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("deterministic output mismatch: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Verify -active=false removes field submesh and emissive glow.
	var activeOut, idleOut, errBuf bytes.Buffer
	if code := Run([]string{"gen", "mesh", "teleporter", "-preset", "pad", "-active=true", "-json", "-out", filepath.Join(dir, "pad_active.glb")}, nil, &activeOut, &errBuf); code != ExitOK {
		t.Fatalf("pad active exit %d: %s", code, errBuf.String())
	}
	if code := Run([]string{"gen", "mesh", "teleporter", "-preset", "pad", "-active=false", "-json", "-out", filepath.Join(dir, "pad_idle.glb")}, nil, &idleOut, &errBuf); code != ExitOK {
		t.Fatalf("pad idle exit %d: %s", code, errBuf.String())
	}
	var docActive, docIdle mtlpResult
	if err := json.Unmarshal(activeOut.Bytes(), &docActive); err != nil {
		t.Fatalf("unmarshal active: %v", err)
	}
	if err := json.Unmarshal(idleOut.Bytes(), &docIdle); err != nil {
		t.Fatalf("unmarshal idle: %v", err)
	}
	if !docActive.HasEmissive || docIdle.HasEmissive {
		t.Fatalf("expected active emissive=true and idle emissive=false: active=%+v idle=%+v", docActive, docIdle)
	}
	if docActive.Vertices <= docIdle.Vertices || docActive.Submeshes <= docIdle.Submeshes {
		t.Fatalf("expected active pad to have more vertices and submeshes than idle: active=%+v idle=%+v", docActive, docIdle)
	}

	// Verify -pylons and -scale affect geometry size and vertex count.
	var p3Out, p6Out bytes.Buffer
	if code := Run([]string{"gen", "mesh", "teleporter", "-preset", "chamber", "-pylons", "3", "-scale", "1.0", "-json", "-out", filepath.Join(dir, "c3.glb")}, nil, &p3Out, &errBuf); code != ExitOK {
		t.Fatalf("chamber 3 exit %d: %s", code, errBuf.String())
	}
	if code := Run([]string{"gen", "mesh", "teleporter", "-preset", "chamber", "-pylons", "6", "-scale", "2.0", "-json", "-out", filepath.Join(dir, "c6.glb")}, nil, &p6Out, &errBuf); code != ExitOK {
		t.Fatalf("chamber 6 exit %d: %s", code, errBuf.String())
	}
	var doc3, doc6 mtlpResult
	if err := json.Unmarshal(p3Out.Bytes(), &doc3); err != nil {
		t.Fatalf("unmarshal c3: %v", err)
	}
	if err := json.Unmarshal(p6Out.Bytes(), &doc6); err != nil {
		t.Fatalf("unmarshal c6: %v", err)
	}
	if doc6.Vertices <= doc3.Vertices {
		t.Fatalf("expected 6-pylon chamber to have more vertices than 3-pylon: p3=%d p6=%d", doc3.Vertices, doc6.Vertices)
	}
	if math.Abs(doc6.BoundsMax[1]-doc3.BoundsMax[1]*2.0) > 1e-2 {
		t.Fatalf("expected 2x scale to double height: h1=%.4f h2=%.4f", doc3.BoundsMax[1], doc6.BoundsMax[1])
	}
}

func TestMeshTeleporterUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "teleporter"},
		{"gen", "mesh", "teleporter", "extra.glb", "-out", outPath},
		{"gen", "mesh", "teleporter", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "teleporter", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "teleporter", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "teleporter", "-pylons", "2", "-out", outPath},
		{"gen", "mesh", "teleporter", "-pylons", "7", "-out", outPath},
		{"gen", "mesh", "teleporter", "-color", "neonpink", "-out", outPath},
		{"gen", "mesh", "teleporter", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
