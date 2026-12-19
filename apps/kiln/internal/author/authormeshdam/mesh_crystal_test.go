package authormeshdam

import (
	"bytes"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshCrystalAllStyles(t *testing.T) {
	for _, style := range MeshCrystalStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCrystalOptions()
			opts.Style = style
			opts.Height = 1.65
			opts.Shards = 8
			opts.Sides = 6
			opts.Seed = 42

			glb, rep, err := BuildMeshCrystalGLB(opts)
			if err != nil {
				t.Fatalf("BuildMeshCrystalGLB(%s): %v", style, err)
			}
			if len(glb) == 0 || rep.Bytes != len(glb) {
				t.Fatalf("unexpected GLB size: len=%d report=%d", len(glb), rep.Bytes)
			}
			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 2 || len(rep.Materials) != 2 {
				t.Fatalf("expected 2 submeshes/materials with base=true, got submeshes=%d mats=%v", rep.Submeshes, rep.Materials)
			}

			// Verify grounding at Y = 0 and exact height normalization.
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Errorf("not grounded at Y=0: boundsMin=%v", rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Errorf("height mismatch: boundsMax[1]=%v, want %v", rep.BoundsMax[1], opts.Height)
			}

			// GLB round-trip check via gltf.Load.
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Materials) != 2 {
				t.Fatalf("gltf materials=%d, want 2", len(doc.Materials))
			}

			totalPrims := 0
			for _, m := range doc.Meshes {
				for _, prim := range m.Primitives {
					totalPrims++
					for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0"} {
						if _, ok := prim.Attributes[attr]; !ok {
							t.Errorf("primitive missing attribute %s", attr)
						}
					}
				}
			}
			if totalPrims != 2 {
				t.Errorf("total primitives=%d, want 2", totalPrims)
			}

			cryMat := doc.Materials[0]
			baseMat := doc.Materials[1]
			if cryMat.RoughnessFactor >= baseMat.RoughnessFactor {
				t.Errorf("crystal roughness (%v) should be glossier than rock base (%v)", cryMat.RoughnessFactor, baseMat.RoughnessFactor)
			}
			if cryMat.EmissiveFactor.X <= 0 && cryMat.EmissiveFactor.Y <= 0 && cryMat.EmissiveFactor.Z <= 0 {
				t.Errorf("expected non-zero emissive with glow=true, got %+v", cryMat.EmissiveFactor)
			}
			if style == mcryStyleOre && cryMat.MetallicFactor < 0.5 {
				t.Errorf("expected metallic ore material, got metallic=%v", cryMat.MetallicFactor)
			}

			// Verify unit outward flat-shaded normals on raw generated geometry.
			mcryAssertBuilderNormals(t, opts)
		})
	}
}

func mcryAssertBuilderNormals(t *testing.T, opts MeshCrystalOptions) {
	t.Helper()
	rng := rand.New(rand.NewSource(opts.Seed))
	cry := &mcryBuilder{}
	base := &mcryBuilder{}
	switch opts.Style {
	case mcryStyleCluster:
		mcryBuildCluster(cry, base, opts, rng)
	case mcryStyleSpire:
		mcryBuildSpire(cry, base, opts, rng)
	case mcryStyleGeode:
		mcryBuildGeode(cry, base, opts, rng)
	case mcryStyleOre:
		mcryBuildOre(cry, base, opts, rng)
	case mcryStyleFloating:
		mcryBuildFloating(cry, base, opts, rng)
	}
	mcryNormalizeAndGround([]*mcryBuilder{cry, base}, opts.Height)

	for _, b := range []*mcryBuilder{cry, base} {
		if len(b.pos) != len(b.nrm) || len(b.pos) != len(b.uv) {
			t.Fatalf("attribute length mismatch: pos=%d nrm=%d uv=%d", len(b.pos), len(b.nrm), len(b.uv))
		}
		for i := 0; i < len(b.idx); i += 3 {
			i0, i1, i2 := b.idx[i], b.idx[i+1], b.idx[i+2]
			p0, p1, p2 := b.pos[i0], b.pos[i1], b.pos[i2]
			e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
			e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
			faceN := math3d.Vec3{
				X: e1.Y*e2.Z - e1.Z*e2.Y,
				Y: e1.Z*e2.X - e1.X*e2.Z,
				Z: e1.X*e2.Y - e1.Y*e2.X,
			}
			fl := math.Sqrt(float64(faceN.X*faceN.X + faceN.Y*faceN.Y + faceN.Z*faceN.Z))
			if fl < 1e-8 {
				continue
			}
			fnx, fny, fnz := float64(faceN.X)/fl, float64(faceN.Y)/fl, float64(faceN.Z)/fl
			for _, vi := range []uint32{i0, i1, i2} {
				n := b.nrm[vi]
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nl-1.0) > 1e-3 {
					t.Fatalf("non-unit normal %+v (len=%v)", n, nl)
				}
				dot := float64(n.X)*fnx + float64(n.Y)*fny + float64(n.Z)*fnz
				if dot < 0.99 {
					t.Fatalf("normal %+v does not match outward face normal (dot=%v)", n, dot)
				}
			}
		}
	}
}

func TestMeshCrystalShardsAndSides(t *testing.T) {
	opts1 := DefaultMeshCrystalOptions()
	opts1.Shards = 1
	opts1.Base = false
	_, rep1, err := BuildMeshCrystalGLB(opts1)
	if err != nil {
		t.Fatalf("shards=1: %v", err)
	}

	opts8 := opts1
	opts8.Shards = 8
	_, rep8, err := BuildMeshCrystalGLB(opts8)
	if err != nil {
		t.Fatalf("shards=8: %v", err)
	}

	opts16 := opts1
	opts16.Shards = 16
	_, rep16, err := BuildMeshCrystalGLB(opts16)
	if err != nil {
		t.Fatalf("shards=16: %v", err)
	}

	if !(rep1.Triangles < rep8.Triangles && rep8.Triangles < rep16.Triangles) {
		t.Fatalf("expected monotonic triangle growth with shards: 1->%d, 8->%d, 16->%d",
			rep1.Triangles, rep8.Triangles, rep16.Triangles)
	}

	// Single 6-sided prism has 6 quads (12 tris) + 6 top tris + 6 bottom tris = 24 tris.
	if rep1.Triangles != 24 {
		t.Errorf("single 6-sided shard triangles=%d, want 24", rep1.Triangles)
	}

	opts4 := opts1
	opts4.Sides = 4
	_, rep4, err := BuildMeshCrystalGLB(opts4)
	if err != nil {
		t.Fatalf("sides=4: %v", err)
	}
	opts8s := opts1
	opts8s.Sides = 8
	_, rep8s, err := BuildMeshCrystalGLB(opts8s)
	if err != nil {
		t.Fatalf("sides=8: %v", err)
	}
	if rep4.Triangles != 16 || rep8s.Triangles != 32 {
		t.Errorf("unexpected prism triangles for sides 4/8: got %d / %d, want 16 / 32", rep4.Triangles, rep8s.Triangles)
	}
}

func TestMeshCrystalGlowAndBaseToggles(t *testing.T) {
	opts := DefaultMeshCrystalOptions()
	opts.Glow = false
	opts.Base = false
	opts.CrystalColor = "#ff44aa"

	glb, rep, err := BuildMeshCrystalGLB(opts)
	if err != nil {
		t.Fatalf("BuildMeshCrystalGLB: %v", err)
	}
	if rep.Glow || rep.Base {
		t.Fatalf("expected glow=false base=false, got glow=%v base=%v", rep.Glow, rep.Base)
	}
	if rep.Submeshes != 1 || len(rep.Materials) != 1 {
		t.Fatalf("expected 1 submesh/material with base=false, got %d / %v", rep.Submeshes, rep.Materials)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Errorf("not grounded at Y=0 when base=false: boundsMin=%v", rep.BoundsMin)
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Materials) != 1 {
		t.Fatalf("expected 1 gltf material, got %d", len(doc.Materials))
	}
	em := doc.Materials[0].EmissiveFactor
	if em.X != 0 || em.Y != 0 || em.Z != 0 {
		t.Errorf("expected zero emissive when glow=false, got %+v", em)
	}
}

func TestMeshCrystalDeterminism(t *testing.T) {
	opts := DefaultMeshCrystalOptions()
	opts.Style = mcryStyleFloating
	opts.Seed = 1337

	glbA, repA, err := BuildMeshCrystalGLB(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	glbB, repB, err := BuildMeshCrystalGLB(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("same seed produced non-deterministic GLB output")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between deterministic runs")
	}

	opts.Seed = 9999
	glbC, _, err := BuildMeshCrystalGLB(opts)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(glbA, glbC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshCrystalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCrystalOptions)
	}{
		{"invalid_style", func(o *MeshCrystalOptions) { o.Style = "diamond" }},
		{"zero_height", func(o *MeshCrystalOptions) { o.Height = 0 }},
		{"negative_height", func(o *MeshCrystalOptions) { o.Height = -2.0 }},
		{"nan_height", func(o *MeshCrystalOptions) { o.Height = math.NaN() }},
		{"shards_too_low", func(o *MeshCrystalOptions) { o.Shards = 0 }},
		{"shards_too_high", func(o *MeshCrystalOptions) { o.Shards = 25 }},
		{"sides_too_low", func(o *MeshCrystalOptions) { o.Sides = 3 }},
		{"sides_too_high", func(o *MeshCrystalOptions) { o.Sides = 9 }},
		{"bad_crystal_color", func(o *MeshCrystalOptions) { o.CrystalColor = "#zzzzzz" }},
		{"bad_base_color", func(o *MeshCrystalOptions) { o.BaseColor = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCrystalOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCrystalGLB(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateMeshCrystalGLB("   ", DefaultMeshCrystalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestMeshCrystalGenerateToFile(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "nested", "cave_crystal.glb")
	opts := DefaultMeshCrystalOptions()
	opts.Style = mcryStyleGeode
	opts.Shards = 12
	opts.Seed = 7

	rep, err := GenerateMeshCrystalGLB(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateMeshCrystalGLB: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("report output=%q, want %q", rep.Output, outPath)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if len(raw) != rep.Bytes {
		t.Fatalf("file bytes=%d, report=%d", len(raw), rep.Bytes)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load written file: %v", err)
	}
}
