package meshfl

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

func TestMeshFlintlockPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"pistol", "blunderbuss", "musket", "dueling", "double", "steampunk"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mflkOptions{
				Preset:  preset,
				Scale:   1.0,
				Ramrod:  true,
				Bayonet: preset == "musket",
				Stand:   preset == "pistol",
				Finish:  "brass",
				Seed:    42,
			}
			built, rep, err := mflkBuildScene(opts)
			if err != nil {
				t.Fatalf("mflkBuildScene(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("rep.Preset = %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("unexpected mesh counts for %s: %+v", preset, rep)
			}
			// Grounded cleanly on y = 0.
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s degenerate Y bounds: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Validate every part's vertex positions, unit normals, UVs, and index bounds.
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable/part count", preset)
			}
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", preset, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", preset, pi)
				}
				for vi, pos := range m.Positions {
					if !mflkIsFinite(float64(pos.X)) || !mflkIsFinite(float64(pos.Y)) || !mflkIsFinite(float64(pos.Z)) {
						t.Fatalf("%s part %d vert %d non-finite position %v", preset, pi, vi, pos)
					}
					n := m.Normals[vi]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mflkIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("%s part %d vert %d non-unit normal %v (len=%v)", preset, pi, vi, n, nl)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, ii, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshFlintlockFlagsAndFinishes(t *testing.T) {
	baseOpts := mflkOptions{
		Preset:  "musket",
		Scale:   1.0,
		Ramrod:  false,
		Bayonet: false,
		Stand:   false,
		Finish:  "brass",
		Seed:    7,
	}
	_, repBase, err := mflkBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Ramrod adds geometry.
	withRamrod := baseOpts
	withRamrod.Ramrod = true
	_, repRamrod, err := mflkBuildScene(withRamrod)
	if err != nil {
		t.Fatalf("ramrod build: %v", err)
	}
	if repRamrod.Triangles <= repBase.Triangles {
		t.Fatalf("expected -ramrod=true to add triangles: base=%d ramrod=%d", repBase.Triangles, repRamrod.Triangles)
	}

	// Bayonet adds geometry and extends length along X.
	withBayonet := baseOpts
	withBayonet.Bayonet = true
	_, repBayonet, err := mflkBuildScene(withBayonet)
	if err != nil {
		t.Fatalf("bayonet build: %v", err)
	}
	if repBayonet.Triangles <= repBase.Triangles {
		t.Fatalf("expected -bayonet=true to add triangles: base=%d bayonet=%d", repBase.Triangles, repBayonet.Triangles)
	}
	baseSpanX := repBase.BoundsMax[0] - repBase.BoundsMin[0]
	bayonetSpanX := repBayonet.BoundsMax[0] - repBayonet.BoundsMin[0]
	if bayonetSpanX <= baseSpanX+0.15 {
		t.Fatalf("expected bayonet to extend musket X span: base=%.3f bayonet=%.3f", baseSpanX, bayonetSpanX)
	}

	// Stand adds geometry and stays grounded at y=0.
	withStand := baseOpts
	withStand.Stand = true
	_, repStand, err := mflkBuildScene(withStand)
	if err != nil {
		t.Fatalf("stand build: %v", err)
	}
	if repStand.Triangles <= repBase.Triangles {
		t.Fatalf("expected -stand=true to add triangles: base=%d stand=%d", repBase.Triangles, repStand.Triangles)
	}
	if math.Abs(repStand.BoundsMin[1]) > 1e-5 {
		t.Fatalf("stand build not grounded: BoundsMin=%v", repStand.BoundsMin)
	}

	// Scale multiplies bounds linearly.
	scaled := baseOpts
	scaled.Scale = 2.0
	_, repScaled, err := mflkBuildScene(scaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	scaledSpanX := repScaled.BoundsMax[0] - repScaled.BoundsMin[0]
	if math.Abs(scaledSpanX-baseSpanX*2.0) > 1e-3 {
		t.Fatalf("scale=2.0 expected X span %.4f, got %.4f", baseSpanX*2.0, scaledSpanX)
	}

	// All 5 finishes build cleanly and tag the fittings material name.
	for _, finish := range []string{"brass", "silver", "iron", "weathered", "gilded"} {
		o := baseOpts
		o.Finish = finish
		_, rep, err := mflkBuildScene(o)
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		wantMat := "fittings_" + finish
		found := false
		for _, m := range rep.Materials {
			if m == wantMat {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("finish %s missing material %q in %v", finish, wantMat, rep.Materials)
		}
	}
}

func TestMeshFlintlockDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mflkOptions{
		Preset:  "steampunk",
		Scale:   1.25,
		Ramrod:  true,
		Bayonet: true,
		Stand:   true,
		Finish:  "gilded",
		Seed:    99,
	}
	if _, err := mflkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mflkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: len(A)=%d len(B)=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshFlintlockCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDueling := filepath.Join(dir, "dueling.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "flintlock",
		"-preset", "dueling",
		"-finish", "gilded",
		"-scale", "1.1",
		"-ramrod=true",
		"-stand=true",
		"-seed", "12",
		"-json",
		"-out", outDueling,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflintlock dueling exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDueling ||
		doc.Preset != "dueling" || doc.Finish != "gilded" || !doc.Stand ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outDueling)
	if err != nil {
		t.Fatalf("read dueling glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for double-barrel pistol.
	outDouble := filepath.Join(dir, "double.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "flintlock",
		"-preset", "double",
		"-finish", "silver",
		"-out", outDouble,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflintlock double exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDouble) || !strings.Contains(stdout.String(), "preset=double") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFlintlockCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "flintlock"},
		{"gen", "mesh", "flintlock", "extra.glb", "-out", outPath},
		{"gen", "mesh", "flintlock", "-preset", "laser", "-out", outPath},
		{"gen", "mesh", "flintlock", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "flintlock", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "flintlock", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
