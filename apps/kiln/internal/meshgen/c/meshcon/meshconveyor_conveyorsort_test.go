package meshcon

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshConveyorSortStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mcnvsStyleDiverter, 10},
		{mcnvsStyleIncline, 10},
		{mcnvsStyleCurve, 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mcnvsCommand}, []string{
				"gen", "mesh", "conveyor",
				"-style", tc.name,
				"-length", "3.8",
				"-width", "0.9",
				"-height", "0.85",
				"-crates", "4",
				"-lit=true",
				"-material", "industrial",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcnvsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != mcnvsMatIndustrial || doc.Parcels != 4 || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("unexpected flags in report: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			// Verify mesh buffers directly via mcnvsBuildScene.
			built, _, err := mcnvsBuildScene(mcnvsOptions{
				Style:    tc.name,
				Length:   3.8,
				Width:    0.9,
				Height:   0.85,
				Parcels:  4,
				Lit:      true,
				Material: mcnvsMatIndustrial,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mcnvsBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshConveyorSortMaterialPresets(t *testing.T) {
	presets := []string{
		mcnvsMatIndustrial,
		mcnvsMatGalvanized,
		mcnvsMatSafetyYellow,
		mcnvsMatStainless,
		mcnvsMatWeathered,
	}
	dir := t.TempDir()
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			out := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mcnvsCommand}, []string{
				"gen", "mesh", "conveyor",
				"-style", "diverter",
				"-material", preset,
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed: exit=%d stderr=%s", preset, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "mat="+preset) {
				t.Fatalf("expected human summary with mat=%s, got %q", preset, stdout.String())
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			if _, err := gltf.Load(data, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
		})
	}
}

func TestMeshConveyorSortParcelsAndLitToggle(t *testing.T) {
	_, repUnlitEmpty, err := mcnvsBuildScene(mcnvsOptions{
		Style:    mcnvsStyleDiverter,
		Parcels:  0,
		Lit:      false,
		Material: mcnvsMatIndustrial,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("unlit empty build: %v", err)
	}
	if repUnlitEmpty.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	_, repLitFull, err := mcnvsBuildScene(mcnvsOptions{
		Style:    mcnvsStyleDiverter,
		Parcels:  5,
		Lit:      true,
		Material: mcnvsMatIndustrial,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("lit full build: %v", err)
	}
	if !repLitFull.HasEmissive {
		t.Fatalf("expected HasEmissive=true when lit=true")
	}
	if repLitFull.Triangles <= repUnlitEmpty.Triangles {
		t.Fatalf("expected more triangles with parcels+lit: %d vs %d", repLitFull.Triangles, repUnlitEmpty.Triangles)
	}
	if repLitFull.Submeshes <= repUnlitEmpty.Submeshes {
		t.Fatalf("expected parcel materials to add submeshes: %d vs %d", repLitFull.Submeshes, repUnlitEmpty.Submeshes)
	}
}

func TestMeshConveyorSortDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		code := clikit.Run([]*clikit.Command{mcnvsCommand}, []string{
			"gen", "mesh", "conveyor",
			"-style", "curve",
			"-crates", "3",
			"-seed", pair.seed,
			"-o", pair.out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s failed: %s", pair.seed, stderr.String())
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
		t.Fatalf("same seed produced different GLB bytes (%d vs %d)", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshConveyorSortValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "conveyor"}},
		{"bad style", []string{"gen", "mesh", "conveyor", "-style", "spiral", "-o", out}},
		{"bad material", []string{"gen", "mesh", "conveyor", "-material", "wood", "-o", out}},
		{"length too small", []string{"gen", "mesh", "conveyor", "-length", "0.5", "-o", out}},
		{"width too large", []string{"gen", "mesh", "conveyor", "-width", "5.0", "-o", out}},
		{"height too small", []string{"gen", "mesh", "conveyor", "-height", "0.1", "-o", out}},
		{"parcels negative", []string{"gen", "mesh", "conveyor", "-crates", "-1", "-o", out}},
		{"parcels too many", []string{"gen", "mesh", "conveyor", "-crates", "6", "-o", out}},
		{"extra positional", []string{"gen", "mesh", "conveyor", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mcnvsCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
