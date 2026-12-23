package meshsn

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

func TestMeshSnowcatAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"groomer", "polar", "quadtrack"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "snowcat",
				"-style", style,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh snowcat %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mswctResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != style {
				t.Fatalf("style mismatch: got %q want %q", doc.Style, style)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: BoundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < mswctDefaultHeight*0.85 {
				t.Fatalf("style %s too short: BoundsMax=%v", style, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshSnowcatGeometryValidity(t *testing.T) {
	for _, style := range []string{"groomer", "polar", "quadtrack"} {
		built, _, err := mswctBuild(mswctOptions{
			Style:  style,
			Width:  mswctDefaultWidth,
			Depth:  mswctDefaultDepth,
			Height: mswctDefaultHeight,
			Blade:  true,
			Lit:    true,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("mswctBuild(%s): %v", style, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nVerts := uint32(len(p.Mesh.Positions))
				if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
					t.Fatalf("%s/%s: attribute length mismatch", style, p.Material.Name)
				}
				if len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s/%s: indices not multiple of 3", style, p.Material.Name)
				}
				for _, idx := range p.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("%s/%s: index %d out of range [0,%d)", style, p.Material.Name, idx, nVerts)
					}
				}
				for i, pos := range p.Mesh.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
						math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
						math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %v", style, p.Material.Name, i, pos)
					}
					n := p.Mesh.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v", style, p.Material.Name, i, nl)
					}
					uv := p.Mesh.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite uv at %d: %v", style, p.Material.Name, i, uv)
					}
				}
			}
		}
	}
}

func TestMeshSnowcatBladeAndLitFlags(t *testing.T) {
	base := mswctOptions{
		Style:  "groomer",
		Width:  mswctDefaultWidth,
		Depth:  mswctDefaultDepth,
		Height: mswctDefaultHeight,
		Blade:  true,
		Lit:    true,
		Seed:   7,
	}
	litBuilt, withBladeRep, err := mswctBuild(base)
	if err != nil {
		t.Fatalf("build with blade+lit: %v", err)
	}

	noBlade := base
	noBlade.Blade = false
	_, noBladeRep, err := mswctBuild(noBlade)
	if err != nil {
		t.Fatalf("build without blade: %v", err)
	}
	if withBladeRep.Triangles <= noBladeRep.Triangles {
		t.Fatalf("expected blade=true (%d tris) > blade=false (%d tris)", withBladeRep.Triangles, noBladeRep.Triangles)
	}
	if withBladeRep.BoundsMax[2] <= noBladeRep.BoundsMax[2] {
		t.Fatalf("expected blade=true to extend forward +Z (%v vs %v)", withBladeRep.BoundsMax[2], noBladeRep.BoundsMax[2])
	}

	unlit := base
	unlit.Lit = false
	unlitBuilt, _, err := mswctBuild(unlit)
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}

	mswctCheckEmissive := func(parts []struct {
		name string
		sum  float32
	}) float32 {
		var total float32
		for _, item := range parts {
			if item.name == "snowcat_floodlight_led" || item.name == "snowcat_warning_beacon" {
				total += item.sum
			}
		}
		return total
	}

	var litItems, unlitItems []struct {
		name string
		sum  float32
	}
	for _, p := range litBuilt.Drawables[0].Parts {
		litItems = append(litItems, struct {
			name string
			sum  float32
		}{p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z})
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		unlitItems = append(unlitItems, struct {
			name string
			sum  float32
		}{p.Material.Name, p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z})
	}

	if mswctCheckEmissive(litItems) <= 0 {
		t.Fatalf("expected positive emissive when -lit=true")
	}
	if mswctCheckEmissive(unlitItems) != 0 {
		t.Fatalf("expected zero emissive when -lit=false")
	}
}

func TestMeshSnowcatDeterminismAndPlainText(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run([]string{"gen", "mesh", "snowcat", "-style", "polar", "-seed", "99", "-o", outA}, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if code := Run([]string{"gen", "mesh", "snowcat", "-style", "polar", "-seed", "99", "-o", outB}, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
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
		t.Fatalf("non-deterministic GLB output for identical seed")
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "style=polar") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}
}

func TestMeshSnowcatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "snowcat"},
		{"gen", "mesh", "snowcat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "snowcat", "-style", "hovercraft", "-o", outPath},
		{"gen", "mesh", "snowcat", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "snowcat", "-width", "9.5", "-o", outPath},
		{"gen", "mesh", "snowcat", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "snowcat", "-depth", "15.0", "-o", outPath},
		{"gen", "mesh", "snowcat", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "snowcat", "-height", "7.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
