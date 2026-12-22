package meshgo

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

func TestMeshGongAllPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		gongCount int
		minH      float64
		maxH      float64
	}{
		{"temple", 1, 1.5, 2.2},
		{"dojo", 1, 1.3, 1.9},
		{"symphonic", 1, 1.7, 2.2},
		{"gamelan", 3, 1.3, 1.8},
		{"tabletop", 1, 0.25, 0.50},
		{"war", 1, 2.1, 2.7},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gong",
				"-preset", tc.name,
				"-out", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshgong %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgngResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != tc.name || doc.Output != outPath {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.GongCount != tc.gongCount {
				t.Fatalf("preset %s: gongCount=%d, want %d", tc.name, doc.GongCount, tc.gongCount)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded BoundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			height := doc.BoundsMax[1] - doc.BoundsMin[1]
			if height < tc.minH || height > tc.maxH {
				t.Fatalf("preset %s: height=%.3f outside [%.2f, %.2f]", tc.name, height, tc.minH, tc.maxH)
			}

			// Verify GLB loads cleanly and every mesh has valid finite geometry and indices.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("preset %s: expected 6 materials in GLB, got %d", tc.name, len(g.Materials))
			}

			// Validate mesh positions, normals, and index bounds directly via builder.
			built, _, err := mgngBuild(mgngOptions{
				Preset:  tc.name,
				Finish:  mgngDefaultFinish,
				Scale:   1.0,
				Mallet:  true,
				Boss:    true,
				Tassels: true,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("mgngBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s: mismatched attribute counts pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s: index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nPos)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
				}
			}
		})
	}
}

func TestMeshGongFlagsFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// All finishes succeed.
	for _, finish := range []string{"bronze", "gold", "aged", "lacquer", "iron"} {
		outPath := filepath.Join(dir, "finish-"+finish+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gong",
			"-preset", "temple",
			"-finish", finish,
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed exit %d: %s", finish, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+finish) {
			t.Fatalf("plain output missing finish=%s: %q", finish, stdout.String())
		}
	}

	// Mallet=false removes the two mallet material slots.
	_, repWithMallet, err := mgngBuild(mgngOptions{Preset: "temple", Finish: "bronze", Scale: 1, Mallet: true, Boss: true, Tassels: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with mallet: %v", err)
	}
	_, repNoMallet, err := mgngBuild(mgngOptions{Preset: "temple", Finish: "bronze", Scale: 1, Mallet: false, Boss: true, Tassels: true, Seed: 1})
	if err != nil {
		t.Fatalf("build without mallet: %v", err)
	}
	if repNoMallet.Submeshes != 4 || repNoMallet.Vertices >= repWithMallet.Vertices {
		t.Fatalf("expected -mallet=false to reduce submeshes to 4 and fewer verts: with=%+v without=%+v", repWithMallet, repNoMallet)
	}

	// Tassels=false reduces triangle count.
	_, repNoTassels, err := mgngBuild(mgngOptions{Preset: "temple", Finish: "bronze", Scale: 1, Mallet: true, Boss: true, Tassels: false, Seed: 1})
	if err != nil {
		t.Fatalf("build without tassels: %v", err)
	}
	if repNoTassels.Triangles >= repWithMallet.Triangles {
		t.Fatalf("expected -tassels=false to reduce triangles: with=%d without=%d", repWithMallet.Triangles, repNoTassels.Triangles)
	}

	// Boss=true protrudes further along +Z on the gong disc than Boss=false.
	builtBoss, _, err := mgngBuild(mgngOptions{Preset: "symphonic", Finish: "bronze", Scale: 1, Mallet: false, Boss: true, Tassels: false, Seed: 1})
	if err != nil {
		t.Fatalf("build boss=true: %v", err)
	}
	builtFlat, _, err := mgngBuild(mgngOptions{Preset: "symphonic", Finish: "bronze", Scale: 1, Mallet: false, Boss: false, Tassels: false, Seed: 1})
	if err != nil {
		t.Fatalf("build boss=false: %v", err)
	}
	bossDisc := builtBoss.Drawables[0].Parts[0].Mesh.Positions
	flatDisc := builtFlat.Drawables[0].Parts[0].Mesh.Positions
	zBoss := float32(math.Inf(-1))
	for _, p := range bossDisc {
		if p.Z > zBoss {
			zBoss = p.Z
		}
	}
	zFlat := float32(math.Inf(-1))
	for _, p := range flatDisc {
		if p.Z > zFlat {
			zFlat = p.Z
		}
	}
	if zBoss <= zFlat+0.03 {
		t.Fatalf("expected boss=true to protrude further along +Z: boss=%.4f flat=%.4f", zBoss, zFlat)
	}

	// Scale doubles bounding box height.
	_, repScaled, err := mgngBuild(mgngOptions{Preset: "dojo", Finish: "bronze", Scale: 2.0, Mallet: true, Boss: true, Tassels: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, repUnscaled, err := mgngBuild(mgngOptions{Preset: "dojo", Finish: "bronze", Scale: 1.0, Mallet: true, Boss: true, Tassels: true, Seed: 1})
	if err != nil {
		t.Fatalf("build unscaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnscaled.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2.0 height mismatch: scaled=%.4f unscaled=%.4f", repScaled.BoundsMax[1], repUnscaled.BoundsMax[1])
	}

	// Determinism: same seed produces identical GLB bytes; different seed differs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	outC := filepath.Join(dir, "detC.glb")
	optsDet := mgngOptions{Preset: "war", Finish: "iron", Scale: 1.0, Mallet: true, Boss: true, Tassels: true, Seed: 42}
	if _, err := mgngWriteGLB(outA, optsDet); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgngWriteGLB(outB, optsDet); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := optsDet
	optsDiff.Seed = 99
	if _, err := mgngWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesA, _ := os.ReadFile(outA)
	bytesB, _ := os.ReadFile(outB)
	bytesC, _ := os.ReadFile(outC)
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("same seed produced different GLB outputs")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB outputs")
	}
}

func TestMeshGongCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gong"},
		{"gen", "mesh", "gong", "extra.glb", "-out", outPath},
		{"gen", "mesh", "gong", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "gong", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "gong", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "gong", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
