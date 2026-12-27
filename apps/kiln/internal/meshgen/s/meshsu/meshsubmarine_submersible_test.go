package meshsu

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

func TestMeshSubmersibleStylesAndValidity(t *testing.T) {
	cases := []struct {
		name  string
		style string
		arms  bool
		lit   bool
	}{
		{"research_arms_lit", "research", true, true},
		{"research_noarms_unlit", "research", false, false},
		{"bathysphere_arms_lit", "bathysphere", true, true},
		{"bathysphere_noarms_unlit", "bathysphere", false, false},
		{"rover_arms_lit", "rover", true, true},
		{"rover_noarms_unlit", "rover", false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := msbmsOptions{
				Style:  tc.style,
				Width:  2.6,
				Depth:  4.6,
				Height: 2.4,
				Arms:   tc.arms,
				Lit:    tc.lit,
				Seed:   42,
			}
			built, rep, err := msbmsBuild(opts)
			if err != nil {
				t.Fatalf("msbmsBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style || rep.Arms != tc.arms || rep.Lit != tc.lit {
				t.Fatalf("unexpected report flags: %+v", rep)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("submeshes = %d, want 7 (hull, frame, steel, accent, acrylic, floodlight, cabin)", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.5 {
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
					if !msbmsIsFinite(float64(p.X)) || !msbmsIsFinite(float64(p.Y)) || !msbmsIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !msbmsIsFinite(float64(n.X)) || !msbmsIsFinite(float64(n.Y)) || !msbmsIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !msbmsIsFinite(float64(uv.X)) || !msbmsIsFinite(float64(uv.Y)) {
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

func TestMeshSubmersibleArmsAndLitVariations(t *testing.T) {
	for _, style := range []string{"research", "bathysphere", "rover"} {
		t.Run(style, func(t *testing.T) {
			withArms, repArms, err := msbmsBuild(msbmsOptions{
				Style: style, Width: 2.6, Depth: 4.6, Height: 2.4, Arms: true, Lit: true, Seed: 7,
			})
			if err != nil {
				t.Fatalf("withArms failed: %v", err)
			}
			noArms, repNoArms, err := msbmsBuild(msbmsOptions{
				Style: style, Width: 2.6, Depth: 4.6, Height: 2.4, Arms: false, Lit: false, Seed: 7,
			})
			if err != nil {
				t.Fatalf("noArms failed: %v", err)
			}
			if repArms.Triangles <= repNoArms.Triangles {
				t.Fatalf("expected -arms=true to add triangles (%d <= %d)", repArms.Triangles, repNoArms.Triangles)
			}

			var litEmissive, unlitEmissive float32
			for _, p := range withArms.Drawables[0].Parts {
				if p.Material.Name == "submersible_floodlight" {
					litEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			for _, p := range noArms.Drawables[0].Parts {
				if p.Material.Name == "submersible_floodlight" {
					unlitEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			if litEmissive <= 0 || unlitEmissive != 0 {
				t.Fatalf("expected lit emissive > 0 and unlit == 0, got lit=%v unlit=%v", litEmissive, unlitEmissive)
			}
		})
	}
}

func TestMeshSubmersibleDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "submarine",
			"-style", "research-submersible",
			"-beam", "2.8",
			"-length", "4.8",
			"-height", "2.5",
			"-arms=true",
			"-lit=true",
			"-seed", "1337",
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

func TestMeshSubmersibleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outResearch := filepath.Join(dir, "research.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "submarine",
		"-style", "research-submersible",
		"-beam", "2.6",
		"-length", "4.6",
		"-height", "2.4",
		"-arms=true",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outResearch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh submarine research exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msbmsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outResearch ||
		doc.Style != "research-submersible" || !doc.Arms || !doc.Lit ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outResearch)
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

	// Plain text run for bathysphere and rov-pod styles.
	for _, style := range []string{"bathysphere", "rov-pod"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "submarine",
			"-style", style,
			"-arms=false",
			"-lit=false",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh submarine %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) ||
			!strings.Contains(stdout.String(), "style="+style) ||
			!strings.Contains(stdout.String(), "arms=false") ||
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

func TestMeshSubmersibleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "submarine", "-style", "research-submersible"},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "extra.glb", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "-beam", "0.5", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "-beam", "20", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "-length", "0.8", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "-length", "25", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "research-submersible", "-height", "15", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "rov-pod", "-cradle=false", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
