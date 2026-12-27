package meshbe

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshBellStandAllStylesValidAndGrounded(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{"bonsho", []string{"bellstand_bronze", "bellstand_brass", "bellstand_timber", "bellstand_stone", "bellstand_iron", "bellstand_roof", "bellstand_rope", "bellstand_tassel"}},
		{"belfry", []string{"bellstand_bronze", "bellstand_brass", "bellstand_timber", "bellstand_stone", "bellstand_iron", "bellstand_roof", "bellstand_rope", "bellstand_tassel"}},
		{"nautical", []string{"bellstand_bronze", "bellstand_brass", "bellstand_timber", "bellstand_iron", "bellstand_rope", "bellstand_tassel"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mblstBuildScene(mblstOptions{
				Style:  tc.name,
				Width:  2.4,
				Depth:  2.4,
				Height: 3.2,
				Swing:  0.0,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mblstBuildScene(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty mesh: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("%s: expected >= 6 material submeshes, got %d (%v)", tc.name, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded mesh on y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 2.8 {
				t.Fatalf("%s: expected bell stand height >= 2.8m, boundsMax=%v", tc.name, rep.BoundsMax)
			}

			matSet := make(map[string]bool, len(rep.Materials))
			for _, m := range rep.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("%s: missing expected material %q in %v", tc.name, want, rep.Materials)
				}
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", tc.name, part.Material.Name)
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
							tc.name, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s index count %d not divisible by 3", tc.name, part.Material.Name, len(m.Indices))
					}
					for i, p := range m.Positions {
						if !mblstIsFinite(float64(p.X)) || !mblstIsFinite(float64(p.Y)) || !mblstIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite position %v", tc.name, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mblstIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", tc.name, part.Material.Name, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if !mblstIsFinite(float64(uv.X)) || !mblstIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv %d non-finite %v", tc.name, part.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index %d out of range (%d >= %d)", tc.name, part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func mblstMaxPartDeltaZ(a, b *scenemodel.Built, matName string) float64 {
	var posA, posB []float32
	for _, dr := range a.Drawables {
		for _, p := range dr.Parts {
			if p.Material.Name == matName {
				for _, v := range p.Mesh.Positions {
					posA = append(posA, v.Z)
				}
			}
		}
	}
	for _, dr := range b.Drawables {
		for _, p := range dr.Parts {
			if p.Material.Name == matName {
				for _, v := range p.Mesh.Positions {
					posB = append(posB, v.Z)
				}
			}
		}
	}
	n := len(posA)
	if len(posB) < n {
		n = len(posB)
	}
	maxD := 0.0
	for i := 0; i < n; i++ {
		d := math.Abs(float64(posA[i] - posB[i]))
		if d > maxD {
			maxD = d
		}
	}
	return maxD
}

func TestMeshBellStandSwingDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "bellstand_a.glb")
	outB := filepath.Join(dir, "bellstand_b.glb")
	opts := mblstOptions{
		Style:  "bonsho",
		Width:  2.8,
		Depth:  2.6,
		Height: 3.5,
		Swing:  18.5,
		Seed:   777,
	}
	if _, err := mblstWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mblstWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Swinging bell/striker across [-25, 25] degrees visibly displaces geometry in Z
	// while keeping the stand grounded at y = 0 for all styles.
	for _, style := range []string{"bonsho", "belfry", "nautical"} {
		builtZero, repZero, err := mblstBuildScene(mblstOptions{Style: style, Width: 2.4, Depth: 2.4, Height: 3.2, Swing: 0.0, Seed: 3})
		if err != nil {
			t.Fatalf("%s swing=0: %v", style, err)
		}
		builtPos, repPos, err := mblstBuildScene(mblstOptions{Style: style, Width: 2.4, Depth: 2.4, Height: 3.2, Swing: 25.0, Seed: 3})
		if err != nil {
			t.Fatalf("%s swing=25: %v", style, err)
		}
		_, repNeg, err := mblstBuildScene(mblstOptions{Style: style, Width: 2.4, Depth: 2.4, Height: 3.2, Swing: -25.0, Seed: 3})
		if err != nil {
			t.Fatalf("%s swing=-25: %v", style, err)
		}

		if math.Abs(repZero.BoundsMin[1]) > 1e-4 || math.Abs(repPos.BoundsMin[1]) > 1e-4 || math.Abs(repNeg.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected grounded y=0 across swings, got minY=%.4f, %.4f, %.4f",
				style, repZero.BoundsMin[1], repPos.BoundsMin[1], repNeg.BoundsMin[1])
		}

		maxDeltaZ := mblstMaxPartDeltaZ(builtZero, builtPos, "bellstand_bronze")
		if maxDeltaZ < 0.05 {
			t.Fatalf("%s: expected -swing=25 to displace bell geometry in Z, maxDeltaZ=%.4f", style, maxDeltaZ)
		}
		if style == "bonsho" {
			strikerDeltaZ := mblstMaxPartDeltaZ(builtZero, builtPos, "bellstand_rope")
			if strikerDeltaZ < 0.20 {
				t.Fatalf("bonsho: expected -swing=25 to swing striker rope significantly in Z, delta=%.4f", strikerDeltaZ)
			}
		}
	}

	// Custom dimensions expand X, Y, Z bounds proportionally.
	_, repSmall, err := mblstBuildScene(mblstOptions{Style: "belfry", Width: 1.8, Depth: 1.8, Height: 2.4, Swing: 0, Seed: 2})
	if err != nil {
		t.Fatalf("small: %v", err)
	}
	_, repLarge, err := mblstBuildScene(mblstOptions{Style: "belfry", Width: 3.6, Depth: 3.6, Height: 4.8, Swing: 0, Seed: 2})
	if err != nil {
		t.Fatalf("large: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0]-repSmall.BoundsMin[0])+1.0 {
		t.Fatalf("expected larger width to expand X span: small=%v..%v large=%v..%v",
			repSmall.BoundsMin[0], repSmall.BoundsMax[0], repLarge.BoundsMin[0], repLarge.BoundsMax[0])
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]+1.5 {
		t.Fatalf("expected larger height to expand Y max: small=%.2f large=%.2f", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2]-repSmall.BoundsMin[2])+1.0 {
		t.Fatalf("expected larger depth to expand Z span: small=%v..%v large=%v..%v",
			repSmall.BoundsMin[2], repSmall.BoundsMax[2], repLarge.BoundsMin[2], repLarge.BoundsMax[2])
	}
}

func TestMeshBellStandCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBonsho := filepath.Join(dir, "bonsho_pavilion.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mblstCommand}, []string{
		"gen", "mesh", "bell",
		"-style", "bonsho",
		"-width", "2.6",
		"-depth", "2.6",
		"-height", "3.4",
		"-swing", "15",
		"-seed", "11",
		"-json",
		"-o", outBonsho,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bell bonsho exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBonsho ||
		doc.Style != "bonsho" || doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded bell stand, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBonsho)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >= 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for nautical style.
	outNautical := filepath.Join(dir, "nautical_shipbell.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mblstCommand}, []string{
		"gen", "mesh", "bell",
		"-style", "nautical",
		"-swing", "-12.5",
		"-o", outNautical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bell nautical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outNautical) ||
		!strings.Contains(stdout.String(), "style=nautical") ||
		!strings.Contains(stdout.String(), "swing=-12.5deg") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBellStandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bell"},
		{"gen", "mesh", "bell", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bell", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bell", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bell", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "bell", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "bell", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "bell", "-swing", "-26", "-o", outPath},
		{"gen", "mesh", "bell", "-swing", "26", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mblstCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
