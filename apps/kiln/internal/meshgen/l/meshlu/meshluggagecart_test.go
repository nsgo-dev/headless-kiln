package meshlu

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

func TestMeshLuggageCartAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name     string
		length   float64
		width    float64
		height   float64
		expected string
	}{
		{name: "bellhop", length: 1.24, width: 0.68, height: 1.94, expected: "brass"},
		{name: "airport", length: 1.05, width: 0.62, height: 1.08, expected: "aluminum"},
		{name: "vintage", length: 1.36, width: 0.72, height: 1.26, expected: "bronze"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "luggagecart",
				"-style", tc.name,
				"-length", mlggcFmtF(tc.length),
				"-width", mlggcFmtF(tc.width),
				"-height", mlggcFmtF(tc.height),
				"-luggage", "3",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshluggagecart %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlggcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Luggage != 3 || doc.Material != tc.expected ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-2 {
				t.Fatalf("style %s not grounded near y=0: min=%v", tc.name, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-tc.height) > 0.05 {
				t.Fatalf("style %s height mismatch: got %f, want %f", tc.name, doc.BoundsMax[1], tc.height)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotL := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-tc.width) > 0.08 || math.Abs(gotL-tc.length) > 0.08 {
				t.Fatalf("style %s footprint mismatch: got %.3fx%.3f, want %.3fx%.3f", tc.name, gotW, gotL, tc.width, tc.length)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mlggcBuildScene(mlggcOptions{
				Style:    tc.name,
				Length:   tc.length,
				Width:    tc.width,
				Height:   tc.height,
				Luggage:  3,
				Material: "auto",
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mlggcBuildScene(%s): %v", tc.name, err)
			}
			mlggcVerifyBuiltMesh(t, tc.name, built)
		})
	}
}

func TestMeshLuggageCartLuggageAndMaterials(t *testing.T) {
	dir := t.TempDir()

	// Luggage count 0..4 should monotonically increase vertex count.
	prevVerts := 0
	for count := 0; count <= 4; count++ {
		_, rep, err := mlggcBuildScene(mlggcOptions{
			Style:    "bellhop",
			Length:   mlggcDefaultLength,
			Width:    mlggcDefaultWidth,
			Height:   mlggcDefaultHeight,
			Luggage:  count,
			Material: "brass",
			Seed:     3,
		})
		if err != nil {
			t.Fatalf("luggage=%d build failed: %v", count, err)
		}
		if rep.Vertices <= prevVerts {
			t.Fatalf("expected vertices to increase with luggage=%d: got %d <= prev %d", count, rep.Vertices, prevVerts)
		}
		prevVerts = rep.Vertices
	}

	// Material presets should produce distinct frame material names.
	presets := []string{"brass", "chrome", "aluminum", "bronze", "aged"}
	seen := make(map[string]bool)
	for _, preset := range presets {
		built, rep, err := mlggcBuildScene(mlggcOptions{
			Style:    "bellhop",
			Length:   mlggcDefaultLength,
			Width:    mlggcDefaultWidth,
			Height:   mlggcDefaultHeight,
			Luggage:  1,
			Material: preset,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("preset %s failed: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("preset %s report material mismatch: got %q", preset, rep.Material)
		}
		frameName := built.Drawables[0].Parts[0].Material.Name
		if seen[frameName] {
			t.Fatalf("duplicate frame material name %q for preset %s", frameName, preset)
		}
		seen[frameName] = true
	}

	// Plain stdout format check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "luggagecart", "-style", "vintage", "-luggage", "4", "-material", "aged", "-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPlain) || !strings.Contains(out, "style=vintage") ||
		!strings.Contains(out, "luggage=4") || !strings.Contains(out, "material=aged") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshLuggageCartDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "luggagecart", "-style", "airport", "-luggage", "3", "-material", "chrome", "-seed", "42", "-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %s", out, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output for identical flags and seed")
	}
}

func TestMeshLuggageCartUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "luggagecart"},
		{"gen", "mesh", "luggagecart", "extra.glb", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-length", "0", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-width", "-0.5", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-height", "0", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-luggage", "-1", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-luggage", "5", "-out", outPath},
		{"gen", "mesh", "luggagecart", "-material", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mlggcFmtF(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func mlggcVerifyBuiltMesh(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				t.Fatalf("style %s part %d attribute length mismatch", label, p.MeshID)
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("style %s part %d indices not multiple of 3", label, p.MeshID)
			}
			for _, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("style %s part %d index %d out of range %d", label, p.MeshID, idx, nVerts)
				}
			}
			for _, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
					math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
					t.Fatalf("style %s part %d non-finite position %v", label, p.MeshID, pos)
				}
			}
			for _, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("style %s part %d non-unit normal %v (len=%f)", label, p.MeshID, n, l)
				}
			}
			for _, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("style %s part %d non-finite UV %v", label, p.MeshID, uv)
				}
			}
		}
	}
}
