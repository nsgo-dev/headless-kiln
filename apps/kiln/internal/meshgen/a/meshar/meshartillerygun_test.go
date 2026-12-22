package meshar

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

func TestMeshArtilleryGunAllStyles(t *testing.T) {
	cases := []struct {
		style        string
		minSubmeshes int
		reqMaterials []string
	}{
		{
			style:        "howitzer",
			minSubmeshes: 7,
			reqMaterials: []string{"artillery_hull_olive", "artillery_trim_olive", "artillery_gunmetal", "artillery_chrome", "artillery_rubber", "artillery_brass", "artillery_optics"},
		},
		{
			style:        "wwii",
			minSubmeshes: 7,
			reqMaterials: []string{"artillery_hull_german_gray", "artillery_trim_german_gray", "artillery_gunmetal", "artillery_chrome", "artillery_rubber", "artillery_brass", "artillery_optics"},
		},
		{
			style:        "railgun",
			minSubmeshes: 8,
			reqMaterials: []string{"artillery_hull_scifi_dark", "artillery_trim_scifi_dark", "artillery_gunmetal", "artillery_chrome", "artillery_rubber", "artillery_brass", "artillery_optics", "artillery_rail_glow"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := martgDefaultOptions()
			opts.Style = tc.style
			built, rep, err := martgBuild(opts)
			if err != nil {
				t.Fatalf("martgBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected report for %s: %+v", tc.style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", tc.style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: BoundsMax=%v", tc.style, rep.BoundsMax)
			}
			for _, reqMat := range tc.reqMaterials {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("%s missing expected material %s (got %v)", tc.style, reqMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", tc.style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", tc.style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", tc.style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", tc.style, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", tc.style, i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s non-finite UV at %d in %s", tc.style, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", tc.style, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshArtilleryGunOptions(t *testing.T) {
	// Target width, length, and height scaling while staying grounded on y=0.
	opts := martgDefaultOptions()
	opts.Style = "howitzer"
	opts.Width = 3.2
	opts.Length = 9.0
	opts.Height = 2.8
	_, rep, err := martgBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled artillery gun not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-3.2) > 1e-3 || math.Abs(rep.Length-9.0) > 1e-3 || math.Abs(rep.Height-2.8) > 1e-3 {
		t.Fatalf("expected 3.2x2.8x9.0, got %.4fx%.4fx%.4f", rep.Width, rep.Height, rep.Length)
	}

	// Higher barrel elevation raises BoundsMax[1] significantly.
	elev0 := martgDefaultOptions()
	elev0.Style = "howitzer"
	elev0.Elev = 0
	_, rep0, err := martgBuild(elev0)
	if err != nil {
		t.Fatalf("elev=0 failed: %v", err)
	}

	elev50 := martgDefaultOptions()
	elev50.Style = "howitzer"
	elev50.Elev = 50
	_, rep50, err := martgBuild(elev50)
	if err != nil {
		t.Fatalf("elev=50 failed: %v", err)
	}
	if rep50.BoundsMax[1] <= rep0.BoundsMax[1]+1.5 {
		t.Fatalf("expected elev=50 maxY (%.3f) > elev=0 maxY (%.3f) + 1.5", rep50.BoundsMax[1], rep0.BoundsMax[1])
	}
	if math.Abs(rep50.BoundsMin[1]) > 1e-4 {
		t.Fatalf("elev=50 not grounded: %v", rep50.BoundsMin)
	}

	// Material preset override applies cleanly.
	for _, preset := range []string{"olive", "desert", "german_gray", "winter", "scifi_dark", "scifi_white"} {
		mOpts := martgDefaultOptions()
		mOpts.Style = "wwii"
		mOpts.Material = preset
		_, mRep, err := martgBuild(mOpts)
		if err != nil {
			t.Fatalf("material preset %s failed: %v", preset, err)
		}
		if mRep.Material != preset || !slices.Contains(mRep.Materials, "artillery_hull_"+preset) {
			t.Fatalf("expected material preset %s in report, got %+v", preset, mRep)
		}
	}
}

func TestMeshArtilleryGunDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := martgDefaultOptions()
	opts.Style = "railgun"
	opts.Elev = 32.5
	opts.Material = "scifi_white"
	opts.Seed = 42

	if _, err := martgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := martgWriteGLB(outB, opts); err != nil {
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

func TestMeshArtilleryGunCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRail := filepath.Join(dir, "railgun.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "artillerygun",
		"-style", "railgun",
		"-width", "3.4",
		"-length", "9.2",
		"-elev", "28",
		"-material", "scifi_dark",
		"-seed", "7",
		"-json",
		"-out", outRail,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshartillerygun railgun exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc martgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRail ||
		doc.Style != "railgun" || doc.Material != "scifi_dark" || doc.Elev != 28 ||
		math.Abs(doc.Width-3.4) > 1e-3 || math.Abs(doc.Length-9.2) > 1e-3 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outRail)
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

	// Plain text run for wwii style.
	outWWII := filepath.Join(dir, "wwii.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "artillerygun",
		"-style", "wwii",
		"-elev", "12",
		"-material", "desert",
		"-out", outWWII,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshartillerygun wwii exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWWII) || !strings.Contains(stdout.String(), "style=wwii") || !strings.Contains(stdout.String(), "material=desert") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshArtilleryGunCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "artillerygun"},
		{"gen", "mesh", "artillerygun", "extra.glb", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-width", "0.5", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-width", "9.5", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-length", "1.0", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-length", "20.0", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-height", "0.4", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-height", "8.0", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-elev", "-10", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-elev", "85", "-out", outPath},
		{"gen", "mesh", "artillerygun", "-material", "neon_pink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
