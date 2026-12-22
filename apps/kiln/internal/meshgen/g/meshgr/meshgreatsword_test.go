package meshgr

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

func TestMeshGreatswordAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"claymore", "zweihander", "colossal", "flamberge", "runeblade", "pedestal"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "greatsword",
				"-preset", preset,
				"-seed", "17",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshgreatsword %s exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mgswResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset || doc.Output != outPath {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("expected valid multi-material mesh, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected mesh grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("expected tall greatsword height > 1.0m, got boundsMax=%v", doc.BoundsMax)
			}

			if preset == "runeblade" && !slices.Contains(doc.Materials, "greatsword_rune") {
				t.Fatalf("expected runeblade to include greatsword_rune material, got %v", doc.Materials)
			}
			if preset == "pedestal" {
				if !slices.Contains(doc.Materials, "greatsword_pedestal") || !slices.Contains(doc.Materials, "greatsword_moss") {
					t.Fatalf("expected pedestal to include stone and moss materials, got %v", doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb materials=%d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshGreatswordFinishesAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Verify all finishes build cleanly.
	finishes := []string{"steel", "darkiron", "gilded", "weathered", "arcane"}
	for _, fin := range finishes {
		t.Run("finish_"+fin, func(t *testing.T) {
			outPath := filepath.Join(dir, "fin_"+fin+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "greatsword",
				"-preset", "claymore",
				"-finish", fin,
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("finish %s exit %d: stderr=%s", fin, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "finish="+fin) || !strings.Contains(stdout.String(), outPath) {
				t.Fatalf("unexpected plain stdout: %q", stdout.String())
			}
		})
	}

	// Verify -fuller=false removes fuller slot, and -glow=true adds rune slot.
	runJSON := func(args ...string) mgswResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		full := append([]string{"gen", "mesh", "greatsword", "-json"}, args...)
		if code := Run(full, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("args %v failed (exit %d): stderr=%s", args, code, stderr.String())
		}
		var doc mgswResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return doc
	}

	baseDoc := runJSON("-preset", "claymore", "-fuller=true", "-glow=false", "-out", filepath.Join(dir, "base.glb"))
	noFullerDoc := runJSON("-preset", "claymore", "-fuller=false", "-glow=false", "-out", filepath.Join(dir, "nofuller.glb"))
	glowDoc := runJSON("-preset", "claymore", "-fuller=true", "-glow=true", "-out", filepath.Join(dir, "glow.glb"))
	scaledDoc := runJSON("-preset", "claymore", "-scale", "1.5", "-blade-len", "1.4", "-out", filepath.Join(dir, "scaled.glb"))

	if !slices.Contains(baseDoc.Materials, "greatsword_fuller") {
		t.Fatalf("expected fuller material when -fuller=true, got %v", baseDoc.Materials)
	}
	if slices.Contains(noFullerDoc.Materials, "greatsword_fuller") {
		t.Fatalf("expected no fuller material when -fuller=false, got %v", noFullerDoc.Materials)
	}
	if slices.Contains(baseDoc.Materials, "greatsword_rune") {
		t.Fatalf("expected no rune material on steel claymore with -glow=false, got %v", baseDoc.Materials)
	}
	if !slices.Contains(glowDoc.Materials, "greatsword_rune") || !glowDoc.Glow {
		t.Fatalf("expected rune material when -glow=true, got %+v", glowDoc)
	}
	if math.Abs(scaledDoc.BladeLen-2.1) > 1e-4 {
		t.Fatalf("expected scaled bladeLen=2.1, got %v", scaledDoc.BladeLen)
	}
	if scaledDoc.BoundsMax[1] <= baseDoc.BoundsMax[1]*1.4 {
		t.Fatalf("expected scaled height > 1.4x base: scaled=%v base=%v", scaledDoc.BoundsMax[1], baseDoc.BoundsMax[1])
	}
}

func TestMeshGreatswordDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")

	args1 := []string{"gen", "mesh", "greatsword", "-preset", "pedestal", "-finish", "arcane", "-glow=true", "-seed", "42", "-out", out1}
	args2 := []string{"gen", "mesh", "greatsword", "-preset", "pedestal", "-finish", "arcane", "-glow=true", "-seed", "42", "-out", out2}

	var outA, errA, outB, errB bytes.Buffer
	if code := Run(args1, nil, &outA, &errA); code != ExitOK {
		t.Fatalf("run 1 failed: %s", errA.String())
	}
	if code := Run(args2, nil, &outB, &errB); code != ExitOK {
		t.Fatalf("run 2 failed: %s", errB.String())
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
		t.Fatalf("expected byte-identical deterministic GLBs, lengths %d vs %d", len(b1), len(b2))
	}

	// Validate internal mesh geometry invariants across all presets.
	for _, preset := range []string{"claymore", "zweihander", "colossal", "flamberge", "runeblade", "pedestal"} {
		built, _, err := mgswBuild(mgswOptions{
			preset: preset,
			scale:  1.0,
			fuller: true,
			glow:   true,
			finish: "steel",
			seed:   9,
		})
		if err != nil {
			t.Fatalf("mgswBuild(%s): %v", preset, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nVerts := len(p.Mesh.Positions)
				if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
					t.Fatalf("%s part %s: mismatched vertex attribute counts", preset, p.Material.Name)
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s part %s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("%s part %s: index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
					}
				}
				for i, pos := range p.Mesh.Positions {
					if !mgswIsFinite(float64(pos.X)) || !mgswIsFinite(float64(pos.Y)) || !mgswIsFinite(float64(pos.Z)) {
						t.Fatalf("%s part %s: non-finite position at %d", preset, p.Material.Name, i)
					}
					nrm := p.Mesh.Normals[i]
					nLen := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
					if math.Abs(nLen-1.0) > 1e-2 {
						t.Fatalf("%s part %s: non-unit normal at %d: len=%v", preset, p.Material.Name, i, nLen)
					}
				}
			}
		}
	}
}

func TestMeshGreatswordCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sword.glb")

	cases := [][]string{
		{"gen", "mesh", "greatsword"},
		{"gen", "mesh", "greatsword", "extra.glb", "-out", outPath},
		{"gen", "mesh", "greatsword", "-preset", "katana", "-out", outPath},
		{"gen", "mesh", "greatsword", "-finish", "obsidian", "-out", outPath},
		{"gen", "mesh", "greatsword", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "greatsword", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "greatsword", "-blade-len", "-0.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
