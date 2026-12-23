package meshcom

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

func TestMeshCommandChairAllStyles(t *testing.T) {
	styles := []string{"captain", "admiral", "tactical"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mcmdDefaultOptions()
			opts.Style = style
			built, rep, err := mcmdBuild(opts)
			if err != nil {
				t.Fatalf("mcmdBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s expected emissive materials with glow=true", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.8 {
				t.Fatalf("%s height too small: BoundsMax=%v", style, rep.BoundsMax)
			}
			for _, reqMat := range []string{"commandchair_leather", "commandchair_titanium", "commandchair_trim"} {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("%s missing expected material %s (got %v)", style, reqMat, rep.Materials)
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

func TestMeshCommandChairOptions(t *testing.T) {
	// Target width, depth, height scaling while staying grounded on y=0.
	opts := mcmdDefaultOptions()
	opts.Style = "captain"
	opts.Width = 1.2
	opts.Depth = 1.1
	opts.Height = 1.6
	_, rep, err := mcmdBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled chair not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-1.2) > 1e-3 || math.Abs(rep.Depth-1.1) > 1e-3 || math.Abs(rep.Height-1.6) > 1e-3 {
		t.Fatalf("expected 1.2x1.1x1.6m, got %.4fx%.4fx%.4fm", rep.Width, rep.Depth, rep.Height)
	}

	// Disabling glow clears HasEmissive.
	noGlow := mcmdDefaultOptions()
	noGlow.Style = "admiral"
	noGlow.Glow = false
	_, ngRep, err := mcmdBuild(noGlow)
	if err != nil {
		t.Fatalf("glow=false failed: %v", err)
	}
	if ngRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Glow=false")
	}

	// Disabling console reduces geometry.
	withCons := mcmdDefaultOptions()
	withCons.Style = "tactical"
	withCons.Console = true
	_, wcRep, _ := mcmdBuild(withCons)

	noCons := mcmdDefaultOptions()
	noCons.Style = "tactical"
	noCons.Console = false
	_, ncRep, err := mcmdBuild(noCons)
	if err != nil {
		t.Fatalf("console=false failed: %v", err)
	}
	if ncRep.Triangles >= wcRep.Triangles {
		t.Fatalf("expected console=false (%d tris) < console=true (%d tris)", ncRep.Triangles, wcRep.Triangles)
	}

	// Swivel changes bounding footprint cleanly while keeping valid normals.
	swiv := mcmdDefaultOptions()
	swiv.Style = "captain"
	swiv.Swivel = 45
	_, swRep, err := mcmdBuild(swiv)
	if err != nil {
		t.Fatalf("swivel=45 failed: %v", err)
	}
	if swRep.Swivel != 45 || math.Abs(swRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected swiveled report: %+v", swRep)
	}
}

func TestMeshCommandChairDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcmdDefaultOptions()
	opts.Style = "admiral"
	opts.Swivel = 25
	opts.Seed = 99

	if _, err := mcmdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcmdWriteGLB(outB, opts); err != nil {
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

func TestMeshCommandChairCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAdmiral := filepath.Join(dir, "admiral.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "commandchair",
		"-style", "admiral",
		"-swivel", "15",
		"-seed", "7",
		"-json",
		"-o", outAdmiral,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh commandchair admiral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcmdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAdmiral ||
		doc.Style != "admiral" || doc.Swivel != 15 || !doc.Console || !doc.Glow || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outAdmiral)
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

	// Plain text run for tactical style.
	outTac := filepath.Join(dir, "tactical.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "commandchair",
		"-style", "tactical",
		"-o", outTac,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh commandchair tactical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTac) || !strings.Contains(stdout.String(), "style=tactical") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCommandChairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "commandchair"},
		{"gen", "mesh", "commandchair", "extra.glb", "-o", outPath},
		{"gen", "mesh", "commandchair", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "commandchair", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "commandchair", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "commandchair", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "commandchair", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "commandchair", "-swivel", "200", "-o", outPath},
		{"gen", "mesh", "commandchair", "-swivel", "-200", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
