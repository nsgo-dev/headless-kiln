package meshho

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

func TestMeshHoverbikeStylesAndValidity(t *testing.T) {
	cases := []struct {
		name  string
		style string
		skids bool
		lit   bool
	}{
		{"cyberpunk_skids_lit", "cyberpunk", true, true},
		{"cyberpunk_retracted_unlit", "cyberpunk", false, false},
		{"recon_skids_lit", "recon", true, true},
		{"recon_retracted_unlit", "recon", false, false},
		{"wasteland_skids_lit", "wasteland", true, true},
		{"wasteland_retracted_unlit", "wasteland", false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mhvrbOptions{
				Style: tc.style,
				Skids: tc.skids,
				Lit:   tc.lit,
				Seed:  42,
			}
			built, rep, err := mhvrbBuild(opts)
			if err != nil {
				t.Fatalf("mhvrbBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style || rep.Skids != tc.skids || rep.Lit != tc.lit {
				t.Fatalf("unexpected report flags: %+v", rep)
			}
			if rep.Submeshes != 8 {
				t.Fatalf("submeshes = %d, want 8 (body, frame, metal, accent, saddle, glass, plasma, lights)", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 0.7 {
				t.Fatalf("asset height too small: BoundsMax=%v", rep.BoundsMax)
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
					if !mhvrbIsFinite(float64(p.X)) || !mhvrbIsFinite(float64(p.Y)) || !mhvrbIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mhvrbIsFinite(float64(n.X)) || !mhvrbIsFinite(float64(n.Y)) || !mhvrbIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mhvrbIsFinite(float64(uv.X)) || !mhvrbIsFinite(float64(uv.Y)) {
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

func TestMeshHoverbikeSkidsLitAndMaterialPresets(t *testing.T) {
	for _, style := range []string{"cyberpunk", "recon", "wasteland"} {
		t.Run(style, func(t *testing.T) {
			deployed, repDeployed, err := mhvrbBuild(mhvrbOptions{
				Style: style, Length: 3.5, Width: 1.2, Height: 1.15, Skids: true, Lit: true, Seed: 7,
			})
			if err != nil {
				t.Fatalf("deployed failed: %v", err)
			}
			retracted, repRetracted, err := mhvrbBuild(mhvrbOptions{
				Style: style, Length: 3.5, Width: 1.2, Height: 1.15, Skids: false, Lit: false, Seed: 7,
			})
			if err != nil {
				t.Fatalf("retracted failed: %v", err)
			}
			if repDeployed.Triangles <= repRetracted.Triangles {
				t.Fatalf("expected -skids=true to add triangles (%d <= %d)", repDeployed.Triangles, repRetracted.Triangles)
			}

			var litPlasma, unlitPlasma, litLights, unlitLights float32
			for _, p := range deployed.Drawables[0].Parts {
				switch p.Material.Name {
				case "hoverbike_plasma":
					litPlasma = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				case "hoverbike_lights":
					litLights = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			for _, p := range retracted.Drawables[0].Parts {
				switch p.Material.Name {
				case "hoverbike_plasma":
					unlitPlasma = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				case "hoverbike_lights":
					unlitLights = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			if litPlasma <= 0 || unlitPlasma != 0 {
				t.Fatalf("plasma emissive mismatch: lit=%v unlit=%v", litPlasma, unlitPlasma)
			}
			if litLights <= 0 || unlitLights != 0 {
				t.Fatalf("lights emissive mismatch: lit=%v unlit=%v", litLights, unlitLights)
			}
		})
	}

	presets := []string{"carbon", "desert", "rust", "chrome", "matte", "neon"}
	for _, preset := range presets {
		t.Run("preset_"+preset, func(t *testing.T) {
			_, rep, err := mhvrbBuild(mhvrbOptions{
				Style:    "cyberpunk",
				Material: preset,
				Skids:    true,
				Lit:      true,
				Seed:     3,
			})
			if err != nil {
				t.Fatalf("preset %s failed: %v", preset, err)
			}
			if rep.Material != preset || rep.Submeshes != 8 {
				t.Fatalf("unexpected preset report: %+v", rep)
			}
		})
	}
}

func TestMeshHoverbikeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "hoverbike",
			"-style", "cyberpunk",
			"-length", "3.6",
			"-width", "1.2",
			"-height", "1.15",
			"-material", "neon",
			"-skids=true",
			"-lit=true",
			"-seed", "1337",
			"-out", out,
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

func TestMeshHoverbikeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCyber := filepath.Join(dir, "cyberpunk.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hoverbike",
		"-style", "cyberpunk",
		"-length", "3.4",
		"-width", "1.15",
		"-height", "1.12",
		"-material", "carbon",
		"-skids=true",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-out", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshhoverbike cyberpunk exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhvrbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCyber ||
		doc.Style != "cyberpunk" || doc.Material != "carbon" || !doc.Skids || !doc.Lit ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCyber)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}

	for _, style := range []string{"recon", "wasteland"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "hoverbike",
			"-style", style,
			"-skids=false",
			"-lit=false",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshhoverbike %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) ||
			!strings.Contains(stdout.String(), "style="+style) ||
			!strings.Contains(stdout.String(), "skids=false") ||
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

func TestMeshHoverbikeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hoverbike"},
		{"gen", "mesh", "hoverbike", "extra.glb", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-length", "1.0", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-length", "9.0", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-width", "0.2", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-width", "4.0", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-height", "0.2", "-out", outPath},
		{"gen", "mesh", "hoverbike", "-height", "4.0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
