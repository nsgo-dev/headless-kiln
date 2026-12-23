package meshfi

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

func TestMeshFishingBoatStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		width          float64
		depth          float64
		height         float64
		wantMinSubmesh int
	}{
		{"trawler", 4.6, 12.8, 7.2, 11},
		{"lobster", 3.4, 9.6, 4.2, 11},
		{"dory", 1.65, 4.8, 1.15, 10},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mfshbOptions{
				Style:  tc.style,
				Width:  tc.width,
				Depth:  tc.depth,
				Height: tc.height,
				Gear:   true,
				Lit:    true,
				Seed:   42,
			}
			built, rep, err := mfshbBuild(opts)
			if err != nil {
				t.Fatalf("mfshbBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if !rep.Gear || !rep.Lit {
				t.Fatalf("expected gear=true lit=true, got gear=%t lit=%t", rep.Gear, rep.Lit)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("fishing boat keel not grounded at y=0: BoundsMin=%v", rep.BoundsMin)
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
					if !mfshbIsFinite(float64(p.X)) || !mfshbIsFinite(float64(p.Y)) || !mfshbIsFinite(float64(p.Z)) {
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
					if !mfshbIsFinite(float64(uv.X)) || !mfshbIsFinite(float64(uv.Y)) {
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

func TestMeshFishingBoatGearAndLitVariations(t *testing.T) {
	for _, style := range []string{"trawler", "lobster", "dory"} {
		t.Run(style, func(t *testing.T) {
			builtWithGear, repWithGear, err := mfshbBuild(mfshbOptions{Style: style, Gear: true, Lit: true, Seed: 7})
			if err != nil {
				t.Fatalf("build with gear failed: %v", err)
			}
			builtNoGear, repNoGear, err := mfshbBuild(mfshbOptions{Style: style, Gear: false, Lit: false, Seed: 7})
			if err != nil {
				t.Fatalf("build without gear failed: %v", err)
			}
			if repWithGear.Triangles <= repNoGear.Triangles {
				t.Fatalf("expected -gear=true (%d tris) > -gear=false (%d tris)", repWithGear.Triangles, repNoGear.Triangles)
			}

			// Verify lit=true sets emissive navigation/cabin materials while lit=false keeps them zero.
			litEmissiveCount := 0
			for _, p := range builtWithGear.Drawables[0].Parts {
				e := p.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					litEmissiveCount++
				}
			}
			if litEmissiveCount < 3 {
				t.Fatalf("expected >= 3 emissive materials when lit=true, got %d", litEmissiveCount)
			}

			unlitEmissiveCount := 0
			for _, p := range builtNoGear.Drawables[0].Parts {
				e := p.Material.Emissive
				if e.X > 0 || e.Y > 0 || e.Z > 0 {
					unlitEmissiveCount++
				}
			}
			if unlitEmissiveCount != 0 {
				t.Fatalf("expected 0 emissive materials when lit=false, got %d", unlitEmissiveCount)
			}
		})
	}
}

func TestMeshFishingBoatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "fishingboat",
			"-style", "trawler",
			"-width", "4.8",
			"-depth", "13.2",
			"-height", "7.4",
			"-gear=true",
			"-lit=true",
			"-seed", "123",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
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

func TestMeshFishingBoatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTrawler := filepath.Join(dir, "trawler.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fishingboat",
		"-style", "trawler",
		"-width", "4.6",
		"-depth", "12.8",
		"-height", "7.2",
		"-gear=true",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outTrawler,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fishingboat trawler exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfshbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTrawler ||
		doc.Style != "trawler" || !doc.Gear || !doc.Lit || doc.Submeshes < 11 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTrawler)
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

	// Plain text run for lobster boat and dory with custom flags.
	outLobster := filepath.Join(dir, "lobster.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fishingboat",
		"-style", "lobster",
		"-gear=false",
		"-lit=false",
		"-o", outLobster,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fishingboat lobster exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLobster) ||
		!strings.Contains(stdout.String(), "style=lobster") ||
		!strings.Contains(stdout.String(), "gear=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	outDory := filepath.Join(dir, "dory.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fishingboat",
		"-style", "dory",
		"-o", outDory,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fishingboat dory exit %d, stderr=%s", code, stderr.String())
	}
	doryBytes, err := os.ReadFile(outDory)
	if err != nil {
		t.Fatalf("read dory.glb: %v", err)
	}
	if _, err := gltf.Load(doryBytes, nil); err != nil {
		t.Fatalf("gltf.Load dory failed: %v", err)
	}
}

func TestMeshFishingBoatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fishingboat"},
		{"gen", "mesh", "fishingboat", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-width", "0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-width", "25", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-depth", "50", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "fishingboat", "-height", "30", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
