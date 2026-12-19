package authornormal

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildZeppelinAllPresets(t *testing.T) {
	presets := []struct {
		name     string
		wantMats int
	}{
		{"transatlantic", 5},
		{"military", 5},
		{"steampunk", 5},
		{"cyberpunk", 6},
		{"dreadnought", 5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshZeppelinOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshZeppelin(opts)
			if err != nil {
				t.Fatalf("BuildMeshZeppelin(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes != tc.wantMats || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantMats {
				t.Fatalf("expected %d submeshes for %s, got %d (materials=%v)", tc.wantMats, tc.name, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ < opts.Length*0.95 || spanZ > opts.Length*1.15 {
				t.Fatalf("%s Z span %v outside expected range around length %v", tc.name, spanZ, opts.Length)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildZeppelinParametersAffectGeometry(t *testing.T) {
	base := DefaultMeshZeppelinOptions()
	base.Preset = "transatlantic"
	_, repBase, err := BuildMeshZeppelin(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	// More engines add geometry.
	noEng := base
	noEng.Engines = 0
	_, repNoEng, err := BuildMeshZeppelin(noEng)
	if err != nil {
		t.Fatalf("no engines: %v", err)
	}
	if repBase.Triangles <= repNoEng.Triangles {
		t.Fatalf("expected engines=4 (%d tris) > engines=0 (%d tris)", repBase.Triangles, repNoEng.Triangles)
	}

	// More ribs add geometry.
	moreRibs := base
	moreRibs.Ribs = 28
	_, repRibs, err := BuildMeshZeppelin(moreRibs)
	if err != nil {
		t.Fatalf("more ribs: %v", err)
	}
	if repRibs.Triangles <= repBase.Triangles {
		t.Fatalf("expected ribs=28 (%d tris) > ribs=14 (%d tris)", repRibs.Triangles, repBase.Triangles)
	}

	// More segments add geometry.
	moreSegs := base
	moreSegs.Segments = 36
	_, repSegs, err := BuildMeshZeppelin(moreSegs)
	if err != nil {
		t.Fatalf("more segments: %v", err)
	}
	if repSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected segments=36 (%d tris) > segments=24 (%d tris)", repSegs.Triangles, repBase.Triangles)
	}

	// Wider finSpan widens overall height/width bounds.
	wideFins := base
	wideFins.FinSpan = 12.0
	_, repWide, err := BuildMeshZeppelin(wideFins)
	if err != nil {
		t.Fatalf("wide fins: %v", err)
	}
	if repWide.BoundsMax[0] <= repBase.BoundsMax[0] {
		t.Fatalf("expected larger finSpan to widen X bounds: wide=%v base=%v", repWide.BoundsMax[0], repBase.BoundsMax[0])
	}

	// Different propAngle changes propeller blade coordinates.
	rotProp := base
	rotProp.PropAngle = 77.5
	builtA, _, err := BuildMeshZeppelin(base)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	builtB, _, err := BuildMeshZeppelin(rotProp)
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	posA := builtA.Drawables[0].Parts[3].Mesh.Positions
	posB := builtB.Drawables[0].Parts[3].Mesh.Positions
	if len(posA) != len(posB) {
		t.Fatalf("expected same vertex count for propAngle change")
	}
	differs := false
	for i := range posA {
		if posA[i] != posB[i] {
			differs = true
			break
		}
	}
	if !differs {
		t.Fatalf("expected propAngle change to rotate propeller vertices")
	}
}

func TestBuildZeppelinDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "zep_a.glb")
	outB := filepath.Join(dir, "zep_b.glb")
	outC := filepath.Join(dir, "zep_c.glb")

	opts := DefaultMeshZeppelinOptions()
	opts.Preset = "dreadnought"
	opts.HullColor = "#5c646d"
	opts.StripeColor = "#a83228"
	opts.GondolaColor = "#2d333a"
	opts.MetalColor = "#889098"
	opts.LightColor = "#ff8822"
	opts.Seed = 42

	repA, err := WriteMeshZeppelinGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshZeppelinGLB A: %v", err)
	}
	repB, err := WriteMeshZeppelinGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshZeppelinGLB B: %v", err)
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
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshZeppelinGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshZeppelinGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildZeppelinValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshZeppelinOptions)
	}{
		{"bad preset", func(o *MeshZeppelinOptions) { o.Preset = "balloon" }},
		{"zero length", func(o *MeshZeppelinOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshZeppelinOptions) { o.Length = -10 }},
		{"nan length", func(o *MeshZeppelinOptions) { o.Length = math.NaN() }},
		{"zero radius", func(o *MeshZeppelinOptions) { o.Radius = 0 }},
		{"zero finSpan", func(o *MeshZeppelinOptions) { o.FinSpan = 0 }},
		{"neg engines", func(o *MeshZeppelinOptions) { o.Engines = -1 }},
		{"too many engines", func(o *MeshZeppelinOptions) { o.Engines = 9 }},
		{"too few ribs", func(o *MeshZeppelinOptions) { o.Ribs = 3 }},
		{"too many ribs", func(o *MeshZeppelinOptions) { o.Ribs = 49 }},
		{"nan propAngle", func(o *MeshZeppelinOptions) { o.PropAngle = math.NaN() }},
		{"low segments", func(o *MeshZeppelinOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshZeppelinOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshZeppelinOptions) { o.HullColor = "silver" }},
		{"bad stripe color", func(o *MeshZeppelinOptions) { o.StripeColor = "#12345" }},
		{"bad gondola color", func(o *MeshZeppelinOptions) { o.GondolaColor = "#zzzzzz" }},
		{"bad metal color", func(o *MeshZeppelinOptions) { o.MetalColor = "brass" }},
		{"bad light color", func(o *MeshZeppelinOptions) { o.LightColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshZeppelinOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshZeppelin(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshZeppelinGLB("   ", DefaultMeshZeppelinOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
