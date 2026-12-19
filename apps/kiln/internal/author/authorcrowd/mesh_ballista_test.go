package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func mblsCheckMeshQuality(t *testing.T, style string, p []math3d.Vec3, n []math3d.Vec3, uv []math3d.Vec2, idx []uint32) {
	t.Helper()
	if len(p) == 0 || len(idx) == 0 {
		t.Fatalf("%s: empty mesh (verts=%d, idx=%d)", style, len(p), len(idx))
	}
	if len(n) != len(p) || len(uv) != len(p) {
		t.Fatalf("%s: mismatched attributes pos=%d norm=%d uv=%d", style, len(p), len(n), len(uv))
	}
	if len(idx)%3 != 0 {
		t.Fatalf("%s: index count %d not divisible by 3", style, len(idx))
	}
	for i := range p {
		if math.IsNaN(float64(p[i].X)) || math.IsNaN(float64(p[i].Y)) || math.IsNaN(float64(p[i].Z)) {
			t.Fatalf("%s: NaN position at %d", style, i)
		}
		nl := math.Sqrt(float64(n[i].X*n[i].X + n[i].Y*n[i].Y + n[i].Z*n[i].Z))
		if math.Abs(nl-1.0) > 1e-4 {
			t.Fatalf("%s: non-unit normal at %d: len=%v", style, i, nl)
		}
		if math.IsNaN(float64(uv[i].X)) || math.IsNaN(float64(uv[i].Y)) || math.IsInf(float64(uv[i].X), 0) || math.IsInf(float64(uv[i].Y), 0) {
			t.Fatalf("%s: non-finite UV at %d: %+v", style, i, uv[i])
		}
	}
	for i := 0; i < len(idx); i += 3 {
		i0, i1, i2 := idx[i], idx[i+1], idx[i+2]
		if int(i0) >= len(p) || int(i1) >= len(p) || int(i2) >= len(p) {
			t.Fatalf("%s: index out of range at tri %d", style, i/3)
		}
		a, b, c := p[i0], p[i1], p[i2]
		e1 := mblsV(float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z))
		e2 := mblsV(float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z))
		cr := e1.Cross(e2)
		if cr.Len() <= 1e-10 {
			continue
		}
		fn := cr.Norm()
		avgN := mblsV(
			float64(n[i0].X+n[i1].X+n[i2].X),
			float64(n[i0].Y+n[i1].Y+n[i2].Y),
			float64(n[i0].Z+n[i1].Z+n[i2].Z),
		).Norm()
		if fn.Dot(avgN) <= 0 {
			t.Fatalf("%s: inward triangle winding at tri %d (dot=%v)", style, i/3, fn.Dot(avgN))
		}
	}
}

func TestMeshBallistaAllStylesAndGrounding(t *testing.T) {
	styles := []struct {
		name     string
		wantMats int
	}{
		{MeshBallistaStyleSiege, 3},
		{MeshBallistaStyleScorpion, 3},
		{MeshBallistaStyleRampart, 3},
		{MeshBallistaStyleHarpoon, 3},
		{MeshBallistaStyleElven, 5},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBallistaOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshBallista(opts)
			if err != nil {
				t.Fatalf("BuildMeshBallista(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("Style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Materials != tc.wantMats {
				t.Fatalf("Materials = %d, want %d", rep.Materials, tc.wantMats)
			}
			if math.Abs(rep.MinY) > 1e-5 {
				t.Fatalf("MinY = %v, want 0.0 (grounded)", rep.MinY)
			}
			if rep.MaxY <= 0.5 {
				t.Fatalf("MaxY = %v, want > 0.5", rep.MaxY)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty stats: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			parts := built.Drawables[0].Parts
			if len(parts) != tc.wantMats {
				t.Fatalf("parts = %d, want %d", len(parts), tc.wantMats)
			}
			for _, part := range parts {
				mblsCheckMeshQuality(t, tc.name, part.Mesh.Positions, part.Mesh.Normals, part.Mesh.UVs, part.Mesh.Indices)
			}
			if tc.name == MeshBallistaStyleElven {
				foundEmissive := false
				for _, part := range parts {
					if part.Material.Emissive != (math3d.Vec3{}) {
						foundEmissive = true
					}
				}
				if !foundEmissive {
					t.Fatalf("elven style expected an emissive runic material")
				}
			}
		})
	}
}

func TestMeshBallistaLoadedAndElevation(t *testing.T) {
	loadedOpts := DefaultMeshBallistaOptions()
	loadedOpts.Loaded = true
	_, loadedRep, err := BuildMeshBallista(loadedOpts)
	if err != nil {
		t.Fatalf("loaded build: %v", err)
	}

	unloadedOpts := DefaultMeshBallistaOptions()
	unloadedOpts.Loaded = false
	_, unloadedRep, err := BuildMeshBallista(unloadedOpts)
	if err != nil {
		t.Fatalf("unloaded build: %v", err)
	}

	if loadedRep.Triangles <= unloadedRep.Triangles {
		t.Fatalf("loaded triangles (%d) should exceed unloaded triangles (%d)", loadedRep.Triangles, unloadedRep.Triangles)
	}

	lowOpts := DefaultMeshBallistaOptions()
	lowOpts.Elevation = -10
	_, lowRep, err := BuildMeshBallista(lowOpts)
	if err != nil {
		t.Fatalf("low elevation build: %v", err)
	}

	highOpts := DefaultMeshBallistaOptions()
	highOpts.Elevation = 40
	_, highRep, err := BuildMeshBallista(highOpts)
	if err != nil {
		t.Fatalf("high elevation build: %v", err)
	}

	if highRep.MaxY <= lowRep.MaxY {
		t.Fatalf("high elevation MaxY (%v) should exceed low elevation MaxY (%v)", highRep.MaxY, lowRep.MaxY)
	}
	if math.Abs(lowRep.MinY) > 1e-5 || math.Abs(highRep.MinY) > 1e-5 {
		t.Fatalf("expected grounded MinY=0 for both elevations, got low=%v high=%v", lowRep.MinY, highRep.MinY)
	}
}

func TestMeshBallistaDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := DefaultMeshBallistaOptions()
	opts.Style = MeshBallistaStyleHarpoon
	opts.Length = 2.6
	opts.Span = 2.2
	opts.Elevation = 18
	opts.Seed = 42
	opts.WoodColor = "#5a3920"
	opts.MetalColor = "#333940"
	opts.RopeColor = "#c7b080"

	repA, err := WriteMeshBallistaGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBallistaGLB A: %v", err)
	}
	repB, err := WriteMeshBallistaGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBallistaGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("non-deterministic report: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB output is not byte-identical for identical options and seed")
	}

	parsed, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != 3 {
		t.Fatalf("unexpected decoded glTF: meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}
}

func TestMeshBallistaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBallistaOptions)
	}{
		{"unknown style", func(o *MeshBallistaOptions) { o.Style = "trebuchet" }},
		{"length too small", func(o *MeshBallistaOptions) { o.Length = 0.1 }},
		{"length NaN", func(o *MeshBallistaOptions) { o.Length = math.NaN() }},
		{"span too large", func(o *MeshBallistaOptions) { o.Span = 50 }},
		{"elevation too low", func(o *MeshBallistaOptions) { o.Elevation = -20 }},
		{"elevation too high", func(o *MeshBallistaOptions) { o.Elevation = 50 }},
		{"bad wood color", func(o *MeshBallistaOptions) { o.WoodColor = "#xyz123" }},
		{"bad metal color", func(o *MeshBallistaOptions) { o.MetalColor = "#123" }},
		{"bad rope color", func(o *MeshBallistaOptions) { o.RopeColor = "notacolor" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBallistaOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBallista(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBallistaGLB("", DefaultMeshBallistaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
