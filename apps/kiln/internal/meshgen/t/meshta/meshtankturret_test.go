package meshta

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

func mtnktxFindPartByName(built *scenemodel.Built, name string) *scenemodel.Part {
	if built == nil || len(built.Drawables) == 0 {
		return nil
	}
	for i := range built.Drawables[0].Parts {
		if built.Drawables[0].Parts[i].Material.Name == name {
			return &built.Drawables[0].Parts[i]
		}
	}
	return nil
}

func TestMeshTankTurretStylesAndValidity(t *testing.T) {
	styles := []struct {
		name           string
		elev           float64
		open           float64
		lit            bool
		wantMinSubmesh int
	}{
		{"mbt", 5.0, 0.0, true, 7},
		{"wwii", 12.0, 0.5, true, 7},
		{"scifi", -5.0, 1.0, true, 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := mtnktxOptions{
				Style:    tc.name,
				Material: "auto",
				Elev:     tc.elev,
				Open:     tc.open,
				Lit:      tc.lit,
				Seed:     42,
			}
			built, rep, err := mtnktxBuild(opts)
			if err != nil {
				t.Fatalf("mtnktxBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("turret not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("turret height too small: BoundsMax=%v", rep.BoundsMax)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < rep.Width*0.85 || spanX > rep.Width*1.45 {
				t.Fatalf("turret width X = %.2f, expected near %.2f", spanX, rep.Width)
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
					if !mtnktxIsFinite(float64(p.X)) || !mtnktxIsFinite(float64(p.Y)) || !mtnktxIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mtnktxIsFinite(float64(uv.X)) || !mtnktxIsFinite(float64(uv.Y)) {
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

func TestMeshTankTurretElevationAndHatch(t *testing.T) {
	// Barrel elevation should raise the muzzle tip vertically.
	builtLow, _, err := mtnktxBuild(mtnktxOptions{Style: "mbt", Material: "olive", Elev: 0, Open: 0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build elev=0: %v", err)
	}
	builtHigh, _, err := mtnktxBuild(mtnktxOptions{Style: "mbt", Material: "olive", Elev: 30, Open: 0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build elev=30: %v", err)
	}

	steelLow := mtnktxFindPartByName(builtLow, "turret_steel")
	steelHigh := mtnktxFindPartByName(builtHigh, "turret_steel")
	if steelLow == nil || steelHigh == nil {
		t.Fatalf("expected turret_steel submesh in both builds")
	}
	maxElevDelta := 0.0
	for i := range steelLow.Mesh.Positions {
		dy := float64(steelHigh.Mesh.Positions[i].Y - steelLow.Mesh.Positions[i].Y)
		if dy > maxElevDelta {
			maxElevDelta = dy
		}
	}
	if maxElevDelta < 1.0 {
		t.Fatalf("expected 30 deg elevation to lift barrel tip significantly, maxElevDelta=%v", maxElevDelta)
	}

	// Opening commander cupola hatch should lift armor lid vertices.
	builtClosed, _, err := mtnktxBuild(mtnktxOptions{Style: "wwii", Material: "steel", Elev: 5, Open: 0.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build open=0: %v", err)
	}
	builtOpen, _, err := mtnktxBuild(mtnktxOptions{Style: "wwii", Material: "steel", Elev: 5, Open: 1.0, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("build open=1: %v", err)
	}
	armorClosed := mtnktxFindPartByName(builtClosed, "turret_armor")
	armorOpen := mtnktxFindPartByName(builtOpen, "turret_armor")
	if armorClosed == nil || armorOpen == nil {
		t.Fatalf("expected turret_armor submesh in both builds")
	}
	maxHatchDelta := 0.0
	for i := range armorClosed.Mesh.Positions {
		pa, pb := armorClosed.Mesh.Positions[i], armorOpen.Mesh.Positions[i]
		dx := float64(pa.X - pb.X)
		dy := float64(pa.Y - pb.Y)
		dz := float64(pa.Z - pb.Z)
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d > maxHatchDelta {
			maxHatchDelta = d
		}
	}
	if maxHatchDelta < 0.30 {
		t.Fatalf("expected open=1.0 to swing cupola hatch lid significantly, maxHatchDelta=%v", maxHatchDelta)
	}
}

func TestMeshTankTurretLitAndMaterials(t *testing.T) {
	_, repLit, err := mtnktxBuild(mtnktxOptions{Style: "scifi", Material: "stealth", Elev: 5, Open: 0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build lit=true: %v", err)
	}
	if !repLit.HasEmissive {
		t.Fatalf("expected HasEmissive=true when lit=true")
	}

	_, repUnlit, err := mtnktxBuild(mtnktxOptions{Style: "scifi", Material: "stealth", Elev: 5, Open: 0, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build lit=false: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	for _, mat := range []string{"auto", "olive", "desert", "winter", "urban", "steel", "stealth"} {
		_, rep, err := mtnktxBuild(mtnktxOptions{Style: "mbt", Material: mat, Elev: 5, Open: 0.25, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
		if rep.Vertices == 0 || rep.Triangles == 0 {
			t.Fatalf("material %s produced empty geometry", mat)
		}
	}
}

func TestMeshTankTurretDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "tankturret",
			"-style", "mbt",
			"-material", "desert",
			"-width", "3.5",
			"-length", "4.8",
			"-height", "1.4",
			"-elev", "14.5",
			"-open", "0.65",
			"-lit",
			"-seed", "77",
			"-out", out,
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

func TestMeshTankTurretCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMBT := filepath.Join(dir, "mbt.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tankturret",
		"-style", "mbt",
		"-material", "olive",
		"-width", "3.4",
		"-length", "4.6",
		"-height", "1.35",
		"-elev", "10",
		"-open", "0.4",
		"-lit=true",
		"-seed", "19",
		"-json",
		"-out", outMBT,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtankturret mbt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtnktxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMBT ||
		doc.Style != "mbt" || doc.Material != "olive" || !doc.HasEmissive ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outMBT)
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

	// Plain text run for scifi style with -lit=false.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tankturret",
		"-style", "scifi",
		"-elev", "20",
		"-open", "0.8",
		"-lit=false",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtankturret scifi exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outSciFi) || !strings.Contains(plain, "style=scifi") || !strings.Contains(plain, "elev=20.0") || !strings.Contains(plain, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshTankTurretCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tankturret"},
		{"gen", "mesh", "tankturret", "extra.glb", "-out", outPath},
		{"gen", "mesh", "tankturret", "-style", "artillery", "-out", outPath},
		{"gen", "mesh", "tankturret", "-material", "neon", "-out", outPath},
		{"gen", "mesh", "tankturret", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "tankturret", "-width", "0.5", "-out", outPath},
		{"gen", "mesh", "tankturret", "-width", "12.0", "-out", outPath},
		{"gen", "mesh", "tankturret", "-length", "1.0", "-out", outPath},
		{"gen", "mesh", "tankturret", "-length", "15.0", "-out", outPath},
		{"gen", "mesh", "tankturret", "-height", "0.2", "-out", outPath},
		{"gen", "mesh", "tankturret", "-height", "6.0", "-out", outPath},
		{"gen", "mesh", "tankturret", "-elev", "-25", "-out", outPath},
		{"gen", "mesh", "tankturret", "-elev", "60", "-out", outPath},
		{"gen", "mesh", "tankturret", "-elev", "NaN", "-out", outPath},
		{"gen", "mesh", "tankturret", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "tankturret", "-open", "1.2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
