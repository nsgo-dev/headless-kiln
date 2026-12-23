package meshpo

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

func TestMeshPortcullisAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"castle", 7},
		{"dungeon", 7},
		{"fortress", 6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mprcBuild(mprcOptions{
				Style:  tc.name,
				Width:  mprcDefaultWidth,
				Height: mprcDefaultHeight,
				Depth:  mprcDefaultDepth,
				Open:   0.25,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mprcBuild(%s) failed: %v", tc.name, err)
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
				t.Fatalf("expected mesh grounded at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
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

func TestMeshPortcullisFlagsEffect(t *testing.T) {
	// -open lifts the iron portcullis grate in every style.
	for _, style := range []string{"castle", "dungeon", "fortress"} {
		bClosed, repClosed, err := mprcBuild(mprcOptions{
			Style: style, Width: 3.8, Height: 4.5, Depth: 1.3, Open: 0.0, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		bOpen, repOpen, err := mprcBuild(mprcOptions{
			Style: style, Width: 3.8, Height: 4.5, Depth: 1.3, Open: 1.0, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if math.Abs(repClosed.BoundsMin[1]) > 1e-5 || math.Abs(repOpen.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s: expected grounded archway at y=0, got closed=%v open=%v", style, repClosed.BoundsMin[1], repOpen.BoundsMin[1])
		}

		// Compare average Y of portcullis_iron_accent (which carries the bottom spikes & rivets).
		var closedSum, openSum float64
		var closedCnt, openCnt int
		for _, p := range bClosed.Drawables[0].Parts {
			if p.Material.Name == "portcullis_iron_accent" {
				for _, v := range p.Mesh.Positions {
					closedSum += float64(v.Y)
					closedCnt++
				}
			}
		}
		for _, p := range bOpen.Drawables[0].Parts {
			if p.Material.Name == "portcullis_iron_accent" {
				for _, v := range p.Mesh.Positions {
					openSum += float64(v.Y)
					openCnt++
				}
			}
		}
		if closedCnt == 0 || openCnt == 0 {
			t.Fatalf("%s: missing portcullis_iron_accent vertices", style)
		}
		if openSum/float64(openCnt) <= closedSum/float64(closedCnt)+0.25 {
			t.Fatalf("%s: expected -open 1 to raise portcullis grate, closedAvgY=%.3f openAvgY=%.3f",
				style, closedSum/float64(closedCnt), openSum/float64(openCnt))
		}
	}

	// Dimensions scale bounds cleanly.
	_, repSmall, err := mprcBuild(mprcOptions{Style: "castle", Width: 2.6, Height: 3.2, Depth: 0.9, Open: 0.2, Seed: 1})
	if err != nil {
		t.Fatalf("small castle: %v", err)
	}
	_, repLarge, err := mprcBuild(mprcOptions{Style: "castle", Width: 5.4, Height: 6.2, Depth: 2.0, Open: 0.2, Seed: 1})
	if err != nil {
		t.Fatalf("large castle: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected wider -width to increase X span")
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected taller -height to increase Y span")
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected deeper -depth to increase Z span")
	}
}

func TestMeshPortcullisDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mprcOptions{Style: "fortress", Width: 5.0, Height: 5.2, Depth: 1.5, Open: 0.35, Seed: 101}
	if _, err := mprcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mprcWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 102
	if _, err := mprcWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected bit-for-bit deterministic GLB output for identical options")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestMeshPortcullisCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFort := filepath.Join(dir, "fortress.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "portcullis",
		"-style", "fortress",
		"-width", "5.2",
		"-height", "5.0",
		"-depth", "1.6",
		"-open", "0.4",
		"-seed", "19",
		"-json",
		"-o", outFort,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portcullis fortress exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFort ||
		doc.Style != "fortress" || doc.Width != 5.2 || doc.Height != 5.0 ||
		doc.Depth != 1.6 || doc.Open != 0.4 || doc.Seed != 19 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outFort)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for dungeon style.
	outDungeon := filepath.Join(dir, "dungeon.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "portcullis", "-style", "dungeon", "-open", "0", "-o", outDungeon}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portcullis dungeon exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=dungeon") {
		t.Fatalf("expected plain-text summary, got %q", stdout.String())
	}

	// Usage validation errors.
	badCases := [][]string{
		{"gen", "mesh", "portcullis"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "-style", "unknown"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "-open", "1.5"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "-open", "-0.1"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "-width", "0.5"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "-height", "1.0"},
		{"gen", "mesh", "portcullis", "-o", filepath.Join(dir, "x.glb"), "-depth", "0.1"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
