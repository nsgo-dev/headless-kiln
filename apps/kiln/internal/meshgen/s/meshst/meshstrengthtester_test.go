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

func TestMeshStrengthTesterAllStylesAndValidity(t *testing.T) {
	styles := []string{"highstriker", "boxing", "grip"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			w, d, h := msttrDefaultDims(style)
			built, rep, err := msttrBuild(msttrOptions{
				Style:  style,
				Width:  w,
				Depth:  d,
				Height: h,
				Score:  0.75,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("msttrBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-w) > 1e-3 || math.Abs(gotH-h) > 1e-3 || math.Abs(gotD-d) > 1e-3 {
				t.Fatalf("%s: bounds mismatch got (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)",
					style, gotW, gotH, gotD, w, h, d)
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
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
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

func TestMeshStrengthTesterDeterminismScoreAndLit(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	w, d, h := msttrDefaultDims("highstriker")
	opts := msttrOptions{
		Style:  "highstriker",
		Width:  w,
		Depth:  d,
		Height: h,
		Score:  0.85,
		Lit:    true,
		Seed:   77,
	}
	if _, err := msttrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msttrWriteGLB(outB, opts); err != nil {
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

	// Score changes geometry (e.g. puck height / needle angle / LED bars).
	outLow := filepath.Join(dir, "low.glb")
	outHigh := filepath.Join(dir, "high.glb")
	optsLow := opts
	optsLow.Score = 0.05
	optsHigh := opts
	optsHigh.Score = 0.98
	if _, err := msttrWriteGLB(outLow, optsLow); err != nil {
		t.Fatalf("write low: %v", err)
	}
	if _, err := msttrWriteGLB(outHigh, optsHigh); err != nil {
		t.Fatalf("write high: %v", err)
	}
	bLow, _ := os.ReadFile(outLow)
	bHigh, _ := os.ReadFile(outHigh)
	if bytes.Equal(bLow, bHigh) {
		t.Fatalf("expected different GLB output for score=0.05 vs score=0.98")
	}

	// Lit=false disables emissive materials across all styles.
	for _, style := range []string{"highstriker", "boxing", "grip"} {
		sw, sd, sh := msttrDefaultDims(style)
		_, rep, err := msttrBuild(msttrOptions{
			Style:  style,
			Width:  sw,
			Depth:  sd,
			Height: sh,
			Score:  0.5,
			Lit:    false,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("msttrBuild(%s, lit=false): %v", style, err)
		}
		if rep.HasEmissive {
			t.Fatalf("%s: expected HasEmissive=false when lit=false", style)
		}
	}
}

func TestMeshStrengthTesterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHighStriker := filepath.Join(dir, "highstriker.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "strengthtester",
		"-style", "highstriker",
		"-width", "1.2",
		"-depth", "1.6",
		"-height", "4.5",
		"-score", "0.9",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outHighStriker,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh strengthtester highstriker exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msttrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHighStriker ||
		doc.Style != "highstriker" || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHighStriker)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for boxing arcade cabinet.
	outBoxing := filepath.Join(dir, "boxing.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "strengthtester",
		"-style", "boxing",
		"-score", "0.82",
		"-o", outBoxing,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh strengthtester boxing exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBoxing) || !strings.Contains(stdout.String(), "style=boxing") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Plain text run for Victorian grip-strength dynamometer.
	outGrip := filepath.Join(dir, "grip.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "strengthtester",
		"-style", "grip",
		"-score", "0.65",
		"-lit=false",
		"-o", outGrip,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh strengthtester grip exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGrip) || !strings.Contains(stdout.String(), "style=grip") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStrengthTesterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "strengthtester"},
		{"gen", "mesh", "strengthtester", "extra.glb", "-o", outPath},
		{"gen", "mesh", "strengthtester", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "strengthtester", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "strengthtester", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "strengthtester", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "strengthtester", "-score", "-0.1", "-o", outPath},
		{"gen", "mesh", "strengthtester", "-score", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
