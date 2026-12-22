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

func TestMeshMechHeadAllStylesAndGeometry(t *testing.T) {
	styles := []string{"gundam", "cyclops", "titan"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			defW, defD, defH := mmhdStyleDefaults(style)
			opts := mmhdOptions{
				style:    style,
				width:    defW,
				depth:    defD,
				height:   defH,
				segments: mmhdDefaultSegments,
				seed:     7,
			}
			built, rep, err := mmhdBuild(opts)
			if err != nil {
				t.Fatalf("mmhdBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotH-defH) > 1e-3 || math.Abs(gotD-defD) > 1e-3 {
				t.Fatalf("%s bounds mismatch: got (%.4f, %.4f, %.4f), want (%.4f, %.4f, %.4f)",
					style, gotW, gotH, gotD, defW, defH, defD)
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
			if code := Run([]string{"gen", "mesh", "mechhead", "-style", style, "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("CLI style %s failed (exit %d): stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}
			var doc mmhdResult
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

func TestMeshMechHeadDimensionsAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outCustom := filepath.Join(dir, "custom_titan.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mechhead",
		"-style", "titan",
		"-width", "3.2",
		"-depth", "3.6",
		"-height", "2.8",
		"-segments", "28",
		"-seed", "19",
		"-o", outCustom,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom titan failed (exit %d): stderr=%s", code, stderr.String())
	}
	var doc mmhdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal custom titan: %v", err)
	}
	gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
	gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
	gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
	if math.Abs(gotW-3.2) > 1e-3 || math.Abs(gotH-2.8) > 1e-3 || math.Abs(gotD-3.6) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got (%.4f, %.4f, %.4f)", gotW, gotH, gotD)
	}
	if doc.Segments != 28 || doc.Seed != 19 {
		t.Fatalf("unexpected segments/seed: %+v", doc)
	}

	// Plain text output.
	outPlain := filepath.Join(dir, "plain_gundam.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "mechhead", "-o", outPlain}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain gundam failed (exit %d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "style=gundam") ||
		!strings.Contains(stdout.String(), "submeshes=") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshMechHeadDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "mechhead", "-style", "cyclops", "-seed", tc.seed, "-o", tc.out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run (%s) failed: %s", tc.seed, stderr.String())
		}
	}

	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("same seed produced different GLB bytes")
	}
	if bytes.Equal(bA, bC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshMechHeadUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mechhead"},
		{"gen", "mesh", "mechhead", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mechhead", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "mechhead", "-width", "0", "-o", outPath},
		{"gen", "mesh", "mechhead", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "mechhead", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "mechhead", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "mechhead", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "mechhead", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
