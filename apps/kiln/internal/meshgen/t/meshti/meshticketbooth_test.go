package meshti

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshTicketBoothAllStylesAndValidity(t *testing.T) {
	styles := []string{"carnival", "cinema", "park"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mtkbOptions{
				Style:  style,
				Width:  1.8,
				Depth:  1.8,
				Height: 3.4,
				Lit:    true,
				Seed:   42,
			}
			built, rep, err := mtkbBuildScene(opts)
			if err != nil {
				t.Fatalf("mtkbBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != int(mtkbSlotCount) {
				t.Fatalf("style %s: unexpected counts %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.15 {
				t.Fatalf("style %s: expected BoundsMax[1] near %.2f, got %v", style, opts.Height, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("style %s: expected 1 drawable, got %d", style, len(built.Drawables))
			}

			var sawBlendGlass, sawEmissive bool
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %d: invalid mesh counts verts=%d idx=%d", style, part.MeshID, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %d: mismatched attribute lengths", style, part.MeshID)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %d: non-finite position at %d: %+v", style, part.MeshID, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style %s part %d: non-unit normal at %d: len=%v", style, part.MeshID, i, nLen)
					}
					uv := m.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %d: non-finite UV at %d: %+v", style, part.MeshID, i, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("style %s part %d: out-of-range index %d >= %d", style, part.MeshID, idx, vCount)
					}
				}
				if part.Material.AlphaMode == render3d.AlphaBlend {
					sawBlendGlass = true
				}
				if part.Material.Emissive.X+part.Material.Emissive.Y+part.Material.Emissive.Z > 0 {
					sawEmissive = true
				}
			}
			if !sawBlendGlass {
				t.Fatalf("style %s: expected translucent glass material with AlphaBlend", style)
			}
			if !sawEmissive {
				t.Fatalf("style %s: expected emissive material when lit=true", style)
			}
		})
	}
}

func TestMeshTicketBoothFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mtkbOptions{
		Style:  "carnival",
		Width:  2.0,
		Depth:  1.9,
		Height: 3.6,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mtkbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write det_a: %v", err)
	}
	if _, err := mtkbWriteGLB(outB, opts); err != nil {
		t.Fatalf("write det_b: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(bytesA), len(bytesB))
	}

	// Different seed produces distinct GLB bytes.
	outC := filepath.Join(dir, "det_c.glb")
	optsDiffSeed := opts
	optsDiffSeed.Seed = 100
	if _, err := mtkbWriteGLB(outC, optsDiffSeed); err != nil {
		t.Fatalf("write det_c: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read det_c: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB output")
	}

	// Lit toggle switches emissive intensity off across styles.
	for _, style := range []string{"carnival", "cinema", "park"} {
		builtLit, _, err := mtkbBuildScene(mtkbOptions{Style: style, Width: 1.8, Depth: 1.8, Height: 3.4, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("%s lit=true: %v", style, err)
		}
		builtDark, _, err := mtkbBuildScene(mtkbOptions{Style: style, Width: 1.8, Depth: 1.8, Height: 3.4, Lit: false, Seed: 1})
		if err != nil {
			t.Fatalf("%s lit=false: %v", style, err)
		}
		var litSum, darkSum float32
		for _, p := range builtLit.Drawables[0].Parts {
			litSum += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
		for _, p := range builtDark.Drawables[0].Parts {
			darkSum += p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		}
		if litSum <= 0 || darkSum != 0 {
			t.Fatalf("style %s: expected lit emissive > 0 and unlit == 0, got lit=%v dark=%v", style, litSum, darkSum)
		}
	}

	// Dimensions affect bounding box proportionally.
	_, repSmall, err := mtkbBuildScene(mtkbOptions{Style: "cinema", Width: 1.5, Depth: 1.5, Height: 3.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("small cinema: %v", err)
	}
	_, repLarge, err := mtkbBuildScene(mtkbOptions{Style: "cinema", Width: 3.0, Depth: 3.0, Height: 6.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("large cinema: %v", err)
	}
	if math.Abs(repLarge.BoundsMax[1]-repSmall.BoundsMax[1]*2.0) > 1e-2 {
		t.Fatalf("expected 2x height %.4f, got %.4f", repSmall.BoundsMax[1]*2.0, repLarge.BoundsMax[1])
	}
}

func TestMeshTicketBoothCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCarnival := filepath.Join(dir, "carnival.glb")

	// JSON output run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ticketbooth",
		"-style", "carnival",
		"-width", "1.9",
		"-depth", "1.9",
		"-height", "3.5",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outCarnival,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ticketbooth carnival exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtkbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCarnival ||
		doc.Style != "carnival" || !doc.Lit ||
		doc.Submeshes != int(mtkbSlotCount) || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCarnival)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != int(mtkbSlotCount) {
		t.Fatalf("expected %d materials in GLB, got %d", mtkbSlotCount, len(g.Materials))
	}

	// Plain text run for park style.
	outPark := filepath.Join(dir, "park.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ticketbooth",
		"-style", "park",
		"-lit=false",
		"-o", outPark,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ticketbooth park exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPark) ||
		!strings.Contains(stdout.String(), "style=park") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTicketBoothCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ticketbooth"},
		{"gen", "mesh", "ticketbooth", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ticketbooth", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "ticketbooth", "-width", "0", "-o", outPath},
		{"gen", "mesh", "ticketbooth", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "ticketbooth", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
