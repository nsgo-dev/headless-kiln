package meshfi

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

func TestMeshFirePitAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name      string
		minSubs   int
		wantMats  []string
		minHeight float64
	}{
		{
			name:      "stone",
			minSubs:   7,
			wantMats:  []string{"flagstone", "capstone", "forged_iron", "charred_timber", "ash_bed", "ember_glow", "flame_core"},
			minHeight: 0.70,
		},
		{
			name:      "viking",
			minSubs:   7,
			wantMats:  []string{"flagstone", "capstone", "forged_iron", "charred_timber", "ash_bed", "ember_glow", "flame_core"},
			minHeight: 0.70,
		},
		{
			name:      "modern",
			minSubs:   6,
			wantMats:  []string{"forged_iron", "corten_steel", "concrete", "lava_rock", "ember_glow", "flame_core"},
			minHeight: 0.50,
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "firepit",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh firepit %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mfptResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubs || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("%s missing expected material %q in %v", tc.name, want, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			w, d, h := mfptDefaultDims(tc.name)
			built, _, err := mfptBuild(mfptOptions{
				Style:  tc.name,
				Width:  w,
				Depth:  d,
				Height: h,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mfptBuild %s: %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshFirePitLitToggleAndDimensions(t *testing.T) {
	for _, style := range []string{"stone", "viking", "modern"} {
		w, d, h := mfptDefaultDims(style)
		_, litRep, err := mfptBuild(mfptOptions{Style: style, Width: w, Depth: d, Height: h, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		_, unlitRep, err := mfptBuild(mfptOptions{Style: style, Width: w, Depth: d, Height: h, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s unlit build: %v", style, err)
		}
		if unlitRep.Triangles >= litRep.Triangles {
			t.Fatalf("%s expected unlit tris (%d) < lit tris (%d)", style, unlitRep.Triangles, litRep.Triangles)
		}
		if unlitRep.Submeshes != litRep.Submeshes-2 {
			t.Fatalf("%s expected unlit submeshes (%d) == lit (%d) - 2", style, unlitRep.Submeshes, litRep.Submeshes)
		}
		for _, m := range unlitRep.Materials {
			if m == "ember_glow" || m == "flame_core" {
				t.Fatalf("%s unlit should not contain emissive material %q", style, m)
			}
		}
	}

	// Custom dimensions expand bounds proportionally.
	_, baseRep, err := mfptBuild(mfptOptions{Style: "viking", Width: 2.0, Depth: 1.0, Height: 0.35, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("base viking: %v", err)
	}
	_, wideRep, err := mfptBuild(mfptOptions{Style: "viking", Width: 4.0, Depth: 1.8, Height: 0.60, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("wide viking: %v", err)
	}
	baseSpanX := baseRep.BoundsMax[0] - baseRep.BoundsMin[0]
	wideSpanX := wideRep.BoundsMax[0] - wideRep.BoundsMin[0]
	if wideSpanX <= baseSpanX*1.5 {
		t.Fatalf("expected wider viking pit: base=%.3f wide=%.3f", baseSpanX, wideSpanX)
	}
	if wideRep.BoundsMax[1] <= baseRep.BoundsMax[1] {
		t.Fatalf("expected taller viking pit: base=%.3f wide=%.3f", baseRep.BoundsMax[1], wideRep.BoundsMax[1])
	}
}

func TestMeshFirePitDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mfptOptions{Style: "modern", Width: 1.6, Depth: 1.6, Height: 0.48, Lit: true, Seed: 99}
	if _, err := mfptWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mfptWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	opts.Seed = 100
	if _, err := mfptWriteGLB(outC, opts); err != nil {
		t.Fatalf("write C: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB for different seed")
	}
}

func TestMeshFirePitUsageErrorsAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "firepit"}},
		{"bad_style", []string{"gen", "mesh", "firepit", "-o", filepath.Join(dir, "x.glb"), "-style", "volcano"}},
		{"neg_width", []string{"gen", "mesh", "firepit", "-o", filepath.Join(dir, "x.glb"), "-width", "-1"}},
		{"small_depth", []string{"gen", "mesh", "firepit", "-o", filepath.Join(dir, "x.glb"), "-depth", "0.05"}},
		{"huge_height", []string{"gen", "mesh", "firepit", "-o", filepath.Join(dir, "x.glb"), "-height", "99"}},
		{"extra_arg", []string{"gen", "mesh", "firepit", "-o", filepath.Join(dir, "x.glb"), "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s expected ExitUsage, got %d (stderr=%s)", tc.name, code, stderr.String())
			}
		})
	}

	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "firepit", "-o", outPath, "-style", "stone", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=stone") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %s", stdout.String())
	}
}
