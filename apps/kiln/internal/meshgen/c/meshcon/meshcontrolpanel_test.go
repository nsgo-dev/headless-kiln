package meshcon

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

func TestMeshControlPanelAllStyles(t *testing.T) {
	reqMats := []string{
		"controlpanel_enclosure",
		"controlpanel_trim",
		"controlpanel_chrome",
		"controlpanel_rubber",
		"controlpanel_hazard",
		"controlpanel_estop_red",
		"controlpanel_dial_face",
		"controlpanel_glass",
		"controlpanel_screen_emit",
		"controlpanel_led_green",
		"controlpanel_led_amber",
		"controlpanel_led_red",
		"controlpanel_copper_wire",
	}

	styles := []string{"industrial", "scifi", "nuclear"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mctpnDefaultOptions()
			opts.Style = style
			built, rep, err := mctpnBuild(opts)
			if err != nil {
				t.Fatalf("mctpnBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < len(reqMats) {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", style, rep.BoundsMin)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s expected emissive materials when lit=true", style)
			}
			for _, reqMat := range reqMats {
				if !slices.Contains(rep.Materials, reqMat) {
					t.Fatalf("%s missing expected material %s (got %v)", style, reqMat, rep.Materials)
				}
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", style, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.IsInf(l, 0) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", style, i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s non-finite UV at %d in %s", style, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", style, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshControlPanelOptionsOpenLitAndMaterials(t *testing.T) {
	// Target width, depth, height scaling while staying grounded on y=0.
	opts := mctpnDefaultOptions()
	opts.Style = "industrial"
	opts.Width = 0.90
	opts.Depth = 0.35
	opts.Height = 1.20
	_, rep, err := mctpnBuild(opts)
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled control panel not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-0.90) > 1e-3 || math.Abs(rep.Depth-0.35) > 1e-3 || math.Abs(rep.Height-1.20) > 1e-3 {
		t.Fatalf("expected 0.90x0.35x1.20m, got %.4fx%.4fx%.4fm", rep.Width, rep.Depth, rep.Height)
	}

	// Opening the hinged service door increases overall depth cleanly across all styles.
	for _, style := range []string{"industrial", "scifi", "nuclear"} {
		closedOpts := mctpnDefaultOptions()
		closedOpts.Style = style
		closedOpts.Open = 0
		_, closedRep, err := mctpnBuild(closedOpts)
		if err != nil {
			t.Fatalf("%s closed build failed: %v", style, err)
		}

		openOpts := mctpnDefaultOptions()
		openOpts.Style = style
		openOpts.Open = 95
		_, openRep, err := mctpnBuild(openOpts)
		if err != nil {
			t.Fatalf("%s open build failed: %v", style, err)
		}
		if openRep.Depth <= closedRep.Depth+0.20 {
			t.Fatalf("%s expected open depth (%.3f) > closed depth (%.3f) + 0.20", style, openRep.Depth, closedRep.Depth)
		}
		if math.Abs(openRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s open panel not grounded: %v", style, openRep.BoundsMin)
		}
	}

	// -lit=false removes all emissive radiance; -lit=true enables it.
	litOpts := mctpnDefaultOptions()
	litOpts.Style = "scifi"
	litOpts.Lit = true
	litBuilt, litRep, err := mctpnBuild(litOpts)
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}
	if !litRep.HasEmissive {
		t.Fatalf("expected HasEmissive=true when lit=true")
	}
	litFound := false
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litFound = true
		}
	}
	if !litFound {
		t.Fatalf("expected at least one emissive material when lit=true")
	}

	darkOpts := mctpnDefaultOptions()
	darkOpts.Style = "scifi"
	darkOpts.Lit = false
	darkBuilt, darkRep, err := mctpnBuild(darkOpts)
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	if darkRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}
	for _, p := range darkBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive on %s when lit=false, got %+v", p.Material.Name, p.Material.Emissive)
		}
	}

	// All material presets build cleanly and produce distinct enclosure colors.
	seen := make(map[[3]float32]string)
	for _, mat := range []string{"steel", "enamel", "titanium", "weathered", "hazard"} {
		mOpts := mctpnDefaultOptions()
		mOpts.Material = mat
		built, mRep, err := mctpnBuild(mOpts)
		if err != nil {
			t.Fatalf("material preset %s failed: %v", mat, err)
		}
		if mRep.Material != mat {
			t.Fatalf("expected material %s, got %s", mat, mRep.Material)
		}
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "controlpanel_enclosure" {
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seen[key]; dup {
					t.Fatalf("material presets %s and %s share identical enclosure color %v", prev, mat, key)
				}
				seen[key] = mat
			}
		}
	}
}

func TestMeshControlPanelDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mctpnDefaultOptions()
	opts.Style = "nuclear"
	opts.Material = "enamel"
	opts.Open = 75
	opts.Seed = 42

	if _, err := mctpnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mctpnWriteGLB(outB, opts); err != nil {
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

func TestMeshControlPanelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNuclear := filepath.Join(dir, "nuclear.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "controlpanel",
		"-style", "nuclear",
		"-material", "enamel",
		"-open-angle", "85",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outNuclear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh controlpanel nuclear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mctpnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outNuclear ||
		doc.Style != "nuclear" || doc.Material != "enamel" || doc.Open != 85 ||
		!doc.Lit || !doc.HasEmissive || doc.Seed != 7 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 10 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outNuclear)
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

	// Plain text run for scifi style with -lit=false.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "controlpanel",
		"-style", "scifi",
		"-material", "titanium",
		"-lit=false",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh controlpanel scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "style=scifi") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshControlPanelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "controlpanel"},
		{"gen", "mesh", "controlpanel", "extra.glb", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-material", "wood", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-width", "0.10", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-width", "3.0", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-depth", "0.02", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-depth", "1.5", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-height", "0.10", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-height", "3.5", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-open-angle", "-5", "-o", outPath},
		{"gen", "mesh", "controlpanel", "-open-angle", "150", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
