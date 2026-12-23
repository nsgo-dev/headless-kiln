package meshtu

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

func TestMeshTugboatAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"harbor", 12},
		{"steam", 12},
		{"pushboat", 12},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mtgbtBuild(mtgbtOptions{
				Style:   tc.name,
				Width:   mtgbtDefaultWidth,
				Depth:   mtgbtDefaultDepth,
				Height:  mtgbtDefaultHeight,
				Fenders: true,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mtgbtBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMaterials {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.minMaterials, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded keel at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch on %s: pos=%d norm=%d uv=%d",
							p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %+v", p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: %+v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("out-of-range index at %s[%d]: %d >= %d", p.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshTugboatFendersLitAndDimensions(t *testing.T) {
	// Fenders add geometry across all styles.
	for _, style := range []string{"harbor", "steam", "pushboat"} {
		_, repNoFenders, err := mtgbtBuild(mtgbtOptions{
			Style: style, Width: 4.6, Depth: 13.5, Height: 6.8, Fenders: false, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s no-fenders: %v", style, err)
		}
		_, repWithFenders, err := mtgbtBuild(mtgbtOptions{
			Style: style, Width: 4.6, Depth: 13.5, Height: 6.8, Fenders: true, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s with-fenders: %v", style, err)
		}
		if repWithFenders.Triangles <= repNoFenders.Triangles {
			t.Fatalf("%s: expected fenders to add triangles (with=%d, without=%d)",
				style, repWithFenders.Triangles, repNoFenders.Triangles)
		}
		spanNoF := repNoFenders.BoundsMax[0] - repNoFenders.BoundsMin[0]
		spanWithF := repWithFenders.BoundsMax[0] - repWithFenders.BoundsMin[0]
		if spanWithF <= spanNoF {
			t.Fatalf("%s: expected side tire fenders to widen beam span (with=%v, without=%v)",
				style, spanWithF, spanNoF)
		}
	}

	// Lit vs unlit controls emissive channels on lights and wheelhouse glass.
	builtLit, _, err := mtgbtBuild(mtgbtOptions{
		Style: "harbor", Width: 4.6, Depth: 13.5, Height: 6.8, Fenders: true, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtUnlit, _, err := mtgbtBuild(mtgbtOptions{
		Style: "harbor", Width: 4.6, Depth: 13.5, Height: 6.8, Fenders: true, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	litEmissiveCount := 0
	for _, p := range builtLit.Drawables[0].Parts {
		e := p.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissiveCount++
		}
	}
	unlitEmissiveCount := 0
	for _, p := range builtUnlit.Drawables[0].Parts {
		e := p.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			unlitEmissiveCount++
		}
	}
	if litEmissiveCount < 4 {
		t.Fatalf("expected >= 4 emissive materials when -lit=true, got %d", litEmissiveCount)
	}
	if unlitEmissiveCount != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d", unlitEmissiveCount)
	}

	// Scaling dimensions scales bounding box cleanly while staying grounded.
	_, repSmall, err := mtgbtBuild(mtgbtOptions{
		Style: "pushboat", Width: 3.0, Depth: 8.0, Height: 4.5, Fenders: true, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("small: %v", err)
	}
	_, repLarge, err := mtgbtBuild(mtgbtOptions{
		Style: "pushboat", Width: 9.0, Depth: 24.0, Height: 13.5, Fenders: true, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("large: %v", err)
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-5 {
		t.Fatalf("large mesh not grounded: boundsMin.y=%v", repLarge.BoundsMin[1])
	}
	smallSpanZ := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	largeSpanZ := repLarge.BoundsMax[2] - repLarge.BoundsMin[2]
	if largeSpanZ < smallSpanZ*2.5 {
		t.Fatalf("expected longer bounding box for 3x depth: small=%v large=%v", smallSpanZ, largeSpanZ)
	}
}

func TestMeshTugboatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mtgbtOptions{
		Style:   "steam",
		Width:   4.8,
		Depth:   14.2,
		Height:  7.4,
		Fenders: true,
		Lit:     true,
		Seed:    99,
	}
	if _, err := mtgbtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtgbtWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mtgbtWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLBs for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLBs for different seeds")
	}
}

func TestMeshTugboatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHarbor := filepath.Join(dir, "harbor.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tugboat",
		"-style", "harbor",
		"-width", "5.0",
		"-depth", "15.0",
		"-height", "7.2",
		"-fenders=true",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outHarbor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tugboat harbor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtgbtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHarbor ||
		doc.Style != "harbor" || !doc.Fenders || !doc.Lit ||
		doc.Submeshes < 12 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded tugboat, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHarbor)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 12 {
		t.Fatalf("expected >= 12 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for pushboat.
	outPush := filepath.Join(dir, "pushboat.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tugboat",
		"-style", "pushboat",
		"-fenders=false",
		"-lit=false",
		"-o", outPush,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tugboat pushboat exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPush) ||
		!strings.Contains(stdout.String(), "style=pushboat") ||
		!strings.Contains(stdout.String(), "fenders=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTugboatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tugboat"},
		{"gen", "mesh", "tugboat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tugboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "tugboat", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "tugboat", "-width", "50", "-o", outPath},
		{"gen", "mesh", "tugboat", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "tugboat", "-depth", "150", "-o", outPath},
		{"gen", "mesh", "tugboat", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "tugboat", "-height", "80", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
