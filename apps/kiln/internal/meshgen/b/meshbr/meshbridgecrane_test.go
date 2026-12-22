package meshbr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mbrgcPartCentroid(built *scenemodel.Built, matName string) (cx, cy, cz float64, ok bool) {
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

func mbrgcPartMinY(built *scenemodel.Built, matName string) (float64, bool) {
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

func mbrgcHasMaterial(mats []string, target string) bool {
	for _, m := range mats {
		if m == target {
			return true
		}
	}
	return false
}

func TestMeshBridgeCraneAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"factory", "foundry", "hangar"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bridgecrane",
				"-style", style,
				"-trolley", "0.60",
				"-drop", "0.40",
				"-lit=true",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbridgecrane %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mbrgcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || !doc.HasEmissive || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 8 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 7.0 {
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

			built, _, err := mbrgcBuild(mbrgcOptions{
				Style:    style,
				Material: mbrgcDefaultMaterial,
				Span:     mbrgcDefaultSpan,
				Width:    mbrgcDefaultWidth,
				Height:   mbrgcDefaultHeight,
				Trolley:  0.60,
				Drop:     0.40,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mbrgcBuild %s: %v", style, err)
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
						if !mbrgcFinite(float64(v.X)) || !mbrgcFinite(float64(v.Y)) || !mbrgcFinite(float64(v.Z)) {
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
						if !mbrgcFinite(float64(uv.X)) || !mbrgcFinite(float64(uv.Y)) {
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
	if code := Run([]string{"gen", "mesh", "bridgecrane", "-style", "factory", "-out", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "style=factory") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBridgeCraneTrolleyDropAndLitVariations(t *testing.T) {
	for _, style := range []string{"factory", "foundry", "hangar"} {
		t.Run(style, func(t *testing.T) {
			leftBuilt, leftRep, err := mbrgcBuild(mbrgcOptions{
				Style:    style,
				Material: "auto",
				Span:     mbrgcDefaultSpan,
				Width:    mbrgcDefaultWidth,
				Height:   mbrgcDefaultHeight,
				Trolley:  0.0,
				Drop:     0.0,
				Lit:      true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("left/high/lit build: %v", err)
			}

			rightBuilt, rightRep, err := mbrgcBuild(mbrgcOptions{
				Style:    style,
				Material: "auto",
				Span:     mbrgcDefaultSpan,
				Width:    mbrgcDefaultWidth,
				Height:   mbrgcDefaultHeight,
				Trolley:  1.0,
				Drop:     1.0,
				Lit:      false,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("right/low/unlit build: %v", err)
			}

			// Trolley travel moves wire_rope along +X.
			lx, _, _, okL := mbrgcPartCentroid(leftBuilt, "wire_rope")
			rx, _, _, okR := mbrgcPartCentroid(rightBuilt, "wire_rope")
			if !okL || !okR {
				t.Fatalf("%s missing wire_rope submesh", style)
			}
			if rx <= lx+5.0 {
				t.Fatalf("%s expected trolley=1.0 wire_rope X (%.3f) > trolley=0.0 X (%.3f) + 5.0", style, rx, lx)
			}

			// Drop lowers wire_rope lowest Y.
			highMinY, okH := mbrgcPartMinY(leftBuilt, "wire_rope")
			lowMinY, okLo := mbrgcPartMinY(rightBuilt, "wire_rope")
			if !okH || !okLo {
				t.Fatalf("%s missing wire_rope minY", style)
			}
			if lowMinY >= highMinY-2.0 {
				t.Fatalf("%s expected drop=1.0 to lower wire_rope minY: high=%.3f low=%.3f", style, highMinY, lowMinY)
			}

			// Both configurations remain grounded at y=0 with identical triangle count.
			if math.Abs(leftRep.BoundsMin[1]) > 1e-5 || math.Abs(rightRep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s grounding broken: left=%v right=%v", style, leftRep.BoundsMin, rightRep.BoundsMin)
			}
			if leftRep.Triangles != rightRep.Triangles {
				t.Fatalf("%s expected same triangle count across trolley/drop/lit: %d vs %d", style, leftRep.Triangles, rightRep.Triangles)
			}

			// Lit toggle switches emissive materials.
			if !leftRep.HasEmissive || rightRep.HasEmissive {
				t.Fatalf("%s expected HasEmissive true/false, got %v/%v", style, leftRep.HasEmissive, rightRep.HasEmissive)
			}
			if !mbrgcHasMaterial(leftRep.Materials, "beacon_lit") || !mbrgcHasMaterial(leftRep.Materials, "worklight_lit") {
				t.Fatalf("%s lit=true missing emissive materials: %v", style, leftRep.Materials)
			}
			if !mbrgcHasMaterial(rightRep.Materials, "beacon_off") || !mbrgcHasMaterial(rightRep.Materials, "worklight_off") {
				t.Fatalf("%s lit=false missing unlit materials: %v", style, rightRep.Materials)
			}
		})
	}
}

func TestMeshBridgeCraneMaterialsDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	opts := mbrgcOptions{
		Style:    "foundry",
		Material: "weathered",
		Span:     22.0,
		Width:    5.5,
		Height:   12.0,
		Trolley:  0.35,
		Drop:     0.55,
		Lit:      true,
		Seed:     99,
	}
	repA, err := mbrgcWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write detA: %v", err)
	}
	repB, err := mbrgcWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("write detB: %v", err)
	}
	rawA, _ := os.ReadFile(outA)
	rawB, _ := os.ReadFile(outB)
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLBs")
	}
	if repA.Material != "weathered" || repB.Material != "weathered" {
		t.Fatalf("unexpected resolved material: %q / %q", repA.Material, repB.Material)
	}
	spanExtent := repA.BoundsMax[0] - repA.BoundsMin[0]
	if spanExtent < 22.0 {
		t.Fatalf("expected span extent >= 22.0, got %.3f", spanExtent)
	}

	// Verify all material presets build cleanly.
	for _, preset := range []string{"auto", "yellow", "foundry", "scifi", "weathered", "blue"} {
		_, rep, err := mbrgcBuild(mbrgcOptions{
			Style:    "factory",
			Material: preset,
			Span:     mbrgcDefaultSpan,
			Width:    mbrgcDefaultWidth,
			Height:   mbrgcDefaultHeight,
			Trolley:  0.5,
			Drop:     0.3,
			Lit:      true,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("material preset %q failed: %v", preset, err)
		}
		if preset == "auto" && rep.Material != "yellow" {
			t.Fatalf("expected factory auto material to resolve to yellow, got %q", rep.Material)
		}
		if preset != "auto" && rep.Material != preset {
			t.Fatalf("expected preset %q to stay %q, got %q", preset, preset, rep.Material)
		}
	}
}

func TestMeshBridgeCraneValidationAndHelp(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	// Help flag (-h) must succeed and not be shadowed by any flag.
	var helpOut, helpErr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bridgecrane", "-h"}, nil, &helpOut, &helpErr); code != ExitOK {
		t.Fatalf("expected -h exit %d, got %d (stderr=%s)", ExitOK, code, helpErr.String())
	}

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "bridgecrane"}},
		{"positional_arg", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "extra"}},
		{"bad_style", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-style", "tower"}},
		{"bad_material", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-material", "wood"}},
		{"span_low", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-span", "2.0"}},
		{"width_high", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-width", "50.0"}},
		{"height_low", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-height", "1.0"}},
		{"trolley_oob", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-trolley", "1.5"}},
		{"drop_oob", []string{"gen", "mesh", "bridgecrane", "-out", validOut, "-drop", "-0.1"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(tc.args, "-json"), nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stdout=%s stderr=%s)", tc.name, ExitUsage, code, stdout.String(), stderr.String())
			}
			var env clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("%s: expected valid JSON error envelope, got %v (%s)", tc.name, err, stdout.String())
			}
			if env.OK || env.Command != "gen" || env.Error == "" {
				t.Fatalf("%s: unexpected error envelope: %+v", tc.name, env)
			}
		})
	}
}
