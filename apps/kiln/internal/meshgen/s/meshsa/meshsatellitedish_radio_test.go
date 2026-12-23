package meshsa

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

func TestMeshRadioDishAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name      string
		wantMat   string
		minHeight float64
		minSpan   float64
	}{
		{name: "observatory", wantMat: "white", minHeight: 10.0, minSpan: 10.0},
		{name: "tactical", wantMat: "olive", minHeight: 4.0, minSpan: 3.0},
		{name: "rooftop", wantMat: "industrial", minHeight: 3.0, minSpan: 1.5},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "satellitedish",
				"-preset", mrddsTestPresets[tc.name],
				"-yaw", "25",
				"-elev", "40",
				"-ribs", "12",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("style %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrddsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Material != tc.wantMat || doc.Ribs != 12 || !doc.Lit {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Submeshes != 10 || len(doc.Materials) != 10 {
				t.Fatalf("style=%s submeshes=%d mats=%v, want 10", doc.Style, doc.Submeshes, doc.Materials)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s base not grounded on y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}
			spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
			spanZ := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Max(spanX, spanZ) < tc.minSpan {
				t.Fatalf("style %s unexpectedly narrow: spanX=%.2f spanZ=%.2f", tc.name, spanX, spanZ)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("gltf materials = %d, want %d", len(g.Materials), doc.Submeshes)
			}

			// Verify mesh attribute integrity via mrddsBuildScene.
			defD, defH, defM := mrddsStyleDefaults(tc.name)
			built, _, err := mrddsBuildScene(mrddsOptions{
				Style:    tc.name,
				Diameter: defD,
				Height:   defH,
				Yaw:      25,
				Elev:     40,
				Ribs:     12,
				Material: defM,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mrddsBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshRadioDishOrientationRibsLitAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical CLI invocations produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "satellitedish",
			"-preset", "observatory",
			"-diameter", "10",
			"-height", "7.5",
			"-yaw", "30",
			"-elev", "45",
			"-ribs", "16",
			"-finish", "arctic",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) ||
			!strings.Contains(stdout.String(), "style=observatory") ||
			!strings.Contains(stdout.String(), "mat=arctic") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("identical runs produced different GLB bytes (%d vs %d)", len(bytesA), len(bytesB))
	}

	// Verify -elev changes dish height and forward extent.
	_, repHorizon, err := mrddsBuildScene(mrddsOptions{
		Style: "observatory", Diameter: 12, Height: 8.5, Yaw: 0, Elev: 0, Ribs: 12, Material: "white", Seed: 1,
	})
	if err != nil {
		t.Fatalf("horizon build: %v", err)
	}
	_, repZenith, err := mrddsBuildScene(mrddsOptions{
		Style: "observatory", Diameter: 12, Height: 8.5, Yaw: 0, Elev: 90, Ribs: 12, Material: "white", Seed: 1,
	})
	if err != nil {
		t.Fatalf("zenith build: %v", err)
	}
	if repHorizon.BoundsMax[2] <= repZenith.BoundsMax[2]+0.5 {
		t.Fatalf("elev=0 should extend farther in +Z than elev=90: horizon=%.2f zenith=%.2f",
			repHorizon.BoundsMax[2], repZenith.BoundsMax[2])
	}
	if repZenith.BoundsMax[1] <= repHorizon.BoundsMax[1]+0.5 {
		t.Fatalf("elev=90 should reach higher +Y than elev=0: zenith=%.2f horizon=%.2f",
			repZenith.BoundsMax[1], repHorizon.BoundsMax[1])
	}

	// Verify -yaw rotates dish forward extent from +Z to +X.
	_, repYaw90, err := mrddsBuildScene(mrddsOptions{
		Style: "observatory", Diameter: 12, Height: 8.5, Yaw: 90, Elev: 0, Ribs: 12, Material: "white", Seed: 1,
	})
	if err != nil {
		t.Fatalf("yaw90 build: %v", err)
	}
	if repYaw90.BoundsMax[0] <= repHorizon.BoundsMax[0]+0.5 {
		t.Fatalf("yaw=90 should extend farther in +X than yaw=0: yaw90=%.2f yaw0=%.2f",
			repYaw90.BoundsMax[0], repHorizon.BoundsMax[0])
	}

	// Verify -ribs increases triangle count.
	_, repRibs6, err := mrddsBuildScene(mrddsOptions{
		Style: "tactical", Diameter: 3.6, Height: 3.2, Yaw: 0, Elev: 35, Ribs: 6, Material: "olive", Seed: 1,
	})
	if err != nil {
		t.Fatalf("ribs=6 build: %v", err)
	}
	_, repRibs20, err := mrddsBuildScene(mrddsOptions{
		Style: "tactical", Diameter: 3.6, Height: 3.2, Yaw: 0, Elev: 35, Ribs: 20, Material: "olive", Seed: 1,
	})
	if err != nil {
		t.Fatalf("ribs=20 build: %v", err)
	}
	if repRibs20.Triangles <= repRibs6.Triangles {
		t.Fatalf("ribs=20 tris (%d) should exceed ribs=6 tris (%d)", repRibs20.Triangles, repRibs6.Triangles)
	}

	// Verify all material presets build cleanly and vary surface base color.
	seenR := map[float32]bool{}
	for _, preset := range []string{"white", "olive", "arctic", "weathered", "industrial"} {
		built, _, err := mrddsBuildScene(mrddsOptions{
			Style: "rooftop", Diameter: 1.8, Height: 2.6, Yaw: 0, Elev: 25, Ribs: 8, Material: preset, Seed: 1,
		})
		if err != nil {
			t.Fatalf("material preset %s failed: %v", preset, err)
		}
		seenR[built.Drawables[0].Parts[0].Material.BaseColor.X] = true
	}
	if len(seenR) < 4 {
		t.Fatalf("expected distinct material preset surface colors, got %d unique R values", len(seenR))
	}

	// Verify -lit toggles emissive channels on strobe and transceiver LEDs.
	builtUnlit, _, err := mrddsBuildScene(mrddsOptions{
		Style: "observatory", Diameter: 12, Height: 8.5, Yaw: 0, Elev: 35, Ribs: 12, Material: "white", Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	builtLit, _, err := mrddsBuildScene(mrddsOptions{
		Style: "observatory", Diameter: 12, Height: 8.5, Yaw: 0, Elev: 35, Ribs: 12, Material: "white", Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}

	mrddsCountLit := func(partsLen int, getSum func(i int) float32) int {
		n := 0
		for i := 0; i < partsLen; i++ {
			if getSum(i) > 0.1 {
				n++
			}
		}
		return n
	}
	unlitParts := builtUnlit.Drawables[0].Parts
	litParts := builtLit.Drawables[0].Parts
	nUnlit := mrddsCountLit(len(unlitParts), func(i int) float32 {
		e := unlitParts[i].Material.Emissive
		return e.X + e.Y + e.Z
	})
	nLit := mrddsCountLit(len(litParts), func(i int) float32 {
		e := litParts[i].Material.Emissive
		return e.X + e.Y + e.Z
	})
	if nUnlit != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d", nUnlit)
	}
	if nLit != 3 {
		t.Fatalf("expected 3 emissive materials when -lit=true, got %d", nLit)
	}
}

func TestMeshRadioDishUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "satellitedish"}},
		{"positional_arg", []string{"gen", "mesh", "satellitedish", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "satellitedish", "-o", out, "-preset", "orbital"}},
		{"bad_material", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-finish", "neon"}},
		{"neg_diameter", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-diameter", "-1"}},
		{"neg_height", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-height", "-2"}},
		{"elev_too_low", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-elev", "-5"}},
		{"elev_too_high", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-elev", "95"}},
		{"ribs_too_low", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-ribs", "3"}},
		{"ribs_too_high", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-o", out, "-ribs", "40"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}

// mrddsTestPresets are the satellite dish presets that build each radio dish style.
var mrddsTestPresets = map[string]string{"observatory": "observatory", "tactical": "tactical", "rooftop": "rooftop-sled"}
