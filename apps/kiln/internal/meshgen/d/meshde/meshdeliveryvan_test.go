package meshde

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

func TestMeshDeliveryVanAllStylesAndGeometry(t *testing.T) {
	styles := []string{"courier", "box", "camper"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mdlvnOptions{
				style: style,
				open:  false,
				lit:   true,
				seed:  42,
			}
			built, rep, err := mdlvnBuild(opts)
			if err != nil {
				t.Fatalf("mdlvnBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("%s degenerate bounds: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s mismatched attribute lengths in %s", style, p.Material.Name)
					}
					if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s invalid index count %d in %s", style, len(m.Indices), p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s non-finite position at %d: %v", style, i, pos)
						}
						if pos.Y < -1e-4 {
							t.Fatalf("%s vertex below Y=0 at %d: %v", style, i, pos)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s non-unit normal at %d: %v (len=%v)", style, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s non-finite UV at %d: %v", style, i, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s index %d out of range %d", style, idx, nVerts)
						}
					}
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "mesh", "deliveryvan", "-style", style, "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("CLI style %s failed (exit %d): stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}
			var doc mdlvnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected JSON result for %s: %+v", style, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s GLB material count %d != submeshes %d", style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshDeliveryVanOpenLitAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare -open=false vs -open=true across all 3 styles.
	for _, style := range []string{"courier", "box", "camper"} {
		t.Run("open_"+style, func(t *testing.T) {
			closedOut := filepath.Join(dir, style+"_closed.glb")
			openOut := filepath.Join(dir, style+"_open.glb")

			var closedDoc, openDoc mdlvnResult
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "mesh", "deliveryvan", "-style", style, "-open=false", "-o", closedOut, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("%s closed failed: %s", style, stderr.String())
			}
			if err := json.Unmarshal(stdout.Bytes(), &closedDoc); err != nil {
				t.Fatalf("unmarshal closed %s: %v", style, err)
			}

			stdout.Reset()
			stderr.Reset()
			if code := Run([]string{"gen", "mesh", "deliveryvan", "-style", style, "-open=true", "-o", openOut, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("%s open failed: %s", style, stderr.String())
			}
			if err := json.Unmarshal(stdout.Bytes(), &openDoc); err != nil {
				t.Fatalf("unmarshal open %s: %v", style, err)
			}

			if !openDoc.Open || closedDoc.Open {
				t.Fatalf("%s unexpected open flags: closed=%t open=%t", style, closedDoc.Open, openDoc.Open)
			}
			if math.Abs(openDoc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s open not grounded at Y=0: %v", style, openDoc.BoundsMin)
			}

			switch style {
			case "box":
				if openDoc.Depth <= closedDoc.Depth+0.3 {
					t.Fatalf("expected box -open liftgate to extend depth: closed=%v open=%v", closedDoc.Depth, openDoc.Depth)
				}
			case "camper":
				if openDoc.Width <= closedDoc.Width+1.0 {
					t.Fatalf("expected camper -open awning to extend width: closed=%v open=%v", closedDoc.Width, openDoc.Width)
				}
			case "courier":
				if openDoc.Depth <= closedDoc.Depth+0.2 {
					t.Fatalf("expected courier -open barn doors to extend depth: closed=%v open=%v", closedDoc.Depth, openDoc.Depth)
				}
			}
		})
	}

	// Compare -lit=true vs -lit=false emissive state.
	litBuilt, _, err := mdlvnBuild(mdlvnOptions{style: "courier", lit: true, seed: 7})
	if err != nil {
		t.Fatalf("mdlvnBuild lit: %v", err)
	}
	unlitBuilt, _, err := mdlvnBuild(mdlvnOptions{style: "courier", lit: false, seed: 7})
	if err != nil {
		t.Fatalf("mdlvnBuild unlit: %v", err)
	}
	litHasEmissive := false
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.5 || p.Material.Emissive.Y > 0.5 || p.Material.Emissive.Z > 0.5 {
			litHasEmissive = true
		}
	}
	if !litHasEmissive {
		t.Fatalf("expected -lit=true to produce positive emissive lights")
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected -lit=false to have zero emissive on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Custom target dimensions (-width, -depth, -height).
	var dimDoc mdlvnResult
	var stdout, stderr bytes.Buffer
	dimOut := filepath.Join(dir, "scaled.glb")
	if code := Run([]string{
		"gen", "mesh", "deliveryvan", "-style", "box",
		"-width", "2.6", "-depth", "7.0", "-height", "3.4",
		"-o", dimOut, "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("scaled box failed: %s", stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), &dimDoc); err != nil {
		t.Fatalf("unmarshal scaled: %v", err)
	}
	if math.Abs(dimDoc.Width-2.6) > 1e-3 || math.Abs(dimDoc.Depth-7.0) > 1e-3 || math.Abs(dimDoc.Height-3.4) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: W=%v D=%v H=%v", dimDoc.Width, dimDoc.Depth, dimDoc.Height)
	}
	if math.Abs(dimDoc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled van not grounded at Y=0: %v", dimDoc.BoundsMin)
	}

	// Plain text output smoke test.
	stdout.Reset()
	stderr.Reset()
	plainOut := filepath.Join(dir, "plain.glb")
	if code := Run([]string{"gen", "mesh", "deliveryvan", "-style", "camper", "-lit=false", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=camper") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshDeliveryVanDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "101"},
		{outB, "101"},
		{outC, "102"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "deliveryvan", "-style", "courier", "-seed", pair.seed, "-o", pair.out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %s", stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seeds produced different GLB bytes")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshDeliveryVanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "deliveryvan"},
		{"gen", "mesh", "deliveryvan", "extra.glb", "-o", outPath},
		{"gen", "mesh", "deliveryvan", "-style", "sedan", "-o", outPath},
		{"gen", "mesh", "deliveryvan", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "deliveryvan", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "deliveryvan", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
