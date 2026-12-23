package meshcar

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

func TestMeshCargoShipAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"container", "bulk", "tanker"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mcrgsDefaultOptions()
			opts.Style = style
			opts.Seed = 42

			built, rep, err := mcrgsBuild(opts)
			if err != nil {
				t.Fatalf("mcrgsBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty mesh: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 8 {
				t.Fatalf("%s: expected >= 8 material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded vessel on y=0, boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.Height*0.85 {
				t.Fatalf("%s: expected tall freighter superstructure & mast, boundsMax=%v", style, rep.BoundsMax)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanX < opts.Width*0.85 || spanZ < opts.Depth*0.95 {
				t.Fatalf("%s: unexpected footprint spanX=%.2f spanZ=%.2f for %.2fx%.2f", style, spanX, spanZ, opts.Width, opts.Depth)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", style, part.Material.Name)
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
							style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s index count %d not divisible by 3", style, part.Material.Name, len(m.Indices))
					}
					for i, p := range m.Positions {
						if !mcrgsIsFinite(float64(p.X)) || !mcrgsIsFinite(float64(p.Y)) || !mcrgsIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite position %v", style, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mcrgsIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", style, part.Material.Name, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if !mcrgsIsFinite(float64(uv.X)) || !mcrgsIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv %d non-finite %v", style, part.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index %d out of range (%d >= %d)", style, part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshCargoShipFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Byte-for-byte determinism across identical runs.
	outA := filepath.Join(dir, "ship_a.glb")
	outB := filepath.Join(dir, "ship_b.glb")
	opts := mcrgsOptions{
		Style:  "container",
		Width:  24,
		Depth:  110,
		Height: 30,
		Load:   0.85,
		Lit:    true,
		Seed:   2026,
	}
	if _, err := mcrgsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcrgsWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Verify -load modulates geometry on all three styles.
	for _, style := range []string{"container", "bulk", "tanker"} {
		oEmpty := mcrgsDefaultOptions()
		oEmpty.Style = style
		oEmpty.Load = 0.0
		_, repEmpty, err := mcrgsBuild(oEmpty)
		if err != nil {
			t.Fatalf("%s load=0 failed: %v", style, err)
		}
		oFull := mcrgsDefaultOptions()
		oFull.Style = style
		oFull.Load = 1.0
		_, repFull, err := mcrgsBuild(oFull)
		if err != nil {
			t.Fatalf("%s load=1 failed: %v", style, err)
		}
		if repFull.Triangles <= repEmpty.Triangles {
			t.Fatalf("%s: expected load=1 to have more triangles than load=0 (empty=%d, full=%d)",
				style, repEmpty.Triangles, repFull.Triangles)
		}
	}

	// Verify -lit turns on emissive on bridge windows, nav beacons, and floodlights.
	oUnlit := mcrgsDefaultOptions()
	oUnlit.Lit = false
	builtUnlit, _, err := mcrgsBuild(oUnlit)
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	oLit := mcrgsDefaultOptions()
	oLit.Lit = true
	builtLit, _, err := mcrgsBuild(oLit)
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}
	emissiveCount := func(bParts int, litCheck bool) int {
		src := builtUnlit
		if litCheck {
			src = builtLit
		}
		cnt := 0
		for _, dr := range src.Drawables {
			for _, p := range dr.Parts {
				em := p.Material.Emissive
				if em.X > 0.1 || em.Y > 0.1 || em.Z > 0.1 {
					cnt++
				}
			}
		}
		return cnt
	}
	if n := emissiveCount(0, false); n != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d", n)
	}
	if n := emissiveCount(0, true); n < 4 {
		t.Fatalf("expected >= 4 emissive materials when -lit=true (glass, nav red/green, floodlight), got %d", n)
	}

	// Custom dimensions scale overall bounds.
	oSmall := mcrgsOptions{Style: "tanker", Width: 14, Depth: 60, Height: 18, Load: 0.5, Seed: 3}
	oLarge := mcrgsOptions{Style: "tanker", Width: 30, Depth: 130, Height: 36, Load: 0.5, Seed: 3}
	_, repSmall, err := mcrgsBuild(oSmall)
	if err != nil {
		t.Fatalf("small tanker: %v", err)
	}
	_, repLarge, err := mcrgsBuild(oLarge)
	if err != nil {
		t.Fatalf("large tanker: %v", err)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*1.7 {
		t.Fatalf("expected custom height to scale vessel: small=%.2f large=%.2f", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2]-repSmall.BoundsMin[2])*1.8 {
		t.Fatalf("expected custom depth to scale vessel length")
	}
}

func TestMeshCargoShipCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outContainer := filepath.Join(dir, "freighter_container.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cargoship",
		"-style", "container",
		"-width", "22",
		"-depth", "96",
		"-height", "28",
		"-load", "0.8",
		"-lit",
		"-seed", "7",
		"-json",
		"-o", outContainer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cargoship container exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrgsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outContainer ||
		doc.Style != "container" || !doc.Lit || doc.Submeshes < 10 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded cargo ship, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outContainer)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 10 {
		t.Fatalf("expected >= 10 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text runs for bulk and tanker styles.
	for _, style := range []string{"bulk", "tanker"} {
		outPath := filepath.Join(dir, "freighter_"+style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "cargoship",
			"-style", style,
			"-load", "0.65",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh cargoship %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style="+style) {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s glb: %v", style, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load(%s) failed: %v", style, err)
		}
	}
}

func TestMeshCargoShipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cargoship"},
		{"gen", "mesh", "cargoship", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cargoship", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "cargoship", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cargoship", "-width", "0", "-o", outPath},
		{"gen", "mesh", "cargoship", "-width", "-5", "-o", outPath},
		{"gen", "mesh", "cargoship", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "cargoship", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "cargoship", "-load", "-0.1", "-o", outPath},
		{"gen", "mesh", "cargoship", "-load", "1.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
