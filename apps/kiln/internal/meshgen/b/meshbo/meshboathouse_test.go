package meshbo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBoathouseAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{mbthsStyleLakeside, mbthsStyleNordic, mbthsStyleHarbor}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mbthsBuildModel(mbthsOptions{
				Style:        style,
				Width:        6.5,
				Depth:        9.0,
				Height:       5.0,
				PilingHeight: 1.8,
				Lit:          true,
				Seed:         42,
			})
			if err != nil {
				t.Fatalf("mbthsBuildModel(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 7 {
				t.Fatalf("expected at least 7 material submeshes for %s, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if !slices.Contains(rep.Materials, "boathouse_emissive") {
				t.Fatalf("expected boathouse_emissive material when lit=true for %s, got %v", style, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0 for %s, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < rep.PilingHeight+rep.Height*0.95 {
				t.Fatalf("expected full height >= %.2f for %s, got max=%v", rep.PilingHeight+rep.Height*0.95, style, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count: %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv %d non-finite: %v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("part %s index %d out of range: %d >= %d", p.Material.Name, i, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshBoathouseDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	opts := mbthsOptions{
		Style:        mbthsStyleLakeside,
		Width:        6.0,
		Depth:        8.5,
		Height:       4.8,
		PilingHeight: 1.6,
		Lit:          true,
		Seed:         123,
	}
	if _, err := mbthsWriteGLB(out1, opts); err != nil {
		t.Fatalf("write det1: %v", err)
	}
	if _, err := mbthsWriteGLB(out2, opts); err != nil {
		t.Fatalf("write det2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB bytes, got %d vs %d differing bytes", len(b1), len(b2))
	}

	// Verify lit=false swaps emissive to glass.
	_, repUnlit, err := mbthsBuildModel(mbthsOptions{
		Style:        mbthsStyleLakeside,
		Width:        6.0,
		Depth:        8.5,
		Height:       4.8,
		PilingHeight: 1.6,
		Lit:          false,
		Seed:         1,
	})
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	if slices.Contains(repUnlit.Materials, "boathouse_emissive") {
		t.Fatalf("expected no boathouse_emissive when lit=false, got %v", repUnlit.Materials)
	}
	if !slices.Contains(repUnlit.Materials, "boathouse_glass") {
		t.Fatalf("expected boathouse_glass when lit=false, got %v", repUnlit.Materials)
	}

	// Verify dimensions affect bounds.
	_, repSmall, err := mbthsBuildModel(mbthsOptions{Style: mbthsStyleHarbor, Width: 4.5, Depth: 6.0, Height: 3.5, PilingHeight: 1.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("small harbor: %v", err)
	}
	_, repLarge, err := mbthsBuildModel(mbthsOptions{Style: mbthsStyleHarbor, Width: 9.0, Depth: 12.0, Height: 6.0, PilingHeight: 2.5, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("large harbor: %v", err)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]+3.0 {
		t.Fatalf("expected large harbor taller than small: %.2f vs %.2f", repLarge.BoundsMax[1], repSmall.BoundsMax[1])
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected large harbor wider than small")
	}
}

func TestMeshBoathouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNordic := filepath.Join(dir, "nordic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "boathouse",
		"-style", "nordic",
		"-width", "6.2",
		"-depth", "8.8",
		"-height", "5.2",
		"-piling-height", "1.5",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outNordic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boathouse nordic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbthsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outNordic ||
		doc.Style != "nordic" || !doc.Lit || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Verify GLB decodes cleanly with pkg/gltf.
	glbData, err := os.ReadFile(outNordic)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbData, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(parsed.Materials) < 7 {
		t.Fatalf("expected at least 7 materials in exported GLB, got %d", len(parsed.Materials))
	}

	// Text mode check.
	outText := filepath.Join(dir, "lakeside.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "boathouse", "-o", outText}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boathouse text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=lakeside") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Validation error checks.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "boathouse", "-style", "lakeside"}},
		{"bad_style", []string{"gen", "mesh", "boathouse", "-o", filepath.Join(dir, "bad.glb"), "-style", "floating"}},
		{"bad_width", []string{"gen", "mesh", "boathouse", "-o", filepath.Join(dir, "bad.glb"), "-width", "1.0"}},
		{"bad_depth", []string{"gen", "mesh", "boathouse", "-o", filepath.Join(dir, "bad.glb"), "-depth", "99.0"}},
		{"bad_height", []string{"gen", "mesh", "boathouse", "-o", filepath.Join(dir, "bad.glb"), "-height", "0.5"}},
		{"bad_piling", []string{"gen", "mesh", "boathouse", "-o", filepath.Join(dir, "bad.glb"), "-piling-height", "10.0"}},
		{"positional_arg", []string{"gen", "mesh", "boathouse", "-o", filepath.Join(dir, "bad.glb"), "extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout.Reset()
			stderr.Reset()
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
