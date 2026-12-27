package meshcr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshCryoTubeAllStyles(t *testing.T) {
	styles := []string{"sleeper", "rack", "specimen"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mcrtbDefaultOptions()
			opts.Style = style
			built, rep, err := mcrtbBuild(opts)
			if err != nil {
				t.Fatalf("mcrtbBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true by default for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s height too small: BoundsMax=%v", style, rep.BoundsMax)
			}

			for _, wantMat := range []string{
				"cryotube_composite",
				"cryotube_frame",
				"cryotube_steel",
				"cryotube_glass",
				"cryotube_rubber",
				"cryotube_display",
				"cryotube_led",
			} {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %s (got %v)", style, wantMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", style, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", style, i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s non-finite UV at %d in %s", style, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", style, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshCryoTubeFlagsAndDimensions(t *testing.T) {
	// Dimension overrides resize bounds cleanly and preserve unit normals and Y=0 grounding.
	oDim := mcrtbDefaultOptions()
	oDim.Style = "sleeper"
	oDim.Width = 1.8
	oDim.Depth = 3.0
	oDim.Height = 1.6
	built, rep, err := mcrtbBuild(oDim)
	if err != nil {
		t.Fatalf("dimension override failed: %v", err)
	}
	if math.Abs(rep.Width-1.8) > 1e-3 || math.Abs(rep.Depth-3.0) > 1e-3 || math.Abs(rep.Height-1.6) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: got %.4fx%.4fx%.4f", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", rep.BoundsMin)
	}
	for _, part := range built.Drawables[0].Parts {
		for i, n := range part.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("non-unit normal after non-uniform scale at %d in %s: len=%v", i, part.Material.Name, l)
			}
		}
	}

	// Open state increases height on sleeper & specimen, and depth on rack.
	for _, style := range []string{"sleeper", "rack", "specimen"} {
		closedOpts := mcrtbDefaultOptions()
		closedOpts.Style = style
		_, rClosed, err := mcrtbBuild(closedOpts)
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		openOpts := closedOpts
		openOpts.Open = true
		_, rOpen, err := mcrtbBuild(openOpts)
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		switch style {
		case "sleeper", "specimen":
			if rOpen.Height <= rClosed.Height {
				t.Fatalf("%s -open should increase height: closed=%.4f open=%.4f", style, rClosed.Height, rOpen.Height)
			}
		case "rack":
			if rOpen.Depth <= rClosed.Depth {
				t.Fatalf("rack -open should increase depth: closed=%.4f open=%.4f", rClosed.Depth, rOpen.Depth)
			}
		}
	}

	// Tiers flag scales rack geometry and height.
	r1Opts := mcrtbDefaultOptions()
	r1Opts.Style = "rack"
	r1Opts.Tiers = 1
	_, r1, _ := mcrtbBuild(r1Opts)

	r3Opts := mcrtbDefaultOptions()
	r3Opts.Style = "rack"
	r3Opts.Tiers = 3
	_, r3, _ := mcrtbBuild(r3Opts)
	if r3.Triangles <= r1.Triangles || r3.Height <= r1.Height {
		t.Fatalf("expected tiers=3 (tris=%d h=%.3f) > tiers=1 (tris=%d h=%.3f)", r3.Triangles, r3.Height, r1.Triangles, r1.Height)
	}

	// -lit=false disables emissive materials.
	noGlow := mcrtbDefaultOptions()
	noGlow.Style = "specimen"
	noGlow.Glow = false
	_, rNoGlow, err := mcrtbBuild(noGlow)
	if err != nil {
		t.Fatalf("glow=false failed: %v", err)
	}
	if rNoGlow.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
}

func TestMeshCryoTubeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcrtbDefaultOptions()
	opts.Style = "rack"
	opts.Tiers = 2
	opts.Open = true
	opts.Seed = 42

	if _, err := mcrtbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcrtbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output, got differing bytes (%d vs %d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCryoTubeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSleeper := filepath.Join(dir, "sleeper.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{CryotubeCommand}, []string{
		"gen", "mesh", "stasis",
		"-style", "sleeper",
		"-open", "1",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outSleeper,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis sleeper exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrtbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSleeper ||
		doc.Style != "sleeper" || !doc.Open || !doc.Glow || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outSleeper)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for specimen style.
	outSpecimen := filepath.Join(dir, "specimen.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{CryotubeCommand}, []string{
		"gen", "mesh", "stasis",
		"-style", "specimen",
		"-o", outSpecimen,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis specimen exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpecimen) || !strings.Contains(stdout.String(), "style=specimen") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCryoTubeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stasis"},
		{"gen", "mesh", "stasis", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "stasis", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "stasis", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "stasis", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "rack", "-o", outPath},
		{"gen", "mesh", "stasis", "-tiers", "2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{CryotubeCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
