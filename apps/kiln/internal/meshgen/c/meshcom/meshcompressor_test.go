package meshcom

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

func TestMeshCompressorAllPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		defaultColor string
	}{
		{mcprPresetGarage, mcprColorRed},
		{mcprPresetVertical, mcprColorBlue},
		{mcprPresetPancake, mcprColorRed},
		{mcprPresetTowable, mcprColorYellow},
		{mcprPresetScrew, mcprColorIndustrial},
		{mcprPresetTwinStack, mcprColorRed},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcprBuildScene(mcprOptions{
				Preset: tc.name,
				Scale:  1.0,
				Hose:   true,
				Gauges: true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mcprBuildScene(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", rep.Preset, tc.name)
			}
			if rep.Color != tc.defaultColor {
				t.Fatalf("default color = %q, want %q", rep.Color, tc.defaultColor)
			}
			if rep.Meshes < 6 || rep.Vertices < 200 || rep.Triangles < 200 {
				t.Fatalf("mesh too sparse for %s: meshes=%d verts=%d tris=%d", tc.name, rep.Meshes, rep.Vertices, rep.Triangles)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected UVs and tangents for %s: hasUVs=%v hasTangents=%v", tc.name, rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0 for %s, got minY=%g", tc.name, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.3 {
				t.Fatalf("unexpectedly flat bounds for %s: %+v", tc.name, rep.Bounds)
			}

			// Verify finite positions/normals/UVs and valid indices across all parts.
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					nPos := len(m.Positions)
					if nPos == 0 || len(m.Normals) != nPos || len(m.UVs) != nPos || len(m.Tangents) != nPos {
						t.Fatalf("attribute length mismatch in part %s", part.Material.Name)
					}
					if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid index count %d in part %s", len(m.Indices), part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %+v", i, part.Material.Name, p)
						}
						n := m.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: len=%g", i, part.Material.Name, nLen)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= nPos {
							t.Fatalf("index %d out of range %d in %s", idx, nPos, part.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshCompressorFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical inputs must produce byte-for-byte identical GLB files.
	dir := t.TempDir()
	glbA := filepath.Join(dir, "det_a.glb")
	glbB := filepath.Join(dir, "det_b.glb")

	opts := mcprOptions{
		Preset: mcprPresetGarage,
		Scale:  1.25,
		Hose:   true,
		Gauges: true,
		Color:  mcprColorRusted,
		Seed:   42,
	}
	if _, err := mcprWriteGLB(glbA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcprWriteGLB(glbB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, err := os.ReadFile(glbA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(glbB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output for identical options (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Scale proportionality check.
	_, rep1, err := mcprBuildScene(mcprOptions{Preset: mcprPresetPancake, Scale: 1.0, Hose: true, Gauges: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mcprBuildScene(mcprOptions{Preset: mcprPresetPancake, Scale: 2.0, Hose: true, Gauges: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	h1 := rep1.Bounds.Max[1] - rep1.Bounds.Min[1]
	h2 := rep2.Bounds.Max[1] - rep2.Bounds.Min[1]
	if math.Abs(h2-2.0*h1) > 1e-4 {
		t.Fatalf("scale 2.0 height = %g, want 2*%g = %g", h2, h1, 2.0*h1)
	}

	// Hose=false removes hose_orange material and reduces triangles on garage preset.
	_, repFull, err := mcprBuildScene(mcprOptions{Preset: mcprPresetGarage, Scale: 1.0, Hose: true, Gauges: true, Seed: 1})
	if err != nil {
		t.Fatalf("full garage: %v", err)
	}
	_, repNoHose, err := mcprBuildScene(mcprOptions{Preset: mcprPresetGarage, Scale: 1.0, Hose: false, Gauges: true, Seed: 1})
	if err != nil {
		t.Fatalf("no-hose garage: %v", err)
	}
	if !slices.Contains(repFull.Materials, "hose_orange") {
		t.Fatalf("expected hose_orange in full garage materials: %v", repFull.Materials)
	}
	if slices.Contains(repNoHose.Materials, "hose_orange") {
		t.Fatalf("unexpected hose_orange when -hose=false: %v", repNoHose.Materials)
	}
	if repNoHose.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without hose: %d >= %d", repNoHose.Triangles, repFull.Triangles)
	}

	// Gauges=false removes gauge_face material and reduces triangles on garage preset.
	_, repNoGauges, err := mcprBuildScene(mcprOptions{Preset: mcprPresetGarage, Scale: 1.0, Hose: true, Gauges: false, Seed: 1})
	if err != nil {
		t.Fatalf("no-gauges garage: %v", err)
	}
	if !slices.Contains(repFull.Materials, "gauge_face") {
		t.Fatalf("expected gauge_face in full garage materials: %v", repFull.Materials)
	}
	if slices.Contains(repNoGauges.Materials, "gauge_face") {
		t.Fatalf("unexpected gauge_face when -gauges=false: %v", repNoGauges.Materials)
	}
	if repNoGauges.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without gauges: %d >= %d", repNoGauges.Triangles, repFull.Triangles)
	}

	// All 5 color palettes build cleanly.
	for _, col := range []string{mcprColorRed, mcprColorYellow, mcprColorBlue, mcprColorIndustrial, mcprColorRusted} {
		_, repCol, err := mcprBuildScene(mcprOptions{Preset: mcprPresetGarage, Scale: 1.0, Hose: true, Gauges: true, Color: col, Seed: 1})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if repCol.Color != col {
			t.Fatalf("color = %q, want %q", repCol.Color, col)
		}
	}
}

func TestMeshCompressorCLIExecutionAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "garage.glb")

	// JSON CLI execution.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "compressor",
		"-out", outPath,
		"-preset", "towable",
		"-scale", "1.1",
		"-hose=true",
		"-gauges=true",
		"-color", "yellow",
		"-seed", "99",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run JSON exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool     `json:"ok"`
		Command   string   `json:"command"`
		Output    string   `json:"output"`
		Preset    string   `json:"preset"`
		Color     string   `json:"color"`
		Scale     float64  `json:"scale"`
		Hose      bool     `json:"hose"`
		Gauges    bool     `json:"gauges"`
		Seed      int64    `json:"seed"`
		Meshes    int      `json:"meshes"`
		Vertices  int      `json:"vertices"`
		Triangles int      `json:"triangles"`
		Materials []string `json:"materials"`
		HasUVs    bool     `json:"hasUVs"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected json header: %+v", doc)
	}
	if doc.Preset != "towable" || doc.Color != "yellow" || math.Abs(doc.Scale-1.1) > 1e-6 || !doc.Hose || !doc.Gauges || doc.Seed != 99 {
		t.Fatalf("unexpected json fields: %+v", doc)
	}
	if doc.Meshes < 6 || doc.Vertices == 0 || doc.Triangles == 0 || !doc.HasUVs {
		t.Fatalf("unexpected mesh stats: %+v", doc)
	}

	// Verify GLB parses cleanly with gltf.Load.
	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != doc.Meshes {
		t.Fatalf("gltf materials = %d, want %d", len(parsed.Materials), doc.Meshes)
	}

	// Plain-text CLI execution.
	plainOut := filepath.Join(dir, "screw.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "compressor",
		"-out", plainOut,
		"-preset", "screw",
		"-hose=false",
		"-gauges=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=screw") || !strings.Contains(stdout.String(), "hose=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Usage error cases.
	usageCases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "mesh", "compressor"}},
		{"positional-arg", []string{"gen", "mesh", "compressor", "-out", outPath, "extra"}},
		{"bad-preset", []string{"gen", "mesh", "compressor", "-out", outPath, "-preset", "steam"}},
		{"bad-color", []string{"gen", "mesh", "compressor", "-out", outPath, "-color", "purple"}},
		{"scale-too-low", []string{"gen", "mesh", "compressor", "-out", outPath, "-scale", "0.1"}},
		{"scale-too-high", []string{"gen", "mesh", "compressor", "-out", outPath, "-scale", "5.0"}},
	}
	for _, tc := range usageCases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			if got := Run(tc.args, nil, &outBuf, &errBuf); got != ExitUsage {
				t.Fatalf("%s: exit %d, want %d (stderr=%s)", tc.name, got, ExitUsage, errBuf.String())
			}
		})
	}
}
