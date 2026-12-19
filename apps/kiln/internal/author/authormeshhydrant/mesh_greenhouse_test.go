package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mgrhVerifyBuiltGeometry(t *testing.T, opts MeshGreenhouseOptions) {
	t.Helper()
	built, rep, err := BuildMeshGreenhouse(opts)
	if err != nil {
		t.Fatalf("BuildMeshGreenhouse(%+v): %v", opts, err)
	}
	if rep.Vertices <= 0 || rep.Triangles <= 0 {
		t.Fatalf("empty geometry for style %q: verts=%d tris=%d", opts.Style, rep.Vertices, rep.Triangles)
	}
	if math.Abs(rep.MinY) > 1e-5 {
		t.Fatalf("style %q not grounded at Y=0: MinY=%v", opts.Style, rep.MinY)
	}
	if rep.MaxY <= 0 {
		t.Fatalf("style %q invalid MaxY=%v", opts.Style, rep.MaxY)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
		t.Fatalf("style %q unexpected drawables/parts", opts.Style)
	}

	totalVerts := 0
	totalTris := 0
	for pi, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("style %q part[%d] empty mesh", opts.Style, pi)
		}
		if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
			t.Fatalf("style %q part[%d] attr len mismatch: pos=%d norm=%d uv=%d",
				opts.Style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("style %q part[%d] index count %d not multiple of 3", opts.Style, pi, len(m.Indices))
		}
		for vi, p := range m.Positions {
			if !mgrhIsFinite(float64(p.X)) || !mgrhIsFinite(float64(p.Y)) || !mgrhIsFinite(float64(p.Z)) {
				t.Fatalf("style %q part[%d] pos[%d] non-finite: %+v", opts.Style, pi, vi, p)
			}
			if p.Y < -1e-4 {
				t.Fatalf("style %q part[%d] pos[%d] below Y=0: %v", opts.Style, pi, vi, p.Y)
			}
		}
		for vi, n := range m.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if !mgrhIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("style %q part[%d] normal[%d] not unit length: %+v (len=%v)", opts.Style, pi, vi, n, l)
			}
		}
		for vi, uv := range m.UVs {
			if !mgrhIsFinite(float64(uv.X)) || !mgrhIsFinite(float64(uv.Y)) {
				t.Fatalf("style %q part[%d] uv[%d] non-finite: %+v", opts.Style, pi, vi, uv)
			}
		}
		nVerts := uint32(len(m.Positions))
		for ii, idx := range m.Indices {
			if idx >= nVerts {
				t.Fatalf("style %q part[%d] index[%d]=%d out of range [0,%d)", opts.Style, pi, ii, idx, nVerts)
			}
		}
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
	}
	if totalVerts != rep.Vertices || totalTris != rep.Triangles {
		t.Fatalf("style %q report counts (%d, %d) != actual (%d, %d)",
			opts.Style, rep.Vertices, rep.Triangles, totalVerts, totalTris)
	}
}

func TestMeshGreenhouseAllStylesAndGLBRoundTrip(t *testing.T) {
	styles := []MeshGreenhouseStyle{
		MeshGreenhouseGarden,
		MeshGreenhouseVictorian,
		MeshGreenhouseBiodome,
		MeshGreenhouseHoop,
		MeshGreenhouseLeanto,
	}
	dir := t.TempDir()
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshGreenhouseOptions()
			opts.Style = st

			mgrhVerifyBuiltGeometry(t, opts)

			outPath := filepath.Join(dir, string(st)+".glb")
			rep, err := WriteMeshGreenhouseGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshGreenhouseGLB(%s): %v", st, err)
			}
			if rep.Output != outPath || rep.Style != st {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if math.Abs(rep.MaxY-opts.Height) > 0.25 {
				t.Fatalf("style %q MaxY=%v far from target Height=%v", st, rep.MaxY, opts.Height)
			}
			for _, wantMat := range []string{"greenhouse_base", "greenhouse_frame", "greenhouse_glass", "greenhouse_bed_box", "greenhouse_soil"} {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("style %q missing material %q in %v", st, wantMat, rep.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(rep.Materials) {
				t.Fatalf("style %q decoded glb mismatch: meshes=%d mats=%d wantMats=%d",
					st, len(parsed.Meshes), len(parsed.Materials), len(rep.Materials))
			}
		})
	}
}

func TestMeshGreenhouseBedsToggle(t *testing.T) {
	styles := []MeshGreenhouseStyle{
		MeshGreenhouseGarden,
		MeshGreenhouseVictorian,
		MeshGreenhouseBiodome,
		MeshGreenhouseHoop,
		MeshGreenhouseLeanto,
	}
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			withBeds := DefaultMeshGreenhouseOptions()
			withBeds.Style = st
			withBeds.Beds = true
			_, repWith, err := BuildMeshGreenhouse(withBeds)
			if err != nil {
				t.Fatalf("beds=true: %v", err)
			}

			noBeds := withBeds
			noBeds.Beds = false
			mgrhVerifyBuiltGeometry(t, noBeds)
			_, repWithout, err := BuildMeshGreenhouse(noBeds)
			if err != nil {
				t.Fatalf("beds=false: %v", err)
			}

			if repWith.Triangles <= repWithout.Triangles {
				t.Fatalf("style %q expected beds=true (%d tris) > beds=false (%d tris)",
					st, repWith.Triangles, repWithout.Triangles)
			}
			if !slices.Contains(repWith.Materials, "greenhouse_soil") {
				t.Fatalf("style %q beds=true missing greenhouse_soil", st)
			}
			if slices.Contains(repWithout.Materials, "greenhouse_soil") || slices.Contains(repWithout.Materials, "greenhouse_bed_box") {
				t.Fatalf("style %q beds=false should omit bed/soil materials, got %v", st, repWithout.Materials)
			}
		})
	}
}

func TestMeshGreenhouseDeterminismAndCustomColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshGreenhouseOptions()
	opts.Style = MeshGreenhouseBiodome
	opts.Width = 5.0
	opts.Depth = 6.5
	opts.Height = 3.5
	opts.FrameColor = "#223344"
	opts.BaseColor = "#556677"
	opts.GlassColor = "#99DDFF"

	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshGreenhouseGLB(outA, opts); err != nil {
		t.Fatalf("WriteMeshGreenhouseGLB A: %v", err)
	}
	if _, err := WriteMeshGreenhouseGLB(outB, opts); err != nil {
		t.Fatalf("WriteMeshGreenhouseGLB B: %v", err)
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
		t.Fatalf("identical options produced different GLB bytes")
	}

	optsDiff := opts
	optsDiff.GlassColor = "#AAEECC"
	outC := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshGreenhouseGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGreenhouseGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different glass-color produced identical GLB bytes")
	}
}

func TestMeshGreenhouseValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshGreenhouseOptions)
	}{
		{"unknown-style", func(o *MeshGreenhouseOptions) { o.Style = "igloo" }},
		{"zero-width", func(o *MeshGreenhouseOptions) { o.Width = 0 }},
		{"neg-depth", func(o *MeshGreenhouseOptions) { o.Depth = -3 }},
		{"nan-height", func(o *MeshGreenhouseOptions) { o.Height = math.NaN() }},
		{"inf-width", func(o *MeshGreenhouseOptions) { o.Width = math.Inf(1) }},
		{"bad-frame-color", func(o *MeshGreenhouseOptions) { o.FrameColor = "#XYZ123" }},
		{"bad-base-color", func(o *MeshGreenhouseOptions) { o.BaseColor = "12345" }},
		{"bad-glass-color", func(o *MeshGreenhouseOptions) { o.GlassColor = "#1234567" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGreenhouseOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshGreenhouse(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshGreenhouseGLB("   ", DefaultMeshGreenhouseOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
