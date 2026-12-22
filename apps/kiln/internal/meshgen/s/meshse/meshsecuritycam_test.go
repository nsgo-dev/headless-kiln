package meshse

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func msccmDefaultTestOpts(style string) msccmOptions {
	return msccmOptions{
		Style:    style,
		Material: msccmDefaultMaterial,
		Scale:    msccmDefaultScale,
		Width:    msccmDefaultWidth,
		Depth:    msccmDefaultDepth,
		Height:   msccmDefaultHeight,
		Yaw:      msccmDefaultYaw,
		Pitch:    msccmDefaultPitch,
		Lit:      true,
		Seed:     42,
	}
}

func TestMeshSecurityCamAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"bullet", 13},
		{"dome", 13},
		{"cyber", 13},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := msccmBuild(msccmDefaultTestOpts(tc.name))
			if err != nil {
				t.Fatalf("msccmBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMaterials {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.minMaterials, rep.Materials)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true when lit=true")
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded boundsMin.y=0, got %v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			sawGlassBlend := false
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					if p.Material.Name == "cam_glass_outer" {
						if p.Material.AlphaMode != render3d.AlphaBlend {
							t.Fatalf("%s: expected cam_glass_outer AlphaBlend, got %v", tc.name, p.Material.AlphaMode)
						}
						sawGlassBlend = true
					}
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch on %s: pos=%d norm=%d uv=%d",
							p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %+v", p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: %+v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("out-of-range index at %s[%d]: %d >= %d", p.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
			if !sawGlassBlend {
				t.Fatalf("%s: expected cam_glass_outer material", tc.name)
			}
		})
	}
}

func TestMeshSecurityCamArticulationLitMaterialsAndScale(t *testing.T) {
	// Yaw and pitch articulation shift geometry cleanly.
	optsNeutral := msccmDefaultTestOpts("bullet")
	optsNeutral.Yaw = 0
	optsNeutral.Pitch = 0
	_, repNeutral, err := msccmBuild(optsNeutral)
	if err != nil {
		t.Fatalf("neutral build: %v", err)
	}

	optsPanned := optsNeutral
	optsPanned.Yaw = 65
	optsPanned.Pitch = -40
	_, repPanned, err := msccmBuild(optsPanned)
	if err != nil {
		t.Fatalf("panned build: %v", err)
	}
	if math.Abs(repPanned.BoundsMax[0]-repNeutral.BoundsMax[0]) < 0.02 {
		t.Fatalf("expected yaw=65 to expand +X bound: neutral=%v panned=%v", repNeutral.BoundsMax[0], repPanned.BoundsMax[0])
	}
	if math.Abs(repPanned.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected panned mesh grounded, got minY=%v", repPanned.BoundsMin[1])
	}

	// Lit vs unlit controls emissive channels on tally, IR ring, and status LEDs.
	optsLit := msccmDefaultTestOpts("cyber")
	optsLit.Lit = true
	builtLit, repLit, err := msccmBuild(optsLit)
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	optsUnlit := optsLit
	optsUnlit.Lit = false
	builtUnlit, repUnlit, err := msccmBuild(optsUnlit)
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	litEmissive := 0
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litEmissive++
		}
	}
	unlitEmissive := 0
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			unlitEmissive++
		}
	}
	if !repLit.HasEmissive || litEmissive < 3 {
		t.Fatalf("expected >= 3 emissive materials when -lit=true, got %d (HasEmissive=%t)", litEmissive, repLit.HasEmissive)
	}
	if repUnlit.HasEmissive || unlitEmissive != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d (HasEmissive=%t)", unlitEmissive, repUnlit.HasEmissive)
	}

	// Material presets all build cleanly and alter housing color.
	presets := []string{"auto", "white", "charcoal", "industrial", "tactical", "cyber"}
	housingColors := make(map[string][3]float32, len(presets))
	for _, preset := range presets {
		opts := msccmDefaultTestOpts("dome")
		opts.Material = preset
		built, _, err := msccmBuild(opts)
		if err != nil {
			t.Fatalf("preset %s failed: %v", preset, err)
		}
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "cam_housing" {
				c := p.Material.BaseColor
				housingColors[preset] = [3]float32{c.X, c.Y, c.Z}
			}
		}
	}
	if housingColors["white"] == housingColors["charcoal"] || housingColors["industrial"] == housingColors["tactical"] {
		t.Fatalf("expected distinct housing colors across material presets: %+v", housingColors)
	}

	// Scale & dimension flags scale bounding box proportionally.
	optsBase := msccmDefaultTestOpts("dome")
	_, repBase, err := msccmBuild(optsBase)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	optsScaled := optsBase
	optsScaled.Scale = 2.0
	_, repScaled, err := msccmBuild(optsScaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	hBase := repBase.BoundsMax[1] - repBase.BoundsMin[1]
	hScaled := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(hScaled-2.0*hBase) > 1e-3 || math.Abs(repScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected 2x scaled grounded height: base=%.4f scaled=%.4f minY=%.4f", hBase, hScaled, repScaled.BoundsMin[1])
	}
}

func TestMeshSecurityCamDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := msccmDefaultTestOpts("bullet")
	opts.Seed = 77
	if _, err := msccmWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msccmWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 78
	if _, err := msccmWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLBs for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLBs for different seeds")
	}
}

func TestMeshSecurityCamCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCyber := filepath.Join(dir, "cyber.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "securitycam",
		"-style", "cyber",
		"-material", "tactical",
		"-scale", "1.5",
		"-width", "0.28",
		"-depth", "0.46",
		"-height", "0.30",
		"-yaw", "25",
		"-pitch", "-22",
		"-lit=true",
		"-seed", "19",
		"-json",
		"-out", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsecuritycam cyber exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msccmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCyber ||
		doc.Style != "cyber" || doc.Material != "tactical" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 13 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded camera, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCyber)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 13 {
		t.Fatalf("expected >= 13 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for dome.
	outDome := filepath.Join(dir, "dome.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "securitycam",
		"-style", "dome",
		"-lit=false",
		"-out", outDome,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsecuritycam dome exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDome) ||
		!strings.Contains(stdout.String(), "style=dome") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSecurityCamCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "securitycam"},
		{"gen", "mesh", "securitycam", "extra.glb", "-out", outPath},
		{"gen", "mesh", "securitycam", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "securitycam", "-material", "marble", "-out", outPath},
		{"gen", "mesh", "securitycam", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "securitycam", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "securitycam", "-width", "0.01", "-out", outPath},
		{"gen", "mesh", "securitycam", "-depth", "9.0", "-out", outPath},
		{"gen", "mesh", "securitycam", "-height", "-1.0", "-out", outPath},
		{"gen", "mesh", "securitycam", "-yaw", "200", "-out", outPath},
		{"gen", "mesh", "securitycam", "-pitch", "-95", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
