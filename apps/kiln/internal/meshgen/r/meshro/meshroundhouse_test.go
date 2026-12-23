package meshro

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

func TestMeshRoundhouseStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		mrndhStyleBrick,
		mrndhStyleTimber,
		mrndhStyleIndustrial,
	}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mrndhOptions{
				Style:  style,
				Bays:   3,
				Width:  5.4,
				Depth:  14.0,
				Height: 7.2,
				Open:   false,
				Lit:    true,
				Seed:   7,
			}
			built, rep, err := mrndhBuild(opts)
			if err != nil {
				t.Fatalf("mrndhBuild(%s): %v", style, err)
			}
			if rep.Style != style || rep.Bays != 3 || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("style %s degenerate bounds on axis %d: min=%v max=%v", style, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}

			// Verify every part's mesh geometry has finite vertices/UVs, unit normals, and in-range indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s mismatched vertex attributes", style, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s non-finite position at %d: %v", style, p.Material.Name, i, v)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite uv at %d: %v", style, p.Material.Name, i, uv)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %s non-unit normal at %d: len=%v", style, p.Material.Name, i, nl)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s part %s out-of-range index %d >= %d", style, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}

			// Verify exported GLB loads cleanly via gltf.Load.
			outPath := filepath.Join(dir, style+".glb")
			if _, err := mrndhWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mrndhWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style %s GLB materials=%d want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshRoundhouseVariations(t *testing.T) {
	// -bays variation: 1 vs 3 vs 5 bays increases span and triangle count.
	_, rep1, err := mrndhBuild(mrndhOptions{Style: mrndhStyleBrick, Bays: 1, Width: 5.4, Depth: 14.0, Height: 7.2, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("bays=1: %v", err)
	}
	_, rep3, err := mrndhBuild(mrndhOptions{Style: mrndhStyleBrick, Bays: 3, Width: 5.4, Depth: 14.0, Height: 7.2, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("bays=3: %v", err)
	}
	_, rep5, err := mrndhBuild(mrndhOptions{Style: mrndhStyleBrick, Bays: 5, Width: 5.4, Depth: 14.0, Height: 7.2, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("bays=5: %v", err)
	}
	if !(rep1.Triangles < rep3.Triangles && rep3.Triangles < rep5.Triangles) {
		t.Fatalf("expected triangles to grow with bays: 1=%d 3=%d 5=%d", rep1.Triangles, rep3.Triangles, rep5.Triangles)
	}
	span1 := rep1.BoundsMax[0] - rep1.BoundsMin[0]
	span5 := rep5.BoundsMax[0] - rep5.BoundsMin[0]
	if span5 <= span1*2.5 {
		t.Fatalf("expected 5-bay X span (%.2f) to be much wider than 1-bay (%.2f)", span5, span1)
	}

	// -open variation: swinging brick doors extend further forward (+Z) when open; industrial rolling doors change geometry.
	dir := t.TempDir()
	brickClosedPath := filepath.Join(dir, "brick_closed.glb")
	brickOpenPath := filepath.Join(dir, "brick_open.glb")
	if _, err := mrndhWriteGLB(brickClosedPath, mrndhOptions{Style: mrndhStyleBrick, Bays: 2, Open: false, Lit: true, Seed: 5}); err != nil {
		t.Fatalf("brick closed: %v", err)
	}
	if _, err := mrndhWriteGLB(brickOpenPath, mrndhOptions{Style: mrndhStyleBrick, Bays: 2, Open: true, Lit: true, Seed: 5}); err != nil {
		t.Fatalf("brick open: %v", err)
	}
	bcData, _ := os.ReadFile(brickClosedPath)
	boData, _ := os.ReadFile(brickOpenPath)
	if bytes.Equal(bcData, boData) {
		t.Fatalf("expected brick -open=true to differ from -open=false")
	}

	indClosed, _, err := mrndhBuild(mrndhOptions{Style: mrndhStyleIndustrial, Bays: 2, Open: false, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("industrial closed: %v", err)
	}
	indOpen, _, err := mrndhBuild(mrndhOptions{Style: mrndhStyleIndustrial, Bays: 2, Open: true, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("industrial open: %v", err)
	}
	// When rolling door is rolled up, fewer corrugation slats are emitted -> fewer door triangles.
	var closedDoorTris, openDoorTris int
	for _, p := range indClosed.Drawables[0].Parts {
		if p.Material.Name == "roundhouse_door" || p.Material.Name == "roundhouse_trim" {
			closedDoorTris += len(p.Mesh.Indices) / 3
		}
	}
	for _, p := range indOpen.Drawables[0].Parts {
		if p.Material.Name == "roundhouse_door" || p.Material.Name == "roundhouse_trim" {
			openDoorTris += len(p.Mesh.Indices) / 3
		}
	}
	if openDoorTris >= closedDoorTris {
		t.Fatalf("expected industrial open rolling door to have fewer shutter ribs/tris than closed: open=%d closed=%d", openDoorTris, closedDoorTris)
	}

	// -lit variation: emissive non-zero when lit=true, zero when lit=false.
	builtLit, _, err := mrndhBuild(mrndhOptions{Style: mrndhStyleTimber, Bays: 2, Lit: true, Seed: 2})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	builtDark, _, err := mrndhBuild(mrndhOptions{Style: mrndhStyleTimber, Bays: 2, Lit: false, Seed: 2})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	foundLitEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Name == "roundhouse_light" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
			foundLitEmissive = true
		}
	}
	if !foundLitEmissive {
		t.Fatalf("expected non-zero emissive on roundhouse_light when Lit=true")
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive on %s when Lit=false, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshRoundhouseDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mrndhOptions{
		Style:  mrndhStyleBrick,
		Bays:   3,
		Width:  5.6,
		Depth:  15.0,
		Height: 7.5,
		Open:   true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mrndhWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mrndhWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("non-deterministic GLB output for identical options and seed")
	}
}

func TestMeshRoundhouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBrick := filepath.Join(dir, "roundhouse.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "roundhouse",
		"-style", "brick",
		"-bays", "3",
		"-width", "5.5",
		"-depth", "14.5",
		"-height", "7.4",
		"-open=true",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outBrick,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roundhouse brick exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrndhResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBrick ||
		doc.Style != "brick" || doc.Bays != 3 || !doc.Open || !doc.Lit ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("roundhouse not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	// Plain text run for industrial style.
	outInd := filepath.Join(dir, "industrial.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "roundhouse",
		"-style", "industrial",
		"-bays", "2",
		"-lit=false",
		"-o", outInd,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roundhouse industrial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outInd) || !strings.Contains(stdout.String(), "style=industrial") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRoundhouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "roundhouse"},
		{"gen", "mesh", "roundhouse", "extra.glb", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-style", "gothic", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-bays", "6", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-width", "20.0", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-depth", "60.0", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "roundhouse", "-height", "30.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
