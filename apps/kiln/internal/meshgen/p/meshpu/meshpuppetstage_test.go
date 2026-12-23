package meshpu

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

func TestMeshPuppetStageAllStylesAndValidity(t *testing.T) {
	styles := []string{
		mppsStylePunch,
		mppsStyleMarionette,
		mppsStyleKamishibai,
	}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "puppetstage",
				"-style", style,
				"-curtain", "0.7",
				"-lit",
				"-props",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh puppetstage %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mppsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Lit || !doc.Props || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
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

			// Verify geometry validity directly via builder.
			built, _, err := mppsBuild(mppsOptions{
				Style:   style,
				Curtain: 0.7,
				Lit:     true,
				Props:   true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mppsBuild %s: %v", style, err)
			}
			mppsAssertBuiltValid(t, style, built)
		})
	}
}

func TestMeshPuppetStageFlagsAndDeterminism(t *testing.T) {
	// 1. Curtain opening changes geometry for punch (adds tiebacks & shifts velvet) and kamishibai (swings doors).
	closedPunch := mppsDefaultOptions()
	closedPunch.Style = mppsStylePunch
	closedPunch.Curtain = 0.0
	_, closedPunchRep, err := mppsBuild(closedPunch)
	if err != nil {
		t.Fatalf("mppsBuild closed punch: %v", err)
	}
	openPunch := closedPunch
	openPunch.Curtain = 1.0
	_, openPunchRep, err := mppsBuild(openPunch)
	if err != nil {
		t.Fatalf("mppsBuild open punch: %v", err)
	}
	if openPunchRep.Vertices <= closedPunchRep.Vertices {
		t.Fatalf("expected open punch curtains to add tieback geometry: closed=%d open=%d", closedPunchRep.Vertices, openPunchRep.Vertices)
	}

	closedKami := mppsDefaultOptions()
	closedKami.Style = mppsStyleKamishibai
	closedKami.Curtain = 0.0
	_, closedKamiRep, err := mppsBuild(closedKami)
	if err != nil {
		t.Fatalf("mppsBuild closed kamishibai: %v", err)
	}
	openKami := closedKami
	openKami.Curtain = 1.0
	_, openKamiRep, err := mppsBuild(openKami)
	if err != nil {
		t.Fatalf("mppsBuild open kamishibai: %v", err)
	}
	if openKamiRep.BoundsMax[2] <= closedKamiRep.BoundsMax[2]+0.05 {
		t.Fatalf("expected open kamishibai doors to swing forward: closed maxZ=%.4f open maxZ=%.4f", closedKamiRep.BoundsMax[2], openKamiRep.BoundsMax[2])
	}

	// 2. -lit=false switches from emissive_footlight to unlit_footlight_glass.
	unlitOpts := mppsDefaultOptions()
	unlitOpts.Style = mppsStyleMarionette
	unlitOpts.Lit = false
	_, unlitRep, err := mppsBuild(unlitOpts)
	if err != nil {
		t.Fatalf("mppsBuild unlit: %v", err)
	}
	if mppsContainsString(unlitRep.Materials, "emissive_footlight") || !mppsContainsString(unlitRep.Materials, "unlit_footlight_glass") {
		t.Fatalf("expected unlit material swap, got %v", unlitRep.Materials)
	}

	// 3. -props=false reduces vertices cleanly.
	withProps := mppsDefaultOptions()
	withProps.Style = mppsStyleMarionette
	withProps.Props = true
	_, withPropsRep, err := mppsBuild(withProps)
	if err != nil {
		t.Fatalf("mppsBuild with props: %v", err)
	}
	noProps := withProps
	noProps.Props = false
	_, noPropsRep, err := mppsBuild(noProps)
	if err != nil {
		t.Fatalf("mppsBuild no props: %v", err)
	}
	if noPropsRep.Vertices >= withPropsRep.Vertices {
		t.Fatalf("expected -props=false to reduce vertices: with=%d without=%d", withPropsRep.Vertices, noPropsRep.Vertices)
	}

	// 4. Custom width, depth, height dimensions.
	customOpts := mppsDefaultOptions()
	customOpts.Style = mppsStylePunch
	customOpts.Width = 2.0
	customOpts.Depth = 1.4
	customOpts.Height = 3.0
	_, customRep, err := mppsBuild(customOpts)
	if err != nil {
		t.Fatalf("mppsBuild custom dims: %v", err)
	}
	if customRep.Width != 2.0 || customRep.Depth != 1.4 || customRep.Height != 3.0 {
		t.Fatalf("unexpected custom report dims: %+v", customRep)
	}
	if customRep.BoundsMax[1] < 2.6 {
		t.Fatalf("expected taller bounds for height=3.0, got %v", customRep.BoundsMax)
	}

	// 5. Determinism: identical flags and seed produce byte-identical GLBs.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "puppetstage", "-style", "marionette", "-curtain", "0.5", "-seed", "99", "-o", p}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}
}

func TestMeshPuppetStageUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "puppetstage"}, "-o"},
		{"bad_style", []string{"gen", "mesh", "puppetstage", "-o", out, "-style", "opera"}, "-style"},
		{"bad_curtain_high", []string{"gen", "mesh", "puppetstage", "-o", out, "-curtain", "1.5"}, "-curtain"},
		{"bad_curtain_low", []string{"gen", "mesh", "puppetstage", "-o", out, "-curtain", "-0.1"}, "-curtain"},
		{"neg_width", []string{"gen", "mesh", "puppetstage", "-o", out, "-width", "-1"}, "-width"},
		{"neg_depth", []string{"gen", "mesh", "puppetstage", "-o", out, "-depth", "-1"}, "-depth"},
		{"neg_height", []string{"gen", "mesh", "puppetstage", "-o", out, "-height", "-1"}, "-height"},
		{"extra_arg", []string{"gen", "mesh", "puppetstage", "-o", out, "extra"}, "positional"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: expected stderr to contain %q, got %q", tc.name, tc.want, stderr.String())
			}
		})
	}
}

func mppsAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: expected non-empty built scene", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if nVerts == 0 || len(part.Mesh.Indices) == 0 {
				t.Fatalf("%s part %s has empty mesh", label, part.Material.Name)
			}
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch: pos=%d nrm=%d uv=%d",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3: %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
		}
	}
}

func mppsContainsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
