package meshsc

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
)

func TestMeshSchoolBusAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"classic", "transit", "short"}
	wantMats := []string{
		"schoolbus_body_yellow",
		"schoolbus_roof_white",
		"schoolbus_trim_black",
		"schoolbus_chrome",
		"schoolbus_glass",
		"schoolbus_rubber",
		"schoolbus_stop_red",
		"schoolbus_headlight",
		"schoolbus_flasher_red",
		"schoolbus_flasher_amber",
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "schoolbus",
				"-o", outPath,
				"-style", style,
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh schoolbus %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mschbResult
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
			if doc.BoundsMax[1] <= 2.2 {
				t.Fatalf("unexpectedly flat school bus height: boundsMax=%v", doc.BoundsMax)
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

func TestMeshSchoolBusFlagsAndDimensions(t *testing.T) {
	// Verify custom width/depth/height fit bounds accurately.
	_, repSized, err := mschbBuild(mschbOptions{
		Style:  "classic",
		Width:  3.0,
		Depth:  12.5,
		Height: 3.6,
		Stop:   false,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mschbBuild sized: %v", err)
	}
	if math.Abs(repSized.Width-3.0) > 1e-2 {
		t.Fatalf("width = %.4f, want 3.0", repSized.Width)
	}
	if math.Abs(repSized.Depth-12.5) > 1e-2 {
		t.Fatalf("depth = %.4f, want 12.5", repSized.Depth)
	}
	if math.Abs(repSized.Height-3.6) > 1e-2 {
		t.Fatalf("height = %.4f, want 3.6", repSized.Height)
	}

	// Verify -stop swings out the stop sign (+X) and front crossing arm (+Z) across all styles.
	for _, style := range []string{"classic", "transit", "short"} {
		_, repStowed, err := mschbBuild(mschbOptions{Style: style, Stop: false, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("mschbBuild %s stowed: %v", style, err)
		}
		_, repDeployed, err := mschbBuild(mschbOptions{Style: style, Stop: true, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("mschbBuild %s deployed: %v", style, err)
		}
		if repDeployed.Width <= repStowed.Width+0.20 {
			t.Fatalf("expected -stop to widen %s via swung-out STOP sign: stowed=%.3f deployed=%.3f", style, repStowed.Width, repDeployed.Width)
		}
		if repDeployed.Depth <= repStowed.Depth+0.50 {
			t.Fatalf("expected -stop to lengthen %s via front crossing gate: stowed=%.3f deployed=%.3f", style, repStowed.Depth, repDeployed.Depth)
		}
	}

	// Verify -lit=false disables emissive factors on all materials, and -lit=true enables them on lamps.
	builtOff, _, err := mschbBuild(mschbOptions{Style: "transit", Lit: false, Seed: 2})
	if err != nil {
		t.Fatalf("mschbBuild lit=false: %v", err)
	}
	for _, p := range builtOff.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X != 0 || em.Y != 0 || em.Z != 0 {
			t.Fatalf("expected zero emissive when Lit=false on %s, got %+v", p.Material.Name, em)
		}
	}

	builtOn, _, err := mschbBuild(mschbOptions{Style: "transit", Lit: true, Seed: 2})
	if err != nil {
		t.Fatalf("mschbBuild lit=true: %v", err)
	}
	emissiveCount := 0
	for _, p := range builtOn.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X > 0 || em.Y > 0 || em.Z > 0 {
			emissiveCount++
		}
	}
	if emissiveCount != 3 {
		t.Fatalf("expected 3 emissive lamp materials when Lit=true, got %d", emissiveCount)
	}

	// Verify non-JSON text output.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "short.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "schoolbus",
		"-o", outPath,
		"-style", "short",
		"-stop",
		"-lit=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("non-json exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=short") || !strings.Contains(stdout.String(), "stop=true") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestMeshSchoolBusDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mschbOptions{
		Style:  "classic",
		Width:  2.7,
		Depth:  11.5,
		Height: 3.3,
		Stop:   true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mschbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mschbWriteGLB(outB, opts); err != nil {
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
	for _, style := range []string{"classic", "transit", "short"} {
		built, _, err := mschbBuild(mschbOptions{
			Style:  style,
			Width:  2.8,
			Depth:  10.0,
			Height: 3.2,
			Stop:   true,
			Lit:    true,
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("mschbBuild(%s): %v", style, err)
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("%s/%s empty or non-triangle mesh", style, part.Material.Name)
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s/%s mismatched attribute counts", style, part.Material.Name)
			}
			for i, p := range m.Positions {
				if !mschbIsFinite(p.X) || !mschbIsFinite(p.Y) || !mschbIsFinite(p.Z) {
					t.Fatalf("%s/%s non-finite position[%d]: %+v", style, part.Material.Name, i, p)
				}
			}
			for i, n := range m.Normals {
				if !mschbIsFinite(n.X) || !mschbIsFinite(n.Y) || !mschbIsFinite(n.Z) {
					t.Fatalf("%s/%s non-finite normal[%d]: %+v", style, part.Material.Name, i, n)
				}
				ln := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(ln-1.0) > 1e-3 {
					t.Fatalf("%s/%s non-unit normal[%d] len=%.6f", style, part.Material.Name, i, ln)
				}
			}
			for i, uv := range m.UVs {
				if !mschbIsFinite(uv.X) || !mschbIsFinite(uv.Y) {
					t.Fatalf("%s/%s non-finite uv[%d]: %+v", style, part.Material.Name, i, uv)
				}
			}
			for i, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("%s/%s index[%d]=%d out of range (%d)", style, part.Material.Name, i, idx, len(m.Positions))
				}
			}
		}
	}
}

func TestMeshSchoolBusValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bus.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "schoolbus"}},
		{"positional arg", []string{"gen", "mesh", "schoolbus", "-o", out, "extra"}},
		{"invalid style", []string{"gen", "mesh", "schoolbus", "-o", out, "-style", "doubledecker"}},
		{"width too small", []string{"gen", "mesh", "schoolbus", "-o", out, "-width", "0.5"}},
		{"width too large", []string{"gen", "mesh", "schoolbus", "-o", out, "-width", "10.0"}},
		{"depth too small", []string{"gen", "mesh", "schoolbus", "-o", out, "-depth", "1.0"}},
		{"depth too large", []string{"gen", "mesh", "schoolbus", "-o", out, "-depth", "50.0"}},
		{"height too small", []string{"gen", "mesh", "schoolbus", "-o", out, "-height", "1.0"}},
		{"height too large", []string{"gen", "mesh", "schoolbus", "-o", out, "-height", "12.0"}},
		{"negative width", []string{"gen", "mesh", "schoolbus", "-o", out, "-width", "-2.0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stdout=%s stderr=%s)", tc.name, code, ExitUsage, stdout.String(), stderr.String())
			}
		})
	}
}

func mschbIsFinite(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}
