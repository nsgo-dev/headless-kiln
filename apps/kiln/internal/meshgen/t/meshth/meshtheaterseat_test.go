package meshth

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

func TestMeshTheaterSeatAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"cinema", "opera", "recliner"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "theaterseat",
				"-style", style,
				"-seats", "3",
				"-seed", "42",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh theaterseat %s failed (exit %d): stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var doc mthsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style || doc.Seats != 3 {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 {
				t.Fatalf("expected 6-material non-empty mesh, got %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded theater seat row (boundsMin[1] == 0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1]+0.7 {
				t.Fatalf("expected realistic backrest height, boundsMin=%v boundsMax=%v", doc.BoundsMin, doc.BoundsMax)
			}
			if math.Abs(doc.BoundsMin[0]+doc.BoundsMax[0]) > 1e-3 {
				t.Fatalf("expected X-centered row, got minX=%.4f maxX=%.4f", doc.BoundsMin[0], doc.BoundsMax[0])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) < 6 {
				t.Fatalf("expected >= 6 materials in GLB, got %d", len(g.Materials))
			}
		})
	}
}

func TestMeshTheaterSeatSeatsFoldedAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Verify seat count monotonically increases row width and triangle count.
	_, rep1, err := mthsBuildTheaterSeat(mthsOptions{Style: "cinema", Seats: 1, Seed: 7})
	if err != nil {
		t.Fatalf("build 1 seat: %v", err)
	}
	_, rep3, err := mthsBuildTheaterSeat(mthsOptions{Style: "cinema", Seats: 3, Seed: 7})
	if err != nil {
		t.Fatalf("build 3 seats: %v", err)
	}
	_, rep6, err := mthsBuildTheaterSeat(mthsOptions{Style: "cinema", Seats: 6, Seed: 7})
	if err != nil {
		t.Fatalf("build 6 seats: %v", err)
	}
	w1 := rep1.BoundsMax[0] - rep1.BoundsMin[0]
	w3 := rep3.BoundsMax[0] - rep3.BoundsMin[0]
	w6 := rep6.BoundsMax[0] - rep6.BoundsMin[0]
	if !(w1 < w3 && w3 < w6) {
		t.Fatalf("expected row widths to increase with seats: 1=%.3f 3=%.3f 6=%.3f", w1, w3, w6)
	}
	if !(rep1.Triangles < rep3.Triangles && rep3.Triangles < rep6.Triangles) {
		t.Fatalf("expected triangle counts to increase with seats: 1=%d 3=%d 6=%d", rep1.Triangles, rep3.Triangles, rep6.Triangles)
	}

	// Verify -folded changes forward depth on every style while remaining grounded.
	for _, style := range []string{"cinema", "opera", "recliner"} {
		_, repDown, err := mthsBuildTheaterSeat(mthsOptions{Style: style, Seats: 2, Folded: false, Seed: 11})
		if err != nil {
			t.Fatalf("build %s unfolded: %v", style, err)
		}
		_, repUp, err := mthsBuildTheaterSeat(mthsOptions{Style: style, Seats: 2, Folded: true, Seed: 11})
		if err != nil {
			t.Fatalf("build %s folded: %v", style, err)
		}
		if math.Abs(repUp.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s folded not grounded: boundsMin=%v", style, repUp.BoundsMin)
		}
		if repUp.BoundsMax[2] >= repDown.BoundsMax[2]-0.02 {
			t.Fatalf("%s folded should reduce forward Z extent: folded maxZ=%.4f unfolded maxZ=%.4f", style, repUp.BoundsMax[2], repDown.BoundsMax[2])
		}
	}

	// Verify explicit dimensions and plain-text stdout summary.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "theaterseat",
		"-style", "opera",
		"-seats", "4",
		"-width", "0.70",
		"-depth", "0.78",
		"-height", "1.18",
		"-folded",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) ||
		!strings.Contains(outStr, "style=opera") ||
		!strings.Contains(outStr, "seats=4") ||
		!strings.Contains(outStr, "folded=true") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshTheaterSeatDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "theaterseat", "-style", "recliner", "-seats", "3", "-seed", "99", "-o", outA}
	argsB := []string{"gen", "mesh", "theaterseat", "-style", "recliner", "-seats", "3", "-seed", "99", "-o", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected deterministic byte-identical GLBs, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// Validate positions, unit normals, UVs, and index bounds across all styles.
	for _, style := range []string{"cinema", "opera", "recliner"} {
		built, _, err := mthsBuildTheaterSeat(mthsOptions{Style: style, Seats: 2, Seed: 5})
		if err != nil {
			t.Fatalf("build %s: %v", style, err)
		}
		if len(built.Drawables) != 1 {
			t.Fatalf("%s: expected 1 drawable, got %d", style, len(built.Drawables))
		}
		for pi, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %d: mismatched attribute lengths pos=%d norm=%d uv=%d", style, pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %d: invalid index count %d", style, pi, len(p.Mesh.Indices))
			}
			for vi, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("%s part %d vert %d non-finite position: %+v", style, pi, vi, pos)
				}
			}
			for vi, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %d vert %d non-unit normal %+v (len=%v)", style, pi, vi, nrm, l)
				}
			}
			for vi, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %d vert %d non-finite uv: %+v", style, pi, vi, uv)
				}
			}
			for ii, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %d index[%d]=%d out of bounds (%d)", style, pi, ii, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshTheaterSeatUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "theaterseat"}},
		{"positional arg", []string{"gen", "mesh", "theaterseat", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "theaterseat", "-o", out, "-style", "bleacher"}},
		{"too few seats", []string{"gen", "mesh", "theaterseat", "-o", out, "-seats", "0"}},
		{"too many seats", []string{"gen", "mesh", "theaterseat", "-o", out, "-seats", "9"}},
		{"bad width", []string{"gen", "mesh", "theaterseat", "-o", out, "-width", "0.10"}},
		{"bad depth", []string{"gen", "mesh", "theaterseat", "-o", out, "-depth", "5.0"}},
		{"bad height", []string{"gen", "mesh", "theaterseat", "-o", out, "-height", "0.20"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stdout=%s stderr=%s)", ExitUsage, code, stdout.String(), stderr.String())
			}
		})
	}
}
