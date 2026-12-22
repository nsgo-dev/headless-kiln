package meshcam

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

func TestMeshCampStoveAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name     string
		flameMat string
		minMats  int
	}{
		{mcstStoveStyleSuitcase, "flame_blue", 7},
		{mcstStoveStyleCanister, "flame_blue", 6},
		{mcstStoveStyleWoodstove, "ember_orange", 4},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcstStoveBuildScene(mcstStoveOptions{
				Style:    tc.name,
				Lit:      true,
				Cookware: true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mcstStoveBuildScene(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Meshes < tc.minMats || rep.Vertices < 300 || rep.Triangles < 300 {
				t.Fatalf("mesh too sparse for %s: meshes=%d verts=%d tris=%d", tc.name, rep.Meshes, rep.Vertices, rep.Triangles)
			}
			if !slices.Contains(rep.Materials, tc.flameMat) {
				t.Fatalf("expected emissive material %q in %s materials: %v", tc.flameMat, tc.name, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected UVs and tangents for %s: hasUVs=%v hasTangents=%v", tc.name, rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0 for %s, got minY=%g", tc.name, rep.Bounds.Min[1])
			}
			gotW := rep.Bounds.Max[0] - rep.Bounds.Min[0]
			gotH := rep.Bounds.Max[1] - rep.Bounds.Min[1]
			gotD := rep.Bounds.Max[2] - rep.Bounds.Min[2]
			if math.Abs(gotW-rep.Width) > 1e-3 || math.Abs(gotH-rep.Height) > 1e-3 || math.Abs(gotD-rep.Depth) > 1e-3 {
				t.Fatalf("bounds (%g, %g, %g) do not match target (%g, %g, %g)", gotW, gotH, gotD, rep.Width, rep.Height, rep.Depth)
			}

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

func TestMeshCampStoveFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical options must yield byte-for-byte identical GLB files.
	dir := t.TempDir()
	glbA := filepath.Join(dir, "det_a.glb")
	glbB := filepath.Join(dir, "det_b.glb")

	opts := mcstStoveOptions{
		Style:    mcstStoveStyleSuitcase,
		Width:    0.60,
		Depth:    0.40,
		Height:   0.42,
		Lit:      true,
		Cookware: true,
		Seed:     42,
	}
	if _, err := mcstStoveWriteGLB(glbA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcstStoveWriteGLB(glbB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// -lit=false removes flame_blue on suitcase/canister and ember_orange on woodstove.
	for _, tc := range []struct {
		style    string
		flameMat string
	}{
		{mcstStoveStyleSuitcase, "flame_blue"},
		{mcstStoveStyleCanister, "flame_blue"},
		{mcstStoveStyleWoodstove, "ember_orange"},
	} {
		_, repLit, err := mcstStoveBuildScene(mcstStoveOptions{Style: tc.style, Lit: true, Cookware: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s lit: %v", tc.style, err)
		}
		_, repDark, err := mcstStoveBuildScene(mcstStoveOptions{Style: tc.style, Lit: false, Cookware: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s unlit: %v", tc.style, err)
		}
		if slices.Contains(repDark.Materials, tc.flameMat) {
			t.Fatalf("%s: unexpected %s when -lit=false: %v", tc.style, tc.flameMat, repDark.Materials)
		}
		if repDark.Triangles >= repLit.Triangles {
			t.Fatalf("%s: expected fewer triangles when -lit=false: %d >= %d", tc.style, repDark.Triangles, repLit.Triangles)
		}

		// -cookware=false reduces triangles.
		_, repNoCook, err := mcstStoveBuildScene(mcstStoveOptions{Style: tc.style, Lit: true, Cookware: false, Seed: 3})
		if err != nil {
			t.Fatalf("%s no cookware: %v", tc.style, err)
		}
		if repNoCook.Triangles >= repLit.Triangles {
			t.Fatalf("%s: expected fewer triangles when -cookware=false: %d >= %d", tc.style, repNoCook.Triangles, repLit.Triangles)
		}
	}

	// Non-uniform custom dimensions preserve unit normals and grounded bounds.
	built, repDim, err := mcstStoveBuildScene(mcstStoveOptions{
		Style:    mcstStoveStyleWoodstove,
		Width:    0.80,
		Depth:    0.65,
		Height:   1.60,
		Lit:      true,
		Cookware: true,
		Seed:     9,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs((repDim.Bounds.Max[0]-repDim.Bounds.Min[0])-0.80) > 1e-3 ||
		math.Abs((repDim.Bounds.Max[1]-repDim.Bounds.Min[1])-1.60) > 1e-3 ||
		math.Abs((repDim.Bounds.Max[2]-repDim.Bounds.Min[2])-0.65) > 1e-3 {
		t.Fatalf("unexpected custom bounds: %+v", repDim.Bounds)
	}
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			for i, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale at %d in %s: %g", i, part.Material.Name, nLen)
				}
			}
		}
	}
}

func TestMeshCampStoveCLIExecutionAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "canister.glb")

	// JSON CLI execution.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "campstove",
		"-o", outPath,
		"-style", "canister",
		"-width", "0.18",
		"-depth", "0.18",
		"-height", "0.26",
		"-lit=true",
		"-cookware=true",
		"-seed", "19",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run JSON exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool     `json:"ok"`
		Command   string   `json:"command"`
		Output    string   `json:"output"`
		Style     string   `json:"style"`
		Width     float64  `json:"width"`
		Depth     float64  `json:"depth"`
		Height    float64  `json:"height"`
		Lit       bool     `json:"lit"`
		Cookware  bool     `json:"cookware"`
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
	if doc.Style != "canister" || math.Abs(doc.Width-0.18) > 1e-6 || math.Abs(doc.Height-0.26) > 1e-6 || !doc.Lit || !doc.Cookware || doc.Seed != 19 {
		t.Fatalf("unexpected json fields: %+v", doc)
	}
	if doc.Meshes < 5 || doc.Vertices == 0 || doc.Triangles == 0 || !doc.HasUVs {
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
	plainOut := filepath.Join(dir, "woodstove.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "campstove", "-o", plainOut, "-style", "woodstove", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=woodstove") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	// Error cases.
	errCases := [][]string{
		{"gen", "mesh", "campstove"},
		{"gen", "mesh", "campstove", "-o", filepath.Join(dir, "bad.glb"), "-style", "nuclear"},
		{"gen", "mesh", "campstove", "-o", filepath.Join(dir, "bad.glb"), "-width", "0.01"},
		{"gen", "mesh", "campstove", "-o", filepath.Join(dir, "bad.glb"), "-height", "9.9"},
		{"gen", "mesh", "campstove", "-o", filepath.Join(dir, "bad.glb"), "extra_arg"},
	}
	for _, args := range errCases {
		stdout.Reset()
		stderr.Reset()
		if got := Run(args, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d)", args, got, ExitUsage)
		}
	}
}
