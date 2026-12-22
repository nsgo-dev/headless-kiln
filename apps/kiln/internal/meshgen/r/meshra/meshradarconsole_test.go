package meshra

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshRadarConsoleAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		wantMaterial   string
		minSubmeshes   int
		minHeightBound float64
	}{
		{name: "naval", wantMaterial: "navy", minSubmeshes: 9, minHeightBound: 1.35},
		{name: "atc", wantMaterial: "charcoal", minSubmeshes: 9, minHeightBound: 1.30},
		{name: "scifi", wantMaterial: "titanium", minSubmeshes: 9, minHeightBound: 1.45},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "radarconsole",
				"-style", tc.name,
				"-blips", "8",
				"-sweep", "65",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshradarconsole %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrdcnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.wantMaterial ||
				doc.Blips != 8 || math.Abs(doc.Sweep-65) > 1e-6 || doc.Seed != 42 || !doc.Hood || !doc.Rack {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeightBound {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %v)", tc.name, doc.BoundsMax, tc.minHeightBound)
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

			built, _, err := mrdcnBuild(mrdcnOptions{
				Style: tc.name,
				Hood:  true,
				Rack:  true,
				Blips: 8,
				Sweep: 65,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mrdcnBuild %s: %v", tc.name, err)
			}
			mrdcnAssertValidMesh(t, tc.name, built)
		})
	}
}

func mrdcnAssertValidMesh(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	emissiveCount := 0
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				t.Fatalf("%s part %q has 0 vertices", label, p.Material.Name)
			}
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %q attribute mismatch: pos=%d norm=%d uv=%d",
					label, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %q invalid index count %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
				emissiveCount++
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %q non-finite pos[%d]=%v", label, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %q non-unit normal[%d] len=%v", label, p.Material.Name, i, l)
				}
			}
			for i, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %q non-finite uv[%d]=%v", label, p.Material.Name, i, uv)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", label, p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
	if emissiveCount < 4 {
		t.Fatalf("%s expected at least 4 emissive materials (radar glow + 3 LED colors), got %d", label, emissiveCount)
	}
}

func TestMeshRadarConsoleMaterialPresets(t *testing.T) {
	presets := []string{"navy", "charcoal", "olive", "titanium", "ivory"}
	seenChassis := map[[3]float32]string{}

	for _, preset := range presets {
		built, rep, err := mrdcnBuild(mrdcnOptions{
			Style:    "naval",
			Material: preset,
			Hood:     true,
			Rack:     true,
			Blips:    6,
			Sweep:    30,
			Seed:     11,
		})
		if err != nil {
			t.Fatalf("preset %s: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("preset %s: report material=%q", preset, rep.Material)
		}
		mrdcnAssertValidMesh(t, preset, built)
		chassisCol := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{chassisCol.X, chassisCol.Y, chassisCol.Z}
		if prev, dup := seenChassis[key]; dup {
			t.Fatalf("preset %s duplicates chassis color of %s: %v", preset, prev, key)
		}
		seenChassis[key] = preset
	}
}

func TestMeshRadarConsoleFeatureTogglesAndDimensions(t *testing.T) {
	for _, style := range []string{"naval", "atc", "scifi"} {
		_, withHood, err := mrdcnBuild(mrdcnOptions{Style: style, Hood: true, Rack: true, Blips: 6, Sweep: 45, Seed: 7})
		if err != nil {
			t.Fatalf("%s withHood: %v", style, err)
		}
		_, noHood, err := mrdcnBuild(mrdcnOptions{Style: style, Hood: false, Rack: true, Blips: 6, Sweep: 45, Seed: 7})
		if err != nil {
			t.Fatalf("%s noHood: %v", style, err)
		}
		if noHood.Triangles >= withHood.Triangles {
			t.Fatalf("%s expected noHood tris (%d) < withHood tris (%d)", style, noHood.Triangles, withHood.Triangles)
		}

		_, noRack, err := mrdcnBuild(mrdcnOptions{Style: style, Hood: true, Rack: false, Blips: 6, Sweep: 45, Seed: 7})
		if err != nil {
			t.Fatalf("%s noRack: %v", style, err)
		}
		if noRack.Triangles >= withHood.Triangles {
			t.Fatalf("%s expected noRack tris (%d) < withRack tris (%d)", style, noRack.Triangles, withHood.Triangles)
		}
		if noRack.BoundsMax[0] >= withHood.BoundsMax[0]-0.15 {
			t.Fatalf("%s expected noRack maxX (%v) < withRack maxX (%v)", style, noRack.BoundsMax[0], withHood.BoundsMax[0])
		}

		_, blips0, err := mrdcnBuild(mrdcnOptions{Style: style, Hood: true, Rack: true, Blips: 0, Sweep: 45, Seed: 7})
		if err != nil {
			t.Fatalf("%s blips0: %v", style, err)
		}
		_, blips16, err := mrdcnBuild(mrdcnOptions{Style: style, Hood: true, Rack: true, Blips: 16, Sweep: 45, Seed: 7})
		if err != nil {
			t.Fatalf("%s blips16: %v", style, err)
		}
		if !(blips0.Triangles < withHood.Triangles && withHood.Triangles < blips16.Triangles) {
			t.Fatalf("%s expected tris(0)<tris(6)<tris(16), got %d, %d, %d",
				style, blips0.Triangles, withHood.Triangles, blips16.Triangles)
		}
	}

	// Custom dimensions expand overall console footprint and height.
	_, defSci, err := mrdcnBuild(mrdcnOptions{Style: "scifi", Hood: true, Rack: false, Blips: 4, Sweep: 90, Seed: 3})
	if err != nil {
		t.Fatalf("default scifi: %v", err)
	}
	_, bigSci, err := mrdcnBuild(mrdcnOptions{Style: "scifi", Width: 2.2, Depth: 1.5, Height: 2.1, Hood: true, Rack: false, Blips: 4, Sweep: 90, Seed: 3})
	if err != nil {
		t.Fatalf("big scifi: %v", err)
	}
	if bigSci.BoundsMax[1] <= defSci.BoundsMax[1]+0.35 {
		t.Fatalf("expected big scifi maxY (%v) > default (%v)", bigSci.BoundsMax[1], defSci.BoundsMax[1])
	}
	if math.Abs(bigSci.BoundsMin[1]) > 1e-4 {
		t.Fatalf("big scifi not grounded: boundsMin=%v", bigSci.BoundsMin)
	}
}

func TestMeshRadarConsoleDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mrdcnOptions{
		Style:    "atc",
		Material: "ivory",
		Hood:     true,
		Rack:     true,
		Blips:    10,
		Sweep:    128.5,
		Seed:     1337,
	}
	if _, err := mrdcnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mrdcnWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output (lenA=%d lenB=%d)", len(rawA), len(rawB))
	}
}

func TestMeshRadarConsoleCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_out",
			args: []string{"gen", "mesh", "radarconsole"},
			want: "-out",
		},
		{
			name: "invalid_style",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-style", "submarine"},
			want: "-style",
		},
		{
			name: "invalid_material",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-material", "wood"},
			want: "-material",
		},
		{
			name: "negative_width",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-width", "-0.5"},
			want: "-width",
		},
		{
			name: "excessive_height",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-height", "9.0"},
			want: "-height",
		},
		{
			name: "blips_negative",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-blips", "-1"},
			want: "-blips",
		},
		{
			name: "blips_too_many",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-blips", "25"},
			want: "-blips",
		},
		{
			name: "sweep_out_of_range",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "-sweep", "400"},
			want: "-sweep",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "radarconsole", "-out", outPath, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: stderr=%q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
