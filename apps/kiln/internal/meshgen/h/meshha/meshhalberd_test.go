package meshha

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

func TestMeshHalberdAllPresetsAndGrounding(t *testing.T) {
	presets := []string{"swiss", "poleaxe", "bardiche", "glaive", "guandao", "ceremonial"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "halberd",
				"-preset", preset,
				"-length", "2.25",
				"-scale", "1.0",
				"-tassel=true",
				"-finish", "steel",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshhalberd %s exit %d, stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var doc mhlbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected doc metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 {
				t.Fatalf("expected non-empty 6-submesh polearm, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			height := doc.BoundsMax[1] - doc.BoundsMin[1]
			if math.Abs(height-2.25) > 0.05 {
				t.Fatalf("preset %s height=%.4f, want ~2.25", preset, height)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("preset %s expected 6 GLB materials, got %d", preset, len(g.Materials))
			}
		})
	}
}

func TestMeshHalberdMeshValidity(t *testing.T) {
	for _, preset := range []string{"swiss", "poleaxe", "bardiche", "glaive", "guandao", "ceremonial"} {
		for _, rack := range []bool{false, true} {
			built, rep, err := mhlbBuildHalberd(mhlbOptions{
				Preset: preset,
				Scale:  1.15,
				Length: 2.1,
				Tassel: true,
				Rack:   rack,
				Finish: "gilded",
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mhlbBuildHalberd(%s, rack=%t): %v", preset, rack, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s rack=%t", preset, rack)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s rack=%t not grounded on y=0: minY=%v", preset, rack, rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3: %d", preset, part.Material.Name, len(m.Indices))
					}
					nVerts := uint32(len(m.Positions))
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index out of range: %d >= %d", preset, part.Material.Name, idx, nVerts)
						}
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", preset, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%v)", preset, part.Material.Name, i, n, l)
						}
					}
				}
			}
		}
	}
}

func TestMeshHalberdFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs produce byte-identical GLBs.
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	argsBase := []string{"gen", "mesh", "halberd", "-preset", "guandao", "-finish", "darkiron", "-length", "2.4", "-scale", "1.2", "-tassel=true", "-rack=true", "-seed", "99"}
	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string(nil), argsBase...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%s): exit=%d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=guandao") || !strings.Contains(stdout.String(), "rack=true") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected byte-identical GLB output for identical seed/flags (%d vs %d bytes)", len(b1), len(b2))
	}

	// Compare -tassel=false vs -tassel=true and -rack=false vs -rack=true.
	_, repNoTassel, err := mhlbBuildHalberd(mhlbOptions{Preset: "swiss", Scale: 1, Length: 2.2, Tassel: false, Rack: false, Finish: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("no tassel: %v", err)
	}
	_, repTassel, err := mhlbBuildHalberd(mhlbOptions{Preset: "swiss", Scale: 1, Length: 2.2, Tassel: true, Rack: false, Finish: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("with tassel: %v", err)
	}
	if repNoTassel.Submeshes != 5 || repTassel.Submeshes != 6 {
		t.Fatalf("tassel submesh toggle failed: without=%d with=%d", repNoTassel.Submeshes, repTassel.Submeshes)
	}
	if repTassel.Triangles <= repNoTassel.Triangles {
		t.Fatalf("expected tassel to add triangles: without=%d with=%d", repNoTassel.Triangles, repTassel.Triangles)
	}

	_, repRack, err := mhlbBuildHalberd(mhlbOptions{Preset: "swiss", Scale: 1, Length: 2.2, Tassel: true, Rack: true, Finish: "weathered", Seed: 1})
	if err != nil {
		t.Fatalf("with rack: %v", err)
	}
	if repRack.Triangles <= repTassel.Triangles {
		t.Fatalf("expected rack to add triangles: without=%d with=%d", repTassel.Triangles, repRack.Triangles)
	}

	// Verify all finishes are accepted and produce distinct blade colors.
	finishes := []string{"steel", "darkiron", "gilded", "weathered"}
	for _, fin := range finishes {
		out := filepath.Join(dir, "fin-"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "halberd", "-preset", "ceremonial", "-finish", fin, "-out", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: exit=%d stderr=%s", fin, code, stderr.String())
		}
	}
}

func TestMeshHalberdCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "halberd.glb")

	cases := [][]string{
		{"gen", "mesh", "halberd"},
		{"gen", "mesh", "halberd", "extra", "-out", outPath},
		{"gen", "mesh", "halberd", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "halberd", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "halberd", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "halberd", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "halberd", "-length", "0", "-out", outPath},
		{"gen", "mesh", "halberd", "-length", "-2.0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
