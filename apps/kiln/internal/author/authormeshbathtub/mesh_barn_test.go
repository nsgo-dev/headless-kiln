package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mbrnVerifyBuiltGeometry(t *testing.T, opts MeshBarnOptions) MeshBarnReport {
	t.Helper()
	built, rep, err := BuildMeshBarn(opts)
	if err != nil {
		t.Fatalf("BuildMeshBarn(%+v): %v", opts, err)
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
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) < 3 {
		t.Fatalf("style %q unexpected drawables/parts count: drawables=%d parts=%d",
			opts.Style, len(built.Drawables), len(built.Drawables[0].Parts))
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
			if !mbrnIsFinite(float64(p.X)) || !mbrnIsFinite(float64(p.Y)) || !mbrnIsFinite(float64(p.Z)) {
				t.Fatalf("style %q part[%d] pos[%d] non-finite: %+v", opts.Style, pi, vi, p)
			}
			if p.Y < -1e-4 {
				t.Fatalf("style %q part[%d] pos[%d] below Y=0: %v", opts.Style, pi, vi, p.Y)
			}
		}
		for vi, n := range m.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if !mbrnIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("style %q part[%d] normal[%d] not unit length: %+v (len=%v)", opts.Style, pi, vi, n, l)
			}
		}
		for vi, uv := range m.UVs {
			if !mbrnIsFinite(float64(uv.X)) || !mbrnIsFinite(float64(uv.Y)) {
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
	return rep
}

func TestMeshBarnAllStylesAndGLBRoundTrip(t *testing.T) {
	styles := []MeshBarnStyle{
		MeshBarnGambrel,
		MeshBarnSilo,
		MeshBarnStable,
		MeshBarnShed,
		MeshBarnGranary,
	}
	dir := t.TempDir()
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultMeshBarnOptions()
			opts.Style = st
			opts.Seed = 42

			rep := mbrnVerifyBuiltGeometry(t, opts)
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Fatalf("style %q expected positive default dims, got %+v", st, rep)
			}

			outPath := filepath.Join(dir, string(st)+".glb")
			wrep, err := WriteMeshBarnGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBarnGLB(%s): %v", st, err)
			}
			if wrep.Output != outPath || wrep.Style != st {
				t.Fatalf("unexpected report: %+v", wrep)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(wrep.Materials) {
				t.Fatalf("style %q decoded glb mismatch: meshes=%d mats=%d wantMats=%d",
					st, len(parsed.Meshes), len(parsed.Materials), len(wrep.Materials))
			}
		})
	}
}

func TestMeshBarnGambrelSiloAttachment(t *testing.T) {
	baseOpts := DefaultMeshBarnOptions()
	baseOpts.Style = MeshBarnGambrel
	baseOpts.Silo = false
	baseRep := mbrnVerifyBuiltGeometry(t, baseOpts)
	if baseRep.Silo {
		t.Fatalf("expected Silo=false in report")
	}

	siloOpts := baseOpts
	siloOpts.Silo = true
	siloRep := mbrnVerifyBuiltGeometry(t, siloOpts)
	if !siloRep.Silo {
		t.Fatalf("expected Silo=true in report")
	}
	if siloRep.Triangles <= baseRep.Triangles+200 {
		t.Fatalf("expected attached silo to add substantial geometry: with=%d without=%d",
			siloRep.Triangles, baseRep.Triangles)
	}
	if siloRep.MaxY <= baseRep.MaxY {
		t.Fatalf("expected attached silo to rise taller than barn cupola: with=%v without=%v",
			siloRep.MaxY, baseRep.MaxY)
	}
}

func TestMeshBarnCustomDimensionsAndGranaryPierCount(t *testing.T) {
	// Compact square granary uses 4 staddle-stone piers; elongated granary uses 6.
	shortOpts := DefaultMeshBarnOptions()
	shortOpts.Style = MeshBarnGranary
	shortOpts.Width = 4.5
	shortOpts.Depth = 4.2
	shortOpts.Height = 5.0
	shortRep := mbrnVerifyBuiltGeometry(t, shortOpts)

	longOpts := shortOpts
	longOpts.Depth = 7.0
	longRep := mbrnVerifyBuiltGeometry(t, longOpts)
	if longRep.Triangles <= shortRep.Triangles {
		t.Fatalf("expected 6-pier elongated granary (%d tris) > 4-pier compact granary (%d tris)",
			longRep.Triangles, shortRep.Triangles)
	}
}

func TestMeshBarnDeterminismAndCustomColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshBarnOptions()
	opts.Style = MeshBarnGambrel
	opts.Silo = true
	opts.Seed = 777
	opts.WallColor = "#882211"
	opts.RoofColor = "#22262A"
	opts.TrimColor = "#F5F2EB"

	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshBarnGLB(outA, opts); err != nil {
		t.Fatalf("WriteMeshBarnGLB A: %v", err)
	}
	if _, err := WriteMeshBarnGLB(outB, opts); err != nil {
		t.Fatalf("WriteMeshBarnGLB B: %v", err)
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
		t.Fatalf("identical seed produced different GLB bytes")
	}

	optsC := opts
	optsC.Seed = 778
	outC := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshBarnGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshBarnGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seed produced identical GLB bytes")
	}
}

func TestMeshBarnValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshBarnOptions
	}{
		{"bad-style", MeshBarnOptions{Style: "castle"}},
		{"neg-width", MeshBarnOptions{Style: MeshBarnGambrel, Width: -1}},
		{"neg-depth", MeshBarnOptions{Style: MeshBarnGambrel, Depth: -2}},
		{"neg-height", MeshBarnOptions{Style: MeshBarnGambrel, Height: -3}},
		{"nan-width", MeshBarnOptions{Style: MeshBarnGambrel, Width: math.NaN()}},
		{"inf-height", MeshBarnOptions{Style: MeshBarnSilo, Height: math.Inf(1)}},
		{"bad-wall-color", MeshBarnOptions{Style: MeshBarnGambrel, WallColor: "red"}},
		{"bad-roof-color", MeshBarnOptions{Style: MeshBarnShed, RoofColor: "#12345"}},
		{"bad-trim-color", MeshBarnOptions{Style: MeshBarnGranary, TrimColor: "#ZZZZZZ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshBarn(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshBarnGLB("", DefaultMeshBarnOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
