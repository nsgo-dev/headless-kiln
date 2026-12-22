package meshch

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

func TestMeshCheckpointAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"military", "quarantine", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mchkpBuild(mchkpOptions{
				Style:  style,
				Preset: "auto",
				Width:  9.0,
				Depth:  5.5,
				Height: 4.6,
				Open:   0.35,
				Lit:    true,
				Spikes: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mchkpBuild(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 8 {
				t.Fatalf("expected 8 submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %s has invalid buffer sizes: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %s attribute count mismatch: pos=%d norm=%d uv=%d", part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mchkpIsFinite(float64(p.X)) || !mchkpIsFinite(float64(p.Y)) || !mchkpIsFinite(float64(p.Z)) {
						t.Fatalf("part %s vertex %d non-finite: %v", part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("part %s normal %d not unit length: len=%v", part.Material.Name, i, l)
					}
				}
				for i, uv := range m.UVs {
					if !mchkpIsFinite(float64(uv.X)) || !mchkpIsFinite(float64(uv.Y)) {
						t.Fatalf("part %s uv %d non-finite: %v", part.Material.Name, i, uv)
					}
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %s index %d out of range: %d >= %d", part.Material.Name, i, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshCheckpointOpenLitSpikesAndPresets(t *testing.T) {
	// Raising the barrier arm (-open=1) should raise the vertical extent compared to closed (-open=0).
	closedBuilt, closedRep, err := mchkpBuild(mchkpOptions{
		Style:  "military",
		Width:  10.0,
		Depth:  5.5,
		Height: 4.0,
		Open:   0.0,
		Lit:    false,
		Spikes: true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	openBuilt, openRep, err := mchkpBuild(mchkpOptions{
		Style:  "military",
		Width:  10.0,
		Depth:  5.5,
		Height: 4.0,
		Open:   1.0,
		Lit:    false,
		Spikes: true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.5 {
		t.Fatalf("expected raised barrier arm (-open=1) to increase max Y: closed=%.3f open=%.3f",
			closedRep.BoundsMax[1], openRep.BoundsMax[1])
	}
	_ = closedBuilt
	_ = openBuilt

	// Lit flag should toggle emissive radiance on floodlight and beacon materials.
	unlitBuilt, _, err := mchkpBuild(mchkpOptions{Style: "scifi", Lit: false, Spikes: true, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	litBuilt, _, err := mchkpBuild(mchkpOptions{Style: "scifi", Lit: true, Spikes: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	mchkpCountEmissive := func(partsCount int, fn func(int) (float32, float32, float32)) int {
		n := 0
		for i := 0; i < partsCount; i++ {
			x, y, z := fn(i)
			if x > 0 || y > 0 || z > 0 {
				n++
			}
		}
		return n
	}
	unlitEm := mchkpCountEmissive(len(unlitBuilt.Drawables[0].Parts), func(i int) (float32, float32, float32) {
		e := unlitBuilt.Drawables[0].Parts[i].Material.Emissive
		return e.X, e.Y, e.Z
	})
	litEm := mchkpCountEmissive(len(litBuilt.Drawables[0].Parts), func(i int) (float32, float32, float32) {
		e := litBuilt.Drawables[0].Parts[i].Material.Emissive
		return e.X, e.Y, e.Z
	})
	if unlitEm != 0 {
		t.Fatalf("expected 0 emissive parts when -lit=false, got %d", unlitEm)
	}
	if litEm != 2 {
		t.Fatalf("expected 2 emissive parts (floodlight + beacon) when -lit=true, got %d", litEm)
	}

	// Spikes deployed vs retracted should change the steel submesh geometry.
	spUp, _, err := mchkpBuild(mchkpOptions{Style: "quarantine", Spikes: true, Seed: 5})
	if err != nil {
		t.Fatalf("spikes up build: %v", err)
	}
	spDown, _, err := mchkpBuild(mchkpOptions{Style: "quarantine", Spikes: false, Seed: 5})
	if err != nil {
		t.Fatalf("spikes down build: %v", err)
	}
	diffPos := false
	pUp := spUp.Drawables[0].Parts[2].Mesh.Positions
	pDown := spDown.Drawables[0].Parts[2].Mesh.Positions
	for i := range pUp {
		if i < len(pDown) && math.Abs(float64(pUp[i].Y-pDown[i].Y)) > 0.05 {
			diffPos = true
			break
		}
	}
	if !diffPos {
		t.Fatalf("expected -spikes=true vs -spikes=false to move tire spike vertices vertically")
	}

	// Material presets should apply distinct structure material names.
	presets := []string{"olive", "desert", "hazmat", "titanium", "weathered"}
	seen := map[string]bool{}
	for _, p := range presets {
		_, rep, err := mchkpBuild(mchkpOptions{Style: "military", Preset: p, Seed: 1})
		if err != nil {
			t.Fatalf("preset %s build: %v", p, err)
		}
		if rep.Preset != p {
			t.Fatalf("preset mismatch: got %q, want %q", rep.Preset, p)
		}
		seen[rep.Materials[0]] = true
	}
	if len(seen) != len(presets) {
		t.Fatalf("expected %d distinct primary materials across presets, got %d (%v)", len(presets), len(seen), seen)
	}
}

func TestMeshCheckpointDimensions(t *testing.T) {
	_, smallRep, err := mchkpBuild(mchkpOptions{
		Style:  "quarantine",
		Width:  6.5,
		Depth:  4.0,
		Height: 3.6,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("small build: %v", err)
	}
	_, largeRep, err := mchkpBuild(mchkpOptions{
		Style:  "quarantine",
		Width:  12.0,
		Depth:  7.2,
		Height: 5.8,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("large build: %v", err)
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	largeSpanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	if largeSpanX <= smallSpanX {
		t.Fatalf("expected larger width to increase X span: small=%.3f large=%.3f", smallSpanX, largeSpanX)
	}
	if largeRep.BoundsMax[1] <= smallRep.BoundsMax[1] {
		t.Fatalf("expected larger height to increase Y max: small=%.3f large=%.3f", smallRep.BoundsMax[1], largeRep.BoundsMax[1])
	}
}

func TestMeshCheckpointDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mchkpOptions{
		Style:  "military",
		Preset: "desert",
		Width:  9.4,
		Depth:  5.8,
		Height: 4.8,
		Open:   0.45,
		Lit:    true,
		Spikes: true,
		Seed:   98765,
	}
	if _, err := mchkpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mchkpWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB output across runs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCheckpointCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMil := filepath.Join(dir, "military.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "checkpoint",
		"-style", "military",
		"-preset", "olive",
		"-width", "9.2",
		"-depth", "5.6",
		"-height", "4.7",
		"-open", "0.5",
		"-lit",
		"-spikes=true",
		"-seed", "9",
		"-json",
		"-out", outMil,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcheckpoint military exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchkpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMil ||
		doc.Style != "military" || doc.Preset != "olive" || !doc.Lit || !doc.Spikes ||
		doc.Open != 0.5 || doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMil)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("loaded GLB has no meshes")
	}

	// Text output mode.
	stdout.Reset()
	stderr.Reset()
	outSci := filepath.Join(dir, "scifi.glb")
	if code := Run([]string{
		"gen", "mesh", "checkpoint",
		"-style", "scifi",
		"-out", outSci,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcheckpoint scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=scifi") {
		t.Fatalf("expected summary line in stdout, got %q", stdout.String())
	}

	// Validation error cases.
	badCases := [][]string{
		{"gen", "mesh", "checkpoint"},
		{"gen", "mesh", "checkpoint", "-out", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "checkpoint", "-style", "medieval", "-out", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "checkpoint", "-preset", "neon", "-out", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "checkpoint", "-width", "-2", "-out", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "checkpoint", "-open", "1.5", "-out", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "checkpoint", "-open", "-0.1", "-out", filepath.Join(dir, "x.glb")},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected error for args %v, got ExitOK", args)
		}
	}
}
