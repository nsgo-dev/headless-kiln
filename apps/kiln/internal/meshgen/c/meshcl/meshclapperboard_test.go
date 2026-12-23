package meshcl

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

func TestMeshClapperboardAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"classic", "timecode", "vintage", "director"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "clapperboard",
				"-style", style,
				"-seed", "42",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh clapperboard %s failed (exit %d): stdout=%s stderr=%s", style, code, stdout.String(), stderr.String())
			}

			var doc mclbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("expected non-empty multi-material mesh, got %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded clapperboard (boundsMin[1] == 0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1]+0.15 {
				t.Fatalf("expected positive height, boundsMin=%v boundsMax=%v", doc.BoundsMin, doc.BoundsMax)
			}
			if style == "timecode" && len(doc.Timecode) != 11 {
				t.Fatalf("expected HH:MM:SS:FF timecode string, got %q", doc.Timecode)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) < 5 {
				t.Fatalf("expected >= 5 materials in GLB for %s, got %d", style, len(g.Materials))
			}
		})
	}
}

func TestMeshClapperboardOpenStandAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Verify -open hinges the top stick upward monotonically while remaining grounded.
	_, repClosed, err := mclbBuildClapperboard(mclbOptions{Style: "classic", Width: 0.30, Height: 0.26, Depth: 0.022, Open: 0.0, Stand: false, Seed: 1})
	if err != nil {
		t.Fatalf("build closed: %v", err)
	}
	_, repMid, err := mclbBuildClapperboard(mclbOptions{Style: "classic", Width: 0.30, Height: 0.26, Depth: 0.022, Open: 0.5, Stand: false, Seed: 1})
	if err != nil {
		t.Fatalf("build half-open: %v", err)
	}
	_, repWide, err := mclbBuildClapperboard(mclbOptions{Style: "classic", Width: 0.30, Height: 0.26, Depth: 0.022, Open: 1.0, Stand: false, Seed: 1})
	if err != nil {
		t.Fatalf("build wide-open: %v", err)
	}

	if repMid.BoundsMax[1] <= repClosed.BoundsMax[1]+0.02 {
		t.Fatalf("expected open=0.5 maxY (%.4f) > open=0 maxY (%.4f)", repMid.BoundsMax[1], repClosed.BoundsMax[1])
	}
	if repWide.BoundsMax[1] <= repMid.BoundsMax[1]+0.02 {
		t.Fatalf("expected open=1.0 maxY (%.4f) > open=0.5 maxY (%.4f)", repWide.BoundsMax[1], repMid.BoundsMax[1])
	}
	for name, r := range map[string]mclbReport{"closed": repClosed, "mid": repMid, "wide": repWide} {
		if math.Abs(r.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s not grounded: boundsMin=%v", name, r.BoundsMin)
		}
	}

	// Verify -stand=true adds easel/stand geometry over -stand=false.
	_, repWithStand, err := mclbBuildClapperboard(mclbOptions{Style: "classic", Width: 0.30, Height: 0.26, Depth: 0.022, Open: 0.35, Stand: true, Seed: 1})
	if err != nil {
		t.Fatalf("build with stand: %v", err)
	}
	if repWithStand.Triangles <= repClosed.Triangles {
		t.Fatalf("expected stand to increase triangles: with=%d without=%d", repWithStand.Triangles, repClosed.Triangles)
	}

	// Plain-text CLI summary check with custom dimensions and timecode style.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "clapperboard",
		"-style", "timecode",
		"-width", "0.36",
		"-height", "0.30",
		"-depth", "0.026",
		"-open", "0.6",
		"-stand=true",
		"-seed", "7",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPlain) ||
		!strings.Contains(outStr, "style=timecode") ||
		!strings.Contains(outStr, "open=0.60") ||
		!strings.Contains(outStr, "timecode=") {
		t.Fatalf("unexpected plain stdout: %q", outStr)
	}
}

func TestMeshClapperboardDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "clapperboard", "-style", "timecode", "-open", "0.45", "-seed", "99", "-o", outA}
	argsB := []string{"gen", "mesh", "clapperboard", "-style", "timecode", "-open", "0.45", "-seed", "99", "-o", outB}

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

	// Different seeds produce different timecode readouts.
	_, repS1, err := mclbBuildClapperboard(mclbOptions{Style: "timecode", Seed: 1, Stand: true})
	if err != nil {
		t.Fatalf("build seed 1: %v", err)
	}
	_, repS2, err := mclbBuildClapperboard(mclbOptions{Style: "timecode", Seed: 2, Stand: true})
	if err != nil {
		t.Fatalf("build seed 2: %v", err)
	}
	if repS1.Timecode == repS2.Timecode {
		t.Fatalf("expected distinct timecodes for distinct seeds, both got %q", repS1.Timecode)
	}

	// Validate positions, unit normals, UVs, and index bounds across all styles.
	for _, style := range []string{"classic", "timecode", "vintage", "director"} {
		built, _, err := mclbBuildClapperboard(mclbOptions{
			Style:  style,
			Width:  0.30,
			Height: 0.26,
			Depth:  0.022,
			Open:   0.5,
			Stand:  true,
			Seed:   13,
		})
		if err != nil {
			t.Fatalf("build %s: %v", style, err)
		}
		if len(built.Drawables) != 1 {
			t.Fatalf("%s: expected 1 drawable, got %d", style, len(built.Drawables))
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 || len(m.Normals) != nVerts || len(m.UVs) != nVerts {
				t.Fatalf("%s/%s: mismatched vertex buffers pos=%d norm=%d uv=%d",
					style, part.Material.Name, nVerts, len(m.Normals), len(m.UVs))
			}
			if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
				t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(m.Indices))
			}
			for i, p := range m.Positions {
				if !mclbIsFinite(float64(p.X)) || !mclbIsFinite(float64(p.Y)) || !mclbIsFinite(float64(p.Z)) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
				}
			}
			for i, n := range m.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if !mclbIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: %+v (len=%v)", style, part.Material.Name, i, n, l)
				}
			}
			for i, uv := range m.UVs {
				if !mclbIsFinite(float64(uv.X)) || !mclbIsFinite(float64(uv.Y)) {
					t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
				}
			}
			for i, idx := range m.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s/%s: index %d out of range at %d (verts=%d)", style, part.Material.Name, idx, i, nVerts)
				}
			}
		}
	}
}

func TestMeshClapperboardUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "clapperboard"}},
		{"positional arg", []string{"gen", "mesh", "clapperboard", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "clapperboard", "-style", "neon", "-o", out}},
		{"open negative", []string{"gen", "mesh", "clapperboard", "-open", "-0.1", "-o", out}},
		{"open too large", []string{"gen", "mesh", "clapperboard", "-open", "1.5", "-o", out}},
		{"width too small", []string{"gen", "mesh", "clapperboard", "-width", "0.05", "-o", out}},
		{"height too large", []string{"gen", "mesh", "clapperboard", "-height", "2.5", "-o", out}},
		{"depth too small", []string{"gen", "mesh", "clapperboard", "-depth", "0.001", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
		})
	}
}
