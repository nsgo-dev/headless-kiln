package meshdr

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

func TestMeshDrillRigStylesAndValidity(t *testing.T) {
	cases := []struct {
		name     string
		style    string
		material string
		lit      bool
	}{
		{"core_default_lit", "core", "", true},
		{"core_military_unlit", "core", "military", false},
		{"quarry_default_lit", "quarry", "", true},
		{"quarry_industrial_unlit", "quarry", "industrial", false},
		{"asteroid_default_lit", "asteroid", "", true},
		{"asteroid_weathered_unlit", "asteroid", "weathered", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mdrlrOptions{
				Style:    tc.style,
				Material: tc.material,
				Width:    3.2,
				Depth:    4.4,
				Height:   6.2,
				Lit:      tc.lit,
				Seed:     42,
			}
			built, rep, err := mdrlrBuild(opts)
			if err != nil {
				t.Fatalf("mdrlrBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style || rep.Lit != tc.lit {
				t.Fatalf("unexpected report flags: %+v", rep)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("submeshes = %d, want 7 (body, frame, steel, accent, rubber, beacon, energy)", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 5.0 {
				t.Fatalf("derrick height too small: BoundsMax=%v", rep.BoundsMax)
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
					if !mdrlrIsFinite(float64(p.X)) || !mdrlrIsFinite(float64(p.Y)) || !mdrlrIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mdrlrIsFinite(float64(n.X)) || !mdrlrIsFinite(float64(n.Y)) || !mdrlrIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mdrlrIsFinite(float64(uv.X)) || !mdrlrIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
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

func TestMeshDrillRigLitAndMaterialVariations(t *testing.T) {
	for _, style := range []string{"core", "quarry", "asteroid"} {
		t.Run(style, func(t *testing.T) {
			litBuilt, _, err := mdrlrBuild(mdrlrOptions{
				Style: style, Width: 3.2, Depth: 4.4, Height: 6.2, Lit: true, Seed: 7,
			})
			if err != nil {
				t.Fatalf("lit build failed: %v", err)
			}
			unlitBuilt, _, err := mdrlrBuild(mdrlrOptions{
				Style: style, Width: 3.2, Depth: 4.4, Height: 6.2, Lit: false, Seed: 7,
			})
			if err != nil {
				t.Fatalf("unlit build failed: %v", err)
			}

			var litBeacon, unlitBeacon, litEnergy, unlitEnergy float32
			for _, p := range litBuilt.Drawables[0].Parts {
				switch p.Material.Name {
				case "drillrig_beacon":
					litBeacon = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				case "drillrig_energy":
					litEnergy = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			for _, p := range unlitBuilt.Drawables[0].Parts {
				switch p.Material.Name {
				case "drillrig_beacon":
					unlitBeacon = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				case "drillrig_energy":
					unlitEnergy = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			if litBeacon <= 0 || unlitBeacon != 0 {
				t.Fatalf("expected lit beacon emissive > 0 and unlit == 0, got lit=%v unlit=%v", litBeacon, unlitBeacon)
			}
			if litEnergy <= 0 || unlitEnergy != 0 {
				t.Fatalf("expected lit energy emissive > 0 and unlit == 0, got lit=%v unlit=%v", litEnergy, unlitEnergy)
			}
		})
	}
}

func TestMeshDrillRigDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	mdrlrArgsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "drillrig",
			"-style", "quarry",
			"-material", "weathered",
			"-width", "3.8",
			"-depth", "5.2",
			"-height", "7.4",
			"-lit=true",
			"-seed", "1337",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(mdrlrArgsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(mdrlrArgsFor(outB), nil, &stdout, &stderr); code != ExitOK {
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

func TestMeshDrillRigCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCore := filepath.Join(dir, "core.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "drillrig",
		"-style", "core",
		"-material", "industrial",
		"-width", "3.2",
		"-depth", "4.4",
		"-height", "6.2",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-out", outCore,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdrillrig core exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdrlrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCore ||
		doc.Style != "core" || doc.Material != "industrial" || !doc.Lit ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCore)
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

	// Plain text runs for quarry and asteroid styles.
	for _, style := range []string{"quarry", "asteroid"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "drillrig",
			"-style", style,
			"-lit=false",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshdrillrig %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) ||
			!strings.Contains(stdout.String(), "style="+style) ||
			!strings.Contains(stdout.String(), "lit=false") {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
		b, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s glb: %v", style, err)
		}
		if _, err := gltf.Load(b, nil); err != nil {
			t.Fatalf("gltf.Load(%s) failed: %v", style, err)
		}
	}
}

func TestMeshDrillRigCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "drillrig"},
		{"gen", "mesh", "drillrig", "extra.glb", "-out", outPath},
		{"gen", "mesh", "drillrig", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "drillrig", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "drillrig", "-width", "0.5", "-out", outPath},
		{"gen", "mesh", "drillrig", "-width", "20", "-out", outPath},
		{"gen", "mesh", "drillrig", "-depth", "1.0", "-out", outPath},
		{"gen", "mesh", "drillrig", "-depth", "25", "-out", outPath},
		{"gen", "mesh", "drillrig", "-height", "1.0", "-out", outPath},
		{"gen", "mesh", "drillrig", "-height", "30", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
