package meshfl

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

func TestMeshFlakCannonAllStyles(t *testing.T) {
	cases := []struct {
		style        string
		wantMat      string
		wantEmissive bool
		minSubmeshes int
		reqMaterials []string
	}{
		{
			style:        "wwii",
			wantMat:      "feldgrau",
			wantEmissive: false,
			minSubmeshes: 7,
			reqMaterials: []string{"flakcannon_armor", "flakcannon_armor_dark", "flakcannon_gunmetal", "flakcannon_chrome", "flakcannon_brass", "flakcannon_rubber", "flakcannon_optics"},
		},
		{
			style:        "naval",
			wantMat:      "navalgray",
			wantEmissive: true,
			minSubmeshes: 9,
			reqMaterials: []string{"flakcannon_armor", "flakcannon_armor_dark", "flakcannon_gunmetal", "flakcannon_chrome", "flakcannon_brass", "flakcannon_rubber", "flakcannon_radome", "flakcannon_optics", "flakcannon_emissive"},
		},
		{
			style:        "scifi",
			wantMat:      "orbital",
			wantEmissive: true,
			minSubmeshes: 9,
			reqMaterials: []string{"flakcannon_armor", "flakcannon_armor_dark", "flakcannon_gunmetal", "flakcannon_chrome", "flakcannon_brass", "flakcannon_rubber", "flakcannon_radome", "flakcannon_optics", "flakcannon_emissive"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mflkcDefaultOptions()
			opts.Style = tc.style
			built, rep, err := mflkcBuild(opts)
			if err != nil {
				t.Fatalf("mflkcBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected report for %s: %+v", tc.style, rep)
			}
			if rep.Material != tc.wantMat {
				t.Fatalf("%s resolved material = %q, want %q", tc.style, rep.Material, tc.wantMat)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("%s HasEmissive = %v, want %v", tc.style, rep.HasEmissive, tc.wantEmissive)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", tc.style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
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
					if !mflkcIsFinite(float64(p.X)) || !mflkcIsFinite(float64(p.Y)) || !mflkcIsFinite(float64(p.Z)) {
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
					if !mflkcIsFinite(float64(uv.X)) || !mflkcIsFinite(float64(uv.Y)) {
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

func TestMeshFlakCannonOptions(t *testing.T) {
	// Target width, depth, and height scaling while staying grounded at y=0.
	opts := mflkcDefaultOptions()
	opts.Style = "naval"
	opts.Width = 3.2
	opts.Depth = 4.1
	opts.Height = 3.5
	_, rep, err := mflkcBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled flak cannon not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-3.2) > 1e-3 || math.Abs(rep.Depth-4.1) > 1e-3 || math.Abs(rep.Height-3.5) > 1e-3 {
		t.Fatalf("expected w=3.2 d=4.1 h=3.5, got w=%.4f d=%.4f h=%.4f", rep.Width, rep.Depth, rep.Height)
	}

	// Barrel elevation increases maximum Y height between 0 deg and 75 deg.
	lowOpts := mflkcDefaultOptions()
	lowOpts.Style = "wwii"
	lowOpts.Elev = 0
	_, lowRep, err := mflkcBuild(lowOpts)
	if err != nil {
		t.Fatalf("elev=0 failed: %v", err)
	}
	highOpts := mflkcDefaultOptions()
	highOpts.Style = "wwii"
	highOpts.Elev = 75
	_, highRep, err := mflkcBuild(highOpts)
	if err != nil {
		t.Fatalf("elev=75 failed: %v", err)
	}
	if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+0.8 {
		t.Fatalf("expected elev=75 maxY (%.3f) significantly higher than elev=0 (%.3f)", highRep.BoundsMax[1], lowRep.BoundsMax[1])
	}

	// Turret yaw rotates turret and gun vertices while keeping grounded Y=0.
	yaw0 := mflkcDefaultOptions()
	yaw0.Style = "scifi"
	yaw0.Yaw = 0
	built0, _, err := mflkcBuild(yaw0)
	if err != nil {
		t.Fatalf("yaw=0 failed: %v", err)
	}
	yaw60 := mflkcDefaultOptions()
	yaw60.Style = "scifi"
	yaw60.Yaw = 60
	built60, rep60, err := mflkcBuild(yaw60)
	if err != nil {
		t.Fatalf("yaw=60 failed: %v", err)
	}
	if rep60.Yaw != 60 || math.Abs(rep60.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected yawed report: %+v", rep60)
	}

	moved := false
	for pi := range built0.Drawables[0].Parts {
		p0 := built0.Drawables[0].Parts[pi].Mesh.Positions
		p60 := built60.Drawables[0].Parts[pi].Mesh.Positions
		for vi := range p0 {
			if math.Abs(float64(p0[vi].X-p60[vi].X)) > 1e-2 || math.Abs(float64(p0[vi].Z-p60[vi].Z)) > 1e-2 {
				moved = true
				break
			}
		}
		if moved {
			break
		}
	}
	if !moved {
		t.Fatalf("expected yaw=60 to rotate turret/gun vertices relative to yaw=0")
	}

	// Material presets resolve cleanly and alter armor base color.
	presets := []string{"feldgrau", "olive", "navalgray", "desert", "arctic", "stealth", "orbital"}
	for _, p := range presets {
		mOpts := mflkcDefaultOptions()
		mOpts.Style = "wwii"
		mOpts.Material = p
		_, mRep, err := mflkcBuild(mOpts)
		if err != nil {
			t.Fatalf("material preset %q failed: %v", p, err)
		}
		if mRep.Material != p {
			t.Fatalf("material preset %q reported %q", p, mRep.Material)
		}
	}
}

func TestMeshFlakCannonDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mflkcDefaultOptions()
	opts.Style = "scifi"
	opts.Elev = 42.5
	opts.Yaw = -35.0
	opts.Material = "stealth"
	opts.Seed = 99

	if _, err := mflkcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mflkcWriteGLB(outB, opts); err != nil {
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

func TestMeshFlakCannonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "flakcannon",
		"-style", "scifi",
		"-elev", "45",
		"-yaw", "25",
		"-material", "orbital",
		"-seed", "7",
		"-json",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflakcannon scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflkcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Material != "orbital" || doc.Elev != 45 || doc.Yaw != 25 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 9 || !doc.HasEmissive {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outSciFi)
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
		"gen", "mesh", "flakcannon",
		"-style", "wwii",
		"-material", "olive",
		"-elev", "30",
		"-out", outWWII,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflakcannon wwii exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWWII) || !strings.Contains(stdout.String(), "style=wwii") || !strings.Contains(stdout.String(), "mat=olive") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFlakCannonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "flakcannon"},
		{"gen", "mesh", "flakcannon", "extra.glb", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-width", "0", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-depth", "-2", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-height", "0", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-elev", "-25", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-elev", "95", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-yaw", "400", "-out", outPath},
		{"gen", "mesh", "flakcannon", "-yaw", "-400", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
