package meshsi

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

func TestMeshSiegeTowerAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"belfry", 6},
		{"ironclad", 5},
		{"helepolis", 6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "siegetower",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh siegetower %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msgtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style mismatch: got %q want %q", doc.Style, tc.name)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < msgtDefaultHeight {
				t.Fatalf("style %s too short: BoundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSiegeTowerGeometryValidityAndFlags(t *testing.T) {
	for _, style := range []string{"belfry", "ironclad", "helepolis"} {
		built, _, err := msgtBuild(msgtOptions{
			Style:      style,
			Width:      msgtDefaultWidth,
			Depth:      msgtDefaultDepth,
			Height:     msgtDefaultHeight,
			Floors:     msgtDefaultFloors,
			Drawbridge: msgtDefaultDrawbridge,
			Wheels:     msgtDefaultWheels,
			Rawhide:    true,
			Banners:    true,
			Seed:       42,
		})
		if err != nil {
			t.Fatalf("msgtBuild(%s): %v", style, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nVerts := uint32(len(p.Mesh.Positions))
				if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
					t.Fatalf("%s/%s: attribute length mismatch", style, p.Material.Name)
				}
				if len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s/%s: indices not multiple of 3", style, p.Material.Name)
				}
				for _, idx := range p.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("%s/%s: index %d out of range [0,%d)", style, p.Material.Name, idx, nVerts)
					}
				}
				for i, pos := range p.Mesh.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
						math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
						math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %v", style, p.Material.Name, i, pos)
					}
					n := p.Mesh.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v", style, p.Material.Name, i, nl)
					}
					uv := p.Mesh.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite uv at %d: %v", style, p.Material.Name, i, uv)
					}
				}
			}
		}
	}

	baseOpts := msgtOptions{
		Style:      "belfry",
		Width:      msgtDefaultWidth,
		Depth:      msgtDefaultDepth,
		Height:     msgtDefaultHeight,
		Floors:     3,
		Drawbridge: 0,
		Wheels:     2,
		Rawhide:    true,
		Banners:    true,
		Seed:       7,
	}
	_, baseRep, err := msgtBuild(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// More floors should produce more triangles.
	moreFloors := baseOpts
	moreFloors.Floors = 5
	_, floorsRep, err := msgtBuild(moreFloors)
	if err != nil {
		t.Fatalf("moreFloors build: %v", err)
	}
	if floorsRep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected floors=5 (%d tris) > floors=3 (%d tris)", floorsRep.Triangles, baseRep.Triangles)
	}

	// 3 wheels per side should produce more triangles than 2 wheels per side.
	moreWheels := baseOpts
	moreWheels.Wheels = 3
	_, wheelsRep, err := msgtBuild(moreWheels)
	if err != nil {
		t.Fatalf("moreWheels build: %v", err)
	}
	if wheelsRep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected wheels=3 (%d tris) > wheels=2 (%d tris)", wheelsRep.Triangles, baseRep.Triangles)
	}

	// Lowered drawbridge (90 deg) should extend further along +Z than raised (0 deg).
	lowered := baseOpts
	lowered.Drawbridge = 90
	_, loweredRep, err := msgtBuild(lowered)
	if err != nil {
		t.Fatalf("lowered build: %v", err)
	}
	if loweredRep.BoundsMax[2] <= baseRep.BoundsMax[2]+1.0 {
		t.Fatalf("expected lowered drawbridge maxZ (%v) > raised maxZ (%v)+1.0", loweredRep.BoundsMax[2], baseRep.BoundsMax[2])
	}

	// Disabling rawhide and banners should reduce submesh count.
	stripped := baseOpts
	stripped.Rawhide = false
	stripped.Banners = false
	_, strippedRep, err := msgtBuild(stripped)
	if err != nil {
		t.Fatalf("stripped build: %v", err)
	}
	if strippedRep.Submeshes >= baseRep.Submeshes {
		t.Fatalf("expected stripped submeshes (%d) < base (%d)", strippedRep.Submeshes, baseRep.Submeshes)
	}
}

func TestMeshSiegeTowerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "siegetower",
			"-style", "ironclad",
			"-floors", "4",
			"-wheels", "3",
			"-drawbridge", "45",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: %d stderr=%s", code, stderr.String())
		}
	}

	a, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("expected byte-identical GLBs for same seed (len %d vs %d)", len(a), len(b))
	}
}

func TestMeshSiegeTowerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "siegetower"}, "-o"},
		{"bad_style", []string{"gen", "mesh", "siegetower", "-o", outPath, "-style", "catapult"}, "-style"},
		{"bad_width", []string{"gen", "mesh", "siegetower", "-o", outPath, "-width", "1.0"}, "-width"},
		{"bad_depth", []string{"gen", "mesh", "siegetower", "-o", outPath, "-depth", "99.0"}, "-depth"},
		{"bad_height", []string{"gen", "mesh", "siegetower", "-o", outPath, "-height", "2.0"}, "-height"},
		{"bad_floors", []string{"gen", "mesh", "siegetower", "-o", outPath, "-floors", "1"}, "-floors"},
		{"bad_drawbridge", []string{"gen", "mesh", "siegetower", "-o", outPath, "-drawbridge", "120"}, "-drawbridge"},
		{"bad_wheels", []string{"gen", "mesh", "siegetower", "-o", outPath, "-wheels", "4"}, "-wheels"},
		{"positional", []string{"gen", "mesh", "siegetower", "-o", outPath, "extra"}, "positional"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
