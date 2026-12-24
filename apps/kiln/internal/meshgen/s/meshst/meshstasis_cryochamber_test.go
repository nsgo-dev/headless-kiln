package meshst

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

func TestMeshCryoChamberAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"vertical", "horizontal", "industrial"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mcrycBuild(mcrycOptions{
				Style: style,
				Open:  0.0,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mcrycBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 9 {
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
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
					uv := uvs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite uv at %d: %+v", style, part.Material.Name, i, uv)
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

func TestMeshCryoChamberOpenLitDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mcrycOptions{
		Style:  "industrial",
		Width:  1.80,
		Depth:  1.40,
		Height: 2.60,
		Open:   0.65,
		Lit:    true,
		Seed:   77,
	}
	if _, err := mcrycWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcrycWriteGLB(outB, opts); err != nil {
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

	// Unlit disables emissive materials.
	_, unlitRep, err := mcrycBuild(mcrycOptions{
		Style: "vertical",
		Open:  0.0,
		Lit:   false,
		Seed:  1,
	})
	if err != nil {
		t.Fatalf("mcrycBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// Opening the canopy hatch changes geometry bounds while preserving y=0 grounding.
	for _, style := range []string{"vertical", "horizontal", "industrial"} {
		_, closedRep, err := mcrycBuild(mcrycOptions{Style: style, Open: 0.0, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, openRep, err := mcrycBuild(mcrycOptions{Style: style, Open: 0.85, Lit: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if math.Abs(openRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s open: expected grounded BoundsMin[1]=0, got %v", style, openRep.BoundsMin)
		}
		if closedRep.BoundsMin == openRep.BoundsMin && closedRep.BoundsMax == openRep.BoundsMax {
			t.Fatalf("%s: expected -open=0.85 to alter canopy bounds", style)
		}
	}

	// Custom dimensions expand the bounding box cleanly while staying grounded.
	_, smallRep, err := mcrycBuild(mcrycOptions{
		Style:  "horizontal",
		Width:  1.80,
		Depth:  0.90,
		Height: 1.00,
		Open:   0.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("small horizontal: %v", err)
	}
	_, largeRep, err := mcrycBuild(mcrycOptions{
		Style:  "horizontal",
		Width:  3.00,
		Depth:  1.50,
		Height: 1.60,
		Open:   0.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("large horizontal: %v", err)
	}
	if (largeRep.BoundsMax[0]-largeRep.BoundsMin[0]) <= (smallRep.BoundsMax[0]-smallRep.BoundsMin[0]) ||
		(largeRep.BoundsMax[1]-largeRep.BoundsMin[1]) <= (smallRep.BoundsMax[1]-smallRep.BoundsMin[1]) ||
		math.Abs(largeRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected custom dimensions to scale bounds cleanly: small=%+v large=%+v", smallRep, largeRep)
	}
}

func TestMeshCryoChamberCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVertical := filepath.Join(dir, "vertical.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stasis",
		"-style", "cryosleep-pod",
		"-open", "0.5",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outVertical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis cryosleep-pod exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrycResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVertical ||
		doc.Style != "vertical" || math.Abs(doc.Open-0.5) > 1e-6 ||
		!doc.Lit || !doc.HasEmissive || doc.Submeshes != 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outVertical)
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

	// Plain text run for horizontal sleeper coffin with -lit=false.
	outHoriz := filepath.Join(dir, "horizontal.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "stasis",
		"-style", "sleeper-coffin",
		"-open", "0.75",
		"-lit=false",
		"-o", outHoriz,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis sleeper-coffin exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHoriz) ||
		!strings.Contains(stdout.String(), "style=sleeper-coffin") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	hBytes, err := os.ReadFile(outHoriz)
	if err != nil {
		t.Fatalf("read horizontal glb: %v", err)
	}
	if _, err := gltf.Load(hBytes, nil); err != nil {
		t.Fatalf("gltf.Load horizontal failed: %v", err)
	}
}

func TestMeshCryoChamberCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod"},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-depth", "9.0", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-height", "9.0", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "cryosleep-pod", "-open", "1.5", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "sleeper-coffin", "-powered=false", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "industrial", "-hoses", "2", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "upright", "-lit=false", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
