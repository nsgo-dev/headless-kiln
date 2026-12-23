package meshi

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

func TestMeshIronMaidenAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"gothic", "reliquary", "crypt"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "ironmaiden",
				"-style", style,
				"-open", "0.45",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh ironmaiden %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mimdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Spikes || !doc.Chains || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 4 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.8 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mimdBuild(mimdOptions{
				Style:  style,
				Width:  mimdDefaultWidth,
				Depth:  mimdDefaultDepth,
				Height: mimdDefaultHeight,
				Open:   0.45,
				Spikes: true,
				Chains: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mimdBuild %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if !mimdFinite(float64(v.X)) || !mimdFinite(float64(v.Y)) || !mimdFinite(float64(v.Z)) {
							t.Fatalf("%s part %s has non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if !mimdFinite(float64(uv.X)) || !mimdFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s has non-finite uv %v", style, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshIronMaidenDoorOpenAndToggles(t *testing.T) {
	_, closedRep, err := mimdBuild(mimdOptions{
		Style:  "gothic",
		Width:  mimdDefaultWidth,
		Depth:  mimdDefaultDepth,
		Height: mimdDefaultHeight,
		Open:   0.0,
		Spikes: true,
		Chains: true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}

	_, wideRep, err := mimdBuild(mimdOptions{
		Style:  "gothic",
		Width:  mimdDefaultWidth,
		Depth:  mimdDefaultDepth,
		Height: mimdDefaultHeight,
		Open:   1.0,
		Spikes: true,
		Chains: true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("wide open build: %v", err)
	}

	if closedRep.Triangles != wideRep.Triangles {
		t.Fatalf("expected door swing to preserve triangle count: closed=%d wide=%d", closedRep.Triangles, wideRep.Triangles)
	}
	if wideRep.BoundsMax[0] <= closedRep.BoundsMax[0]+0.1 {
		t.Fatalf("expected wide open doors to expand X bounds: closed=%.3f wide=%.3f", closedRep.BoundsMax[0], wideRep.BoundsMax[0])
	}
	if wideRep.BoundsMax[2] <= closedRep.BoundsMax[2]+0.05 {
		t.Fatalf("expected wide open doors to expand +Z bounds: closed=%.3f wide=%.3f", closedRep.BoundsMax[2], wideRep.BoundsMax[2])
	}

	_, bareRep, err := mimdBuild(mimdOptions{
		Style:  "gothic",
		Width:  mimdDefaultWidth,
		Depth:  mimdDefaultDepth,
		Height: mimdDefaultHeight,
		Open:   0.35,
		Spikes: false,
		Chains: false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= closedRep.Triangles {
		t.Fatalf("expected -spikes=false -chains=false tris (%d) < full tris (%d)", bareRep.Triangles, closedRep.Triangles)
	}
}

func TestMeshIronMaidenDeterministicGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mimdOptions{
		Style:  "reliquary",
		Width:  1.1,
		Depth:  0.85,
		Height: 2.4,
		Open:   0.5,
		Spikes: true,
		Chains: true,
		Seed:   99,
	}
	if _, err := mimdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mimdWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected deterministic GLB bytes, got differing outputs (%d vs %d bytes)", len(aBytes), len(bBytes))
	}
}

func TestMeshIronMaidenUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "ironmaiden"}, "needs -o"},
		{"bad_style", []string{"gen", "mesh", "ironmaiden", "-o", out, "-style", "scifi"}, "-style must be"},
		{"bad_open_high", []string{"gen", "mesh", "ironmaiden", "-o", out, "-open", "1.5"}, "-open must be"},
		{"bad_open_low", []string{"gen", "mesh", "ironmaiden", "-o", out, "-open", "-0.1"}, "-open must be"},
		{"bad_width", []string{"gen", "mesh", "ironmaiden", "-o", out, "-width", "0.1"}, "-width must be"},
		{"bad_depth", []string{"gen", "mesh", "ironmaiden", "-o", out, "-depth", "9.0"}, "-depth must be"},
		{"bad_height", []string{"gen", "mesh", "ironmaiden", "-o", out, "-height", "0.2"}, "-height must be"},
		{"extra_pos", []string{"gen", "mesh", "ironmaiden", "-o", out, "extra"}, "no positional arguments"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected error for %s, got ExitOK", tc.name)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
