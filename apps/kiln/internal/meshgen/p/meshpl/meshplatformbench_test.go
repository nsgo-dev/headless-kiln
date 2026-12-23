package meshpl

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

func TestMeshPlatformBenchAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minHeight    float64
		minSubmeshes int
	}{
		{mplbnStyleVictorian, 1.4, 7},
		{mplbnStyleCanopy, 2.5, 7},
		{mplbnStyleModern, 2.1, 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "platformbench",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh platformbench %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mplbnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Slats != mplbnDefaultSlats || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small (%.3f < %.3f): boundsMax=%v", tc.name, doc.BoundsMax[1], tc.minHeight, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mplbnBuild(mplbnOptions{
				Style:  tc.name,
				Width:  mplbnDefaultWidth,
				Depth:  mplbnDefaultDepth,
				Height: mplbnDefaultHeight,
				Slats:  mplbnDefaultSlats,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mplbnBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					nVerts := uint32(len(m.Positions))
					if nVerts == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid counts: pos=%d idx=%d", tc.name, part.Material.Name, nVerts, len(m.Indices))
					}
					if len(m.Normals) != int(nVerts) || len(m.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index[%d]=%d out of bounds (%d)", tc.name, part.Material.Name, i, idx, nVerts)
						}
					}
					for i, v := range m.Positions {
						if !mplbnIsFinite(float64(v.X)) || !mplbnIsFinite(float64(v.Y)) || !mplbnIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s non-finite vertex[%d]: %v", tc.name, part.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						if !mplbnIsFinite(float64(n.X)) || !mplbnIsFinite(float64(n.Y)) || !mplbnIsFinite(float64(n.Z)) {
							t.Fatalf("%s part %s non-finite normal[%d]: %v", tc.name, part.Material.Name, i, n)
						}
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal[%d]=%v (len=%v)", tc.name, part.Material.Name, i, n, nLen)
						}
					}
					for i, uv := range m.UVs {
						if !mplbnIsFinite(float64(uv.X)) || !mplbnIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s non-finite uv[%d]: %v", tc.name, part.Material.Name, i, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshPlatformBenchLitToggle(t *testing.T) {
	for _, style := range []string{mplbnStyleVictorian, mplbnStyleCanopy, mplbnStyleModern} {
		t.Run(style, func(t *testing.T) {
			builtLit, _, err := mplbnBuild(mplbnOptions{
				Style:  style,
				Width:  2.4,
				Depth:  1.15,
				Height: 0,
				Slats:  5,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("lit build: %v", err)
			}
			builtDark, _, err := mplbnBuild(mplbnOptions{
				Style:  style,
				Width:  2.4,
				Depth:  1.15,
				Height: 0,
				Slats:  5,
				Lit:    false,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("unlit build: %v", err)
			}

			litEmissive := 0.0
			for _, p := range builtLit.Drawables[0].Parts {
				e := p.Material.Emissive
				litEmissive += float64(e.X + e.Y + e.Z)
			}
			darkEmissive := 0.0
			for _, p := range builtDark.Drawables[0].Parts {
				e := p.Material.Emissive
				darkEmissive += float64(e.X + e.Y + e.Z)
			}
			if litEmissive <= 0.5 {
				t.Fatalf("%s expected positive emissive when -lit=true, got %v", style, litEmissive)
			}
			if darkEmissive != 0 {
				t.Fatalf("%s expected zero emissive when -lit=false, got %v", style, darkEmissive)
			}
		})
	}
}

func TestMeshPlatformBenchDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options & seed yield byte-identical GLBs.
	opts := mplbnOptions{
		Style:  mplbnStyleCanopy,
		Width:  3.0,
		Depth:  1.3,
		Height: 3.1,
		Slats:  6,
		Lit:    true,
		Seed:   123,
	}
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	if _, err := mplbnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mplbnWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLBs for same seed, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// More slats increases triangle count.
	_, rep3, err := mplbnBuild(mplbnOptions{Style: mplbnStyleVictorian, Width: 2.4, Depth: 1.15, Height: 0, Slats: 3, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("slats=3: %v", err)
	}
	_, rep8, err := mplbnBuild(mplbnOptions{Style: mplbnStyleVictorian, Width: 2.4, Depth: 1.15, Height: 0, Slats: 8, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("slats=8: %v", err)
	}
	if rep8.Triangles <= rep3.Triangles {
		t.Fatalf("expected slats=8 tris (%d) > slats=3 tris (%d)", rep8.Triangles, rep3.Triangles)
	}

	// Custom dimensions expand bounds and stay grounded at y=0.
	_, repCompact, err := mplbnBuild(mplbnOptions{Style: mplbnStyleModern, Width: 1.4, Depth: 0.9, Height: 2.0, Slats: 4, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("compact modern: %v", err)
	}
	_, repLarge, err := mplbnBuild(mplbnOptions{Style: mplbnStyleModern, Width: 4.2, Depth: 1.8, Height: 3.4, Slats: 4, Lit: false, Seed: 5})
	if err != nil {
		t.Fatalf("large modern: %v", err)
	}
	if math.Abs(repCompact.BoundsMin[1]) > 1e-4 || math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected both modern benches grounded: compact=%v large=%v", repCompact.BoundsMin, repLarge.BoundsMin)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repCompact.BoundsMax[0]-repCompact.BoundsMin[0])+2.0 {
		t.Fatalf("expected wider bench X span: compact=%v..%v large=%v..%v",
			repCompact.BoundsMin[0], repCompact.BoundsMax[0], repLarge.BoundsMin[0], repLarge.BoundsMax[0])
	}
	if repLarge.BoundsMax[1] <= repCompact.BoundsMax[1]+1.0 {
		t.Fatalf("expected taller bench Y span: compact=%.3f large=%.3f", repCompact.BoundsMax[1], repLarge.BoundsMax[1])
	}
}

func TestMeshPlatformBenchCLIValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bench.glb")

	// Plain text output path.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "platformbench", "-style", "victorian", "-lit=false", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=victorian") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "platformbench"}},
		{"bad_style", []string{"gen", "mesh", "platformbench", "-style", "gothic", "-o", out}},
		{"bad_width_low", []string{"gen", "mesh", "platformbench", "-width", "0.5", "-o", out}},
		{"bad_width_high", []string{"gen", "mesh", "platformbench", "-width", "9.0", "-o", out}},
		{"bad_depth", []string{"gen", "mesh", "platformbench", "-depth", "0.2", "-o", out}},
		{"bad_height", []string{"gen", "mesh", "platformbench", "-height", "0.4", "-o", out}},
		{"bad_slats_low", []string{"gen", "mesh", "platformbench", "-slats", "1", "-o", out}},
		{"bad_slats_high", []string{"gen", "mesh", "platformbench", "-slats", "20", "-o", out}},
		{"extra_positional", []string{"gen", "mesh", "platformbench", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			if code := Run(tc.args, nil, &outBuf, &errBuf); code == ExitOK {
				t.Fatalf("%s: expected non-zero exit code, got ExitOK (stdout=%s)", tc.name, outBuf.String())
			}
		})
	}
}
