package meshfo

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

// mflkpTestPresets are the forklift presets that build each forklift prop style.
var mflkpTestPresets = map[string]string{"warehouse": "electric", "yard": "yard", "scifi": "scifi"}

func TestMeshForkliftPropStylesAndValidity(t *testing.T) {
	cases := []struct {
		name     string
		style    string
		material string
		lift     float64
		lit      bool
	}{
		{"warehouse_default_lit", "warehouse", "", 0.15, true},
		{"warehouse_raised_unlit", "warehouse", "steel-grey", 0.90, false},
		{"yard_default_lit", "yard", "", 0.25, true},
		{"yard_olive_unlit", "yard", "military-olive", 0.80, false},
		{"scifi_default_lit", "scifi", "", 0.20, true},
		{"scifi_orange_unlit", "scifi", "industrial-orange", 0.95, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mflkpOptions{
				Style:    tc.style,
				Lift:     tc.lift,
				Material: tc.material,
				Lit:      tc.lit,
				Seed:     42,
			}
			built, rep, err := mflkpBuild(opts)
			if err != nil {
				t.Fatalf("mflkpBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style || rep.Lit != tc.lit || math.Abs(rep.Lift-tc.lift) > 1e-9 {
				t.Fatalf("unexpected report fields: %+v", rep)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("submeshes = %d, want 7 (body, steel, chrome, rubber, cabin, beacon, headlight)", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.8 {
				t.Fatalf("asset height too small: BoundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mflkpIsFinite(float64(p.X)) || !mflkpIsFinite(float64(p.Y)) || !mflkpIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mflkpIsFinite(float64(n.X)) || !mflkpIsFinite(float64(n.Y)) || !mflkpIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mflkpIsFinite(float64(uv.X)) || !mflkpIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshForkliftPropLiftAndLitVariations(t *testing.T) {
	for _, style := range []string{"warehouse", "yard", "scifi"} {
		t.Run(style, func(t *testing.T) {
			lowBuilt, lowRep, err := mflkpBuild(mflkpOptions{
				Style: style, Lift: 0.0, Lit: true, Seed: 7,
			})
			if err != nil {
				t.Fatalf("low lift build failed: %v", err)
			}
			highBuilt, highRep, err := mflkpBuild(mflkpOptions{
				Style: style, Lift: 1.0, Lit: false, Seed: 7,
			})
			if err != nil {
				t.Fatalf("high lift build failed: %v", err)
			}
			if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+0.5 {
				t.Fatalf("expected -lift=1.0 to raise telescopic mast and forks significantly (low=%.3f, high=%.3f)",
					lowRep.BoundsMax[1], highRep.BoundsMax[1])
			}

			var litBeacon, unlitBeacon, litHead, unlitHead float32
			for _, p := range lowBuilt.Drawables[0].Parts {
				switch p.Material.Name {
				case "forklift_beacon":
					litBeacon = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				case "forklift_headlight":
					litHead = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			for _, p := range highBuilt.Drawables[0].Parts {
				switch p.Material.Name {
				case "forklift_beacon":
					unlitBeacon = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				case "forklift_headlight":
					unlitHead = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
			if litBeacon <= 0 || unlitBeacon != 0 || litHead <= 0 || unlitHead != 0 {
				t.Fatalf("expected lit emissive > 0 and unlit == 0, got beacon=(%v,%v) head=(%v,%v)",
					litBeacon, unlitBeacon, litHead, unlitHead)
			}
		})
	}
}

func TestMeshForkliftPropDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "forklift", "-preset", "yard",
			"-material", "safety-yellow",
			"-width", "1.9",
			"-length", "3.9",
			"-height", "2.6",
			"-lift", "0.55",
			"-lit=true",
			"-seed", "1337",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshForkliftPropCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWarehouse := filepath.Join(dir, "warehouse.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "forklift", "-preset", "electric",
		"-width", "1.3",
		"-length", "3.2",
		"-height", "2.25",
		"-lift", "0.40",
		"-material", "safety-yellow",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outWarehouse,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh forklift warehouse exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflkpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWarehouse ||
		doc.Style != "electric" || doc.Material != "safety-yellow" || !doc.Lit ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWarehouse)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for yard and scifi styles.
	for _, style := range []string{"yard", "scifi"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "forklift",
			"-preset", mflkpTestPresets[style],
			"-lift", "0.75",
			"-lit=false",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh forklift %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) ||
			!strings.Contains(stdout.String(), "preset="+mflkpTestPresets[style]) ||
			!strings.Contains(stdout.String(), "lit=false") {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
		b, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s glb: %v", style, err)
		}
		if _, err := gltf.Load(b, nil); err != nil {
			t.Fatalf("gltf.Load(%s) failed: %v", style, err)
		}
	}

	// Validation error cases.
	badCases := [][]string{
		{"gen", "mesh", "forklift", "-preset", "electric"},
		{"gen", "mesh", "forklift", "-preset", "electric", "-o", filepath.Join(dir, "bad.glb"), "extra"},
		{"gen", "mesh", "forklift", "-preset", "unknown", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "electric", "-material", "neon-pink", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "electric", "-lift", "1.5", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "electric", "-width", "0.2", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "electric", "-length", "99", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "electric", "-height", "0.5", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "yard", "-pallet=false", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "scifi", "-fork-height", "1", "-o", filepath.Join(dir, "bad.glb")},
		{"gen", "mesh", "forklift", "-preset", "terrain", "-material", "steel-grey", "-o", filepath.Join(dir, "bad.glb")},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, code, stderr.String())
		}
	}
}
