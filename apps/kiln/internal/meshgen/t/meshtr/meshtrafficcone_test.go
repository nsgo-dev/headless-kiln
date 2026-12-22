package meshtr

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

func TestMeshTrafficConeAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "cone", minMats: 5},
		{name: "drum", minMats: 5},
		{name: "runway", minMats: 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "trafficcone",
				"-style", tc.name,
				"-height", "0.75",
				"-base-width", "0.38",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshtrafficcone %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtrfcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] < 0.65 || doc.BoundsMax[1] > 1.05 {
				t.Fatalf("style %s unexpected height: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d glb materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			built, _, err := mtrfcBuild(mtrfcOptions{
				Style:     tc.name,
				Height:    0.75,
				BaseWidth: 0.38,
				Stack:     1,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("mtrfcBuild(%s): %v", tc.name, err)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s attribute length mismatch", tc.name, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d: %v", tc.name, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
						t.Fatalf("style %s part %s non-unit normal at %d (mag=%v): %v", tc.name, part.Material.Name, i, mag, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv at %d: %v", tc.name, part.Material.Name, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("style %s part %s index[%d]=%d >= %d", tc.name, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshTrafficConeStacking(t *testing.T) {
	_, rep1, err := mtrfcBuild(mtrfcOptions{Style: "cone", Height: 0.75, BaseWidth: 0.38, Stack: 1, Seed: 3})
	if err != nil {
		t.Fatalf("stack 1: %v", err)
	}
	_, rep3, err := mtrfcBuild(mtrfcOptions{Style: "cone", Height: 0.75, BaseWidth: 0.38, Stack: 3, Seed: 3})
	if err != nil {
		t.Fatalf("stack 3: %v", err)
	}
	_, rep5, err := mtrfcBuild(mtrfcOptions{Style: "cone", Height: 0.75, BaseWidth: 0.38, Stack: 5, Seed: 3})
	if err != nil {
		t.Fatalf("stack 5: %v", err)
	}

	if rep3.BoundsMax[1] <= rep1.BoundsMax[1]+0.15 || rep5.BoundsMax[1] <= rep3.BoundsMax[1]+0.15 {
		t.Fatalf("expected stack height to increase monotonically: s1=%.3f s3=%.3f s5=%.3f",
			rep1.BoundsMax[1], rep3.BoundsMax[1], rep5.BoundsMax[1])
	}
	if rep3.Triangles <= rep1.Triangles*2 || rep5.Triangles <= rep3.Triangles {
		t.Fatalf("expected triangle count to scale with stack: s1=%d s3=%d s5=%d",
			rep1.Triangles, rep3.Triangles, rep5.Triangles)
	}
	if math.Abs(rep5.BoundsMin[1]) > 1e-4 {
		t.Fatalf("stack 5 not grounded: boundsMin=%v", rep5.BoundsMin)
	}
}

func TestMeshTrafficConeLitAndPresets(t *testing.T) {
	for _, style := range []string{"cone", "drum", "runway"} {
		unlitBuilt, unlitRep, err := mtrfcBuild(mtrfcOptions{
			Style:     style,
			Height:    0.75,
			BaseWidth: 0.38,
			Stack:     1,
			Lit:       false,
			Seed:      5,
		})
		if err != nil {
			t.Fatalf("unlit %s: %v", style, err)
		}
		litBuilt, litRep, err := mtrfcBuild(mtrfcOptions{
			Style:     style,
			Height:    0.75,
			BaseWidth: 0.38,
			Stack:     1,
			Lit:       true,
			Seed:      5,
		})
		if err != nil {
			t.Fatalf("lit %s: %v", style, err)
		}

		unlitEmissive := 0
		for _, part := range unlitBuilt.Drawables[0].Parts {
			e := part.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				unlitEmissive++
			}
		}
		if unlitEmissive != 0 {
			t.Fatalf("style %s unlit expected 0 emissive materials, got %d", style, unlitEmissive)
		}

		litEmissive := 0
		for _, part := range litBuilt.Drawables[0].Parts {
			e := part.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				litEmissive++
			}
		}
		if litEmissive < 2 {
			t.Fatalf("style %s lit expected >= 2 emissive materials, got %d", style, litEmissive)
		}
		if style != "runway" && litRep.BoundsMax[1] <= unlitRep.BoundsMax[1]+0.02 {
			t.Fatalf("style %s expected -lit topper to increase height: unlit=%.3f lit=%.3f",
				style, unlitRep.BoundsMax[1], litRep.BoundsMax[1])
		}
	}

	// Verify all material presets and both base shapes build cleanly.
	for _, mat := range []string{"orange", "lime", "blue", "weathered", "aviation"} {
		for _, base := range []string{"square", "octagonal"} {
			_, rep, err := mtrfcBuild(mtrfcOptions{
				Style:     "cone",
				Height:    0.75,
				BaseWidth: 0.38,
				BaseShape: base,
				Material:  mat,
				Stack:     1,
				Seed:      2,
			})
			if err != nil {
				t.Fatalf("preset %s base %s: %v", mat, base, err)
			}
			if rep.Material != mat || rep.BaseShape != base {
				t.Fatalf("unexpected resolved metadata: got material=%q base=%q, want %q/%q",
					rep.Material, rep.BaseShape, mat, base)
			}
		}
	}
}

func TestMeshTrafficConeDimensions(t *testing.T) {
	_, smallRep, err := mtrfcBuild(mtrfcOptions{
		Style:     "cone",
		Height:    0.45,
		BaseWidth: 0.28,
		Stack:     1,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("small cone: %v", err)
	}
	_, tallRep, err := mtrfcBuild(mtrfcOptions{
		Style:     "cone",
		Height:    1.15,
		BaseWidth: 0.56,
		Stack:     1,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("tall cone: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	tallSpanX := tallRep.BoundsMax[0] - tallRep.BoundsMin[0]
	if tallSpanX <= smallSpanX+0.20 {
		t.Fatalf("expected wider base-width to increase X span: small=%.3f tall=%.3f", smallSpanX, tallSpanX)
	}
	if tallRep.BoundsMax[1] <= smallRep.BoundsMax[1]+0.60 {
		t.Fatalf("expected taller height to increase Y max: small=%.3f tall=%.3f", smallRep.BoundsMax[1], tallRep.BoundsMax[1])
	}
}

func TestMeshTrafficConeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mtrfcOptions{
		Style:     "cone",
		Height:    0.80,
		BaseWidth: 0.40,
		BaseShape: "square",
		Stack:     3,
		Material:  "lime",
		Lit:       true,
		Seed:      42,
	}
	if _, err := mtrfcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrfcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshTrafficConeValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_output",
			args: []string{"gen", "mesh", "trafficcone"},
			want: "-out",
		},
		{
			name: "bad_style",
			args: []string{"gen", "mesh", "trafficcone", "-style", "pylon", "-out", out},
			want: "-style",
		},
		{
			name: "bad_height",
			args: []string{"gen", "mesh", "trafficcone", "-height", "0.10", "-out", out},
			want: "-height",
		},
		{
			name: "bad_base_width",
			args: []string{"gen", "mesh", "trafficcone", "-base-width", "1.50", "-out", out},
			want: "-base-width",
		},
		{
			name: "bad_base_shape",
			args: []string{"gen", "mesh", "trafficcone", "-base", "hexagonal", "-out", out},
			want: "-base",
		},
		{
			name: "bad_stack_range",
			args: []string{"gen", "mesh", "trafficcone", "-stack", "7", "-out", out},
			want: "-stack",
		},
		{
			name: "stack_not_allowed_on_drum",
			args: []string{"gen", "mesh", "trafficcone", "-style", "drum", "-stack", "2", "-out", out},
			want: "-stack",
		},
		{
			name: "bad_material",
			args: []string{"gen", "mesh", "trafficcone", "-material", "neonpink", "-out", out},
			want: "-material",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "trafficcone", "-out", out, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d; stderr=%s", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: expected stderr containing %q, got %q", tc.name, tc.want, stderr.String())
			}
		})
	}
}
