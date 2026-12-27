package meshfl

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshWarBannerAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "heraldic", minMats: 7},
		{name: "tribal", minMats: 8},
		{name: "samurai", minMats: 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwbnCommand}, []string{
				"gen", "mesh", "flag",
				"-style", tc.name,
				"-width", "1.2",
				"-depth", "0.6",
				"-height", "3.2",
				"-wave", "0.5",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh flag %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwbnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] < 2.9 || doc.BoundsMax[1] > 3.6 {
				t.Fatalf("style %s unexpected height: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d glb materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			built, _, err := mwbnBuild(mwbnOptions{
				Style:  tc.name,
				Width:  1.2,
				Depth:  0.6,
				Height: 3.2,
				Wind:   0.5,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mwbnBuild(%s): %v", tc.name, err)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style %s part %s attribute length mismatch", tc.name, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d: %v", tc.name, part.Material.Name, i, p)
					}
				}
				for i, n := range m.Normals {
					mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
						t.Fatalf("style %s part %s non-unit normal at %d (mag=%v): %v", tc.name, part.Material.Name, i, mag, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite uv at %d: %v", tc.name, part.Material.Name, i, uv)
					}
				}
				nVerts := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("style %s part %s index[%d]=%d >= %d", tc.name, part.Material.Name, i, idx, nVerts)
					}
				}
			}
		})
	}
}

func TestMeshWarBannerDimensionsAndWind(t *testing.T) {
	_, smallRep, err := mwbnBuild(mwbnOptions{
		Style:  "heraldic",
		Width:  0.8,
		Depth:  0.4,
		Height: 2.0,
		Wind:   0.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("small heraldic: %v", err)
	}
	_, tallRep, err := mwbnBuild(mwbnOptions{
		Style:  "heraldic",
		Width:  1.8,
		Depth:  0.9,
		Height: 4.5,
		Wind:   0.9,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("tall heraldic: %v", err)
	}
	if tallRep.BoundsMax[1] <= smallRep.BoundsMax[1]+2.0 {
		t.Fatalf("expected taller height to increase boundsMax Y: small=%v tall=%v", smallRep.BoundsMax[1], tallRep.BoundsMax[1])
	}
	smallSpanX := smallRep.BoundsMax[0] - smallRep.BoundsMin[0]
	tallSpanX := tallRep.BoundsMax[0] - tallRep.BoundsMin[0]
	if tallSpanX <= smallSpanX+0.7 {
		t.Fatalf("expected wider width to increase X span: small=%.3f tall=%.3f", smallSpanX, tallSpanX)
	}

	// Verify wind alters cloth billow in samurai style.
	_, calmRep, err := mwbnBuild(mwbnOptions{
		Style:  "samurai",
		Width:  1.1,
		Depth:  0.4,
		Height: 3.0,
		Wind:   0.0,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("calm samurai: %v", err)
	}
	_, windyRep, err := mwbnBuild(mwbnOptions{
		Style:  "samurai",
		Width:  1.1,
		Depth:  0.4,
		Height: 3.0,
		Wind:   1.0,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("windy samurai: %v", err)
	}
	if windyRep.BoundsMax[2] < calmRep.BoundsMax[2] && windyRep.BoundsMin[2] > calmRep.BoundsMin[2] {
		t.Fatalf("expected wind to keep or expand Z bounds: calm=[%v,%v] windy=[%v,%v]",
			calmRep.BoundsMin[2], calmRep.BoundsMax[2], windyRep.BoundsMin[2], windyRep.BoundsMax[2])
	}
}

func TestMeshWarBannerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mwbnOptions{
		Style:  "tribal",
		Width:  1.15,
		Depth:  0.60,
		Height: 3.1,
		Wind:   0.6,
		Seed:   123,
	}
	if _, err := mwbnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwbnWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 999
	if _, err := mwbnWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("identical seed produced non-deterministic GLB output")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshWarBannerInvalidUsage(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing output",
			args: []string{"gen", "mesh", "flag", "-style", "heraldic"},
			want: "-o",
		},
		{
			name: "unknown style",
			args: []string{"gen", "mesh", "flag", "-o", out, "-style", "pirate"},
			want: "-style",
		},
		{
			name: "width out of range",
			args: []string{"gen", "mesh", "flag", "-o", out, "-width", "0.1"},
			want: "-width",
		},
		{
			name: "depth out of range",
			args: []string{"gen", "mesh", "flag", "-o", out, "-depth", "5.0"},
			want: "-depth",
		},
		{
			name: "height out of range",
			args: []string{"gen", "mesh", "flag", "-o", out, "-height", "0.5"},
			want: "-height",
		},
		{
			name: "wind out of range",
			args: []string{"gen", "mesh", "flag", "-o", out, "-wave", "1.5"},
			want: "-wave",
		},
		{
			name: "extra positional arg",
			args: []string{"gen", "mesh", "flag", "-o", out, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwbnCommand}, tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected failure for %s, got ExitOK", tc.name)
			}
			combined := stdout.String() + stderr.String()
			if !strings.Contains(combined, tc.want) {
				t.Fatalf("expected error containing %q, got: %s", tc.want, combined)
			}
		})
	}
}
