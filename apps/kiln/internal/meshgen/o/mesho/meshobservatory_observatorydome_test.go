package mesho

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func mobdmPartByName(built *scenemodel.Built, name string) *scenemodel.Part {
	for _, d := range built.Drawables {
		for i := range d.Parts {
			if d.Parts[i].Material.Name == name {
				return &d.Parts[i]
			}
		}
	}
	return nil
}

func TestMeshObservatoryDomeStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		mobdmStyleClassic,
		mobdmStyleModern,
		mobdmStyleSteampunk,
	}

	seenDomeColors := make(map[[3]int]string)

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outPath := filepath.Join(dir, style+".glb")
			opts := mobdmOptions{
				Style:  style,
				Width:  8.5,
				Depth:  8.0,
				Height: 10.5,
				Open:   0.65,
				Elev:   42.0,
				Lit:    true,
				Seed:   17,
			}

			built, rep, err := mobdmBuild(opts)
			if err != nil {
				t.Fatalf("mobdmBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 9 {
				t.Fatalf("expected 9 PBR materials for lit %s, got %d (%v)", style, len(rep.Materials), rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", style, rep.BoundsMin)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(spanX-opts.Width) > 1e-2 || math.Abs(spanY-opts.Height) > 1e-2 || math.Abs(spanZ-opts.Depth) > 1e-2 {
				t.Fatalf("bounds span (%.3f, %.3f, %.3f) != requested (%.3f, %.3f, %.3f)",
					spanX, spanY, spanZ, opts.Width, opts.Height, opts.Depth)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, style, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, style, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", style, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
						l := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s/%s: %+v (len=%v)", style, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV in %s/%s: %+v", style, p.Material.Name, uv)
						}
					}
				}
			}

			domePart := mobdmPartByName(built, "observatory_dome")
			if domePart == nil {
				t.Fatalf("missing observatory_dome part in %s", style)
			}
			col := domePart.Material.BaseColor
			key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
			if prev, dup := seenDomeColors[key]; dup {
				t.Fatalf("style %s duplicated dome color of %s", style, prev)
			}
			seenDomeColors[key] = style

			// Verify exported GLB loads cleanly via gltf.Load.
			if _, err := mobdmWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mobdmWriteGLB(%s): %v", style, err)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 9 {
				t.Fatalf("expected 9 GLB materials for %s, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshObservatoryDomeVariations(t *testing.T) {
	base := mobdmOptions{
		Style:  mobdmStyleClassic,
		Width:  8.0,
		Depth:  8.0,
		Height: 10.0,
		Open:   0.0,
		Elev:   42.0,
		Lit:    true,
		Seed:   5,
	}

	// -open=1.0 parts shutters farther apart in X than -open=0.0.
	closedBuilt, _, err := mobdmBuild(base)
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	openOpts := base
	openOpts.Open = 1.0
	openBuilt, _, err := mobdmBuild(openOpts)
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	maxAbsX := func(p *scenemodel.Part) float64 {
		best := 0.0
		for _, v := range p.Mesh.Positions {
			if a := math.Abs(float64(v.X)); a > best {
				best = a
			}
		}
		return best
	}
	closedShutterX := maxAbsX(mobdmPartByName(closedBuilt, "observatory_shutter"))
	openShutterX := maxAbsX(mobdmPartByName(openBuilt, "observatory_shutter"))
	if openShutterX <= closedShutterX+0.4 {
		t.Fatalf("expected open shutters to spread farther in X: closed=%.3f open=%.3f", closedShutterX, openShutterX)
	}

	// -elev=75 pitches telescope tip higher in Y than -elev=15.
	lowOpts := base
	lowOpts.Open = 0.8
	lowOpts.Elev = 15.0
	lowBuilt, _, err := mobdmBuild(lowOpts)
	if err != nil {
		t.Fatalf("low elev build: %v", err)
	}
	highOpts := lowOpts
	highOpts.Elev = 75.0
	highBuilt, _, err := mobdmBuild(highOpts)
	if err != nil {
		t.Fatalf("high elev build: %v", err)
	}
	maxY := func(p *scenemodel.Part) float64 {
		best := -math.MaxFloat64
		for _, v := range p.Mesh.Positions {
			if float64(v.Y) > best {
				best = float64(v.Y)
			}
		}
		return best
	}
	lowScopeY := maxY(mobdmPartByName(lowBuilt, "observatory_telescope"))
	highScopeY := maxY(mobdmPartByName(highBuilt, "observatory_telescope"))
	if highScopeY <= lowScopeY+0.8 {
		t.Fatalf("expected -elev=75 to raise telescope max-Y over -elev=15: low=%.3f high=%.3f", lowScopeY, highScopeY)
	}

	// -lit=false removes observatory_beacon emissive material.
	unlitOpts := base
	unlitOpts.Lit = false
	unlitBuilt, unlitRep, err := mobdmBuild(unlitOpts)
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if mobdmPartByName(unlitBuilt, "observatory_beacon") != nil {
		t.Fatalf("expected no observatory_beacon material when -lit=false")
	}
	if len(unlitRep.Materials) != 8 {
		t.Fatalf("expected 8 materials when -lit=false, got %d (%v)", len(unlitRep.Materials), unlitRep.Materials)
	}
}

func TestMeshObservatoryDomeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mobdmOptions{
		Style:  mobdmStyleSteampunk,
		Width:  9.0,
		Depth:  9.0,
		Height: 11.5,
		Open:   0.75,
		Elev:   55.0,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mobdmWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mobdmWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshObservatoryDomeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "modern.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mobdmCommand}, []string{
		"gen", "mesh", "observatory",
		"-style", "modern",
		"-width", "10",
		"-depth", "10",
		"-height", "12",
		"-slit-open", "0.85",
		"-telescope-pitch", "50",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh observatory modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mobdmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "modern" || doc.Width != 10 || doc.Depth != 10 || doc.Height != 12 ||
		math.Abs(doc.Open-0.85) > 1e-6 || math.Abs(doc.Elev-50) > 1e-6 ||
		!doc.Lit || doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 9 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	// Plain text run for classic observatory.
	outPlain := filepath.Join(dir, "classic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mobdmCommand}, []string{
		"gen", "mesh", "observatory",
		"-style", "classic",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh observatory classic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=classic") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshObservatoryDomeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "observatory"},
		{"gen", "mesh", "observatory", "extra.glb", "-o", outPath},
		{"gen", "mesh", "observatory", "-style", "baroque", "-o", outPath},
		{"gen", "mesh", "observatory", "-width", "0", "-o", outPath},
		{"gen", "mesh", "observatory", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "observatory", "-height", "0", "-o", outPath},
		{"gen", "mesh", "observatory", "-slit-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "observatory", "-slit-open", "1.1", "-o", outPath},
		{"gen", "mesh", "observatory", "-telescope-pitch", "10", "-o", outPath},
		{"gen", "mesh", "observatory", "-telescope-pitch", "80", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mobdmCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
