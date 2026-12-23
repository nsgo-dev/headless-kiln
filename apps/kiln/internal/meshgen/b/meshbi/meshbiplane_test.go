package meshbi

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

func TestMeshBiplaneStylesAndValidity(t *testing.T) {
	styles := []struct {
		name           string
		prop           float64
		wantMinSubmesh int
	}{
		{"fighter", 22.0, 9},
		{"stunt", 45.0, 9},
		{"duster", -30.0, 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := mbplnOptions{
				Style: tc.name,
				Prop:  tc.prop,
				Seed:  42,
			}
			built, rep, err := mbplnBuild(opts)
			if err != nil {
				t.Fatalf("mbplnBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d", rep.Submeshes, tc.wantMinSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("biplane not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("biplane height too small: BoundsMax=%v", rep.BoundsMax)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < rep.Width*0.85 || spanX > rep.Width*1.15 {
				t.Fatalf("wingspan X = %.2f, expected near %.2f", spanX, rep.Width)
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
					if !mbplnIsFinite(float64(p.X)) || !mbplnIsFinite(float64(p.Y)) || !mbplnIsFinite(float64(p.Z)) {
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
					if !mbplnIsFinite(float64(uv.X)) || !mbplnIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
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

func mbplnFindPartByName(built *scenemodel.Built, name string) *scenemodel.Part {
	if built == nil || len(built.Drawables) == 0 {
		return nil
	}
	for i := range built.Drawables[0].Parts {
		if built.Drawables[0].Parts[i].Material.Name == name {
			return &built.Drawables[0].Parts[i]
		}
	}
	return nil
}

func TestMeshBiplanePropVariation(t *testing.T) {
	builtA, _, err := mbplnBuild(mbplnOptions{Style: "fighter", Prop: 0, Seed: 7})
	if err != nil {
		t.Fatalf("build prop=0: %v", err)
	}
	builtB, _, err := mbplnBuild(mbplnOptions{Style: "fighter", Prop: 90, Seed: 7})
	if err != nil {
		t.Fatalf("build prop=90: %v", err)
	}

	woodA := mbplnFindPartByName(builtA, "biplane_wood")
	woodB := mbplnFindPartByName(builtB, "biplane_wood")
	if woodA == nil || woodB == nil {
		t.Fatalf("expected biplane_wood submesh in both builds")
	}
	if len(woodA.Mesh.Positions) != len(woodB.Mesh.Positions) {
		t.Fatalf("expected matching wood vertex counts, got %d vs %d", len(woodA.Mesh.Positions), len(woodB.Mesh.Positions))
	}

	maxDelta := 0.0
	for i := range woodA.Mesh.Positions {
		pa, pb := woodA.Mesh.Positions[i], woodB.Mesh.Positions[i]
		dx := float64(pa.X - pb.X)
		dy := float64(pa.Y - pb.Y)
		dz := float64(pa.Z - pb.Z)
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d > maxDelta {
			maxDelta = d
		}
	}
	if maxDelta < 0.25 {
		t.Fatalf("expected propeller rotation to move blade vertices significantly, maxDelta=%v", maxDelta)
	}
}

func TestMeshBiplaneDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "biplane",
			"-style", "stunt",
			"-width", "7.8",
			"-depth", "6.0",
			"-height", "2.6",
			"-prop", "35.5",
			"-seed", "77",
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

func TestMeshBiplaneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFighter := filepath.Join(dir, "fighter.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "biplane",
		"-style", "fighter",
		"-width", "8.6",
		"-depth", "6.3",
		"-height", "2.75",
		"-prop", "18.5",
		"-seed", "19",
		"-json",
		"-o", outFighter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh biplane fighter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbplnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFighter ||
		doc.Style != "fighter" || doc.Submeshes != 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outFighter)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 9 {
		t.Fatalf("expected 9 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for duster style.
	outDuster := filepath.Join(dir, "duster.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "biplane",
		"-style", "duster",
		"-prop", "60",
		"-o", outDuster,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh biplane duster exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outDuster) || !strings.Contains(plain, "style=duster") || !strings.Contains(plain, "prop=60.0") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshBiplaneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "biplane"},
		{"gen", "mesh", "biplane", "extra.glb", "-o", outPath},
		{"gen", "mesh", "biplane", "-style", "glider", "-o", outPath},
		{"gen", "mesh", "biplane", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "biplane", "-width", "1.5", "-o", outPath},
		{"gen", "mesh", "biplane", "-width", "25.0", "-o", outPath},
		{"gen", "mesh", "biplane", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "biplane", "-depth", "20.0", "-o", outPath},
		{"gen", "mesh", "biplane", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "biplane", "-height", "10.0", "-o", outPath},
		{"gen", "mesh", "biplane", "-prop", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
