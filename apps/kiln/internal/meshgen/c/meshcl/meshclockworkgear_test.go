package meshcl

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

func TestMeshClockworkGearAllStyles(t *testing.T) {
	styles := []struct {
		name      string
		width     string
		depth     string
		height    string
		minVerts  int
		minTris   int
		wantCount int
	}{
		{"train", "2.4", "0.72", "1.85", 2000, 1500, 5},
		{"escapement", "1.9", "0.68", "2.60", 2000, 1500, 5},
		{"planetary", "1.8", "0.60", "2.05", 2000, 1500, 5},
	}

	wantMats := []string{
		"clockwork_burnished_brass",
		"clockwork_aged_bronze",
		"clockwork_machined_steel",
		"clockwork_cast_iron",
		"clockwork_copper_rivet",
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "clockworkgear",
				"-style", tc.name,
				"-width", tc.width,
				"-depth", tc.depth,
				"-height", tc.height,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mckgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices < tc.minVerts || doc.Triangles < tc.minTris ||
				doc.Submeshes != tc.wantCount {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("style %s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			for _, wm := range wantMats {
				found := false
				for _, m := range doc.Materials {
					if m == wm {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("style %s missing material %q in %v", tc.name, wm, doc.Materials)
				}
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: expected %d materials in GLB, got %d", tc.name, doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshClockworkGearIntegrityAndDimensions(t *testing.T) {
	for _, style := range []string{"train", "escapement", "planetary"} {
		built, rep, err := mckgBuild(mckgOptions{
			Style:  style,
			Width:  2.2,
			Depth:  0.70,
			Height: 1.90,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("mckgBuild(%s): %v", style, err)
		}
		if rep.Submeshes != 5 {
			t.Fatalf("style %s: got %d submeshes, want 5", style, rep.Submeshes)
		}

		for _, dr := range built.Drawables {
			for _, p := range dr.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s attribute mismatch: pos=%d norm=%d uv=%d", style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid index count: %d", style, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("style %s part %s out-of-range index %d >= %d", style, p.Material.Name, idx, nPos)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("style %s part %s non-finite vertex %d: %+v", style, p.Material.Name, i, v)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("style %s part %s non-unit normal %d: %+v (len=%v)", style, p.Material.Name, i, n, l)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv %d: %+v", style, p.Material.Name, i, uv)
					}
				}
			}
		}
	}

	// Larger dimensions produce larger bounding box.
	_, repSmall, err := mckgBuild(mckgOptions{Style: "train", Width: 1.4, Depth: 0.5, Height: 1.2, Seed: 3})
	if err != nil {
		t.Fatalf("mckgBuild small: %v", err)
	}
	_, repLarge, err := mckgBuild(mckgOptions{Style: "train", Width: 3.2, Depth: 1.1, Height: 2.6, Seed: 3})
	if err != nil {
		t.Fatalf("mckgBuild large: %v", err)
	}
	if repLarge.BoundsMax[0]-repLarge.BoundsMin[0] <= repSmall.BoundsMax[0]-repSmall.BoundsMin[0] {
		t.Fatalf("expected larger width to widen bounds: small=%v..%v large=%v..%v", repSmall.BoundsMin, repSmall.BoundsMax, repLarge.BoundsMin, repLarge.BoundsMax)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected larger height to raise bounds: small=%.3f large=%.3f", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}

	// Plain text output smoke check.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "clockworkgear", "-style", "planetary", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=planetary") {
		t.Fatalf("plain stdout missing style=planetary: %q", stdout.String())
	}
}

func TestMeshClockworkGearDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	out3 := filepath.Join(dir, "det3.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "clockworkgear",
			"-style", "escapement",
			"-width", "2.1",
			"-depth", "0.75",
			"-height", "2.4",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %d %s", out, code, stderr.String())
		}
	}
	var stdout3, stderr3 bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "clockworkgear",
		"-style", "escapement",
		"-width", "2.1",
		"-depth", "0.75",
		"-height", "2.4",
		"-seed", "100",
		"-o", out3,
	}, nil, &stdout3, &stderr3); code != ExitOK {
		t.Fatalf("run det3 failed: %d %s", code, stderr3.String())
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read det3: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: len1=%d len2=%d", len(b1), len(b2))
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seeds to change gear/pendulum phasing")
	}
}

func TestMeshClockworkGearCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "clockworkgear"},
		{"gen", "mesh", "clockworkgear", "extra.glb", "-o", outPath},
		{"gen", "mesh", "clockworkgear", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "clockworkgear", "-width", "0", "-o", outPath},
		{"gen", "mesh", "clockworkgear", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "clockworkgear", "-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
