package meshwi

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

func TestMeshWindTurbineAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"modern", "offshore", "vertical", "prairie", "micro", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mwtbBuildModel(mwtbOptions{
				Preset: preset,
				Scale:  1.0,
				Blades: 3,
				Angle:  30.0,
				Beacon: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mwtbBuildModel(%s) failed: %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset=%q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("expected 6 material submeshes with beacon=true for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 3.0 {
				t.Fatalf("expected positive height for %s, got max=%v", preset, rep.BoundsMax)
			}

			// Validate every part's positions, normals, UVs, and triangle indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("part %s index %d out of range: %d >= %d", p.Material.Name, i, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshWindTurbineFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options yield byte-identical GLBs.
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	opts := mwtbOptions{
		Preset: "modern",
		Scale:  1.25,
		Blades: 4,
		Angle:  75.0,
		Beacon: true,
		Finish: "weathered",
		Seed:   99,
	}
	if _, err := mwtbWriteGLB(out1, opts); err != nil {
		t.Fatalf("write det1: %v", err)
	}
	if _, err := mwtbWriteGLB(out2, opts); err != nil {
		t.Fatalf("write det2: %v", err)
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
		t.Fatalf("expected deterministic GLB bytes, got %d vs %d differing bytes", len(b1), len(b2))
	}

	// Scale proportionality.
	_, rep1, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 1.0, Blades: 3, Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 2.0, Blades: 3, Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x height with scale=2: got %.4f vs %.4f", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}

	// Blade count changes triangle count.
	_, rep2B, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 1.0, Blades: 2, Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("blades 2: %v", err)
	}
	_, rep6B, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 1.0, Blades: 6, Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("blades 6: %v", err)
	}
	if rep6B.Triangles <= rep2B.Triangles {
		t.Fatalf("expected 6 blades (%d tris) > 2 blades (%d tris)", rep6B.Triangles, rep2B.Triangles)
	}

	// Beacon toggle omits beacon submesh on non-scifi presets.
	_, repNoBeacon, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 1.0, Blades: 3, Beacon: false, Seed: 1})
	if err != nil {
		t.Fatalf("beacon=false: %v", err)
	}
	if repNoBeacon.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes without beacon, got %d (%v)", repNoBeacon.Submeshes, repNoBeacon.Materials)
	}

	// Rotor angle changes vertex bounds / positions.
	_, repAng0, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 1.0, Blades: 2, Angle: 0, Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("angle 0: %v", err)
	}
	_, repAng90, err := mwtbBuildModel(mwtbOptions{Preset: "modern", Scale: 1.0, Blades: 2, Angle: 90, Beacon: true, Seed: 1})
	if err != nil {
		t.Fatalf("angle 90: %v", err)
	}
	if math.Abs(repAng90.BoundsMax[1]-repAng0.BoundsMax[1]) < 1.0 {
		t.Fatalf("expected 2-blade rotor at 90 deg to stand taller than 0 deg: 0=%.2f, 90=%.2f", repAng0.BoundsMax[1], repAng90.BoundsMax[1])
	}

	// All finishes accepted.
	for _, fin := range []string{"white", "offshore", "weathered", "galvanized", "scifi"} {
		_, repFin, err := mwtbBuildModel(mwtbOptions{Preset: "micro", Scale: 1.0, Blades: 3, Finish: fin, Beacon: true, Seed: 1})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if repFin.Finish != fin {
			t.Fatalf("finish=%q, want %q", repFin.Finish, fin)
		}
	}
}

func TestMeshWindTurbineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOffshore := filepath.Join(dir, "offshore.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "windturbine",
		"-preset", "offshore",
		"-scale", "1.1",
		"-blades", "3",
		"-angle", "45",
		"-beacon=true",
		"-finish", "offshore",
		"-seed", "7",
		"-json",
		"-out", outOffshore,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwindturbine offshore exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwtbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOffshore ||
		doc.Preset != "offshore" || doc.Finish != "offshore" || doc.Blades != 3 || !doc.Beacon ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOffshore)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scifi preset.
	outScifi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "windturbine",
		"-preset", "scifi",
		"-blades", "5",
		"-beacon=false",
		"-out", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwindturbine scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScifi) ||
		!strings.Contains(stdout.String(), "preset=scifi") ||
		!strings.Contains(stdout.String(), "finish=scifi") ||
		!strings.Contains(stdout.String(), "blades=5") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWindTurbineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "windturbine"},
		{"gen", "mesh", "windturbine", "extra.glb", "-out", outPath},
		{"gen", "mesh", "windturbine", "-preset", "tidal", "-out", outPath},
		{"gen", "mesh", "windturbine", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "windturbine", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "windturbine", "-blades", "1", "-out", outPath},
		{"gen", "mesh", "windturbine", "-blades", "7", "-out", outPath},
		{"gen", "mesh", "windturbine", "-angle", "-1", "-out", outPath},
		{"gen", "mesh", "windturbine", "-angle", "361", "-out", outPath},
		{"gen", "mesh", "windturbine", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
