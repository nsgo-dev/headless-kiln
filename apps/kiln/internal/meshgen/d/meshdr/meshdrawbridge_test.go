package meshdr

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

func TestMeshDrawbridgeAllStylesAndValidity(t *testing.T) {
	styles := []string{"castle", "bascule", "dungeon"}

	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			built, rep, err := mdwbBuild(mdwbOptions{
				Style:  st,
				Width:  6.5,
				Depth:  5.0,
				Height: 7.0,
				Angle:  25.0,
				Open:   1.0 - 25.0/90.0,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mdwbBuild(%s) failed: %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("style = %q, want %q", rep.Style, st)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("submeshes = %d, want >= 6 (materials=%v)", rep.Submeshes, rep.Materials)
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
						t.Fatalf("attribute mismatch on %s: pos=%d norm=%d uv=%d",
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

func TestMeshDrawbridgeAngleAndOpenPosing(t *testing.T) {
	// Lowered (0 deg) vs half-raised (45 deg) vs closed (90 deg) should change +Z reach.
	for _, st := range []string{"castle", "dungeon"} {
		_, repLow, err := mdwbBuild(mdwbOptions{Style: st, Width: 6, Depth: 5, Height: 6.5, Angle: 0, Open: 1, Seed: 1})
		if err != nil {
			t.Fatalf("%s lowered: %v", st, err)
		}
		_, repHalf, err := mdwbBuild(mdwbOptions{Style: st, Width: 6, Depth: 5, Height: 6.5, Angle: 45, Open: 0.5, Seed: 1})
		if err != nil {
			t.Fatalf("%s half: %v", st, err)
		}
		_, repClosed, err := mdwbBuild(mdwbOptions{Style: st, Width: 6, Depth: 5, Height: 6.5, Angle: 90, Open: 0, Seed: 1})
		if err != nil {
			t.Fatalf("%s closed: %v", st, err)
		}
		if !(repLow.BoundsMax[2] > repHalf.BoundsMax[2] && repHalf.BoundsMax[2] > repClosed.BoundsMax[2]) {
			t.Fatalf("%s: expected maxZ to decrease as bridge raises: low=%v half=%v closed=%v",
				st, repLow.BoundsMax[2], repHalf.BoundsMax[2], repClosed.BoundsMax[2])
		}
	}

	// Bascule overhead gaff-arms raise the top Y extent as the bridge lifts.
	_, bascLow, err := mdwbBuild(mdwbOptions{Style: "bascule", Width: 6, Depth: 5, Height: 6.5, Angle: 0, Open: 1, Seed: 1})
	if err != nil {
		t.Fatalf("bascule low: %v", err)
	}
	_, bascClosed, err := mdwbBuild(mdwbOptions{Style: "bascule", Width: 6, Depth: 5, Height: 6.5, Angle: 75, Open: 1.0 - 75.0/90.0, Seed: 1})
	if err != nil {
		t.Fatalf("bascule closed: %v", err)
	}
	if bascClosed.BoundsMax[1] <= bascLow.BoundsMax[1]+1.0 {
		t.Fatalf("bascule: expected overhead gaff-arms to raise maxY when lifted: low=%v closed=%v",
			bascLow.BoundsMax[1], bascClosed.BoundsMax[1])
	}
}

func TestMeshDrawbridgeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mdwbOptions{Style: "castle", Width: 6.0, Depth: 5.0, Height: 6.5, Angle: 30, Open: 2.0 / 3.0, Seed: 99}
	if _, err := mdwbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdwbWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 100
	if _, err := mdwbWriteGLB(outC, optsDiff); err != nil {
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
		t.Fatalf("expected different seed to produce distinct GLB output")
	}
}

func TestMeshDrawbridgeCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	for _, st := range []string{"castle", "bascule", "dungeon"} {
		t.Run(st+"_json", func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "drawbridge",
				"-o", outPath,
				"-style", st,
				"-width", "7.0",
				"-depth", "5.5",
				"-height", "7.2",
				"-open", "0.5",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool       `json:"ok"`
				Command   string     `json:"command"`
				Output    string     `json:"output"`
				Style     string     `json:"style"`
				Width     float64    `json:"width"`
				Depth     float64    `json:"depth"`
				Height    float64    `json:"height"`
				Angle     float64    `json:"angle"`
				Open      float64    `json:"open"`
				Vertices  int        `json:"vertices"`
				Triangles int        `json:"triangles"`
				Submeshes int        `json:"submeshes"`
				Materials []string   `json:"materials"`
				BoundsMin [3]float64 `json:"boundsMin"`
				BoundsMax [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != st || math.Abs(doc.Angle-45.0) > 1e-6 || math.Abs(doc.Open-0.5) > 1e-6 {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) < 6 {
				t.Fatalf("unexpected counts: %+v", doc)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != len(doc.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
			}
		})
	}

	// Plain text output check
	outText := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "drawbridge",
		"-o", outText,
		"-style", "dungeon",
		"-angle", "60",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "dungeon drawbridge") || !strings.Contains(stdout.String(), "angle=60.0 deg") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshDrawbridgeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "drawbridge"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "drawbridge", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-style", "unknown"}, ExitUsage},
		{"bad_width", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad_depth", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-depth", "-2"}, ExitUsage},
		{"bad_height", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-height", "0"}, ExitUsage},
		{"angle_low", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-angle", "-5"}, ExitUsage},
		{"angle_high", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-angle", "95"}, ExitUsage},
		{"open_low", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-open", "-0.1"}, ExitUsage},
		{"open_high", []string{"gen", "mesh", "drawbridge", "-o", outPath, "-open", "1.2"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
