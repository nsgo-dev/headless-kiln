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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshDeskOfficeAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantMaterial string
		wantLamp     bool
		minSubmeshes int
		minHeight    float64
	}{
		{name: "executive", wantMaterial: "mahogany", wantLamp: true, minSubmeshes: 7, minHeight: 1.0},
		{name: "standing", wantMaterial: "modern-white", wantLamp: false, minSubmeshes: 7, minHeight: 1.4},
		{name: "detective", wantMaterial: "noir-steel", wantLamp: true, minSubmeshes: 7, minHeight: 1.0},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mdskoCommand}, []string{
				"gen", "mesh", "desk",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh desk %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdskoResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.wantMaterial || doc.Lamp != tc.wantLamp ||
				!doc.Clutter || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %v)", tc.name, doc.BoundsMax, tc.minHeight)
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

			built, _, err := mdskoBuild(mdskoOptions{
				Style:   tc.name,
				Clutter: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdskoBuild %s: %v", tc.name, err)
			}
			mdskoAssertValidMesh(t, tc.name, built)
		})
	}
}

func mdskoAssertValidMesh(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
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
}

func TestMeshDeskOfficeOptionsAndMaterials(t *testing.T) {
	// Toggle lamp & clutter reduces triangle count.
	_, bareRep, err := mdskoBuild(mdskoOptions{
		Style:   "executive",
		Drawers: 2,
		Lamp:    false,
		LampSet: true,
		Clutter: false,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("bare executive: %v", err)
	}
	_, fullRep, err := mdskoBuild(mdskoOptions{
		Style:   "executive",
		Drawers: 4,
		Lamp:    true,
		LampSet: true,
		Clutter: true,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("full executive: %v", err)
	}
	if fullRep.Triangles <= bareRep.Triangles {
		t.Fatalf("expected full executive tris (%d) > bare (%d)", fullRep.Triangles, bareRep.Triangles)
	}

	// Custom dimensions widen and raise standing desk.
	_, defStand, err := mdskoBuild(mdskoOptions{Style: "standing", Clutter: true, Seed: 3})
	if err != nil {
		t.Fatalf("default standing: %v", err)
	}
	_, tallStand, err := mdskoBuild(mdskoOptions{
		Style:   "standing",
		Width:   2.1,
		Depth:   0.95,
		Height:  1.25,
		Lamp:    true,
		LampSet: true,
		Clutter: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("tall standing: %v", err)
	}
	if tallStand.BoundsMax[1] <= defStand.BoundsMax[1]+0.15 {
		t.Fatalf("expected tall standing maxY (%v) > default (%v)", tallStand.BoundsMax[1], defStand.BoundsMax[1])
	}
	if math.Abs(tallStand.BoundsMin[1]) > 1e-4 {
		t.Fatalf("tall standing not grounded: boundsMin=%v", tallStand.BoundsMin)
	}

	// All material presets build cleanly.
	for _, mat := range []string{"mahogany", "walnut", "oak", "modern-white", "noir-steel"} {
		built, rep, err := mdskoBuild(mdskoOptions{
			Style:    "detective",
			Material: mat,
			Drawers:  3,
			Lamp:     true,
			LampSet:  true,
			Clutter:  true,
			Seed:     11,
		})
		if err != nil {
			t.Fatalf("material %s: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("material mismatch: got %q want %q", rep.Material, mat)
		}
		mdskoAssertValidMesh(t, "mat-"+mat, built)
	}
}

func TestMeshDeskOfficeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mdskoOptions{
		Style:   "detective",
		Drawers: 3,
		Lamp:    true,
		LampSet: true,
		Clutter: true,
		Seed:    1337,
	}
	if _, err := mdskoWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdskoWriteGLB(outB, opts); err != nil {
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

func TestMeshDeskOfficeCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing out",
			args: []string{"gen", "mesh", "desk", "-style", "executive"},
			want: "-o",
		},
		{
			name: "bad style",
			args: []string{"gen", "mesh", "desk", "-style", "futuristic", "-o", outPath},
			want: "-style",
		},
		{
			name: "bad material",
			args: []string{"gen", "mesh", "desk", "-material", "marble", "-o", outPath},
			want: "-material",
		},
		{
			name: "bad width",
			args: []string{"gen", "mesh", "desk", "-width", "-1", "-o", outPath},
			want: "-width",
		},
		{
			name: "bad drawers",
			args: []string{"gen", "mesh", "desk", "-drawer-count", "9", "-o", outPath},
			want: "-drawer-count",
		},
		{
			name: "positional arg",
			args: []string{"gen", "mesh", "desk", "-o", outPath, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mdskoCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d; stderr=%s", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to mention %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
