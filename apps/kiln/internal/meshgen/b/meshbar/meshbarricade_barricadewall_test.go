package meshbar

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

func TestMeshBarricadeWallStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		width          float64
		depth          float64
		height         float64
		topRail        string
		material       string
		wantMinSubmesh int
	}{
		{"concrete", 3.2, 1.1, 1.85, "wire", "weathered", 7},
		{"sandbag", 3.0, 1.25, 1.65, "wire", "desert", 7},
		{"scifi", 2.8, 1.15, 2.1, "chevron", "tactical", 9},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mbrcwOptions{
				Style:    tc.style,
				Width:    tc.width,
				Depth:    tc.depth,
				Height:   tc.height,
				Damage:   0.35,
				TopRail:  tc.topRail,
				Viewport: true,
				Struts:   true,
				Lit:      true,
				Material: tc.material,
				Seed:     42,
			}
			built, rep, err := mbrcwBuild(opts)
			if err != nil {
				t.Fatalf("mbrcwBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.TopRail != tc.topRail || rep.Material != tc.material || !rep.Viewport || !rep.Struts || !rep.Lit {
				t.Fatalf("unexpected report flags: %+v", rep)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("barricade not grounded at y=0: BoundsMin=%v", rep.BoundsMin)
			}

			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-tc.width) > 1e-2 || math.Abs(gotH-tc.height) > 1e-2 || math.Abs(gotD-tc.depth) > 1e-2 {
				t.Fatalf("bounds size = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)", gotW, gotH, gotD, tc.width, tc.height, tc.depth)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mbrcwIsFinite(float64(p.X)) || !mbrcwIsFinite(float64(p.Y)) || !mbrcwIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mbrcwIsFinite(float64(uv.X)) || !mbrcwIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshBarricadeWallFeatureVariations(t *testing.T) {
	for _, style := range []string{"concrete", "sandbag", "scifi"} {
		t.Run(style, func(t *testing.T) {
			builtFull, repFull, err := mbrcwBuild(mbrcwOptions{
				Style:    style,
				Damage:   0.8,
				TopRail:  "wire",
				Viewport: true,
				Struts:   true,
				Lit:      true,
				Material: "military",
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("full build failed: %v", err)
			}
			builtBare, repBare, err := mbrcwBuild(mbrcwOptions{
				Style:    style,
				Damage:   0.0,
				TopRail:  "none",
				Viewport: false,
				Struts:   false,
				Lit:      false,
				Material: "urban",
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("bare build failed: %v", err)
			}
			if repFull.Triangles <= repBare.Triangles {
				t.Fatalf("expected full build (%d tris) > bare build (%d tris)", repFull.Triangles, repBare.Triangles)
			}

			litEmissive := 0
			for _, p := range builtFull.Drawables[0].Parts {
				e := p.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					litEmissive++
				}
			}
			if litEmissive < 2 {
				t.Fatalf("expected >= 2 emissive materials when lit=true, got %d", litEmissive)
			}

			unlitEmissive := 0
			for _, p := range builtBare.Drawables[0].Parts {
				e := p.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					unlitEmissive++
				}
			}
			if unlitEmissive != 0 {
				t.Fatalf("expected 0 emissive materials when lit=false, got %d", unlitEmissive)
			}

			// Verify chevron toprail includes hazard materials.
			_, repChev, err := mbrcwBuild(mbrcwOptions{
				Style:   style,
				TopRail: "chevron",
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("chevron build failed: %v", err)
			}
			hasYellow, hasBlack := false, false
			for _, name := range repChev.Materials {
				if name == "barricade_hazard_yellow" {
					hasYellow = true
				}
				if name == "barricade_hazard_black" {
					hasBlack = true
				}
			}
			if !hasYellow || !hasBlack {
				t.Fatalf("expected hazard yellow and black materials for chevron toprail, got %v", repChev.Materials)
			}
		})
	}
}

func TestMeshBarricadeWallDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "barricade",
			"-style", "concrete",
			"-length", "3.4",
			"-depth", "1.2",
			"-height", "1.9",
			"-damage", "0.5",
			"-toprail", "wire",
			"-viewport=true",
			"-struts=true",
			"-lit=true",
			"-material", "weathered",
			"-seed", "123",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbrcwCommand}, argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mbrcwCommand}, argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshBarricadeWallCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mbrcwCommand}, []string{
		"gen", "mesh", "barricade",
		"-style", "scifi",
		"-length", "2.8",
		"-depth", "1.15",
		"-height", "2.1",
		"-damage", "0.25",
		"-toprail", "chevron",
		"-viewport=true",
		"-struts=true",
		"-lit=true",
		"-material", "tactical",
		"-seed", "9",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh barricade scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrcwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.TopRail != "chevron" || doc.Material != "tactical" ||
		!doc.Viewport || !doc.Struts || !doc.Lit || doc.Submeshes < 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for sandbag with custom flags.
	outSandbag := filepath.Join(dir, "sandbag.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mbrcwCommand}, []string{
		"gen", "mesh", "barricade",
		"-style", "sandbag",
		"-damage", "0.4",
		"-toprail", "none",
		"-viewport=false",
		"-struts=false",
		"-lit=false",
		"-material", "military",
		"-o", outSandbag,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh barricade sandbag exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSandbag) ||
		!strings.Contains(stdout.String(), "style=sandbag") ||
		!strings.Contains(stdout.String(), "toprail=none") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	sandbagBytes, err := os.ReadFile(outSandbag)
	if err != nil {
		t.Fatalf("read sandbag.glb: %v", err)
	}
	if _, err := gltf.Load(sandbagBytes, nil); err != nil {
		t.Fatalf("gltf.Load sandbag failed: %v", err)
	}
}

func TestMeshBarricadeWallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "barricade"},
		{"gen", "mesh", "barricade", "extra.glb", "-o", outPath},
		{"gen", "mesh", "barricade", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "barricade", "-length", "0", "-o", outPath},
		{"gen", "mesh", "barricade", "-length", "20", "-o", outPath},
		{"gen", "mesh", "barricade", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "barricade", "-depth", "10", "-o", outPath},
		{"gen", "mesh", "barricade", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "barricade", "-height", "12", "-o", outPath},
		{"gen", "mesh", "barricade", "-damage", "-0.1", "-o", outPath},
		{"gen", "mesh", "barricade", "-damage", "1.5", "-o", outPath},
		{"gen", "mesh", "barricade", "-toprail", "spikes", "-o", outPath},
		{"gen", "mesh", "barricade", "-material", "marble", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mbrcwCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
