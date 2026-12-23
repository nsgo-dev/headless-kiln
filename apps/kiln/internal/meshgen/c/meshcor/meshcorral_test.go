package meshcor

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

func TestMeshCorralAllStylesValidAndGrounded(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{"western", []string{"corral_timber", "corral_iron", "corral_hay", "corral_rope", "corral_water"}},
		{"rodeo", []string{"corral_paint", "corral_galvanized", "corral_timber", "corral_iron", "corral_hay", "corral_rope", "corral_water"}},
		{"medieval", []string{"corral_timber", "corral_wattle", "corral_stone", "corral_iron", "corral_hay", "corral_water", "corral_glow"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcrlBuildScene(mcrlOptions{
				Style:  tc.name,
				Width:  8.0,
				Depth:  6.0,
				Height: 1.5,
				Open:   0.0,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcrlBuildScene(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty mesh: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("%s: expected >= 6 material submeshes, got %d (%v)", tc.name, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded mesh on y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.4 {
				t.Fatalf("%s: expected corral height >= 1.4m, boundsMax=%v", tc.name, rep.BoundsMax)
			}

			matSet := make(map[string]bool, len(rep.Materials))
			for _, m := range rep.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("%s: missing expected material %q in %v", tc.name, want, rep.Materials)
				}
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", tc.name, part.Material.Name)
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
							tc.name, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s index count %d not divisible by 3", tc.name, part.Material.Name, len(m.Indices))
					}
					for i, p := range m.Positions {
						if !mcrlIsFinite(float64(p.X)) || !mcrlIsFinite(float64(p.Y)) || !mcrlIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite position %v", tc.name, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mcrlIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", tc.name, part.Material.Name, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if !mcrlIsFinite(float64(uv.X)) || !mcrlIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv %d non-finite %v", tc.name, part.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index %d out of range (%d >= %d)", tc.name, part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshCorralOpenGateAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "corral_a.glb")
	outB := filepath.Join(dir, "corral_b.glb")
	opts := mcrlOptions{
		Style:  "western",
		Width:  9.0,
		Depth:  7.0,
		Height: 1.6,
		Open:   0.45,
		Seed:   777,
	}
	if _, err := mcrlWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcrlWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Opening the gate swings it outward (+Z), extending BoundsMax[2] across all styles.
	for _, style := range []string{"western", "rodeo", "medieval"} {
		_, repClosed, err := mcrlBuildScene(mcrlOptions{Style: style, Width: 8, Depth: 6, Height: 1.5, Open: 0.0, Seed: 1})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, repOpen, err := mcrlBuildScene(mcrlOptions{Style: style, Width: 8, Depth: 6, Height: 1.5, Open: 1.0, Seed: 1})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.5 {
			t.Fatalf("%s: expected open=1.0 gate swing to increase BoundsMax[2]: closed=%.3f open=%.3f",
				style, repClosed.BoundsMax[2], repOpen.BoundsMax[2])
		}
	}

	// Width and depth changes expand footprint bounds proportionally.
	_, repSmall, err := mcrlBuildScene(mcrlOptions{Style: "rodeo", Width: 6, Depth: 5, Height: 1.4, Open: 0, Seed: 2})
	if err != nil {
		t.Fatalf("small: %v", err)
	}
	_, repLarge, err := mcrlBuildScene(mcrlOptions{Style: "rodeo", Width: 12, Depth: 10, Height: 1.8, Open: 0, Seed: 2})
	if err != nil {
		t.Fatalf("large: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0]-repSmall.BoundsMin[0])+4.0 {
		t.Fatalf("expected larger width to expand X span: small=%v..%v large=%v..%v",
			repSmall.BoundsMin[0], repSmall.BoundsMax[0], repLarge.BoundsMin[0], repLarge.BoundsMax[0])
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2]-repSmall.BoundsMin[2])+4.0 {
		t.Fatalf("expected larger depth to expand Z span: small=%v..%v large=%v..%v",
			repSmall.BoundsMin[2], repSmall.BoundsMax[2], repLarge.BoundsMin[2], repLarge.BoundsMax[2])
	}
}

func TestMeshCorralCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWestern := filepath.Join(dir, "western_corral.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "corral",
		"-style", "western",
		"-width", "8.5",
		"-depth", "6.5",
		"-height", "1.55",
		"-open", "0.6",
		"-seed", "11",
		"-json",
		"-o", outWestern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh corral western exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWestern ||
		doc.Style != "western" || doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded corral, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWestern)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >= 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for medieval style.
	outMed := filepath.Join(dir, "medieval_paddock.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "corral",
		"-style", "medieval",
		"-open", "0.25",
		"-o", outMed,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh corral medieval exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMed) ||
		!strings.Contains(stdout.String(), "style=medieval") ||
		!strings.Contains(stdout.String(), "open=0.25") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCorralCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "corral"},
		{"gen", "mesh", "corral", "extra.glb", "-o", outPath},
		{"gen", "mesh", "corral", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "corral", "-width", "0", "-o", outPath},
		{"gen", "mesh", "corral", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "corral", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "corral", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "corral", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "corral", "-open", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
