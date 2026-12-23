package meshdr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDropshipAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"troop", "gunship", "cargo"}
	wantMats := []string{
		"dropship_hull",
		"dropship_armor_dark",
		"dropship_gunmetal",
		"dropship_trim",
		"dropship_glass",
		"dropship_thruster_glow",
		"dropship_nav_red",
		"dropship_nav_cyan",
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dropship",
				"-o", outPath,
				"-style", style,
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dropship %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mdshResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != len(wantMats) {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded mesh (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 2.5 {
				t.Fatalf("unexpectedly flat dropship height: boundsMax=%v", doc.BoundsMax)
			}
			for _, m := range wantMats {
				if !slices.Contains(doc.Materials, m) {
					t.Fatalf("style %s missing expected material %q in %v", style, m, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB material count = %d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshDropshipFlagsAndDimensions(t *testing.T) {
	// Verify custom width/depth/height fit bounds accurately.
	_, repSized, err := mdshBuild(mdshOptions{
		Style:     "troop",
		Width:     20.0,
		Depth:     24.0,
		Height:    7.5,
		RampOpen:  false,
		VTOLAngle: 35,
		Glow:      true,
		Seed:      3,
	})
	if err != nil {
		t.Fatalf("mdshBuild sized: %v", err)
	}
	if math.Abs(repSized.Width-20.0) > 1e-2 {
		t.Fatalf("width = %.4f, want 20.0", repSized.Width)
	}
	if math.Abs(repSized.Depth-24.0) > 1e-2 {
		t.Fatalf("depth = %.4f, want 24.0", repSized.Depth)
	}
	if math.Abs(repSized.Height-7.5) > 1e-2 {
		t.Fatalf("height = %.4f, want 7.5", repSized.Height)
	}

	// Verify -ramp-open changes geometry for all styles.
	for _, style := range []string{"troop", "gunship", "cargo"} {
		_, repClosed, err := mdshBuild(mdshOptions{Style: style, RampOpen: false, Glow: true, Seed: 1})
		if err != nil {
			t.Fatalf("mdshBuild %s closed: %v", style, err)
		}
		_, repOpen, err := mdshBuild(mdshOptions{Style: style, RampOpen: true, Glow: true, Seed: 1})
		if err != nil {
			t.Fatalf("mdshBuild %s open: %v", style, err)
		}
		if repClosed.Triangles == repOpen.Triangles && repClosed.Depth == repOpen.Depth {
			t.Fatalf("expected -ramp-open to modify %s geometry", style)
		}
	}

	// Verify -glow=false disables emissive factors on thruster and nav materials.
	builtOff, _, err := mdshBuild(mdshOptions{Style: "gunship", Glow: false, Seed: 2})
	if err != nil {
		t.Fatalf("mdshBuild glow=false: %v", err)
	}
	for _, p := range builtOff.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X != 0 || em.Y != 0 || em.Z != 0 {
			t.Fatalf("expected zero emissive when Glow=false on %s, got %+v", p.Material.Name, em)
		}
	}

	// Verify non-JSON text output.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cargo.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "dropship",
		"-o", outPath,
		"-style", "cargo",
		"-ramp-open",
		"-vtol-angle", "45",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("non-json exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=cargo") || !strings.Contains(stdout.String(), "ramp-open=true") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestMeshDropshipDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mdshOptions{
		Style:     "troop",
		Width:     16.0,
		Depth:     20.0,
		Height:    6.0,
		RampOpen:  true,
		VTOLAngle: 25,
		Glow:      true,
		Seed:      42,
	}
	if _, err := mdshWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdshWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLB output for identical options")
	}

	// Validate positions, unit normals, UVs, and triangle indices across all styles.
	for _, style := range []string{"troop", "gunship", "cargo"} {
		built, _, err := mdshBuild(mdshOptions{
			Style:     style,
			Width:     18.0,
			Depth:     21.0,
			Height:    6.5,
			RampOpen:  true,
			VTOLAngle: -30,
			Glow:      true,
			Seed:      9,
		})
		if err != nil {
			t.Fatalf("mdshBuild(%s): %v", style, err)
		}
		for _, p := range built.Drawables[0].Parts {
			m := p.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("%s/%s: invalid vertex/index lengths: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s/%s: attribute mismatch: pos=%d norm=%d uv=%d", style, p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
			}
			for i, pos := range m.Positions {
				if mdshIsBadFloat(pos.X) || mdshIsBadFloat(pos.Y) || mdshIsBadFloat(pos.Z) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", style, p.Material.Name, i, pos)
				}
				n := m.Normals[i]
				if mdshIsBadFloat(n.X) || mdshIsBadFloat(n.Y) || mdshIsBadFloat(n.Z) {
					t.Fatalf("%s/%s: non-finite normal at %d: %+v", style, p.Material.Name, i, n)
				}
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: len=%f", style, p.Material.Name, i, nLen)
				}
				uv := m.UVs[i]
				if mdshIsBadFloat(uv.X) || mdshIsBadFloat(uv.Y) {
					t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, p.Material.Name, i, uv)
				}
			}
			for _, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("%s/%s: index %d out of range [0,%d)", style, p.Material.Name, idx, len(m.Positions))
				}
			}
		}
	}
}

func TestMeshDropshipValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_o", []string{"gen", "mesh", "dropship", "-json"}},
		{"bad_style", []string{"gen", "mesh", "dropship", "-o", out, "-style", "shuttle", "-json"}},
		{"bad_width", []string{"gen", "mesh", "dropship", "-o", out, "-width", "1.0", "-json"}},
		{"bad_depth", []string{"gen", "mesh", "dropship", "-o", out, "-depth", "200", "-json"}},
		{"bad_height", []string{"gen", "mesh", "dropship", "-o", out, "-height", "-3", "-json"}},
		{"bad_vtol", []string{"gen", "mesh", "dropship", "-o", out, "-vtol-angle", "120", "-json"}},
		{"extra_arg", []string{"gen", "mesh", "dropship", "-o", out, "extra", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s stdout=%s", tc.name, code, ExitUsage, stderr.String(), stdout.String())
			}
			var doc clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid json error envelope: %v\nraw=%s", tc.name, err, stdout.String())
			}
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("%s: unexpected error envelope: %+v", tc.name, doc)
			}
		})
	}
}

func mdshIsBadFloat(f float32) bool {
	return math.IsNaN(float64(f)) || math.IsInf(float64(f), 0)
}
