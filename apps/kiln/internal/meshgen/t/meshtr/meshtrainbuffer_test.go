package meshtr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTrainBufferStylesAndGeometry(t *testing.T) {
	styles := []struct {
		name          string
		wantMaterials []string
	}{
		{
			name: "steel",
			wantMaterials: []string{
				"trainbuffer_rail_steel",
				"trainbuffer_iron",
				"trainbuffer_chrome",
				"trainbuffer_wood",
				"trainbuffer_ballast",
				"trainbuffer_hazard_red",
				"trainbuffer_hazard_white",
				"trainbuffer_lamp_red",
			},
		},
		{
			name: "hydraulic",
			wantMaterials: []string{
				"trainbuffer_rail_steel",
				"trainbuffer_iron",
				"trainbuffer_chrome",
				"trainbuffer_concrete",
				"trainbuffer_hazard_yellow",
				"trainbuffer_hazard_black",
				"trainbuffer_hazard_red",
				"trainbuffer_lamp_red",
			},
		},
		{
			name: "timber",
			wantMaterials: []string{
				"trainbuffer_rail_steel",
				"trainbuffer_iron",
				"trainbuffer_wood",
				"trainbuffer_ballast",
				"trainbuffer_hazard_red",
				"trainbuffer_hazard_white",
				"trainbuffer_lamp_red",
			},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gen", "mesh", "trainbuffer", "-style", tc.name, "-json", "-o", outPath}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh trainbuffer %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtbfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result envelope: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Lamp {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < len(tc.wantMaterials) {
				t.Fatalf("unexpected mesh counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			for _, mat := range tc.wantMaterials {
				if !slices.Contains(doc.Materials, mat) {
					t.Fatalf("style %s missing expected material %q in %v", tc.name, mat, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.2 {
				t.Fatalf("style %s height unexpectedly small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}

			// Directly verify vertex attributes, normals, UVs, and indices.
			cfg, err := mtbfResolveOptions(mtbfOptions{
				Style:  tc.name,
				Width:  mtbfDefaultWidth,
				Depth:  mtbfDefaultDepth,
				Height: mtbfDefaultHeight,
				Gauge:  mtbfDefaultGauge,
				Lamp:   true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("resolve options: %v", err)
			}
			built, _, err := mtbfBuildScene(cfg)
			if err != nil {
				t.Fatalf("build scene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid index count %d in %s", len(p.Mesh.Indices), p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if !mtbfIsFinite(float64(pos.X)) || !mtbfIsFinite(float64(pos.Y)) || !mtbfIsFinite(float64(pos.Z)) {
							t.Fatalf("non-finite position %v in %s", pos, p.Material.Name)
						}
					}
					for _, norm := range p.Mesh.Normals {
						ln := math.Sqrt(float64(norm.X*norm.X + norm.Y*norm.Y + norm.Z*norm.Z))
						if math.Abs(ln-1.0) > 1e-2 {
							t.Fatalf("non-unit normal %v (len=%v) in %s", norm, ln, p.Material.Name)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !mtbfIsFinite(float64(uv.X)) || !mtbfIsFinite(float64(uv.Y)) {
							t.Fatalf("non-finite uv %v in %s", uv, p.Material.Name)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("out-of-range index %d >= %d in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshTrainBufferFlagsAndOverrides(t *testing.T) {
	dir := t.TempDir()

	// Test custom dimensions, narrow gauge, lamp disabled, and plain stdout.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "trainbuffer",
		"-style", "hydraulic",
		"-width", "3.2",
		"-depth", "4.5",
		"-height", "1.6",
		"-gauge", "1.0",
		"-lamp=false",
		"-seed", "42",
		"-json",
		"-o", outCustom,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom gen mesh trainbuffer exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtbfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Style != "hydraulic" || doc.Width != 3.2 || doc.Depth != 4.5 || doc.Height != 1.6 || doc.Gauge != 1.0 || doc.Lamp || doc.Seed != 42 {
		t.Fatalf("unexpected custom report: %+v", doc)
	}
	if slices.Contains(doc.Materials, "trainbuffer_lamp_red") {
		t.Fatalf("expected no lamp material when -lamp=false, got %v", doc.Materials)
	}
	depthSpan := doc.BoundsMax[2] - doc.BoundsMin[2]
	if depthSpan < 4.4 {
		t.Fatalf("expected depth span >= 4.4, got %.3f", depthSpan)
	}

	// Plain text output check.
	outPlain := filepath.Join(dir, "plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "trainbuffer", "-style", "timber", "-o", outPlain}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain timber exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=timber") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrainBufferDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "trainbuffer", "-style", "steel", "-seed", "77", "-o", outA}
	argsB := []string{"gen", "mesh", "trainbuffer", "-style", "steel", "-seed", "77", "-o", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected byte-identical GLB outputs for identical seed, got %d vs %d bytes", len(bytesA), len(bytesB))
	}
}

func TestMeshTrainBufferUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "trainbuffer"},
		{"gen", "mesh", "trainbuffer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "trainbuffer", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "trainbuffer", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "trainbuffer", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "trainbuffer", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "trainbuffer", "-gauge", "0.2", "-o", outPath},
		{"gen", "mesh", "trainbuffer", "-width", "1.5", "-gauge", "1.435", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
