package meshho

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

func TestMeshHoverCarAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"spinner", "sedan", "truck"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hovercar",
				"-o", outPath,
				"-style", style,
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh hovercar %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mhvccResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded mesh (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			defW, defD, defH := mhvccDefaultDims(style)
			if math.Abs(doc.Width-defW) > 1e-3 || math.Abs(doc.Depth-defD) > 1e-3 || math.Abs(doc.Height-defH) > 1e-3 {
				t.Fatalf("dims = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)",
					doc.Width, doc.Depth, doc.Height, defW, defD, defH)
			}
			for _, mat := range []string{"hovercar_hull", "hovercar_trim", "hovercar_glass", "hovercar_metal", "hovercar_repulsor", "hovercar_light_white", "hovercar_light_red"} {
				if !slices.Contains(doc.Materials, mat) {
					t.Fatalf("style %s missing material %q in %v", style, mat, doc.Materials)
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

			// Verify normals are unit-length and UVs are finite on built geometry.
			built, _, err := mhvccBuild(mhvccOptions{Style: style, Seed: 7})
			if err != nil {
				t.Fatalf("mhvccBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d",
							len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d: %v (len=%v)", i, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d: %v", i, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshHoverCarCustomDimsAndHover(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "hovercar",
		"-o", outPath,
		"-style", "sedan",
		"-width", "2.4",
		"-depth", "5.2",
		"-height", "1.4",
		"-hover", "0.45",
		"-seed", "42",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen mesh hovercar custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) ||
		!strings.Contains(stdout.String(), "style=sedan") ||
		!strings.Contains(stdout.String(), "hover=0.45m") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	_, rep, err := mhvccBuild(mhvccOptions{
		Style:  "sedan",
		Width:  2.4,
		Depth:  5.2,
		Height: 1.4,
		Hover:  0.45,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("mhvccBuild custom: %v", err)
	}
	if math.Abs(rep.Width-2.4) > 1e-3 || math.Abs(rep.Depth-5.2) > 1e-3 || math.Abs(rep.Height-1.4) > 1e-3 {
		t.Fatalf("custom dims = (%.3f, %.3f, %.3f), want (2.4, 5.2, 1.4)", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.BoundsMin[1]-0.45) > 1e-3 {
		t.Fatalf("expected boundsMin[1]=0.45, got %v", rep.BoundsMin)
	}
}

func TestMeshHoverCarDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "run1.glb")
	out2 := filepath.Join(dir, "run2.glb")

	opts := mhvccOptions{Style: "spinner", Seed: 99}
	if _, err := mhvccWriteGLB(out1, opts); err != nil {
		t.Fatalf("run1: %v", err)
	}
	if _, err := mhvccWriteGLB(out2, opts); err != nil {
		t.Fatalf("run2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read run1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read run2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}
}

func TestMeshHoverCarUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hovercar"},
		{"gen", "mesh", "hovercar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hovercar", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hovercar", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "hovercar", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "hovercar", "-width", "7.0", "-o", outPath},
		{"gen", "mesh", "hovercar", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "hovercar", "-depth", "15.0", "-o", outPath},
		{"gen", "mesh", "hovercar", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "hovercar", "-height", "6.0", "-o", outPath},
		{"gen", "mesh", "hovercar", "-hover", "-0.1", "-o", outPath},
		{"gen", "mesh", "hovercar", "-hover", "3.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
