package meshar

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

func TestMeshArmorStandAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"knight", 6},
		{"samurai", 6},
		{"viking", 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := marmstBuild(marmstOptions{
				Style:  tc.name,
				Width:  marmstDefaultWidth,
				Depth:  marmstDefaultDepth,
				Height: marmstDefaultHeight,
				Crest:  true,
				Weapon: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("marmstBuild(%s) failed: %v", tc.name, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected mesh grounded at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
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
		})
	}
}

func TestMeshArmorStandFlagsEffect(t *testing.T) {
	for _, style := range []string{"knight", "samurai", "viking"} {
		_, repFull, err := marmstBuild(marmstOptions{
			Style:  style,
			Width:  marmstDefaultWidth,
			Depth:  marmstDefaultDepth,
			Height: marmstDefaultHeight,
			Crest:  true,
			Weapon: true,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("%s full: %v", style, err)
		}
		_, repNoCrest, err := marmstBuild(marmstOptions{
			Style:  style,
			Width:  marmstDefaultWidth,
			Depth:  marmstDefaultDepth,
			Height: marmstDefaultHeight,
			Crest:  false,
			Weapon: true,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("%s no crest: %v", style, err)
		}
		if repFull.Vertices <= repNoCrest.Vertices || repFull.BoundsMax[1] <= repNoCrest.BoundsMax[1] {
			t.Fatalf("%s: expected -crest=true to add crest geometry and height (full verts=%d h=%.3f, noCrest verts=%d h=%.3f)",
				style, repFull.Vertices, repFull.BoundsMax[1], repNoCrest.Vertices, repNoCrest.BoundsMax[1])
		}

		_, repNoWeapon, err := marmstBuild(marmstOptions{
			Style:  style,
			Width:  marmstDefaultWidth,
			Depth:  marmstDefaultDepth,
			Height: marmstDefaultHeight,
			Crest:  true,
			Weapon: false,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("%s no weapon: %v", style, err)
		}
		if repFull.Vertices <= repNoWeapon.Vertices {
			t.Fatalf("%s: expected -weapon=true to add weapon geometry (full=%d, noWeapon=%d)",
				style, repFull.Vertices, repNoWeapon.Vertices)
		}
	}

	// Non-uniform dimension scaling scales bounding box cleanly while preserving unit normals and grounding.
	_, repBase, err := marmstBuild(marmstOptions{
		Style:  "knight",
		Width:  marmstDefaultWidth,
		Depth:  marmstDefaultDepth,
		Height: marmstDefaultHeight,
		Crest:  true,
		Weapon: true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	builtScaled, repScaled, err := marmstBuild(marmstOptions{
		Style:  "knight",
		Width:  marmstDefaultWidth * 1.5,
		Depth:  marmstDefaultDepth * 0.8,
		Height: marmstDefaultHeight * 2.0,
		Crest:  true,
		Weapon: true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded: boundsMin.y=%v", repScaled.BoundsMin[1])
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: got %v, want %v", repScaled.BoundsMax[1], repBase.BoundsMax[1]*2.0)
	}
	for _, dr := range builtScaled.Drawables {
		for _, p := range dr.Parts {
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale at %s[%d]: %+v", p.Material.Name, i, n)
				}
			}
		}
	}
}

func TestMeshArmorStandDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := marmstOptions{
		Style:  "viking",
		Width:  0.85,
		Depth:  0.65,
		Height: 1.90,
		Crest:  true,
		Weapon: true,
		Seed:   77,
	}
	if _, err := marmstWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := marmstWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 78
	if _, err := marmstWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected bit-for-bit deterministic GLB output for identical options")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestMeshArmorStandCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSamurai := filepath.Join(dir, "samurai.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "armorstand",
		"-style", "samurai",
		"-width", "0.82",
		"-depth", "0.64",
		"-height", "1.92",
		"-crest=true",
		"-weapon=true",
		"-seed", "19",
		"-json",
		"-o", outSamurai,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh armorstand samurai exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc marmstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSamurai ||
		doc.Style != "samurai" || !doc.Crest || !doc.Weapon || doc.Seed != 19 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outSamurai)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for knight style.
	outKnight := filepath.Join(dir, "knight.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "armorstand",
		"-style", "knight",
		"-crest=false",
		"-weapon=false",
		"-o", outKnight,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh armorstand knight exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outKnight) ||
		!strings.Contains(stdout.String(), "style=knight") ||
		!strings.Contains(stdout.String(), "crest=false") ||
		!strings.Contains(stdout.String(), "weapon=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshArmorStandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "armorstand"},
		{"gen", "mesh", "armorstand", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "armorstand", "extra.glb", "-o", outPath},
		{"gen", "mesh", "armorstand", "-style", "spartan", "-o", outPath},
		{"gen", "mesh", "armorstand", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "armorstand", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "armorstand", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "armorstand", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "armorstand", "-height", "9.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
