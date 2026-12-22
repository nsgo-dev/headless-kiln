package meshho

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

func TestMeshHockeyAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name      string
		minMats   int
		wantGlass bool
		wantIce   bool
		wantBall  bool
		wantLight bool
	}{
		{name: "goal", minMats: 5, wantLight: true},
		{name: "boards", minMats: 5, wantGlass: true},
		{name: "penaltybox", minMats: 6, wantGlass: true},
		{name: "pond", minMats: 4},
		{name: "street", minMats: 5, wantBall: true},
		{name: "crease", minMats: 6, wantIce: true, wantLight: true},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hockey",
				"-out", outPath,
				"-preset", tc.name,
				"-width", "1.83",
				"-goal-height", "1.22",
				"-depth", "1.12",
				"-net=true",
				"-sticks", "2",
				"-pucks", "4",
				"-glass=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhckResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Sticks != 2 || doc.Pucks != 4 || !doc.Net || !doc.Glass {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Materials < tc.minMats {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d mats=%d (want >=%d)",
					tc.name, doc.Vertices, doc.Triangles, doc.Materials, tc.minMats)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: minY=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s unexpectedly flat: maxY=%v", tc.name, doc.BoundsMax[1])
			}

			// Validate scene mesh integrity directly.
			built, _, err := mhckBuildScene(mhckOptions{
				preset:     tc.name,
				width:      1.83,
				goalHeight: 1.22,
				depth:      1.12,
				net:        true,
				sticks:     2,
				pucks:      4,
				glass:      true,
				seed:       42,
			})
			if err != nil {
				t.Fatalf("mhckBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s has non-finite vertex %+v", p.Material.Name, pos)
						}
					}
					for _, norm := range p.Mesh.Normals {
						l := math.Sqrt(float64(norm.X*norm.X + norm.Y*norm.Y + norm.Z*norm.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal %+v (len=%v)", p.Material.Name, norm, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s out-of-range index %d >= %d", p.Material.Name, idx, nVerts)
						}
					}
				}
			}

			// Verify GLB round-trip via gltf.Load.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("preset %s glb materials=%d, report=%d", tc.name, len(g.Materials), doc.Materials)
			}

			matNames := make(map[string]bool, len(g.Materials))
			for _, m := range g.Materials {
				matNames[m.Name] = true
			}
			if tc.wantGlass && !matNames["hockey_glass_clear"] {
				t.Fatalf("preset %s missing hockey_glass_clear material", tc.name)
			}
			if tc.wantIce && !matNames["hockey_ice_blue"] {
				t.Fatalf("preset %s missing hockey_ice_blue material", tc.name)
			}
			if tc.wantBall && !matNames["hockey_street_orange"] {
				t.Fatalf("preset %s missing hockey_street_orange material", tc.name)
			}
			if tc.wantLight && !matNames["hockey_light_red"] {
				t.Fatalf("preset %s missing hockey_light_red material", tc.name)
			}
		})
	}
}

func TestMeshHockeyFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLB files.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hockey", "-out", out, "-preset", "crease", "-sticks", "3", "-pucks", "6", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("meshhockey output is not byte-deterministic")
	}

	// -net=false omits net material and reduces triangle count.
	outNetOn := filepath.Join(dir, "net_on.glb")
	outNetOff := filepath.Join(dir, "net_off.glb")
	var out1, out2, errBuf bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hockey", "-out", outNetOn, "-preset", "goal", "-net=true", "-sticks", "0", "-pucks", "0", "-json"}, nil, &out1, &errBuf); code != ExitOK {
		t.Fatalf("net=true failed: %s", errBuf.String())
	}
	if code := Run([]string{"gen", "mesh", "hockey", "-out", outNetOff, "-preset", "goal", "-net=false", "-sticks", "0", "-pucks", "0", "-json"}, nil, &out2, &errBuf); code != ExitOK {
		t.Fatalf("net=false failed: %s", errBuf.String())
	}
	var rOn, rOff mhckResult
	if err := json.Unmarshal(out1.Bytes(), &rOn); err != nil {
		t.Fatalf("unmarshal rOn: %v", err)
	}
	if err := json.Unmarshal(out2.Bytes(), &rOff); err != nil {
		t.Fatalf("unmarshal rOff: %v", err)
	}
	if rOff.Triangles >= rOn.Triangles || rOff.Materials >= rOn.Materials {
		t.Fatalf("expected -net=false to reduce tris/mats: on=(%d,%d) off=(%d,%d)",
			rOn.Triangles, rOn.Materials, rOff.Triangles, rOff.Materials)
	}

	// -glass=false on boards omits plexiglass material.
	outGlassOff := filepath.Join(dir, "boards_noglass.glb")
	out1.Reset()
	errBuf.Reset()
	if code := Run([]string{"gen", "mesh", "hockey", "-out", outGlassOff, "-preset", "boards", "-glass=false", "-sticks", "0", "-pucks", "0"}, nil, &out1, &errBuf); code != ExitOK {
		t.Fatalf("boards glass=false failed: %s", errBuf.String())
	}
	if !strings.Contains(out1.String(), "preset=boards") || !strings.Contains(out1.String(), "glass=false") {
		t.Fatalf("unexpected plain output: %q", out1.String())
	}
	raw, err := os.ReadFile(outGlassOff)
	if err != nil {
		t.Fatalf("read boards_noglass: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load boards_noglass: %v", err)
	}
	for _, m := range g.Materials {
		if m.Name == "hockey_glass_clear" {
			t.Fatalf("expected no hockey_glass_clear material when -glass=false")
		}
	}
}

func TestMeshHockeyUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hockey"},
		{"gen", "mesh", "hockey", "extra.glb", "-out", outPath},
		{"gen", "mesh", "hockey", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "hockey", "-width", "0", "-out", outPath},
		{"gen", "mesh", "hockey", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "hockey", "-goal-height", "0", "-out", outPath},
		{"gen", "mesh", "hockey", "-depth", "0", "-out", outPath},
		{"gen", "mesh", "hockey", "-sticks", "-1", "-out", outPath},
		{"gen", "mesh", "hockey", "-sticks", "13", "-out", outPath},
		{"gen", "mesh", "hockey", "-pucks", "-1", "-out", outPath},
		{"gen", "mesh", "hockey", "-pucks", "25", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
