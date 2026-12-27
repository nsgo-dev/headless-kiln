package meshsm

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

func TestMeshSmokehouseAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		command      *clikit.Command
		kind         string
	}{
		{"timber", 6, MeshsmokehouseCommand, "smokehouse"},
		{"stone", 6, MeshsmokehouseCommand, "smokehouse"},
		{"barrel", 4, BarrelSmokerCommand, "grill"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{tc.command}, []string{
				"gen", "mesh", tc.kind,
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh smokehouse %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msmkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := msmkBuild(msmkOptions{
				Style: tc.name,
				Open:  msmkDefaultOpen,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("msmkBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !msmkIsFinite(float64(v.X)) || !msmkIsFinite(float64(v.Y)) || !msmkIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if !msmkIsFinite(float64(uv.X)) || !msmkIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s has non-finite uv %v", tc.name, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshSmokehouseLitToggleAndEmbers(t *testing.T) {
	hasEmber := func(mats []string) bool {
		for _, m := range mats {
			if m == "smokehouse_ember" {
				return true
			}
		}
		return false
	}

	for _, style := range []string{"timber", "stone", "barrel"} {
		_, litRep, err := msmkBuild(msmkOptions{Style: style, Open: 0.25, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("msmkBuild lit %s: %v", style, err)
		}
		if !hasEmber(litRep.Materials) {
			t.Fatalf("%s lit=true missing smokehouse_ember material: %v", style, litRep.Materials)
		}

		_, unlitRep, err := msmkBuild(msmkOptions{Style: style, Open: 0.25, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("msmkBuild unlit %s: %v", style, err)
		}
		if hasEmber(unlitRep.Materials) {
			t.Fatalf("%s lit=false unexpectedly contains smokehouse_ember material: %v", style, unlitRep.Materials)
		}
	}
}

func TestMeshSmokehouseOpenArticulationAndDimensions(t *testing.T) {
	_, closedRep, err := msmkBuild(msmkOptions{Style: "timber", Width: 2.6, Depth: 2.2, Height: 3.1, Open: 0.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	_, openRep, err := msmkBuild(msmkOptions{Style: "timber", Width: 2.6, Depth: 2.2, Height: 3.1, Open: 1.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2] {
		t.Fatalf("expected ajar/open timber door to extend +Z bounds: closed=%v open=%v", closedRep.BoundsMax, openRep.BoundsMax)
	}

	barrelClosedBuilt, _, err := msmkBuild(msmkOptions{Style: "barrel", Open: 0.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("barrel closed build: %v", err)
	}
	barrelOpenBuilt, _, err := msmkBuild(msmkOptions{Style: "barrel", Open: 1.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("barrel open build: %v", err)
	}
	maxWoodY := func(b *scenemodel.Built) float32 {
		best := float32(-1e9)
		for _, d := range b.Drawables {
			for _, p := range d.Parts {
				if p.Material.Name == "smokehouse_firewood" {
					for _, v := range p.Mesh.Positions {
						if v.Y > best {
							best = v.Y
						}
					}
				}
			}
		}
		return best
	}
	if maxWoodY(barrelOpenBuilt) <= maxWoodY(barrelClosedBuilt)+0.15 {
		t.Fatalf("expected open barrel lid handle to lift upward: closed=%.4f open=%.4f",
			maxWoodY(barrelClosedBuilt), maxWoodY(barrelOpenBuilt))
	}
}

func TestMeshSmokehouseDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "smokehouse", "-style", "timber", "-seed", "99", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=timber") {
			t.Fatalf("expected human summary, got %q", stdout.String())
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
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB output for identical seed")
	}
}

func TestMeshSmokehouseValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "smokehouse"},
		{"gen", "mesh", "smokehouse", "-o", out, "extra"},
		{"gen", "mesh", "smokehouse", "-o", out, "-style", "invalid"},
		{"gen", "mesh", "smokehouse", "-o", out, "-style", "barrel"}, // now a style of grill
		{"gen", "mesh", "smokehouse", "-o", out, "-open", "1.5"},
		{"gen", "mesh", "smokehouse", "-o", out, "-open", "-0.1"},
		{"gen", "mesh", "smokehouse", "-o", out, "-width", "-1"},
		{"gen", "mesh", "smokehouse", "-o", out, "-height", "20"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
