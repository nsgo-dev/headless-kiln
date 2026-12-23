package meshpo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func mpkrtVec3Len(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func TestMeshPokerTableAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"casino", "saloon", "vip"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mpkrtOptions{
				Style: style,
				Chips: true,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := mpkrtBuild(opts)
			if err != nil {
				t.Fatalf("mpkrtBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, style)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit", style)
			}
			if rep.Submeshes < 8 {
				t.Fatalf("%s: expected at least 8 submeshes with chips & lit, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}

			defW, defD, defH := mpkrtStyleDefaults(style)
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			if math.Abs(gotW-defW) > 0.06 || math.Abs(gotD-defD) > 0.06 || gotH < defH-0.02 {
				t.Fatalf("%s: unexpected bounds dims=(%.4f, %.4f, %.4f) for defaults (%.4f, %.4f, %.4f)",
					style, gotW, gotD, gotH, defW, defD, defH)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", style, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", style, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := mpkrtVec3Len(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", style, part.Material.Name, i, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", style, part.Material.Name, i)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", style, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}

			// Verify exported GLB loads cleanly via gltf.Load.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mpkrtWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mpkrtWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("%s: glb materials=%d want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshPokerTableChipsLitAndDimensions(t *testing.T) {
	// With chips vs without chips on VIP style.
	_, withChips, err := mpkrtBuild(mpkrtOptions{
		Style: "vip",
		Chips: true,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mpkrtBuild with chips: %v", err)
	}
	_, noChips, err := mpkrtBuild(mpkrtOptions{
		Style: "vip",
		Chips: false,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mpkrtBuild without chips: %v", err)
	}
	if noChips.Triangles >= withChips.Triangles {
		t.Fatalf("expected fewer triangles when chips=false: noChips=%d withChips=%d", noChips.Triangles, withChips.Triangles)
	}
	if noChips.Submeshes >= withChips.Submeshes {
		t.Fatalf("expected fewer submeshes when chips=false: noChips=%d withChips=%d", noChips.Submeshes, withChips.Submeshes)
	}

	// Unlit omits emissive LED strip.
	_, unlitRep, err := mpkrtBuild(mpkrtOptions{
		Style: "casino",
		Chips: true,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mpkrtBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}
	for _, m := range unlitRep.Materials {
		if m == "poker_led_glow" {
			t.Fatalf("expected poker_led_glow to be omitted when lit=false")
		}
	}

	// Custom dimensions preserve grounding and unit normals (including depth > width).
	built, customRep, err := mpkrtBuild(mpkrtOptions{
		Style:  "casino",
		Width:  1.40,
		Depth:  1.80,
		Height: 0.92,
		Chips:  true,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("mpkrtBuild custom dims: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom table not grounded: minY=%v", customRep.BoundsMin[1])
	}
	if customRep.BoundsMax[1] < 0.91 || customRep.BoundsMax[1] > 1.02 {
		t.Fatalf("custom height out of range: got %.4f want [0.91, 1.02]", customRep.BoundsMax[1])
	}
	_, bareCustom, err := mpkrtBuild(mpkrtOptions{
		Style:  "casino",
		Width:  1.40,
		Depth:  1.80,
		Height: 0.92,
		Chips:  false,
		Lit:    false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("mpkrtBuild bare custom dims: %v", err)
	}
	if math.Abs(bareCustom.BoundsMax[1]-0.92) > 0.01 {
		t.Fatalf("bare custom rail height mismatch: got %.4f want ~0.92", bareCustom.BoundsMax[1])
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				l := mpkrtVec3Len(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("custom part %s non-unit normal at %d (len=%v)", part.Material.Name, i, l)
				}
			}
		}
	}
}

func TestMeshPokerTableDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mpkrtOptions{Style: "saloon", Chips: true, Lit: true, Seed: 99}
	opts2 := mpkrtOptions{Style: "saloon", Chips: true, Lit: true, Seed: 100}

	if _, err := mpkrtWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mpkrtWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mpkrtWriteGLB(outC, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds")
	}
}

func TestMeshPokerTableCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVIP := filepath.Join(dir, "vip.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pokertable",
		"-style", "vip",
		"-width", "2.80",
		"-depth", "1.40",
		"-height", "0.82",
		"-chips=true",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outVIP,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pokertable vip exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpkrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVIP ||
		doc.Style != "vip" || !doc.Chips || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outVIP)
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

	// Plain text run for casino style with -chips=false -lit=false.
	outCasino := filepath.Join(dir, "casino.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pokertable",
		"-style", "casino",
		"-chips=false",
		"-lit=false",
		"-o", outCasino,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pokertable casino exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCasino) ||
		!strings.Contains(stdout.String(), "style=casino") ||
		!strings.Contains(stdout.String(), "chips=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPokerTableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pokertable"},
		{"gen", "mesh", "pokertable", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pokertable", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "pokertable", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "pokertable", "-width", "0.10", "-o", outPath},
		{"gen", "mesh", "pokertable", "-depth", "9.99", "-o", outPath},
		{"gen", "mesh", "pokertable", "-height", "0.10", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
