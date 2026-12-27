package meshpo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshPortalGateAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"arcane", "demonic", "waygate"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mpgtCommand}, []string{
				"gen", "mesh", "portal",
				"-style", style,
				"-width", "5.6",
				"-depth", "3.2",
				"-height", "6.4",
				"-active=true",
				"-steps=true",
				"-chevrons", "7",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh portal %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mpgtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 || doc.Materials != 6 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%d",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-5.6) > 1e-2 || math.Abs(gotH-6.4) > 1e-2 || math.Abs(gotD-3.2) > 1e-2 {
				t.Fatalf("style %s bounds mismatch: got (%.3f, %.3f, %.3f), want (5.6, 6.4, 3.2)", style, gotW, gotH, gotD)
			}

			// Verify mesh geometry, unit normals, finite UVs, and translucent vortex material.
			built, _, err := mpgtBuild(mpgtOptions{
				Style:    style,
				Width:    5.6,
				Depth:    3.2,
				Height:   6.4,
				Active:   true,
				Steps:    true,
				Chevrons: 7,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mpgtBuild %s: %v", style, err)
			}
			foundVortex := false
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
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("style %s has non-unit normal: %v (len=%.4f)", style, n, nl)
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
					if p.Material.AlphaMode == render3d.AlphaBlend && p.Material.DoubleSided {
						foundVortex = true
					}
				}
			}
			if !foundVortex {
				t.Fatalf("style %s expected a double-sided AlphaBlend vortex material", style)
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

func TestMeshPortalGateDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical flags and seed produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mpgtCommand}, []string{
			"gen", "mesh", "portal", "-style", "demonic", "-seed", "99", "-chevrons", "9", "-o", p,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh portal determinism run exit %d: %s", code, stderr.String())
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

	// Plain text output format check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mpgtCommand}, []string{
		"gen", "mesh", "portal", "-style", "waygate", "-active=false", "-steps=false", "-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portal plain run exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=waygate") || !strings.Contains(stdout.String(), "active=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Toggling -active and -steps reduces submesh count cleanly.
	_, repOn, err := mpgtBuild(mpgtOptions{Style: "arcane", Width: 5.6, Depth: 3.2, Height: 6.4, Active: true, Steps: true, Chevrons: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build on: %v", err)
	}
	_, repOff, err := mpgtBuild(mpgtOptions{Style: "arcane", Width: 5.6, Depth: 3.2, Height: 6.4, Active: false, Steps: false, Chevrons: 7, Seed: 1})
	if err != nil {
		t.Fatalf("build off: %v", err)
	}
	if repOff.Submeshes >= repOn.Submeshes || repOff.Triangles >= repOn.Triangles {
		t.Fatalf("expected fewer submeshes/triangles with active=false & steps=false: on=%+v off=%+v", repOn, repOff)
	}
}

func TestMeshPortalGateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "portal"},
		{"gen", "mesh", "portal", "extra.glb", "-o", outPath},
		{"gen", "mesh", "portal", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "portal", "-width", "0", "-o", outPath},
		{"gen", "mesh", "portal", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "portal", "-height", "0", "-o", outPath},
		{"gen", "mesh", "portal", "-chevrons", "2", "-o", outPath},
		{"gen", "mesh", "portal", "-chevrons", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mpgtCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
