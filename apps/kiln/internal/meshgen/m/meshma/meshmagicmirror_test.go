package meshma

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

func TestMeshMagicMirrorAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"gilded", "gothic", "tabletop"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "magicmirror",
				"-style", style,
				"-glow=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh magicmirror %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mmgmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 || doc.Materials < 5 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%d",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.4 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			defW, defD, defH := mmgmStyleDefaults(style)
			built, _, err := mmgmBuild(mmgmOptions{
				Style:  style,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Glow:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mmgmBuild %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid counts: verts=%d indices=%d", style, p.MeshID, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %d mismatched attribute lengths", style, p.MeshID)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s has non-finite position: %v", style, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s has non-unit normal %v (len=%.4f)", style, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s has non-finite UV: %v", style, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s index %d out of range [0,%d)", style, idx, nVerts)
						}
					}
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s: %v", style, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("style %s: glTF materials %d != report %d", style, len(g.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshMagicMirrorFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical flags and seed produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "magicmirror", "-style", "gilded", "-seed", "99", "-width", "1.4", "-height", "2.6", "-o", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh magicmirror determinism run exit %d: %s", code, stderr.String())
		}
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
		t.Fatalf("expected byte-identical deterministic GLB outputs")
	}

	// Different seed produces distinct GLB output.
	outC := filepath.Join(dir, "det_c.glb")
	var stdoutC, stderrC bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "magicmirror", "-style", "gilded", "-seed", "100", "-width", "1.4", "-height", "2.6", "-o", outC,
	}, nil, &stdoutC, &stderrC); code != ExitOK {
		t.Fatalf("gen mesh magicmirror seed 100 run exit %d: %s", code, stderrC.String())
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seeds to produce distinct GLB outputs")
	}

	// Dimension override check: doubling -height doubles bounding box height.
	defW, defD, defH := mmgmStyleDefaults("gothic")
	_, rep1, err := mmgmBuild(mmgmOptions{Style: "gothic", Width: defW, Depth: defD, Height: defH, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("build default gothic: %v", err)
	}
	_, rep2, err := mmgmBuild(mmgmOptions{Style: "gothic", Width: defW, Depth: defD, Height: defH * 2.0, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("build double-height gothic: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected doubled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Glow toggle check: -glow=false reduces material count cleanly and remains grounded.
	tW, tD, tH := mmgmStyleDefaults("tabletop")
	_, repOn, err := mmgmBuild(mmgmOptions{Style: "tabletop", Width: tW, Depth: tD, Height: tH, Glow: true, Seed: 7})
	if err != nil {
		t.Fatalf("build tabletop glow=true: %v", err)
	}
	_, repOff, err := mmgmBuild(mmgmOptions{Style: "tabletop", Width: tW, Depth: tD, Height: tH, Glow: false, Seed: 7})
	if err != nil {
		t.Fatalf("build tabletop glow=false: %v", err)
	}
	if repOff.Materials >= repOn.Materials {
		t.Fatalf("expected fewer materials with -glow=false: off=%d on=%d", repOff.Materials, repOn.Materials)
	}
	if math.Abs(repOff.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0 with -glow=false: boundsMin=%v", repOff.BoundsMin)
	}

	// Plain-text stdout output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "magicmirror", "-style", "tabletop", "-glow=false", "-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh magicmirror plain run exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tabletop") || !strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMagicMirrorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "magicmirror"},
		{"gen", "mesh", "magicmirror", "extra.glb", "-o", outPath},
		{"gen", "mesh", "magicmirror", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "magicmirror", "-width", "0", "-o", outPath},
		{"gen", "mesh", "magicmirror", "-width", "-1.2", "-o", outPath},
		{"gen", "mesh", "magicmirror", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "magicmirror", "-height", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
