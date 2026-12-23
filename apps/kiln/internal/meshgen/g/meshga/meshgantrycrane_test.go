package meshga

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
)

func mgntcPartCentroid(built *scenemodel.Built, matName string) (cx, cy, cz float64, ok bool) {
	var sx, sy, sz float64
	var count int
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			if part.Material.Name != matName {
				continue
			}
			for _, v := range part.Mesh.Positions {
				sx += float64(v.X)
				sy += float64(v.Y)
				sz += float64(v.Z)
				count++
			}
		}
	}
	if count == 0 {
		return 0, 0, 0, false
	}
	n := float64(count)
	return sx / n, sy / n, sz / n, true
}

func mgntcPartMinY(built *scenemodel.Built, matName string) (float64, bool) {
	minY := math.Inf(1)
	found := false
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			if part.Material.Name != matName {
				continue
			}
			for _, v := range part.Mesh.Positions {
				if float64(v.Y) < minY {
					minY = float64(v.Y)
					found = true
				}
			}
		}
	}
	return minY, found
}

func TestMeshGantryCraneAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"seaport", "rtg", "factory"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			// gen mesh harborcrane -preset seaport and yard-rtg run the seaport and rtg styles; its tests check them through the command line.
			if style == "factory" {
				outPath := filepath.Join(dir, style+".glb")
				var stdout, stderr bytes.Buffer
				code := Run([]string{
					"gen", "mesh", "gantrycrane",
					"-style", style,
					"-trolley", "0.60",
					"-hoist", "0.40",
					"-lit=true",
					"-seed", "42",
					"-json",
					"-o", outPath,
				}, nil, &stdout, &stderr)
				if code != ExitOK {
					t.Fatalf("gen mesh gantrycrane %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
				}

				var doc mgntcResult
				if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
					t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
				}
				if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
					doc.Style != style || !doc.Lit || doc.Seed != 42 {
					t.Fatalf("unexpected doc for %s: %+v", style, doc)
				}
				if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
					t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
						style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
				}
				if math.Abs(doc.BoundsMin[1]) > 1e-5 {
					t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
				}
				if doc.BoundsMax[1] < 20.0 {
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
			}

			built, _, err := mgntcBuild(mgntcOptions{
				Style:   style,
				Width:   mgntcDefaultWidth,
				Depth:   mgntcDefaultDepth,
				Height:  mgntcDefaultHeight,
				Trolley: 0.60,
				Hoist:   0.40,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mgntcBuild %s: %v", style, err)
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
						if !mgntcFinite(float64(v.X)) || !mgntcFinite(float64(v.Y)) || !mgntcFinite(float64(v.Z)) {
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
						if !mgntcFinite(float64(uv.X)) || !mgntcFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s has non-finite uv %v", style, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}

	// Plain-text CLI summary output check.
	plainOut := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "gantrycrane", "-style", "factory", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "style=factory") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGantryCraneTrolleyHoistAndLitVariations(t *testing.T) {
	for _, style := range []string{"seaport", "rtg", "factory"} {
		t.Run(style, func(t *testing.T) {
			leftBuilt, leftRep, err := mgntcBuild(mgntcOptions{
				Style:   style,
				Width:   mgntcDefaultWidth,
				Depth:   mgntcDefaultDepth,
				Height:  mgntcDefaultHeight,
				Trolley: 0.0,
				Hoist:   0.0,
				Lit:     true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("left/high/lit build: %v", err)
			}

			rightBuilt, rightRep, err := mgntcBuild(mgntcOptions{
				Style:   style,
				Width:   mgntcDefaultWidth,
				Depth:   mgntcDefaultDepth,
				Height:  mgntcDefaultHeight,
				Trolley: 1.0,
				Hoist:   1.0,
				Lit:     false,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("right/low/unlit build: %v", err)
			}

			// Trolley shift moves operator cab along +X.
			lx, _, _, okL := mgntcPartCentroid(leftBuilt, "cab_glass")
			rx, _, _, okR := mgntcPartCentroid(rightBuilt, "cab_glass")
			if !okL || !okR {
				t.Fatalf("%s missing cab_glass submesh", style)
			}
			if rx <= lx+4.0 {
				t.Fatalf("%s expected trolley=1.0 cab X (%.3f) > trolley=0.0 cab X (%.3f) + 4.0", style, rx, lx)
			}

			// Both configurations stay grounded at y=0 and preserve triangle count.
			if math.Abs(leftRep.BoundsMin[1]) > 1e-5 || math.Abs(rightRep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s grounding broken: left=%v right=%v", style, leftRep.BoundsMin, rightRep.BoundsMin)
			}
			if leftRep.Triangles != rightRep.Triangles {
				t.Fatalf("%s expected same triangle count across trolley/hoist/lit: %d vs %d", style, leftRep.Triangles, rightRep.Triangles)
			}

			// Hoist drop lowers the hazard-striped spreader/hook assembly (centroid of hazard_black drops).
			_, highY, _, okH := mgntcPartCentroid(leftBuilt, "hazard_black")
			_, lowY, _, okLo := mgntcPartCentroid(rightBuilt, "hazard_black")
			if !okH || !okLo {
				t.Fatalf("%s missing hazard_black submesh", style)
			}
			if lowY >= highY-0.5 {
				t.Fatalf("%s expected hoist=1.0 to lower hazard_black centroid: high=%.3f low=%.3f", style, highY, lowY)
			}

			// Lit toggle switches emissive beacon/floodlight materials.
			hasMat := func(mats []string, target string) bool {
				for _, m := range mats {
					if m == target {
						return true
					}
				}
				return false
			}
			if !hasMat(leftRep.Materials, "beacon_red_lit") || !hasMat(leftRep.Materials, "flood_lit") {
				t.Fatalf("%s lit=true missing emissive materials: %v", style, leftRep.Materials)
			}
			if !hasMat(rightRep.Materials, "beacon_red_off") || !hasMat(rightRep.Materials, "flood_off") {
				t.Fatalf("%s lit=false missing unlit materials: %v", style, rightRep.Materials)
			}
			if _, ok := mgntcPartMinY(rightBuilt, "beacon_red_off"); !ok {
				t.Fatalf("%s expected beacon_red_off geometry", style)
			}
		})
	}
}

func TestMeshGantryCraneDeterministicGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mgntcOptions{
		Style:   "seaport",
		Width:   20.0,
		Depth:   15.0,
		Height:  32.0,
		Trolley: 0.72,
		Hoist:   0.45,
		Lit:     true,
		Seed:    99,
	}
	if _, err := mgntcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgntcWriteGLB(outB, opts); err != nil {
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

func TestMeshGantryCraneUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "gantrycrane"}, "needs -o"},
		{"bad_style", []string{"gen", "mesh", "gantrycrane", "-o", out, "-style", "tower"}, "-style must be"},
		{"moved_seaport", []string{"gen", "mesh", "gantrycrane", "-o", out, "-style", "seaport"}, "kiln gen mesh harborcrane -preset seaport"},
		{"moved_rtg", []string{"gen", "mesh", "gantrycrane", "-o", out, "-style", "rtg"}, "kiln gen mesh harborcrane -preset yard-rtg"},
		{"bad_width_low", []string{"gen", "mesh", "gantrycrane", "-o", out, "-width", "2.0"}, "-width must be"},
		{"bad_width_high", []string{"gen", "mesh", "gantrycrane", "-o", out, "-width", "100.0"}, "-width must be"},
		{"bad_depth_low", []string{"gen", "mesh", "gantrycrane", "-o", out, "-depth", "1.0"}, "-depth must be"},
		{"bad_height_low", []string{"gen", "mesh", "gantrycrane", "-o", out, "-height", "2.0"}, "-height must be"},
		{"bad_trolley_low", []string{"gen", "mesh", "gantrycrane", "-o", out, "-trolley", "-0.1"}, "-trolley must be"},
		{"bad_trolley_high", []string{"gen", "mesh", "gantrycrane", "-o", out, "-trolley", "1.2"}, "-trolley must be"},
		{"bad_hoist_low", []string{"gen", "mesh", "gantrycrane", "-o", out, "-hoist", "-0.2"}, "-hoist must be"},
		{"bad_hoist_high", []string{"gen", "mesh", "gantrycrane", "-o", out, "-hoist", "1.5"}, "-hoist must be"},
		{"extra_pos", []string{"gen", "mesh", "gantrycrane", "-o", out, "extra"}, "no positional arguments"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage for %s, got %d (stderr=%q)", tc.name, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}
