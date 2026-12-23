package mesham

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

func TestMeshAmbulanceVanAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "modular", minMats: 12},
		{name: "euro", minMats: 12},
		{name: "field", minMats: 11},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "ambulance",
				"-preset", tc.name,
				"-width", "2.35",
				"-length", "6.40",
				"-height", "2.85",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh ambulance %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mambvResult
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
			if doc.BoundsMax[1] < 2.5 || doc.BoundsMax[1] > 3.8 {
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

			built, _, err := mambvBuild(mambvOptions{
				Style:  tc.name,
				Width:  2.35,
				Depth:  6.40,
				Height: 2.85,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mambvBuild(%s): %v", tc.name, err)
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

func TestMeshAmbulanceVanOpenAndLitVariations(t *testing.T) {
	for _, style := range []string{"modular", "euro", "field"} {
		closedBuilt, closedRep, err := mambvBuild(mambvOptions{
			Style:  style,
			Width:  2.35,
			Depth:  6.40,
			Height: 2.85,
			Open:   false,
			Lit:    false,
			Seed:   3,
		})
		if err != nil {
			t.Fatalf("closed %s: %v", style, err)
		}
		openLitBuilt, openLitRep, err := mambvBuild(mambvOptions{
			Style:  style,
			Width:  2.35,
			Depth:  6.40,
			Height: 2.85,
			Open:   true,
			Lit:    true,
			Seed:   3,
		})
		if err != nil {
			t.Fatalf("open+lit %s: %v", style, err)
		}

		// Opening rear twin doors swings them backward (-Z) beyond the closed rear bumper.
		if openLitRep.BoundsMin[2] >= closedRep.BoundsMin[2]-0.30 {
			t.Fatalf("style %s: expected -open to extend rear -Z bounds: closed=%.3f open=%.3f",
				style, closedRep.BoundsMin[2], openLitRep.BoundsMin[2])
		}
		if math.Abs(openLitRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s open+lit not grounded: boundsMin=%v", style, openLitRep.BoundsMin)
		}

		// Verify unlit has zero emissive and lit has multiple emissive parts.
		unlitEmissive := 0
		for _, part := range closedBuilt.Drawables[0].Parts {
			e := part.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				unlitEmissive++
			}
		}
		if unlitEmissive != 0 {
			t.Fatalf("style %s unlit expected 0 emissive materials, got %d", style, unlitEmissive)
		}
		litEmissive := 0
		for _, part := range openLitBuilt.Drawables[0].Parts {
			e := part.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				litEmissive++
			}
		}
		if litEmissive < 3 {
			t.Fatalf("style %s lit expected >= 3 emissive materials, got %d", style, litEmissive)
		}
	}
}

func TestMeshAmbulanceVanDimensions(t *testing.T) {
	_, compactRep, err := mambvBuild(mambvOptions{
		Style:  "euro",
		Width:  1.90,
		Depth:  5.00,
		Height: 2.30,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("compact euro: %v", err)
	}
	_, largeRep, err := mambvBuild(mambvOptions{
		Style:  "euro",
		Width:  2.80,
		Depth:  7.80,
		Height: 3.30,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("large euro: %v", err)
	}
	compactSpanX := compactRep.BoundsMax[0] - compactRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= compactSpanX+0.7 {
		t.Fatalf("expected wider width to increase X span: compact=%.3f large=%.3f", compactSpanX, largeSpanX)
	}
	compactSpanZ := compactRep.BoundsMax[2] - compactRep.BoundsMin[2]
	largeSpanZ := largeRep.BoundsMax[2] - largeRep.BoundsMin[2]
	if largeSpanZ <= compactSpanZ+2.0 {
		t.Fatalf("expected deeper depth to increase Z span: compact=%.3f large=%.3f", compactSpanZ, largeSpanZ)
	}
	if largeRep.BoundsMax[1] <= compactRep.BoundsMax[1]+0.8 {
		t.Fatalf("expected taller height to increase Y max: compact=%.3f large=%.3f", compactRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshAmbulanceVanDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mambvOptions{
		Style:  "modular",
		Width:  2.35,
		Depth:  6.40,
		Height: 2.85,
		Open:   true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mambvWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mambvWriteGLB(outB, opts); err != nil {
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

func TestMeshAmbulanceVanValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_output",
			args: []string{"gen", "mesh", "ambulance"},
			want: "-o",
		},
		{
			name: "bad_style",
			args: []string{"gen", "mesh", "ambulance", "-preset", "hovercraft", "-o", out},
			want: "-preset",
		},
		{
			name: "bad_width",
			args: []string{"gen", "mesh", "ambulance", "-preset", "modular", "-width", "0.5", "-o", out},
			want: "-width",
		},
		{
			name: "bad_length",
			args: []string{"gen", "mesh", "ambulance", "-preset", "euro", "-length", "15.0", "-o", out},
			want: "-length",
		},
		{
			name: "bad_height",
			args: []string{"gen", "mesh", "ambulance", "-preset", "field", "-height", "1.0", "-o", out},
			want: "-height",
		},
		{
			name: "box_flag_on_modular",
			args: []string{"gen", "mesh", "ambulance", "-preset", "modular", "-door-open", "0.5", "-o", out},
			want: "-door-open",
		},
		{
			name: "open_on_box",
			args: []string{"gen", "mesh", "ambulance", "-preset", "box", "-open", "1", "-o", out},
			want: "-open",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "ambulance", "-o", out, "extra"},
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
