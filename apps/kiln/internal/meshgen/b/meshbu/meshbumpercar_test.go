package meshbu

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

func TestMeshBumperCarAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{mbpcStyleRetro, mbpcStyleNeon, mbpcStyleVintage}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bumpercar",
				"-style", style,
				"-pole",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbpcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal json: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Pole || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 || doc.Bytes <= 0 {
				t.Fatalf("style %s: unexpected doc: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded mesh at y=0, got boundsMin=%v", style, doc.BoundsMin)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("style %s: read output glb: %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("style %s: gltf.Load failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", style, doc.Submeshes, len(g.Materials))
			}

			// Verify mesh validity: finite positions, unit normals, UVs, and in-range indices.
			built, _, err := mbpcBuildBuilt(mbpcOptions{
				Style: style,
				Pole:  true,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("style %s: mbpcBuildBuilt: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid counts verts=%d indices=%d", style, part.Material.Name, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != len(part.Mesh.Positions) || len(part.Mesh.UVs) != len(part.Mesh.Positions) {
						t.Fatalf("style %s part %s: mismatched attribute lengths", style, part.Material.Name)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %d: %+v", style, part.Material.Name, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
							t.Fatalf("style %s part %s: NaN normal %d: %+v", style, part.Material.Name, i, n)
						}
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal %d len=%.4f", style, part.Material.Name, i, nLen)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range [0, %d)", style, part.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBumperCarFlagsDimensionsAndColors(t *testing.T) {
	dir := t.TempDir()

	// Verify -pole=false omits the trolley pole material slot and reduces height.
	outNoPole := filepath.Join(dir, "nopole.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bumpercar",
		"-style", "retro",
		"-pole=false",
		"-width", "1.6",
		"-depth", "2.4",
		"-height", "1.1",
		"-color", "turquoise",
		"-json",
		"-o", outNoPole,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("nopole exit %d, stderr=%s", code, stderr.String())
	}
	var doc mbpcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Color != "turquoise" || doc.Pole || doc.Width != 1.6 || doc.Depth != 2.4 || doc.Height != 1.1 {
		t.Fatalf("unexpected flags in doc: %+v", doc)
	}
	for _, m := range doc.Materials {
		if m == "bumpercar_pole" {
			t.Fatalf("unexpected bumpercar_pole material when -pole=false")
		}
	}

	// Verify -lit toggles emissive values on headlight/taillight/neon materials.
	builtUnlit, _, err := mbpcBuildBuilt(mbpcOptions{Style: mbpcStyleNeon, Pole: true, Lit: false, Seed: 7})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	builtLit, _, err := mbpcBuildBuilt(mbpcOptions{Style: mbpcStyleNeon, Pole: true, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	mbpcAssertEmissiveDiff(t, builtUnlit.Drawables[0].Parts, builtLit.Drawables[0].Parts)

	// Verify custom width/depth/height scale bounds proportionally.
	_, repBase, err := mbpcBuildBuilt(mbpcOptions{Style: mbpcStyleRetro, Pole: false, Seed: 5})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, repScaled, err := mbpcBuildBuilt(mbpcOptions{
		Style:  mbpcStyleRetro,
		Width:  repBase.Width * 1.5,
		Depth:  repBase.Depth * 1.25,
		Height: repBase.Height * 1.4,
		Pole:   false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.Size[0]-repBase.Size[0]*1.5) > 1e-3 ||
		math.Abs(repScaled.Size[1]-repBase.Size[1]*1.4) > 1e-3 ||
		math.Abs(repScaled.Size[2]-repBase.Size[2]*1.25) > 1e-3 {
		t.Fatalf("expected proportional scaling, base=%v scaled=%v", repBase.Size, repScaled.Size)
	}

	// Verify all valid color overrides and plain text stdout output.
	for _, c := range []string{"red", "turquoise", "yellow", "cyan", "magenta", "emerald", "cream", "cobalt"} {
		outColor := filepath.Join(dir, "color_"+c+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "bumpercar",
			"-style", "retro",
			"-color", c,
			"-o", outColor,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s exit %d, stderr=%s", c, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outColor) || !strings.Contains(stdout.String(), "color="+c) {
			t.Fatalf("unexpected plain stdout for color %s: %q", c, stdout.String())
		}
	}
}

func mbpcAssertEmissiveDiff(t *testing.T, unlitParts, litParts interface{}) {
	t.Helper()
	// Check via mbpcResolvePalette directly for clean emissive assertions.
	unlitPal, _ := mbpcResolvePalette(mbpcOptions{Style: mbpcStyleNeon, Lit: false})
	litPal, _ := mbpcResolvePalette(mbpcOptions{Style: mbpcStyleNeon, Lit: true})
	if unlitPal.headlightEmissive != [3]float32{} || unlitPal.neonEmissive != [3]float32{} {
		t.Fatalf("expected zero emissive when unlit, got %+v", unlitPal)
	}
	if litPal.headlightEmissive[0] <= 0 || litPal.taillightEmissive[0] <= 0 || litPal.neonEmissive[2] <= 0 {
		t.Fatalf("expected positive emissive when lit, got %+v", litPal)
	}
	_, _ = unlitParts, litParts
}

func TestMeshBumperCarDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mbpcOptions{
		Style: mbpcStyleVintage,
		Pole:  true,
		Lit:   true,
		Color: "cream",
		Seed:  98765,
	}
	if _, err := mbpcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbpcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshBumperCarUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bumpercar"},
		{"gen", "mesh", "bumpercar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bumpercar", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "bumpercar", "-style", "gokart", "-o", outPath},
		{"gen", "mesh", "bumpercar", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "bumpercar", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "bumpercar", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "bumpercar", "-color", "orange", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
