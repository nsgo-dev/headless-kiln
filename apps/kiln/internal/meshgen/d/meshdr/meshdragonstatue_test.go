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

func TestMeshDragonStatueAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"guardian", "imperial", "bust"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dragonstatue",
				"-style", style,
				"-height", "3.4",
				"-plinth=true",
				"-glow=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dragonstatue %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mdrgsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 || doc.Materials < 4 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%d",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.Height-3.4) > 1e-3 || math.Abs(doc.BoundsMax[1]-3.4) > 1e-3 {
				t.Fatalf("style %s expected height 3.4, got height=%.4f boundsMax=%v", style, doc.Height, doc.BoundsMax)
			}

			// Verify mesh geometry attributes, unit normals, finite UVs, and valid indices.
			built, _, err := mdrgsBuild(mdrgsOptions{
				Style:  style,
				Height: 3.4,
				Plinth: true,
				Glow:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mdrgsBuild %s: %v", style, err)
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
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s has non-finite position: %v", style, pos)
						}
						nrm := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal: %v (len=%.4f)", style, p.MeshID, nrm, nLen)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite UV: %v", style, p.MeshID, uv)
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

func TestMeshDragonStatueDimensionsTogglesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dragonstatue", "-style", "imperial", "-height", "4.0", "-seed", "77", "-o", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh dragonstatue determinism run exit %d: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=imperial") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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

	// Explicit -width, -depth, -height scaling check.
	_, repBox, err := mdrgsBuild(mdrgsOptions{
		Style:  "guardian",
		Width:  2.6,
		Depth:  2.1,
		Height: 3.8,
		Plinth: true,
		Glow:   true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("build explicit box: %v", err)
	}
	if math.Abs(repBox.Width-2.6) > 1e-3 || math.Abs(repBox.Depth-2.1) > 1e-3 || math.Abs(repBox.Height-3.8) > 1e-3 {
		t.Fatalf("expected 2.6x3.8x2.1, got %.4fx%.4fx%.4f", repBox.Width, repBox.Height, repBox.Depth)
	}
	if math.Abs(repBox.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0, got boundsMin=%v", repBox.BoundsMin)
	}

	// Disabling -glow and -plinth reduces vertex count and material count cleanly.
	_, repOn, err := mdrgsBuild(mdrgsOptions{Style: "guardian", Height: 3.2, Plinth: true, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("build on: %v", err)
	}
	_, repOff, err := mdrgsBuild(mdrgsOptions{Style: "guardian", Height: 3.2, Plinth: false, Glow: false, Seed: 1})
	if err != nil {
		t.Fatalf("build off: %v", err)
	}
	if repOff.Vertices >= repOn.Vertices || repOff.Materials >= repOn.Materials {
		t.Fatalf("expected fewer verts and materials with -plinth=false -glow=false: off=(%d,%d) on=(%d,%d)",
			repOff.Vertices, repOff.Materials, repOn.Vertices, repOn.Materials)
	}
	if math.Abs(repOff.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded y=0 with -plinth=false: boundsMin=%v", repOff.BoundsMin)
	}

	// Different seeds change geometry deterministically.
	_, repSeed1, err := mdrgsBuild(mdrgsOptions{Style: "bust", Height: 2.0, Plinth: true, Glow: true, Seed: 1})
	if err != nil {
		t.Fatalf("build seed 1: %v", err)
	}
	_, repSeed9, err := mdrgsBuild(mdrgsOptions{Style: "bust", Height: 2.0, Plinth: true, Glow: true, Seed: 9})
	if err != nil {
		t.Fatalf("build seed 9: %v", err)
	}
	if repSeed1.Depth == repSeed9.Depth && repSeed1.Width == repSeed9.Width {
		t.Fatalf("expected seed variation to alter bust proportions slightly: seed1=%+v seed9=%+v", repSeed1, repSeed9)
	}
}

func TestMeshDragonStatueCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dragonstatue"},
		{"gen", "mesh", "dragonstatue", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dragonstatue", "-o", filepath.Join(dir, "out.obj")},
		{"gen", "mesh", "dragonstatue", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dragonstatue", "-height", "0", "-o", outPath},
		{"gen", "mesh", "dragonstatue", "-height", "99", "-o", outPath},
		{"gen", "mesh", "dragonstatue", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "dragonstatue", "-depth", "50", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
