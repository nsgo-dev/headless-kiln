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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshPortalRingAllStylesAndValidity(t *testing.T) {
	styles := []string{"jumpgate", "astrolabe", "crystal"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, "portalring-"+style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mprgCommand}, []string{
				"gen", "mesh", "portal",
				"-style", style,
				"-width", "6.4",
				"-depth", "2.6",
				"-height", "6.8",
				"-segments", "48",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh portal %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mprgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected report header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 6 || len(doc.Materials) != 6 {
				t.Fatalf("expected 6-material portal mesh for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("%s invalid bounds: min=%v max=%v", style, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output GLB: %v", err)
			}
			if len(raw) != doc.Bytes {
				t.Fatalf("file size %d != report bytes %d", len(raw), doc.Bytes)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("%s expected 6 materials in GLB, got %d", style, len(g.Materials))
			}

			// Verify translucent aperture material is present with AlphaBlend & DoubleSided.
			foundAperture := false
			for _, mat := range g.Materials {
				if strings.HasSuffix(mat.Name, "_aperture") {
					foundAperture = true
					if mat.AlphaMode != gltf.AlphaBlend || !mat.DoubleSided {
						t.Fatalf("%s aperture material %q expected AlphaBlend + DoubleSided, got mode=%v doubleSided=%v",
							style, mat.Name, mat.AlphaMode, mat.DoubleSided)
					}
				}
			}
			if !foundAperture {
				t.Fatalf("%s missing aperture material in GLB", style)
			}

			// Validate raw mesh buffers directly via mprgBuild.
			built, _, err := mprgBuild(mprgOptions{
				Style:    style,
				Width:    doc.Width,
				Depth:    doc.Depth,
				Height:   doc.Height,
				Segments: doc.Segments,
				Aperture: doc.Aperture,
				Seed:     doc.Seed,
			})
			if err != nil {
				t.Fatalf("mprgBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: verts=%d indices=%d", style, part.MeshID, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %d mismatched attribute lengths", style, part.MeshID)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %d non-finite position at %d: %+v", style, part.MeshID, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d non-unit normal at %d: %+v (len=%v)", style, part.MeshID, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d non-finite UV at %d: %+v", style, part.MeshID, i, uv)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %d index[%d]=%d out of range [0,%d)", style, part.MeshID, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshPortalRingDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical parameters produce identical bytes.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mprgCommand}, []string{
			"gen", "mesh", "portal",
			"-style", "crystal",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("crystal determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=crystal") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-for-byte deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Aperture=false omits the translucent membrane submesh.
	_, repWithAp, err := mprgBuild(mprgOptions{
		Style: "jumpgate", Width: 6.0, Depth: 2.4, Height: 6.4, Segments: 48, Aperture: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build with aperture: %v", err)
	}
	_, repNoAp, err := mprgBuild(mprgOptions{
		Style: "jumpgate", Width: 6.0, Depth: 2.4, Height: 6.4, Segments: 48, Aperture: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build without aperture: %v", err)
	}
	if repNoAp.Submeshes != repWithAp.Submeshes-1 || repNoAp.Triangles >= repWithAp.Triangles {
		t.Fatalf("expected aperture=false to drop 1 submesh and reduce tris: with=%+v without=%+v", repWithAp, repNoAp)
	}

	// Increasing segments increases triangle count.
	_, repLowSeg, err := mprgBuild(mprgOptions{
		Style: "astrolabe", Width: 6.0, Depth: 2.4, Height: 6.4, Segments: 24, Aperture: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("build low segments: %v", err)
	}
	_, repHighSeg, err := mprgBuild(mprgOptions{
		Style: "astrolabe", Width: 6.0, Depth: 2.4, Height: 6.4, Segments: 72, Aperture: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("build high segments: %v", err)
	}
	if repHighSeg.Triangles <= repLowSeg.Triangles {
		t.Fatalf("expected more segments (%d tris) > fewer segments (%d tris)", repHighSeg.Triangles, repLowSeg.Triangles)
	}
}

func TestMeshPortalRingUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "portal"},
		{"gen", "mesh", "portal", "extra.glb", "-o", outPath},
		{"gen", "mesh", "portal", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "portal", "-width", "0", "-o", outPath},
		{"gen", "mesh", "portal", "-width", "201", "-o", outPath},
		{"gen", "mesh", "portal", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "portal", "-height", "0", "-o", outPath},
		{"gen", "mesh", "portal", "-segments", "15", "-o", outPath},
		{"gen", "mesh", "portal", "-segments", "97", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mprgCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
