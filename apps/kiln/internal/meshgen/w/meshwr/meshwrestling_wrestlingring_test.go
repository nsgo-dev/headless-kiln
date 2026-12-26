package meshwr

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

func TestMeshWrestlingRingAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style     string
		wantRopes int
		minMats   int
	}{
		{"broadcast-pro", 3, 9},
		{"boxing", 4, 12},
		{"lucha", 3, 10},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "wrestling",
				"-style", tc.style,
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh wrestling %s exit %d: stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mwstrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.style || doc.Ropes != tc.wantRopes || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.style, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !mwstrContainsString(doc.Materials, "emissive_ring_led") {
				t.Fatalf("%s expected emissive_ring_led when -lit=true, got %v", tc.style, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 2.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mwstrBuild(mwstrOptions{
				Style: map[string]string{"broadcast-pro": "pro", "boxing": "boxing", "lucha": "lucha"}[tc.style], // the builder has its own names
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mwstrBuild %s: %v", tc.style, err)
			}
			mwstrAssertBuiltValid(t, tc.style, built)
		})
	}
}

func TestMeshWrestlingRingFlagsAndDeterminism(t *testing.T) {
	// 1. -lit=false switches emissive_ring_led to unlit_ring_led across all styles.
	for _, style := range []string{mwstrStylePro, mwstrStyleBoxing, mwstrStyleLucha} {
		opts := mwstrDefaultOptions()
		opts.Style = style
		opts.Lit = false
		_, rep, err := mwstrBuild(opts)
		if err != nil {
			t.Fatalf("mwstrBuild unlit %s: %v", style, err)
		}
		if mwstrContainsString(rep.Materials, "emissive_ring_led") || !mwstrContainsString(rep.Materials, "unlit_ring_led") {
			t.Fatalf("%s expected unlit material swap, got %v", style, rep.Materials)
		}
	}

	// 2. Custom width, depth, height dimensions scale the ring properly while remaining grounded.
	customOpts := mwstrDefaultOptions()
	customOpts.Style = mwstrStylePro
	customOpts.Width = 7.4
	customOpts.Depth = 7.0
	customOpts.Height = 3.1
	built, customRep, err := mwstrBuild(customOpts)
	if err != nil {
		t.Fatalf("mwstrBuild custom dims: %v", err)
	}
	mwstrAssertBuiltValid(t, "custom", built)
	if customRep.Width != 7.4 || customRep.Depth != 7.0 || customRep.Height != 3.1 {
		t.Fatalf("unexpected custom report dims: %+v", customRep)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom ring not grounded at y=0: boundsMin=%v", customRep.BoundsMin)
	}
	if customRep.BoundsMax[1] < 2.95 {
		t.Fatalf("expected taller bounds for height=3.1, got %v", customRep.BoundsMax)
	}

	// 3. Boxing style includes brass ring-bell table and hardwood stools/plinths.
	boxOpts := mwstrDefaultOptions()
	boxOpts.Style = mwstrStyleBoxing
	_, boxRep, err := mwstrBuild(boxOpts)
	if err != nil {
		t.Fatalf("mwstrBuild boxing: %v", err)
	}
	if !mwstrContainsString(boxRep.Materials, "polished_ring_brass") || !mwstrContainsString(boxRep.Materials, "ringside_hardwood") {
		t.Fatalf("expected boxing ring to include brass bell and hardwood props, got %v", boxRep.Materials)
	}

	// 4. Byte-for-byte determinism for identical flags and seed.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "wrestling", "-style", "lucha", "-lit=true", "-seed", "99", "-o", p}, nil, &stdout, &stderr)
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

func TestMeshWrestlingRingUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "wrestling", "-style", "broadcast-pro"}, "-o"},
		{"bad_style", []string{"gen", "mesh", "wrestling", "-o", out, "-style", "unknown"}, "-style"},
		{"neg_width", []string{"gen", "mesh", "wrestling", "-style", "broadcast-pro", "-o", out, "-width", "-1"}, "-width"},
		{"neg_depth", []string{"gen", "mesh", "wrestling", "-style", "broadcast-pro", "-o", out, "-depth", "-1"}, "-depth"},
		{"neg_height", []string{"gen", "mesh", "wrestling", "-style", "broadcast-pro", "-o", out, "-height", "-1"}, "-height"},
		{"extra_arg", []string{"gen", "mesh", "wrestling", "-style", "broadcast-pro", "-o", out, "extra"}, "positional"},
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

func mwstrAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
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

func mwstrContainsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
