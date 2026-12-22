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
)

func TestMeshTapeReelPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"studio", "computer", "wiretap", "mastering", "desktop", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mtprOptions{
				Preset: preset,
				Scale:  1.0,
				Lit:    true,
				Stand:  true,
				Reels:  "silver",
				Seed:   42,
			}
			built, rep, err := mtprBuildScene(opts)
			if err != nil {
				t.Fatalf("mtprBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded boundsMin.Y=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s: degenerate vertical bounds min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Verify every part has valid indices, finite positions, and unit-length normals.
			parts := built.Drawables[0].Parts
			hasEmissive := false
			for _, p := range parts {
				m := p.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset %s part %s: invalid mesh buffers pos=%d idx=%d", preset, p.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset %s part %s: mismatched attribute lengths", preset, p.Material.Name)
				}
				for i, pos := range m.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
						math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("preset %s part %s: non-finite position at %d", preset, p.Material.Name, i)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("preset %s part %s: non-unit normal at %d (len=%f)", preset, p.Material.Name, i, l)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("preset %s part %s: index %d out of range (%d)", preset, p.Material.Name, idx, len(m.Positions))
					}
				}
				em := p.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("preset %s: expected emissive materials when -lit=true", preset)
			}
		})
	}
}

func TestMeshTapeReelFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB files.
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	opts := mtprOptions{Preset: "studio", Scale: 1.0, Lit: true, Stand: true, Reels: "gold", Seed: 1337}
	if _, err := mtprWriteGLB(out1, opts); err != nil {
		t.Fatalf("write det1: %v", err)
	}
	if _, err := mtprWriteGLB(out2, opts); err != nil {
		t.Fatalf("write det2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}

	// Different seed changes geometry (reel rotation / needle / tape pack).
	out3 := filepath.Join(dir, "det3.glb")
	optsDiffSeed := opts
	optsDiffSeed.Seed = 9999
	if _, err := mtprWriteGLB(out3, optsDiffSeed); err != nil {
		t.Fatalf("write det3: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read det3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB output for different seed")
	}

	// -lit=false disables emissive on all materials.
	builtUnlit, _, err := mtprBuildScene(mtprOptions{Preset: "scifi", Scale: 1.0, Lit: false, Stand: true, Reels: "black", Seed: 5})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X != 0 || em.Y != 0 || em.Z != 0 {
			t.Fatalf("expected zero emissive when lit=false, got %v on %s", em, p.Material.Name)
		}
	}

	// -stand=false reduces height and remains grounded on y=0.
	_, repStand, err := mtprBuildScene(mtprOptions{Preset: "computer", Scale: 1.0, Lit: true, Stand: true, Reels: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("build stand: %v", err)
	}
	_, repNoStand, err := mtprBuildScene(mtprOptions{Preset: "computer", Scale: 1.0, Lit: true, Stand: false, Reels: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("build no-stand: %v", err)
	}
	if repNoStand.BoundsMax[1] >= repStand.BoundsMax[1] {
		t.Fatalf("expected stand=false height (%f) < stand=true height (%f)", repNoStand.BoundsMax[1], repStand.BoundsMax[1])
	}
	if math.Abs(repNoStand.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected stand=false grounded at y=0, got %v", repNoStand.BoundsMin)
	}

	// -scale multiplies bounding box uniformly.
	_, repScaled, err := mtprBuildScene(mtprOptions{Preset: "desktop", Scale: 2.0, Lit: true, Stand: false, Reels: "red", Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, repBase, err := mtprBuildScene(mtprOptions{Preset: "desktop", Scale: 1.0, Lit: true, Stand: false, Reels: "red", Seed: 1})
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height: got %f vs 2*%f", repScaled.BoundsMax[1], repBase.BoundsMax[1])
	}

	// All reel finishes produce distinct base colors on tapereel_reel.
	seenReelColors := make(map[[3]float32]string)
	for _, finish := range []string{"silver", "gold", "black", "red"} {
		mat := mtprReelMaterial(finish)
		key := [3]float32{mat.BaseColor.X, mat.BaseColor.Y, mat.BaseColor.Z}
		if prev, dup := seenReelColors[key]; dup {
			t.Fatalf("reel finish %s duplicates color of %s", finish, prev)
		}
		seenReelColors[key] = finish
	}
}

func TestMeshTapeReelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStudio := filepath.Join(dir, "studio.glb")

	// JSON execution.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tapereel",
		"-preset", "studio",
		"-scale", "1.25",
		"-lit=true",
		"-stand=true",
		"-reels", "gold",
		"-seed", "7",
		"-json",
		"-out", outStudio,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtapereel studio exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtprTapeReelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStudio ||
		doc.Preset != "studio" || doc.Reels != "gold" || !doc.Lit || !doc.Stand ||
		doc.Seed != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outStudio)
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

	// Plain text execution for wiretap preset.
	outWiretap := filepath.Join(dir, "wiretap.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tapereel",
		"-preset", "wiretap",
		"-stand=false",
		"-lit=false",
		"-reels", "red",
		"-out", outWiretap,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtapereel wiretap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWiretap) || !strings.Contains(stdout.String(), "preset=wiretap") || !strings.Contains(stdout.String(), "reels=red") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTapeReelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tapereel"},
		{"gen", "mesh", "tapereel", "extra.glb", "-out", outPath},
		{"gen", "mesh", "tapereel", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "tapereel", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "tapereel", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "tapereel", "-reels", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
