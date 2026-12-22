package meshbl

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

func TestMeshBleachersAllPresetsAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name         string
		wantMats     []string
		minSubmeshes int
	}{
		{name: "aluminum", wantMats: []string{"bleacher_planks", "bleacher_frame", "bleacher_treads", "bleacher_nosing"}, minSubmeshes: 4},
		{name: "grandstand", wantMats: []string{"bleacher_planks", "bleacher_frame", "bleacher_treads", "bleacher_seats", "bleacher_nosing", "bleacher_canopy", "bleacher_glass"}, minSubmeshes: 7},
		{name: "gym", wantMats: []string{"bleacher_planks", "bleacher_frame", "bleacher_treads", "bleacher_nosing"}, minSubmeshes: 4},
		{name: "bucket", wantMats: []string{"bleacher_planks", "bleacher_frame", "bleacher_treads", "bleacher_seats", "bleacher_nosing"}, minSubmeshes: 5},
		{name: "wood", wantMats: []string{"bleacher_planks", "bleacher_frame", "bleacher_treads", "bleacher_nosing"}, minSubmeshes: 4},
		{name: "pressbox", wantMats: []string{"bleacher_planks", "bleacher_frame", "bleacher_treads", "bleacher_seats", "bleacher_nosing", "bleacher_canopy", "bleacher_glass"}, minSubmeshes: 7},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mblcBuild(mblcOptions{
				Preset: tc.name,
				Rows:   6,
				Length: 9.0,
				Aisle:  true,
				Roof:   false,
				Rails:  true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mblcBuild(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", tc.name, rep)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("preset %s: got %d submeshes, want >= %d (mats=%v)", tc.name, rep.Submeshes, tc.minSubmeshes, rep.Materials)
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("preset %s: missing material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("preset %s not grounded on y=0: BoundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.2 {
				t.Fatalf("preset %s unexpectedly flat: BoundsMax=%v", tc.name, rep.BoundsMax)
			}

			// Validate every vertex, normal, UV, and triangle index.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s: attribute count mismatch pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %d: %v", tc.name, p.Material.Name, i, v)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s: non-unit normal %d: len=%v", tc.name, p.Material.Name, i, nl)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}

			// Verify GLB export and gltf.Load round-trip.
			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := mblcWriteGLB(outPath, mblcOptions{
				Preset: tc.name,
				Rows:   6,
				Length: 9.0,
				Aisle:  true,
				Roof:   false,
				Rails:  true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mblcWriteGLB(%s): %v", tc.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != wrep.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d, report submeshes=%d", tc.name, len(g.Materials), wrep.Submeshes)
			}
		})
	}
}

func TestMeshBleachersFlagsAndColors(t *testing.T) {
	// Toggle aisle, roof, rails, rows, and length on aluminum preset.
	_, baseRep, err := mblcBuild(mblcOptions{
		Preset: "aluminum",
		Rows:   3,
		Length: 6.0,
		Aisle:  false,
		Roof:   false,
		Rails:  false,
		Color:  "aluminum",
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	if slices.Contains(baseRep.Materials, "bleacher_nosing") || slices.Contains(baseRep.Materials, "bleacher_canopy") {
		t.Fatalf("unexpected aisle/canopy materials when disabled: %v", baseRep.Materials)
	}

	_, fullRep, err := mblcBuild(mblcOptions{
		Preset: "aluminum",
		Rows:   12,
		Length: 14.0,
		Aisle:  true,
		Roof:   true,
		Rails:  true,
		Color:  "red",
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	if !slices.Contains(fullRep.Materials, "bleacher_nosing") || !slices.Contains(fullRep.Materials, "bleacher_canopy") {
		t.Fatalf("expected aisle nosing and roof canopy materials: %v", fullRep.Materials)
	}
	if fullRep.Triangles <= baseRep.Triangles || fullRep.BoundsMax[1] <= baseRep.BoundsMax[1] {
		t.Fatalf("expected larger/taller mesh with 12 rows + roof + rails: full=%+v base=%+v", fullRep, baseRep)
	}
	if fullRep.Color != "red" {
		t.Fatalf("expected resolved color red, got %q", fullRep.Color)
	}

	// Verify all named color options build cleanly.
	for _, col := range []string{"aluminum", "wood", "blue", "red", "green"} {
		_, rep, err := mblcBuild(mblcOptions{
			Preset: "bucket",
			Rows:   5,
			Length: 8.0,
			Aisle:  true,
			Rails:  true,
			Color:  col,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("color %s: report got %q", col, rep.Color)
		}
	}
}

func TestMeshBleachersDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mblcOptions{
		Preset: "bucket",
		Rows:   7,
		Length: 10.5,
		Aisle:  true,
		Roof:   true,
		Rails:  true,
		Color:  "green",
		Seed:   12345,
	}
	if _, err := mblcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mblcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshBleachersCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "grandstand.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bleachers",
		"-out", outJSON,
		"-preset", "grandstand",
		"-rows", "8",
		"-length", "12.0",
		"-aisle=true",
		"-roof=true",
		"-rails=true",
		"-color", "blue",
		"-seed", "9",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbleachers json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblcBleachersResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "grandstand" || doc.Rows != 8 || doc.Color != "blue" ||
		!doc.Aisle || !doc.Roof || !doc.Rails || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded bounds, got min=%v", doc.BoundsMin)
	}

	// Plain text run for gym preset.
	outPlain := filepath.Join(dir, "gym.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bleachers",
		"-out", outPlain,
		"-preset", "gym",
		"-rows", "5",
		"-length", "7.5",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbleachers gym exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=gym") || !strings.Contains(stdout.String(), "rows=5") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBleachersCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bleachers"},
		{"gen", "mesh", "bleachers", "extra.glb", "-out", outPath},
		{"gen", "mesh", "bleachers", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "bleachers", "-rows", "2", "-out", outPath},
		{"gen", "mesh", "bleachers", "-rows", "13", "-out", outPath},
		{"gen", "mesh", "bleachers", "-length", "0", "-out", outPath},
		{"gen", "mesh", "bleachers", "-length", "1.5", "-out", outPath},
		{"gen", "mesh", "bleachers", "-length", "65", "-out", outPath},
		{"gen", "mesh", "bleachers", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
