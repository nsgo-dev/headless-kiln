package meshn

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

func TestMeshNeonPanelStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name    string
		wantW   float64
		wantD   float64
		wantH   float64
		minMats int
		minTris int
	}{
		{"vertical", 0.90, 0.34, 3.40, 7, 1500},
		{"marquee", 3.20, 0.42, 1.35, 7, 1500},
		{"wall", 4.40, 0.48, 2.80, 6, 1500},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mnnpBuild(mnnpOptions{
				Style: tc.name,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mnnpBuild(%s) error: %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Width != tc.wantW || rep.Depth != tc.wantD || rep.Height != tc.wantH {
				t.Fatalf("defaults mismatch for %s: got (%.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f)",
					tc.name, rep.Width, rep.Depth, rep.Height, tc.wantW, tc.wantD, tc.wantH)
			}
			if rep.Vertices <= 0 || rep.Triangles < tc.minTris {
				t.Fatalf("expected rich mesh for %s, got verts=%d tris=%d (minTris=%d)", tc.name, rep.Vertices, rep.Triangles, tc.minTris)
			}
			if rep.Submeshes < tc.minMats {
				t.Fatalf("expected >= %d material submeshes for %s, got %d (%v)", tc.minMats, tc.name, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected positive height for %s, got maxY=%v", tc.name, rep.BoundsMax[1])
			}

			emissiveCount := 0
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
						emissiveCount++
					}
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("%s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV at %d: %+v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nVerts || int(b) >= nVerts || int(c) >= nVerts {
							t.Fatalf("%s part %s out-of-range index (%d,%d,%d) >= %d", tc.name, p.Material.Name, a, b, c, nVerts)
						}
						if a == b || b == c || a == c {
							t.Fatalf("%s part %s degenerate triangle (%d,%d,%d)", tc.name, p.Material.Name, a, b, c)
						}
					}
				}
			}
			if emissiveCount < 2 {
				t.Fatalf("expected >= 2 emissive neon materials for %s, got %d", tc.name, emissiveCount)
			}
		})
	}
}

func TestMeshNeonPanelDeterminismAndCustomDims(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mnnpOptions{
		Style:  "wall",
		Width:  5.2,
		Depth:  0.60,
		Height: 3.4,
		Seed:   42,
	}

	if _, err := mnnpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mnnpWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB bytes for identical options")
	}

	// Verify different seeds produce valid distinct outputs.
	outC := filepath.Join(dir, "c.glb")
	optsC := opts
	optsC.Seed = 99
	if _, err := mnnpWriteGLB(outC, optsC); err != nil {
		t.Fatalf("write C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seeds to produce distinct GLB geometry")
	}
}

func TestMeshNeonPanelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMarquee := filepath.Join(dir, "marquee.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "neonpanel",
		"-style", "marquee",
		"-width", "3.6",
		"-depth", "0.5",
		"-height", "1.5",
		"-seed", "7",
		"-json",
		"-o", outMarquee,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh neonpanel marquee exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mnnpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMarquee ||
		doc.Style != "marquee" || doc.Width != 3.6 || doc.Depth != 0.5 || doc.Height != 1.5 ||
		doc.Seed != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outMarquee)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected multi-material marquee GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for default vertical style.
	outVert := filepath.Join(dir, "vertical.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "neonpanel",
		"-o", outVert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh neonpanel vertical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVert) || !strings.Contains(stdout.String(), "style=vertical") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshNeonPanelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "neonpanel"}},
		{"extra positional arg", []string{"gen", "mesh", "neonpanel", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "neonpanel", "-style", "hologram", "-o", out}},
		{"negative width", []string{"gen", "mesh", "neonpanel", "-width", "-1", "-o", out}},
		{"negative depth", []string{"gen", "mesh", "neonpanel", "-depth", "-0.5", "-o", out}},
		{"negative height", []string{"gen", "mesh", "neonpanel", "-height", "-2", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
