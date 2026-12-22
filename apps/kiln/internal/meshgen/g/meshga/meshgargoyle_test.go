package meshga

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

func TestMeshGargoyleAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"perched", "waterspout", "winged", "guardian", "awakened", "bust"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gargoyle",
				"-preset", preset,
				"-out", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshgargoyle %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mgrgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 3 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded y=0, got BoundsMin[1]=%v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("expected positive height, got BoundsMax=%v", doc.BoundsMax)
			}

			// Verify GLB loads cleanly and has matching materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}

			// Verify mesh buffers directly via mgrgBuild for finite positions, unit normals, valid indices.
			built, _, err := mgrgBuild(mgrgOptions{
				Preset:   preset,
				Scale:    1.0,
				Wingspan: 1.0,
				Glow:     doc.Glow,
				Moss:     doc.Moss,
				Finish:   doc.Finish,
				Seed:     doc.Seed,
			})
			if err != nil {
				t.Fatalf("mgrgBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("inconsistent vertex attribute lengths in part %s", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid index count %d in part %s", len(p.Mesh.Indices), p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %+v", i, p.Material.Name, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, p.Material.Name, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range (%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}

			// Awakened defaults to obsidian + glow; guardian includes bronze shield.
			if preset == "awakened" {
				if doc.Finish != "obsidian" || !doc.Glow {
					t.Fatalf("awakened should default to obsidian+glow, got finish=%s glow=%t", doc.Finish, doc.Glow)
				}
			}
			if preset == "guardian" {
				hasShield := false
				for _, mn := range doc.Materials {
					if mn == "gargoyle_shield" {
						hasShield = true
					}
				}
				if !hasShield {
					t.Fatalf("guardian should include gargoyle_shield material, got %v", doc.Materials)
				}
			}
		})
	}
}

func TestMeshGargoyleFlagsFinishesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Test all finishes.
	for _, finish := range []string{"limestone", "granite", "mossy", "obsidian", "bronze"} {
		outPath := filepath.Join(dir, "finish-"+finish+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "gargoyle",
			"-preset", "perched",
			"-finish", finish,
			"-out", outPath,
			"-json",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: exit=%d stderr=%s", finish, code, stderr.String())
		}
		var doc mgrgResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal finish %s: %v", finish, err)
		}
		if doc.Finish != finish {
			t.Fatalf("got finish %q, want %q", doc.Finish, finish)
		}
		if finish == "mossy" && !doc.Moss {
			t.Fatalf("mossy finish should enable moss by default")
		}
	}

	// Test -scale, -wingspan, -glow, -moss, and plain-text output.
	narrowOut := filepath.Join(dir, "narrow.glb")
	wideOut := filepath.Join(dir, "wide.glb")
	var stdout, stderr bytes.Buffer

	if code := Run([]string{
		"gen", "mesh", "gargoyle", "-preset", "winged", "-wingspan", "0.7", "-scale", "1.0", "-json", "-out", narrowOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("narrow winged exit %d: %s", code, stderr.String())
	}
	var narrowDoc mgrgResult
	if err := json.Unmarshal(stdout.Bytes(), &narrowDoc); err != nil {
		t.Fatalf("unmarshal narrow: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gargoyle", "-preset", "winged", "-wingspan", "1.6", "-scale", "2.0", "-glow", "-moss", "-seed", "42", "-json", "-out", wideOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("wide winged exit %d: %s", code, stderr.String())
	}
	var wideDoc mgrgResult
	if err := json.Unmarshal(stdout.Bytes(), &wideDoc); err != nil {
		t.Fatalf("unmarshal wide: %v", err)
	}
	narrowSpanX := narrowDoc.BoundsMax[0] - narrowDoc.BoundsMin[0]
	wideSpanX := wideDoc.BoundsMax[0] - wideDoc.BoundsMin[0]
	if wideSpanX <= narrowSpanX*2.5 {
		t.Fatalf("expected wide+scaled wingspan X (%v) >> narrow X (%v)", wideSpanX, narrowSpanX)
	}
	if !wideDoc.Glow || !wideDoc.Moss {
		t.Fatalf("expected glow=true and moss=true, got %+v", wideDoc)
	}

	// Determinism: identical flags + seed produce byte-identical GLBs.
	detA := filepath.Join(dir, "detA.glb")
	detB := filepath.Join(dir, "detB.glb")
	for _, p := range []string{detA, detB} {
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "gargoyle", "-preset", "awakened", "-wingspan", "1.25", "-moss", "-seed", "99", "-out", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run %s failed: %s", p, stderr.String())
		}
		if !strings.Contains(stdout.String(), p) || !strings.Contains(stdout.String(), "preset=awakened") {
			t.Fatalf("unexpected plain text output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(detA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(detB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLBs, got len %d vs %d", len(bytesA), len(bytesB))
	}
}

func TestMeshGargoyleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gargoyle"},
		{"gen", "mesh", "gargoyle", "extra.glb", "-out", outPath},
		{"gen", "mesh", "gargoyle", "-out", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "gargoyle", "-preset", "dragon", "-out", outPath},
		{"gen", "mesh", "gargoyle", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "gargoyle", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "gargoyle", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "gargoyle", "-wingspan", "0.2", "-out", outPath},
		{"gen", "mesh", "gargoyle", "-wingspan", "2.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
