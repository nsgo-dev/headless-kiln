package meshpl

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

func TestMeshPlowAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style    string
		wantMats []string
	}{
		{
			style: "moldboard",
			wantMats: []string{
				"plow_timber",
				"plow_iron_forged",
				"plow_steel_scoured",
				"plow_paint",
				"plow_rubber",
			},
		},
		{
			style: "tractor",
			wantMats: []string{
				"plow_iron_forged",
				"plow_steel_scoured",
				"plow_paint",
				"plow_rubber",
				"plow_marker",
			},
		},
		{
			style: "snowplow",
			wantMats: []string{
				"plow_iron_forged",
				"plow_steel_scoured",
				"plow_paint",
				"plow_rubber",
				"plow_marker",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "plow",
				"-o", outPath,
				"-style", tc.style,
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh plow %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mplowResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.style || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != len(tc.wantMats) {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d (want %d)",
					doc.Vertices, doc.Triangles, doc.Submeshes, len(tc.wantMats))
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded mesh (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.6 {
				t.Fatalf("unexpectedly flat plow height: boundsMax=%v", doc.BoundsMax)
			}
			for _, m := range tc.wantMats {
				if !slices.Contains(doc.Materials, m) {
					t.Fatalf("style %s missing expected material %q in %v", tc.style, m, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB material count = %d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPlowFlagsAndVariations(t *testing.T) {
	// Verify custom width/depth/height fit bounds accurately.
	_, repSized, err := mplowBuild(mplowOptions{
		Style:  "snowplow",
		Width:  3.2,
		Depth:  1.8,
		Height: 1.4,
		Blades: 3,
		Angle:  15,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mplowBuild sized: %v", err)
	}
	if math.Abs(repSized.Width-3.2) > 1e-2 {
		t.Fatalf("width = %.4f, want 3.2", repSized.Width)
	}
	if math.Abs(repSized.Depth-1.8) > 1e-2 {
		t.Fatalf("depth = %.4f, want 1.8", repSized.Depth)
	}
	if math.Abs(repSized.Height-1.4) > 1e-2 {
		t.Fatalf("height = %.4f, want 1.4", repSized.Height)
	}

	// Verify -blades scales triangle count and depth monotonically for tractor style.
	_, rep2, err := mplowBuild(mplowOptions{Style: "tractor", Blades: 2, Seed: 1})
	if err != nil {
		t.Fatalf("mplowBuild tractor 2: %v", err)
	}
	_, rep5, err := mplowBuild(mplowOptions{Style: "tractor", Blades: 5, Seed: 1})
	if err != nil {
		t.Fatalf("mplowBuild tractor 5: %v", err)
	}
	if rep5.Triangles <= rep2.Triangles {
		t.Fatalf("expected 5 blades to have more triangles than 2 blades (%d vs %d)", rep5.Triangles, rep2.Triangles)
	}
	if rep5.Depth <= rep2.Depth {
		t.Fatalf("expected 5 blades to be deeper than 2 blades (%.3f vs %.3f)", rep5.Depth, rep2.Depth)
	}

	// Verify -angle visibly alters geometry across snowplow and tractor styles.
	_, repSnow0, err := mplowBuild(mplowOptions{Style: "snowplow", Angle: 0, Seed: 1})
	if err != nil {
		t.Fatalf("mplowBuild snowplow angle=0: %v", err)
	}
	_, repSnow25, err := mplowBuild(mplowOptions{Style: "snowplow", Angle: 25, Seed: 1})
	if err != nil {
		t.Fatalf("mplowBuild snowplow angle=25: %v", err)
	}
	if math.Abs(repSnow0.Depth-repSnow25.Depth) < 0.02 && math.Abs(repSnow0.Width-repSnow25.Width) < 0.02 {
		t.Fatalf("expected -angle to modify snowplow bounds (0deg=%+v, 25deg=%+v)", repSnow0, repSnow25)
	}

	_, repTractNeg, err := mplowBuild(mplowOptions{Style: "tractor", Blades: 4, Angle: -25, Seed: 1})
	if err != nil {
		t.Fatalf("mplowBuild tractor angle=-25: %v", err)
	}
	_, repTractPos, err := mplowBuild(mplowOptions{Style: "tractor", Blades: 4, Angle: 25, Seed: 1})
	if err != nil {
		t.Fatalf("mplowBuild tractor angle=25: %v", err)
	}
	if math.Abs(repTractNeg.Width-repTractPos.Width) < 0.1 {
		t.Fatalf("expected -angle to adjust tractor width (-25deg=%.3f, +25deg=%.3f)", repTractNeg.Width, repTractPos.Width)
	}

	// Verify non-JSON text output.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tractor.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "plow",
		"-o", outPath,
		"-style", "tractor",
		"-blades", "4",
		"-angle", "12",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("non-json exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tractor") || !strings.Contains(stdout.String(), "blades=4") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestMeshPlowDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mplowOptions{
		Style:  "tractor",
		Width:  2.1,
		Depth:  4.2,
		Height: 1.5,
		Blades: 4,
		Angle:  -15,
		Seed:   42,
	}
	if _, err := mplowWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mplowWriteGLB(outB, opts); err != nil {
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
	for _, style := range []string{"moldboard", "tractor", "snowplow"} {
		built, _, err := mplowBuild(mplowOptions{
			Style:  style,
			Blades: 4,
			Angle:  -20,
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("mplowBuild(%s): %v", style, err)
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
				if mplowIsBadFloat(pos.X) || mplowIsBadFloat(pos.Y) || mplowIsBadFloat(pos.Z) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", style, p.Material.Name, i, pos)
				}
				n := m.Normals[i]
				if mplowIsBadFloat(n.X) || mplowIsBadFloat(n.Y) || mplowIsBadFloat(n.Z) {
					t.Fatalf("%s/%s: non-finite normal at %d: %+v", style, p.Material.Name, i, n)
				}
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: len=%f", style, p.Material.Name, i, nLen)
				}
				uv := m.UVs[i]
				if mplowIsBadFloat(uv.X) || mplowIsBadFloat(uv.Y) {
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

func TestMeshPlowValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_o", []string{"gen", "mesh", "plow", "-json"}},
		{"bad_style", []string{"gen", "mesh", "plow", "-o", out, "-style", "harrow", "-json"}},
		{"bad_width", []string{"gen", "mesh", "plow", "-o", out, "-width", "0.1", "-json"}},
		{"bad_depth", []string{"gen", "mesh", "plow", "-o", out, "-depth", "20", "-json"}},
		{"bad_height", []string{"gen", "mesh", "plow", "-o", out, "-height", "-1", "-json"}},
		{"bad_blades_low", []string{"gen", "mesh", "plow", "-o", out, "-blades", "1", "-json"}},
		{"bad_blades_high", []string{"gen", "mesh", "plow", "-o", out, "-blades", "6", "-json"}},
		{"bad_angle", []string{"gen", "mesh", "plow", "-o", out, "-angle", "45", "-json"}},
		{"extra_arg", []string{"gen", "mesh", "plow", "-o", out, "extra", "-json"}},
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

func mplowIsBadFloat(f float32) bool {
	return math.IsNaN(float64(f)) || math.IsInf(float64(f), 0)
}
