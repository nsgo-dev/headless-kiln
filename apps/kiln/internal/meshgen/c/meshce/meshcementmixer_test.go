package meshce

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

func TestMeshCementMixerAllStyles(t *testing.T) {
	cases := []struct {
		style string
		spin  float64
		chute float64
		lit   bool
	}{
		{"truck", 35, -20, true},
		{"portable", 90, 15, true},
		{"trailer", 145, 30, false},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			litFlag := "-lit=true"
			if !tc.lit {
				litFlag = "-lit=false"
			}
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "cementmixer",
				"-style", tc.style,
				"-spin", mcmxrFmtFloat(tc.spin),
				"-chute", mcmxrFmtFloat(tc.chute),
				litFlag,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh cementmixer %s exit %d: stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mcmxrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Lit != tc.lit || doc.HasEmissive != tc.lit {
				t.Fatalf("style %s: got lit=%t hasEmissive=%t, want %t", tc.style, doc.Lit, doc.HasEmissive, tc.lit)
			}
			if doc.Submeshes < 8 {
				t.Fatalf("style %s: expected at least 8 PBR submeshes, got %d", tc.style, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty mesh verts=%d tris=%d", tc.style, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.style, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 || doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
				t.Fatalf("style %s: invalid dimensions %+v", tc.style, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshCementMixerMeshValidity(t *testing.T) {
	styles := []string{"truck", "portable", "trailer"}
	for _, style := range styles {
		for _, spin := range []float64{0, 60, 210} {
			for _, chute := range []float64{-45, 0, 45} {
				built, rep, err := mcmxrBuild(mcmxrOptions{
					Style: style,
					Spin:  spin,
					Chute: chute,
					Lit:   true,
					Seed:  42,
				})
				if err != nil {
					t.Fatalf("mcmxrBuild(%s, spin=%v, chute=%v): %v", style, spin, chute, err)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("style %s: minY=%v, want 0", style, rep.BoundsMin[1])
				}
				if math.Abs((rep.BoundsMin[0]+rep.BoundsMax[0])*0.5) > 1e-3 ||
					math.Abs((rep.BoundsMin[2]+rep.BoundsMax[2])*0.5) > 1e-3 {
					t.Fatalf("style %s: not centered on XZ: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
				}

				for _, d := range built.Drawables {
					for _, p := range d.Parts {
						nPos := len(p.Mesh.Positions)
						if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
							t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", style, p.Material.Name, nPos, len(p.Mesh.Indices))
						}
						if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
							t.Fatalf("style %s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
								style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
						}
						for i, pos := range p.Mesh.Positions {
							if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
								math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
								t.Fatalf("style %s part %s: non-finite position at %d", style, p.Material.Name, i)
							}
						}
						for i, n := range p.Mesh.Normals {
							l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
							if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
								t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
							}
						}
						for i, uv := range p.Mesh.UVs {
							if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
								math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
								t.Fatalf("style %s part %s: non-finite UV at %d", style, p.Material.Name, i)
							}
						}
						for i, idx := range p.Mesh.Indices {
							if int(idx) >= nPos {
								t.Fatalf("style %s part %s: index %d out of range [0,%d) at %d", style, p.Material.Name, idx, nPos, i)
							}
						}
					}
				}
			}
		}
	}
}

func TestMeshCementMixerVariations(t *testing.T) {
	dir := t.TempDir()
	baseOpts := mcmxrOptions{Style: "truck", Spin: 0, Chute: 0, Lit: true, Seed: 11}
	spinOpts := mcmxrOptions{Style: "truck", Spin: 75, Chute: 0, Lit: true, Seed: 11}
	chuteOpts := mcmxrOptions{Style: "truck", Spin: 0, Chute: 35, Lit: true, Seed: 11}
	unlitOpts := mcmxrOptions{Style: "truck", Spin: 0, Chute: 0, Lit: false, Seed: 11}

	basePath := filepath.Join(dir, "base.glb")
	spinPath := filepath.Join(dir, "spin.glb")
	chutePath := filepath.Join(dir, "chute.glb")
	unlitPath := filepath.Join(dir, "unlit.glb")

	repBase, err := mcmxrWriteGLB(basePath, baseOpts)
	if err != nil {
		t.Fatalf("write base: %v", err)
	}
	if _, err := mcmxrWriteGLB(spinPath, spinOpts); err != nil {
		t.Fatalf("write spin: %v", err)
	}
	if _, err := mcmxrWriteGLB(chutePath, chuteOpts); err != nil {
		t.Fatalf("write chute: %v", err)
	}
	repUnlit, err := mcmxrWriteGLB(unlitPath, unlitOpts)
	if err != nil {
		t.Fatalf("write unlit: %v", err)
	}

	bBase, _ := os.ReadFile(basePath)
	bSpin, _ := os.ReadFile(spinPath)
	bChute, _ := os.ReadFile(chutePath)
	bUnlit, _ := os.ReadFile(unlitPath)

	if bytes.Equal(bBase, bSpin) {
		t.Fatalf("expected -spin to change drum geometry")
	}
	if bytes.Equal(bBase, bChute) {
		t.Fatalf("expected -chute to change discharge chute geometry")
	}
	if bytes.Equal(bBase, bUnlit) || !repBase.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected -lit=false to disable emissive materials: base=%t unlit=%t", repBase.HasEmissive, repUnlit.HasEmissive)
	}
}

func TestMeshCementMixerDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcmxrOptions{
		Style:  "trailer",
		Width:  1.8,
		Depth:  3.0,
		Height: 1.85,
		Spin:   48,
		Chute:  -22,
		Lit:    true,
		Seed:   999,
	}
	repA, err := mcmxrWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mcmxrWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("write B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: A=%+v B=%+v", repA, repB)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic GLB bytes for identical options and seed")
	}
}

func TestMeshCementMixerPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "portable.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cementmixer",
		"-style", "portable",
		"-spin", "45",
		"-chute", "10",
		"-lit=false",
		"-seed", "3",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cementmixer plain exit %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=portable") ||
		!strings.Contains(out, "spin=45.0") || !strings.Contains(out, "chute=10.0") ||
		!strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshCementMixerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cementmixer"},
		{"gen", "mesh", "cementmixer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-chute", "-46", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-chute", "46", "-o", outPath},
		{"gen", "mesh", "cementmixer", "-spin", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mcmxrFmtFloat(v float64) string {
	return strings.TrimRight(strings.TrimRight(
		func() string {
			b, _ := json.Marshal(v)
			return string(b)
		}(), "0"), ".")
}
