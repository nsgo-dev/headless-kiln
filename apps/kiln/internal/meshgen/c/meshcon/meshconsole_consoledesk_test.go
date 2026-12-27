package meshcon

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

func TestMeshConsoleDeskAllStylesAndValidity(t *testing.T) {
	styles := []string{"bridge", "bunker", "security"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mcnsdBuild(mcnsdOptions{
				Style:  style,
				Width:  mcnsdDefaultWidth,
				Depth:  mcnsdDefaultDepth,
				Height: mcnsdDefaultHeight,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcnsdBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit=true", style)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			extX := rep.BoundsMax[0] - rep.BoundsMin[0]
			extY := rep.BoundsMax[1] - rep.BoundsMin[1]
			extZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(extX-mcnsdDefaultWidth) > 1e-3 ||
				math.Abs(extY-mcnsdDefaultHeight) > 1e-3 ||
				math.Abs(extZ-mcnsdDefaultDepth) > 1e-3 {
				t.Fatalf("%s: bounds extents (%.4f, %.4f, %.4f) do not match requested (%.4f, %.4f, %.4f)",
					style, extX, extY, extZ, mcnsdDefaultWidth, mcnsdDefaultHeight, mcnsdDefaultDepth)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						style, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if !mcnsdIsFinite(float64(p.X)) || !mcnsdIsFinite(float64(p.Y)) || !mcnsdIsFinite(float64(p.Z)) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					uv := uvs[i]
					if !mcnsdIsFinite(float64(uv.X)) || !mcnsdIsFinite(float64(uv.Y)) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, k, len(pos))
					}
				}
			}
		})
	}
}

func TestMeshConsoleDeskFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mcnsdOptions{
		Style:  "bunker",
		Width:  2.8,
		Depth:  1.2,
		Height: 1.5,
		Lit:    true,
		Seed:   77,
	}
	if _, err := mcnsdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcnsdWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Unlit toggle disables emissive materials while keeping geometry valid.
	_, unlitRep, err := mcnsdBuild(mcnsdOptions{
		Style:  "bridge",
		Width:  mcnsdDefaultWidth,
		Depth:  mcnsdDefaultDepth,
		Height: mcnsdDefaultHeight,
		Lit:    false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("mcnsdBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// Custom dimensions produce exact requested extents and stay grounded at y=0.
	_, customRep, err := mcnsdBuild(mcnsdOptions{
		Style:  "security",
		Width:  3.1,
		Depth:  1.35,
		Height: 1.62,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("mcnsdBuild custom: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", customRep.BoundsMin)
	}
	if math.Abs((customRep.BoundsMax[0]-customRep.BoundsMin[0])-3.1) > 1e-3 ||
		math.Abs((customRep.BoundsMax[1]-customRep.BoundsMin[1])-1.62) > 1e-3 ||
		math.Abs((customRep.BoundsMax[2]-customRep.BoundsMin[2])-1.35) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: min=%v max=%v", customRep.BoundsMin, customRep.BoundsMax)
	}
}

func TestMeshConsoleDeskCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBridge := filepath.Join(dir, "bridge.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mcnsdCommand}, []string{
		"gen", "mesh", "console",
		"-style", "bridge",
		"-width", "2.6",
		"-depth", "1.1",
		"-height", "1.45",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outBridge,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh console bridge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcnsdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBridge ||
		doc.Style != "bridge" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBridge)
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

	// Plain text run for security style with -lit=false.
	outSec := filepath.Join(dir, "security.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mcnsdCommand}, []string{
		"gen", "mesh", "console",
		"-style", "security",
		"-lit=false",
		"-o", outSec,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh console security exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSec) || !strings.Contains(stdout.String(), "style=security") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshConsoleDeskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "console"},
		{"gen", "mesh", "console", "extra.glb", "-o", outPath},
		{"gen", "mesh", "console", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "console", "-width", "0", "-o", outPath},
		{"gen", "mesh", "console", "-width", "-2.0", "-o", outPath},
		{"gen", "mesh", "console", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "console", "-height", "-1.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mcnsdCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
