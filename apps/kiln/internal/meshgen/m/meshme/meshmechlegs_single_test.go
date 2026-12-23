package meshme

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

func TestMeshMechLegAllStylesAndGeometry(t *testing.T) {
	styles := []string{"chicken", "heavy", "spider"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mmlgOptions{
				style:      style,
				side:       "right",
				finish:     mmlgDefaultFinishForStyle(style),
				segments:   mmlgDefaultSegments,
				armor:      true,
				hydraulics: true,
				seed:       42,
			}
			built, rep, err := mmlgBuild(opts)
			if err != nil {
				t.Fatalf("mmlgBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 5 {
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
			if code := Run([]string{"gen", "mesh", "mechlegs", "-side", "right", "-style", map[string]string{"chicken": "reverse", "heavy": "biped", "spider": "quad"}[style], "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("CLI style %s failed (exit %d): stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}
			var doc mmlgResult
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

func TestMeshMechLegSideMirrorDimensionsAndToggles(t *testing.T) {
	dir := t.TempDir()

	// Left vs Right mirroring.
	var rightDoc, leftDoc mmlgResult
	for _, tc := range []struct {
		side string
		dst  *mmlgResult
	}{
		{"right", &rightDoc},
		{"left", &leftDoc},
	} {
		var stdout, stderr bytes.Buffer
		outPath := filepath.Join(dir, tc.side+".glb")
		if code := Run([]string{"gen", "mesh", "mechlegs", "-style", "reverse", "-side", tc.side, "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("side %s failed: %s", tc.side, stderr.String())
		}
		if err := json.Unmarshal(stdout.Bytes(), tc.dst); err != nil {
			t.Fatalf("unmarshal %s: %v", tc.side, err)
		}
	}
	if math.Abs(leftDoc.BoundsMin[0]+rightDoc.BoundsMax[0]) > 1e-4 || math.Abs(leftDoc.BoundsMax[0]+rightDoc.BoundsMin[0]) > 1e-4 {
		t.Fatalf("expected mirrored X bounds: right=[%v,%v] left=[%v,%v]",
			rightDoc.BoundsMin[0], rightDoc.BoundsMax[0], leftDoc.BoundsMin[0], leftDoc.BoundsMax[0])
	}
	if leftDoc.Triangles != rightDoc.Triangles {
		t.Fatalf("expected identical triangle count for left/right mirror: left=%d right=%d", leftDoc.Triangles, rightDoc.Triangles)
	}

	// Custom target dimensions (-width, -depth, -height).
	var dimDoc mmlgResult
	var stdout, stderr bytes.Buffer
	dimOut := filepath.Join(dir, "scaled.glb")
	if code := Run([]string{
		"gen", "mesh", "mechlegs", "-side", "right", "-style", "biped",
		"-width", "1.6", "-depth", "1.9", "-height", "4.5",
		"-o", dimOut, "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("scaled heavy failed: %s", stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), &dimDoc); err != nil {
		t.Fatalf("unmarshal scaled: %v", err)
	}
	if math.Abs(dimDoc.Width-1.6) > 1e-3 || math.Abs(dimDoc.Depth-1.9) > 1e-3 || math.Abs(dimDoc.Height-4.5) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: W=%v D=%v H=%v", dimDoc.Width, dimDoc.Depth, dimDoc.Height)
	}
	if math.Abs(dimDoc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled leg not grounded at Y=0: %v", dimDoc.BoundsMin)
	}

	// Stripped armor and hydraulics reduce triangle count cleanly.
	var bareDoc mmlgResult
	stdout.Reset()
	stderr.Reset()
	bareOut := filepath.Join(dir, "bare.glb")
	if code := Run([]string{
		"gen", "mesh", "mechlegs", "-side", "right", "-style", "reverse",
		"-armor=false", "-hydraulics=false",
		"-o", bareOut, "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("bare chicken failed: %s", stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), &bareDoc); err != nil {
		t.Fatalf("unmarshal bare: %v", err)
	}
	if bareDoc.Armor || bareDoc.Hydraulics {
		t.Fatalf("expected armor=false hydraulics=false: %+v", bareDoc)
	}
	if bareDoc.Triangles >= rightDoc.Triangles {
		t.Fatalf("expected bare leg to have fewer triangles than full leg: bare=%d full=%d", bareDoc.Triangles, rightDoc.Triangles)
	}

	// Plain text output smoke test.
	stdout.Reset()
	stderr.Reset()
	plainOut := filepath.Join(dir, "plain.glb")
	if code := Run([]string{"gen", "mesh", "mechlegs", "-side", "right", "-style", "quad", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=quad") || !strings.Contains(stdout.String(), "material=industrial") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshMechLegFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	finishes := []string{"olive", "gunmetal", "desert", "arctic", "industrial"}
	for _, fin := range finishes {
		outPath := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "mechlegs", "-side", "right", "-style", "biped", "-material", fin, "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: %s", fin, stderr.String())
		}
	}

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")
	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "77"},
		{outB, "77"},
		{outC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "mechlegs", "-side", "right", "-style", "reverse", "-seed", pair.seed, "-o", pair.out}, nil, &stdout, &stderr); code != ExitOK {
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

func TestMeshMechLegCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mechlegs", "-side", "right"},
		{"gen", "mesh", "mechlegs", "-side", "right", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-style", "chicken", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "center", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-material", "crimson", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-stride", "0.5", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-armor=false", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "mechlegs", "-side", "right", "-segments", "64", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
