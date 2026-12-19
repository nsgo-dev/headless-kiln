package authormeshuvcopy

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestTentAllStylesGeometryIntegrity(t *testing.T) {
	for _, style := range MeshTentStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshTentOptions()
			opts.Style = style
			opts.Width = 3.0
			opts.Depth = 3.6
			opts.Height = 2.4
			opts.Sag = 0.15
			opts.Segments = 10
			opts.OpenFront = true
			opts.Ropes = true
			opts.Seed = 42

			built, rep, err := BuildMeshTentBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshTentBuilt(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 3 {
				t.Fatalf("expected multi-material output (>= 3 materials), got %v", rep.Materials)
			}
			if !slices.Contains(rep.Materials, "tent_fabric") || !slices.Contains(rep.Materials, "tent_wood") {
				t.Fatalf("expected tent_fabric and tent_wood in materials, got %v", rep.Materials)
			}
			if rep.Bounds.Min[1] < -0.05 || rep.Bounds.Min[1] > 0.05 {
				t.Errorf("expected grounded min Y near 0, got %v", rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] < opts.Height*0.85 {
				t.Errorf("expected peak Y near %v, got %v", opts.Height, rep.Bounds.Max[1])
			}

			// Verify every vertex, normal, UV, and index in the built parts.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d nrm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !mtntIsFinite(float64(pos.X)) || !mtntIsFinite(float64(pos.Y)) || !mtntIsFinite(float64(pos.Z)) {
							t.Fatalf("part %s vertex %d non-finite: %v", p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mtntIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal %d not unit length: %v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mtntIsFinite(float64(uv.X)) || !mtntIsFinite(float64(uv.Y)) {
							t.Fatalf("part %s uv %d non-finite: %v", p.Material.Name, i, uv)
						}
						if uv.X < -1e-4 || uv.X > 1+1e-4 || uv.Y < -1e-4 || uv.Y > 1+1e-4 {
							t.Fatalf("part %s uv %d out of [0,1]: %v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range: %d >= %d", p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestTentDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultMeshTentOptions()
	optsA.Style = "aframe"
	optsA.Seed = 12345

	built1, rep1, err := BuildMeshTentBuilt(optsA)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	built2, rep2, err := BuildMeshTentBuilt(optsA)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("counts differ across identical runs: %+v vs %+v", rep1, rep2)
	}
	p1 := built1.Drawables[0].Parts[0].Mesh.Positions
	p2 := built2.Drawables[0].Parts[0].Mesh.Positions
	if len(p1) != len(p2) {
		t.Fatalf("position count mismatch: %d vs %d", len(p1), len(p2))
	}
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("non-deterministic vertex %d: %v vs %v", i, p1[i], p2[i])
		}
	}

	// Different seed should vary cloth ripple positions.
	optsB := optsA
	optsB.Seed = 99999
	built3, _, err := BuildMeshTentBuilt(optsB)
	if err != nil {
		t.Fatalf("third build: %v", err)
	}
	p3 := built3.Drawables[0].Parts[0].Mesh.Positions
	diffs := 0
	for i := range p1 {
		if p1[i] != p3[i] {
			diffs++
		}
	}
	if diffs == 0 {
		t.Fatalf("expected different seed to change organic cloth ripple vertices")
	}
}

func TestTentSagRopesAndOpenFrontToggles(t *testing.T) {
	// 1. Sag increases inward/downward displacement on cloth.
	base := DefaultMeshTentOptions()
	base.Style = "tarp"
	base.Sag = 0.0
	bZero, _, err := BuildMeshTentBuilt(base)
	if err != nil {
		t.Fatalf("sag=0: %v", err)
	}
	sagged := base
	sagged.Sag = 0.35
	bSag, _, err := BuildMeshTentBuilt(sagged)
	if err != nil {
		t.Fatalf("sag=0.35: %v", err)
	}
	meanY := func(pos []float32) float64 {
		sum := 0.0
		for _, y := range pos {
			sum += float64(y)
		}
		return sum / float64(len(pos))
	}
	var yZero, ySag []float32
	for _, v := range bZero.Drawables[0].Parts[0].Mesh.Positions {
		yZero = append(yZero, v.Y)
	}
	for _, v := range bSag.Drawables[0].Parts[0].Mesh.Positions {
		ySag = append(ySag, v.Y)
	}
	if meanY(ySag) >= meanY(yZero) {
		t.Errorf("expected sag=0.35 to lower mean tarp Y: sag=%v zero=%v", meanY(ySag), meanY(yZero))
	}

	// 2. Ropes toggle removes tent_rope material and reduces triangles.
	withRopes := DefaultMeshTentOptions()
	withRopes.Style = "aframe"
	withRopes.Ropes = true
	_, repWithRopes, err := BuildMeshTentBuilt(withRopes)
	if err != nil {
		t.Fatalf("with ropes: %v", err)
	}
	noRopes := withRopes
	noRopes.Ropes = false
	_, repNoRopes, err := BuildMeshTentBuilt(noRopes)
	if err != nil {
		t.Fatalf("no ropes: %v", err)
	}
	if !slices.Contains(repWithRopes.Materials, "tent_rope") {
		t.Errorf("expected tent_rope when ropes=true, got %v", repWithRopes.Materials)
	}
	if slices.Contains(repNoRopes.Materials, "tent_rope") {
		t.Errorf("expected no tent_rope when ropes=false, got %v", repNoRopes.Materials)
	}
	if repNoRopes.Triangles >= repWithRopes.Triangles {
		t.Errorf("expected fewer triangles without ropes: noRopes=%d withRopes=%d",
			repNoRopes.Triangles, repWithRopes.Triangles)
	}

	// 3. OpenFront toggle changes geometry for aframe and yurt.
	for _, style := range []string{"aframe", "yurt"} {
		openOpts := DefaultMeshTentOptions()
		openOpts.Style = style
		openOpts.OpenFront = true
		_, repOpen, err := BuildMeshTentBuilt(openOpts)
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		closedOpts := openOpts
		closedOpts.OpenFront = false
		_, repClosed, err := BuildMeshTentBuilt(closedOpts)
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		if repOpen.Triangles == repClosed.Triangles && repOpen.Vertices == repClosed.Vertices {
			t.Errorf("%s: expected open-front toggle to change geometry counts", style)
		}
	}
}

func TestTentValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshTentOptions)
		want string
	}{
		{"bad style", func(o *MeshTentOptions) { o.Style = "igloo" }, "unsupported style"},
		{"zero width", func(o *MeshTentOptions) { o.Width = 0 }, "width"},
		{"neg depth", func(o *MeshTentOptions) { o.Depth = -1 }, "depth"},
		{"nan height", func(o *MeshTentOptions) { o.Height = math.NaN() }, "height"},
		{"sag negative", func(o *MeshTentOptions) { o.Sag = -0.1 }, "sag"},
		{"sag too large", func(o *MeshTentOptions) { o.Sag = 0.5 }, "sag"},
		{"segments too low", func(o *MeshTentOptions) { o.Segments = 1 }, "segments"},
		{"segments too high", func(o *MeshTentOptions) { o.Segments = 100 }, "segments"},
		{"bad fabric color", func(o *MeshTentOptions) { o.FabricColor = "not-hex" }, "fabric-color"},
		{"bad wood color", func(o *MeshTentOptions) { o.WoodColor = "#12345" }, "wood-color"},
		{"bad stripe color", func(o *MeshTentOptions) { o.StripeColor = "#zzzzzz" }, "stripe-color"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshTentOptions()
			tc.edit(&o)
			_, _, err := BuildMeshTentBuilt(o)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestTentFileExportGLBAndJSON(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshTentOptions()
	opts.Style = "pavilion"
	opts.FabricColor = "#e8dfd0"
	opts.WoodColor = "#5a3c24"
	opts.StripeColor = "#224488"

	glbPath := filepath.Join(dir, "pavilion.glb")
	repGLB, err := BuildMeshTentFile(glbPath, opts)
	if err != nil {
		t.Fatalf("BuildMeshTentFile(.glb): %v", err)
	}
	if repGLB.Format != "glb" || repGLB.Bytes <= 0 {
		t.Fatalf("unexpected GLB report: %+v", repGLB)
	}
	rawGLB, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	doc, err := gltf.Load(rawGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Materials) < 3 {
		t.Fatalf("expected multi-material GLB, got meshes=%d materials=%d", len(doc.Meshes), len(doc.Materials))
	}

	jsonPath := filepath.Join(dir, "pavilion.json")
	repJSON, err := BuildMeshTentFile(jsonPath, opts)
	if err != nil {
		t.Fatalf("BuildMeshTentFile(.json): %v", err)
	}
	if repJSON.Format != "json" || repJSON.Bytes <= 0 {
		t.Fatalf("unexpected JSON report: %+v", repJSON)
	}
	rawJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json: %v", err)
	}
	var parsed mtntSceneJSON
	if err := json.Unmarshal(rawJSON, &parsed); err != nil {
		t.Fatalf("unmarshal scene json: %v", err)
	}
	if parsed.Style != "pavilion" || len(parsed.Meshes) < 3 || len(parsed.Materials) < 3 {
		t.Fatalf("unexpected parsed scene json: style=%q meshes=%d materials=%d",
			parsed.Style, len(parsed.Meshes), len(parsed.Materials))
	}

	// Unsupported extension should fail.
	if _, err := BuildMeshTentFile(filepath.Join(dir, "tent.obj"), opts); err == nil {
		t.Fatalf("expected error for unsupported .obj extension")
	}
}
