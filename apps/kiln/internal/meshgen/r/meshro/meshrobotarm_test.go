package meshro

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
)

func TestMeshRobotArmAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name        string
		defaultMat  string
		endEffector string
		minMats     int
		minHeight   float64
	}{
		{name: "welding", defaultMat: "orange", endEffector: "welding_torch", minMats: 8, minHeight: 1.4},
		{name: "cleanroom", defaultMat: "white", endEffector: "vacuum_gripper", minMats: 7, minHeight: 0.9},
		{name: "cargo", defaultMat: "gunmetal", endEffector: "hydraulic_claw", minMats: 8, minHeight: 2.0},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "robotarm",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshrobotarm %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrbtaResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Material != tc.defaultMat || doc.EndEffector != tc.endEffector || doc.Axes != 6 || doc.Lit {
				t.Fatalf("unexpected style metadata for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}

			built, _, err := mrbtaBuildModel(mrbtaOptions{
				style:    tc.name,
				material: "auto",
				pose:     0.5,
				seed:     42,
			})
			if err != nil {
				t.Fatalf("mrbtaBuildModel(%s): %v", tc.name, err)
			}
			mrbtaAssertValidBuilt(t, tc.name, built)
		})
	}
}

func TestMeshRobotArmPoseYawAndLitVariations(t *testing.T) {
	styles := []string{"welding", "cleanroom", "cargo"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			retractedBuilt, retractedRep, err := mrbtaBuildModel(mrbtaOptions{
				style:    style,
				material: "auto",
				pose:     0.0,
				yaw:      0.0,
				lit:      false,
				seed:     7,
			})
			if err != nil {
				t.Fatalf("retracted build %s: %v", style, err)
			}
			mrbtaAssertValidBuilt(t, style+"_retracted", retractedBuilt)

			extendedBuilt, extendedRep, err := mrbtaBuildModel(mrbtaOptions{
				style:    style,
				material: "auto",
				pose:     1.0,
				yaw:      0.0,
				lit:      true,
				seed:     7,
			})
			if err != nil {
				t.Fatalf("extended build %s: %v", style, err)
			}
			mrbtaAssertValidBuilt(t, style+"_extended", extendedBuilt)

			if math.Abs(extendedRep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s extended pose not grounded: boundsMin=%v", style, extendedRep.BoundsMin)
			}
			if extendedRep.BoundsMax[2] <= retractedRep.BoundsMax[2]+0.15 {
				t.Fatalf("%s expected pose=1 to extend forward along +Z: retractedMaxZ=%.3f extendedMaxZ=%.3f",
					style, retractedRep.BoundsMax[2], extendedRep.BoundsMax[2])
			}

			// Yaw 90 degrees should swing the arm reach from +Z into +X.
			_, yawRep, err := mrbtaBuildModel(mrbtaOptions{
				style:    style,
				material: "auto",
				pose:     0.9,
				yaw:      90.0,
				lit:      false,
				seed:     7,
			})
			if err != nil {
				t.Fatalf("yaw build %s: %v", style, err)
			}
			if yawRep.BoundsMax[0] <= extendedRep.BoundsMax[0]+0.15 {
				t.Fatalf("%s expected yaw=90 to extend along +X: yaw0MaxX=%.3f yaw90MaxX=%.3f",
					style, extendedRep.BoundsMax[0], yawRep.BoundsMax[0])
			}

			// Verify emissive LEDs are active when -lit=true and zero when -lit=false.
			emissiveFound := 0
			for _, d := range extendedBuilt.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "status_beacon_green" || p.Material.Name == "status_beacon_amber" || p.Material.Name == "effector_beacon_led" {
						e := p.Material.Emissive
						if e.X+e.Y+e.Z <= 0.5 {
							t.Fatalf("%s -lit=true expected emissive on %s, got %+v", style, p.Material.Name, e)
						}
						emissiveFound++
					}
				}
			}
			if emissiveFound < 2 {
				t.Fatalf("%s expected at least 2 emissive beacon materials, got %d", style, emissiveFound)
			}
			for _, d := range retractedBuilt.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "status_beacon_green" || p.Material.Name == "status_beacon_amber" || p.Material.Name == "effector_beacon_led" {
						e := p.Material.Emissive
						if e.X != 0 || e.Y != 0 || e.Z != 0 {
							t.Fatalf("%s -lit=false expected zero emissive on %s, got %+v", style, p.Material.Name, e)
						}
					}
				}
			}

			// CLI invocation with -yaw, -pose, and -lit writes a valid GLB.
			outPath := filepath.Join(dir, style+"_posed_lit.glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "robotarm",
				"-style", style,
				"-yaw", "45",
				"-pose", "0.85",
				"-lit",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("cli %s posed/lit exit %d: stderr=%s", style, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "lit=true") || !strings.Contains(stdout.String(), "yaw=45.0") {
				t.Fatalf("unexpected plain output: %q", stdout.String())
			}
		})
	}
}

func TestMeshRobotArmDeterminismDimensionsAndMaterials(t *testing.T) {
	dir := t.TempDir()

	// Identical flags & seed produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	baseArgs := []string{"gen", "mesh", "robotarm", "-style", "welding", "-yaw", "30", "-pose", "0.65", "-lit", "-seed", "99"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, baseArgs...), "-out", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run exit %d: stderr=%s", code, stderr.String())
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
		t.Fatalf("meshrobotarm output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Height, reach, and material overrides.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "robotarm",
		"-style", "cargo",
		"-material", "titanium",
		"-height", "2.6",
		"-reach", "2.2",
		"-json",
		"-out", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom dimensions exit %d: stderr=%s", code, stderr.String())
	}
	var doc mrbtaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal custom json: %v", err)
	}
	if doc.Material != "titanium" {
		t.Fatalf("expected material titanium, got %q", doc.Material)
	}
	if math.Abs(doc.Height-2.6) > 1e-3 {
		t.Fatalf("unexpected custom height: %.4f (want 2.6)", doc.Height)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dimensions not grounded: boundsMin=%v", doc.BoundsMin)
	}

	// Verify all explicit material presets build cleanly.
	for _, mat := range []string{"orange", "white", "gunmetal", "yellow", "titanium"} {
		built, rep, err := mrbtaBuildModel(mrbtaOptions{
			style:    "welding",
			material: mat,
			pose:     0.5,
			seed:     1,
		})
		if err != nil {
			t.Fatalf("material %s build failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("material %s report mismatch: got %q", mat, rep.Material)
		}
		mrbtaAssertValidBuilt(t, "mat_"+mat, built)
	}
}

func TestMeshRobotArmCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "robotarm"},
		{"gen", "mesh", "robotarm", "-out", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "robotarm", "extra.glb", "-out", outPath},
		{"gen", "mesh", "robotarm", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "robotarm", "-material", "neon", "-out", outPath},
		{"gen", "mesh", "robotarm", "-height", "-1", "-out", outPath},
		{"gen", "mesh", "robotarm", "-reach", "-0.5", "-out", outPath},
		{"gen", "mesh", "robotarm", "-pose", "-0.1", "-out", outPath},
		{"gen", "mesh", "robotarm", "-pose", "1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mrbtaAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("%s: no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
					label, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s non-triangle index count %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %s index out of range: %d >= %d", label, p.Material.Name, idx, nVerts)
				}
			}
			for i, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("%s part %s vertex %d non-finite position", label, p.Material.Name, i)
				}
				n := p.Mesh.Normals[i]
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s vertex %d non-unit normal len=%v", label, p.Material.Name, i, nLen)
				}
				uv := p.Mesh.UVs[i]
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s vertex %d non-finite UV", label, p.Material.Name, i)
				}
			}
		}
	}
}
