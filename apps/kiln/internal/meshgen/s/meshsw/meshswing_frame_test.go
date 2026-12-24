package meshsw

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

// mswfrTestStyles maps the builder's style names to the swing -style values that run them.
var mswfrTestStyles = map[string]string{"park": "steel-aframe", "porch": "porch-arbor", "tire": "tire-stand"}

func TestMeshSwingFrameAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"park", "porch", "tire"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mswfrBuildScene(mswfrOptions{
				style:  style,
				width:  3.2,
				depth:  2.0,
				height: 2.5,
				seats:  2,
				swing:  12.0,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mswfrBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 || rep.Materials != rep.Submeshes {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 2.2 {
				t.Fatalf("%s: expected realistic frame height, got BoundsMax=%v", style, rep.BoundsMax)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						style, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
					u := uvs[i]
					if math.IsNaN(float64(u.X)) || math.IsInf(float64(u.X), 0) ||
						math.IsNaN(float64(u.Y)) || math.IsInf(float64(u.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, u)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, k, len(pos))
					}
				}
			}
		})
	}
}

func TestMeshSwingFrameSeatsSwingAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mswfrOptions{
		style:  "park",
		width:  3.6,
		depth:  2.2,
		height: 2.6,
		seats:  3,
		swing:  15.0,
		seed:   99,
	}
	if _, err := mswfrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mswfrWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Verify GLB parses cleanly via gltf.Load.
	if g, err := gltf.Load(bytesA, nil); err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	} else if len(g.Materials) < 4 {
		t.Fatalf("expected >=4 materials in GLB, got %d", len(g.Materials))
	}

	// Seats 1..4 monotonically increase triangle count for park style.
	prevTris := 0
	for seats := mswfrMinSeats; seats <= mswfrMaxSeats; seats++ {
		_, rep, err := mswfrBuildScene(mswfrOptions{
			style:  "park",
			width:  4.0,
			depth:  2.0,
			height: 2.5,
			seats:  seats,
			swing:  0,
			seed:   7,
		})
		if err != nil {
			t.Fatalf("seats=%d: %v", seats, err)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("expected triangles to increase with seats=%d: prev=%d cur=%d", seats, prevTris, rep.Triangles)
		}
		prevTris = rep.Triangles
	}

	// Swing deflection shifts the rubber tire / seat center in +Z vs -Z.
	mswfrMeanRubberZ := func(style string, swing float64) float64 {
		built, _, err := mswfrBuildScene(mswfrOptions{
			style:  style,
			width:  3.2,
			depth:  2.0,
			height: 2.5,
			seats:  1,
			swing:  swing,
			seed:   5,
		})
		if err != nil {
			t.Fatalf("style=%s swing=%v: %v", style, swing, err)
		}
		for _, part := range built.Drawables[0].Parts {
			if part.Material.Name == "swing_rubber_belt" || part.Material.Name == "swing_cushion_fabric" {
				sumZ := 0.0
				for _, p := range part.Mesh.Positions {
					sumZ += float64(p.Z)
				}
				return sumZ / float64(len(part.Mesh.Positions))
			}
		}
		t.Fatalf("expected seat/tire material in %s", style)
		return 0
	}

	for _, style := range []string{"park", "porch", "tire"} {
		zNeg := mswfrMeanRubberZ(style, -25)
		zZero := mswfrMeanRubberZ(style, 0)
		zPos := mswfrMeanRubberZ(style, 25)
		if !(zNeg < zZero-0.25 && zPos > zZero+0.25) {
			t.Fatalf("%s: expected swing deflection to shift seat Z: neg=%.3f zero=%.3f pos=%.3f", style, zNeg, zZero, zPos)
		}
	}
}

func TestMeshSwingFrameCLIOperations(t *testing.T) {
	dir := t.TempDir()

	for _, tc := range []struct {
		name  string
		style string
		extra []string
	}{
		{"park", "park", []string{"-seats", "3", "-swing-angle", "10"}},
		{"porch", "porch", []string{"-swing-angle", "-15"}},
		{"tire", "tire", []string{"-swing-angle", "20"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			args := append([]string{
				"gen", "mesh", "swing",
				"-style", mswfrTestStyles[tc.style],
				"-width", "3.4",
				"-depth", "2.1",
				"-height", "2.6",
				"-seed", "11",
				"-json",
				"-o", outPath,
			}, tc.extra...)

			var stdout, stderr bytes.Buffer
			if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh swing %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mswfrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.style || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Materials < 4 {
				t.Fatalf("unexpected json result: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", outPath, err)
			}
			if len(g.Materials) != doc.Materials {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Materials, len(g.Materials))
			}
		})
	}
}

func TestMeshSwingFrameCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "swing", "-style", "steel-aframe"}, "needs -o"},
		{"positional_arg", []string{"gen", "mesh", "swing", "-style", "steel-aframe", "-o", out, "extra"}, "no positional"},
		{"bad_style", []string{"gen", "mesh", "swing", "-o", out, "-style", "hammock"}, "-style must be"},
		{"frame_color", []string{"gen", "mesh", "swing", "-style", "porch-arbor", "-o", out, "-frame-color", "#223344"}, "does not apply"},
		{"seed_on_swing_style", []string{"gen", "mesh", "swing", "-style", "park", "-o", out, "-seed", "3"}, "does not apply"},
		{"depth_on_swing_style", []string{"gen", "mesh", "swing", "-style", "slide", "-o", out, "-depth", "2"}, "does not apply"},
		{"bad_width", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-width", "0"}, "-width must be"},
		{"bad_depth", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-depth", "-1"}, "-depth must be"},
		{"bad_height", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-height", "0"}, "-height must be"},
		{"seats_low", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-seats", "0"}, "-seats must be"},
		{"seats_high", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-seats", "5"}, "-seats must be"},
		{"swing_low", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-swing-angle", "-35"}, "-swing-angle must be"},
		{"swing_high", []string{"gen", "mesh", "swing", "-style", "tire-stand", "-o", out, "-swing-angle", "45"}, "-swing-angle must be"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%q)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: expected stderr containing %q, got %q", tc.name, tc.want, stderr.String())
			}
		})
	}
}
