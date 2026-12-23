package meshch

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

func TestMeshChairliftAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style     string
		seats     int
		width     string
		wantMats  int
		hasBubble bool
	}{
		{style: "quad", seats: 4, width: "2.4", wantMats: 5, hasBubble: false},
		{style: "bubble", seats: 6, width: "3.4", wantMats: 6, hasBubble: true},
		{style: "vintage", seats: 2, width: "1.4", wantMats: 5, hasBubble: false},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, "chairlift-"+tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "chairlift",
				"-style", tc.style,
				"-width", tc.width,
				"-depth", "1.3",
				"-height", "3.5",
				"-seats", string(rune('0' + tc.seats)),
				"-bar=true",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh chairlift %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mchlfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.style || doc.Seats != tc.seats || !doc.Bar {
				t.Fatalf("unexpected report header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != tc.wantMats || len(doc.Materials) != tc.wantMats {
				t.Fatalf("expected %d-material chairlift mesh for %s, got verts=%d tris=%d submeshes=%d mats=%v",
					tc.wantMats, tc.style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("%s invalid bounds: min=%v max=%v", tc.style, doc.BoundsMin, doc.BoundsMax)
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
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != tc.wantMats {
				t.Fatalf("%s expected %d materials in GLB, got %d", tc.style, tc.wantMats, len(g.Materials))
			}

			foundBubble := false
			for _, mat := range g.Materials {
				if strings.Contains(mat.Name, "polycarbonate") {
					foundBubble = true
					if mat.AlphaMode != gltf.AlphaBlend || !mat.DoubleSided {
						t.Fatalf("%s bubble material %q expected AlphaBlend + DoubleSided, got mode=%v doubleSided=%v",
							tc.style, mat.Name, mat.AlphaMode, mat.DoubleSided)
					}
				}
			}
			if foundBubble != tc.hasBubble {
				t.Fatalf("%s hasBubble=%v, foundBubble=%v", tc.style, tc.hasBubble, foundBubble)
			}

			// Validate raw mesh buffers directly via mchlfBuild.
			built, _, err := mchlfBuild(mchlfOptions{
				Style:  tc.style,
				Width:  doc.Width,
				Depth:  doc.Depth,
				Height: doc.Height,
				Seats:  doc.Seats,
				Bar:    doc.Bar,
				Seed:   doc.Seed,
			})
			if err != nil {
				t.Fatalf("mchlfBuild(%s): %v", tc.style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: verts=%d indices=%d", tc.style, part.MeshID, nVerts, len(part.Mesh.Indices))
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %d mismatched attribute lengths", tc.style, part.MeshID)
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %d non-finite position at %d: %+v", tc.style, part.MeshID, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %d non-unit normal at %d: %+v (len=%v)", tc.style, part.MeshID, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d non-finite UV at %d: %+v", tc.style, part.MeshID, i, uv)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("%s part %d index[%d]=%d out of range [0,%d)", tc.style, part.MeshID, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshChairliftDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "chairlift",
			"-style", "bubble",
			"-seats", "6",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("bubble determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=bubble") || !strings.Contains(stdout.String(), "seats=6") || !strings.Contains(stdout.String(), out) {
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

	// Seat count variation: 6 seats produces more triangles than 2 seats.
	_, rep2, err := mchlfBuild(mchlfOptions{
		Style: "quad", Width: 2.0, Depth: 1.25, Height: 3.4, Seats: 2, Bar: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build 2-seat quad: %v", err)
	}
	_, rep6, err := mchlfBuild(mchlfOptions{
		Style: "quad", Width: 3.2, Depth: 1.25, Height: 3.4, Seats: 6, Bar: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build 6-seat quad: %v", err)
	}
	if rep6.Triangles <= rep2.Triangles {
		t.Fatalf("expected 6-seat quad to have more triangles than 2-seat (%d vs %d)", rep6.Triangles, rep2.Triangles)
	}

	// Bar variation: bar=false raises restraint bar & footrests, shifting bounding box height/depth while staying grounded.
	_, repBarDown, err := mchlfBuild(mchlfOptions{
		Style: "quad", Width: 2.4, Depth: 1.25, Height: 3.4, Seats: 4, Bar: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build bar=true: %v", err)
	}
	_, repBarUp, err := mchlfBuild(mchlfOptions{
		Style: "quad", Width: 2.4, Depth: 1.25, Height: 3.4, Seats: 4, Bar: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build bar=false: %v", err)
	}
	if math.Abs(repBarUp.BoundsMin[1]) > 1e-5 {
		t.Fatalf("bar=false should still be grounded at Y=0, got %v", repBarUp.BoundsMin)
	}
	if math.Abs(repBarDown.BoundsMax[1]-repBarUp.BoundsMax[1]) < 0.1 {
		t.Fatalf("expected raising bar to change overall grounded height significantly (down=%.3f vs up=%.3f)",
			repBarDown.BoundsMax[1], repBarUp.BoundsMax[1])
	}
}

func TestMeshChairliftCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chairlift"},
		{"gen", "mesh", "chairlift", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chairlift", "-style", "gondola", "-o", outPath},
		{"gen", "mesh", "chairlift", "-width", "0", "-o", outPath},
		{"gen", "mesh", "chairlift", "-width", "101", "-o", outPath},
		{"gen", "mesh", "chairlift", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "chairlift", "-height", "0", "-o", outPath},
		{"gen", "mesh", "chairlift", "-seats", "1", "-o", outPath},
		{"gen", "mesh", "chairlift", "-seats", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
