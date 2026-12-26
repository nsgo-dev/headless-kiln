package meshbas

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

func TestMeshHoopBallAllStylesAndValidity(t *testing.T) {
	styles := []string{
		"padded-arena",
		"slatted-street",
		"yard",
	}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "basketball",
				"-style", style,
				"-ball",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh basketball %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mhpblResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Ball || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 3.0 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			// Verify style-specific materials are present.
			switch style {
			case "padded-arena":
				if !mhpblContainsString(doc.Materials, "tempered_backboard_glass") ||
					!mhpblContainsString(doc.Materials, "emissive_red_led") ||
					!mhpblContainsString(doc.Materials, "woven_nylon_net") {
					t.Fatalf("arena missing expected materials: %v", doc.Materials)
				}
			case "slatted-street":
				if !mhpblContainsString(doc.Materials, "galvanized_chain_net") ||
					!mhpblContainsString(doc.Materials, "perforated_white_steel") {
					t.Fatalf("street missing expected materials: %v", doc.Materials)
				}
			case "yard":
				if !mhpblContainsString(doc.Materials, "painted_wood_fanboard") ||
					!mhpblContainsString(doc.Materials, "worn_cotton_net") {
					t.Fatalf("yard missing expected materials: %v", doc.Materials)
				}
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

			built, _, err := mhpblBuild(mhpblOptions{
				Style: map[string]string{"padded-arena": "arena", "slatted-street": "street", "yard": "yard"}[style], // the builder has its own names
				Ball:  true,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mhpblBuild %s: %v", style, err)
			}
			mhpblAssertBuiltValid(t, style, built)
		})
	}
}

func TestMeshHoopBallFlagsAndDeterminism(t *testing.T) {
	// 1. -ball=false removes pebbled basketball leather material and reduces vertex count.
	withBall := mhpblDefaultOptions()
	withBall.Style = mhpblStyleArena
	withBall.Ball = true
	_, withBallRep, err := mhpblBuild(withBall)
	if err != nil {
		t.Fatalf("mhpblBuild with ball: %v", err)
	}
	noBall := withBall
	noBall.Ball = false
	_, noBallRep, err := mhpblBuild(noBall)
	if err != nil {
		t.Fatalf("mhpblBuild without ball: %v", err)
	}
	if !mhpblContainsString(withBallRep.Materials, "pebbled_basketball_leather") {
		t.Fatalf("expected basketball material when -ball=true, got %v", withBallRep.Materials)
	}
	if mhpblContainsString(noBallRep.Materials, "pebbled_basketball_leather") {
		t.Fatalf("expected basketball material removed when -ball=false, got %v", noBallRep.Materials)
	}
	if noBallRep.Vertices >= withBallRep.Vertices {
		t.Fatalf("expected -ball=false to reduce vertices: with=%d without=%d", withBallRep.Vertices, noBallRep.Vertices)
	}

	// 2. -lit=false swaps emissive_red_led to unlit_red_led on arena.
	unlitOpts := mhpblDefaultOptions()
	unlitOpts.Style = mhpblStyleArena
	unlitOpts.Lit = false
	_, unlitRep, err := mhpblBuild(unlitOpts)
	if err != nil {
		t.Fatalf("mhpblBuild unlit arena: %v", err)
	}
	if mhpblContainsString(unlitRep.Materials, "emissive_red_led") || !mhpblContainsString(unlitRep.Materials, "unlit_red_led") {
		t.Fatalf("expected unlit LED material swap on arena, got %v", unlitRep.Materials)
	}

	// 3. Custom width, depth, height dimensions.
	customOpts := mhpblDefaultOptions()
	customOpts.Style = mhpblStyleStreet
	customOpts.Width = 1.80
	customOpts.Depth = 2.40
	customOpts.Height = 4.60
	builtCustom, customRep, err := mhpblBuild(customOpts)
	if err != nil {
		t.Fatalf("mhpblBuild custom dims: %v", err)
	}
	mhpblAssertBuiltValid(t, "custom_street", builtCustom)
	if customRep.Width != 1.80 || customRep.Depth != 2.40 || customRep.Height != 4.60 {
		t.Fatalf("unexpected custom report dims: %+v", customRep)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom street not grounded at y=0: boundsMin=%v", customRep.BoundsMin)
	}
	if customRep.BoundsMax[1] < 4.2 {
		t.Fatalf("expected taller bounds for height=4.60, got %v", customRep.BoundsMax)
	}

	// 4. Determinism: identical flags and seed produce byte-identical GLBs.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "basketball", "-style", "padded-arena", "-ball", "-lit", "-seed", "99", "-o", p}, nil, &stdout, &stderr)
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

func TestMeshHoopBallUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "basketball", "-style", "padded-arena"}, "-o"},
		{"bad_style", []string{"gen", "mesh", "basketball", "-o", out, "-style", "beach"}, "-style"},
		{"neg_width", []string{"gen", "mesh", "basketball", "-style", "padded-arena", "-o", out, "-width", "-1"}, "-width"},
		{"neg_depth", []string{"gen", "mesh", "basketball", "-style", "padded-arena", "-o", out, "-depth", "-1"}, "-depth"},
		{"neg_height", []string{"gen", "mesh", "basketball", "-style", "padded-arena", "-o", out, "-height", "-1"}, "-height"},
		{"extra_arg", []string{"gen", "mesh", "basketball", "-style", "padded-arena", "-o", out, "extra"}, "positional"},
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

func mhpblAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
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
			for i, p := range part.Mesh.Positions {
				if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
					math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
					math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s non-finite position at %d: %v", label, part.Material.Name, i, p)
				}
			}
			for i, n := range part.Mesh.Normals {
				if math.IsNaN(float64(n.X)) || math.IsInf(float64(n.X), 0) ||
					math.IsNaN(float64(n.Y)) || math.IsInf(float64(n.Y), 0) ||
					math.IsNaN(float64(n.Z)) || math.IsInf(float64(n.Z), 0) {
					t.Fatalf("%s part %s non-finite normal at %d: %v", label, part.Material.Name, i, n)
				}
				length := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(length-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal at %d: len=%f (%v)", label, part.Material.Name, i, length, n)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV at %d: %v", label, part.Material.Name, i, uv)
				}
			}
		}
	}
}

func mhpblContainsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
