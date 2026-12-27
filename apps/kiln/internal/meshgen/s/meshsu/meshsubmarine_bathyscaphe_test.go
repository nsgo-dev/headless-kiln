package meshsu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshBathyscaphePresetsAndValidity(t *testing.T) {
	presets := []string{"research", "trieste", "rov", "solo", "steampunk", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mbthOptions{
				Preset: preset,
				Scale:  1.0,
				Arms:   true,
				Lights: true,
				Skids:  true,
				Seed:   42,
			}
			built, rep, err := mbthBuildScene(opts)
			if err != nil {
				t.Fatalf("mbthBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("expected 6 material submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			cx := (rep.BoundsMin[0] + rep.BoundsMax[0]) * 0.5
			cz := (rep.BoundsMin[2] + rep.BoundsMax[2]) * 0.5
			if math.Abs(cx) > 1e-3 || math.Abs(cz) > 1e-3 {
				t.Fatalf("preset %s not centered in X/Z: cx=%v cz=%v", preset, cx, cz)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("attribute length mismatch in %s", part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3 in %s", part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s", i, part.Material.Name)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, part.Material.Name, l)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("out-of-range index %d at %d in %s (verts=%d)", idx, i, part.Material.Name, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshBathyscapheFlagsAndColors(t *testing.T) {
	baseOpts := mbthOptions{
		Preset: "research",
		Scale:  1.0,
		Arms:   true,
		Lights: true,
		Skids:  true,
		Seed:   42,
	}
	_, baseRep, err := mbthBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Uniform scale.
	scaledOpts := baseOpts
	scaledOpts.Scale = 2.5
	_, scaledRep, err := mbthBuildScene(scaledOpts)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	baseH := baseRep.BoundsMax[1] - baseRep.BoundsMin[1]
	scaledH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	if math.Abs(scaledH-baseH*2.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", baseH*2.5, scaledH)
	}

	// Disabling arms, lights, and skids reduces geometry and omits light slot.
	bareOpts := baseOpts
	bareOpts.Arms = false
	bareOpts.Lights = false
	bareOpts.Skids = false
	_, bareRep, err := mbthBuildScene(bareOpts)
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= baseRep.Triangles {
		t.Fatalf("expected fewer triangles without arms/lights/skids: bare=%d base=%d", bareRep.Triangles, baseRep.Triangles)
	}
	for _, mat := range bareRep.Materials {
		if mat == "bathy_lights" || mat == "bathy_arms" {
			t.Fatalf("expected %s to be omitted when disabled", mat)
		}
	}

	// All color palette overrides succeed.
	for _, col := range []string{"yellow", "orange", "white", "navy", "scifi"} {
		cOpts := baseOpts
		cOpts.Color = col
		_, cRep, err := mbthBuildScene(cOpts)
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if cRep.Color != col {
			t.Fatalf("expected color %q, got %q", col, cRep.Color)
		}
	}
}

func TestMeshBathyscapheDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mbthOptions{
		Preset: "research",
		Scale:  1.0,
		Arms:   true,
		Lights: true,
		Skids:  true,
		Color:  "yellow",
		Seed:   1234,
	}
	if _, err := mbthWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbthWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	opts.Seed = 5678
	if _, err := mbthWriteGLB(outC, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshBathyscapheCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "research.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbthCommand}, []string{
		"gen", "mesh", "submarine",
		"-style", "research",
		"-scale", "1.25",
		"-arms=true",
		"-lit=true",
		"-skids=true",
		"-hull-color", "orange",
		"-seed", "99",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh submarine json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbthResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "research" || doc.Color != "orange" || doc.Seed != 99 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bathyscaphe, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scifi preset.
	outPlain := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mbthCommand}, []string{
		"gen", "mesh", "submarine",
		"-style", "scifi",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh submarine scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBathyscapheCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "submarine"},
		{"gen", "mesh", "submarine", "extra.glb", "-o", outPath},
		{"gen", "mesh", "submarine", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "submarine", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "submarine", "-scale", "-2", "-o", outPath},
		{"gen", "mesh", "submarine", "-scale", "101", "-o", outPath},
		{"gen", "mesh", "submarine", "-hull-color", "purple", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbthCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
