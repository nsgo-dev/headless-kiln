package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBillboardSingle(t *testing.T) {
	opts := DefaultMeshBillboardOptions()
	opts.Layout = "single"
	opts.Width = 1.5
	opts.Height = 2.0
	opts.SubdivY = 1
	opts.WindColors = true

	built, rep, err := BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("BuildMeshBillboard(single): %v", err)
	}
	if rep.Layout != "single" || rep.Cards != 1 || rep.SubdivY != 1 ||
		rep.Vertices != 4 || rep.Triangles != 2 || !rep.DoubleSided || !rep.WindColors {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-6 || math.Abs(rep.BoundsMax[1]-2.0) > 1e-6 {
		t.Fatalf("expected grounded Y in [0, 2.0], got [%g, %g]", rep.BoundsMin[1], rep.BoundsMax[1])
	}
	if math.Abs(rep.BoundsMin[0]+0.75) > 1e-6 || math.Abs(rep.BoundsMax[0]-0.75) > 1e-6 {
		t.Fatalf("expected centered X in [-0.75, 0.75], got [%g, %g]", rep.BoundsMin[0], rep.BoundsMax[0])
	}

	part := built.Drawables[0].Parts[0]
	uMin, uMax := float32(1e9), float32(-1e9)
	vMin, vMax := float32(1e9), float32(-1e9)
	for _, uv := range part.Mesh.UVs {
		if uv.X < uMin {
			uMin = uv.X
		}
		if uv.X > uMax {
			uMax = uv.X
		}
		if uv.Y < vMin {
			vMin = uv.Y
		}
		if uv.Y > vMax {
			vMax = uv.Y
		}
	}
	if math.Abs(float64(uMin)) > 1e-6 || math.Abs(float64(uMax-1)) > 1e-6 ||
		math.Abs(float64(vMin)) > 1e-6 || math.Abs(float64(vMax-1)) > 1e-6 {
		t.Fatalf("UVs should cover [0,1]^2, got U=[%g,%g] V=[%g,%g]", uMin, uMax, vMin, vMax)
	}
}

func TestMeshBillboardLayoutsAndCounts(t *testing.T) {
	// Cross: 2 cards -> 4 tris.
	opts := DefaultMeshBillboardOptions()
	opts.Layout = "cross"
	_, rep, err := BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("cross: %v", err)
	}
	if rep.Cards != 2 || rep.Vertices != 8 || rep.Triangles != 4 {
		t.Fatalf("cross report: %+v", rep)
	}

	// Star with Cards=4 -> 8 tris.
	opts = DefaultMeshBillboardOptions()
	opts.Layout = "star"
	opts.Cards = 4
	_, rep, err = BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("star: %v", err)
	}
	if rep.Cards != 4 || rep.Vertices != 16 || rep.Triangles != 8 {
		t.Fatalf("star report: %+v", rep)
	}

	// Clump with Cards=5, SubdivY=3, Bend=0.2 -> 5 * 3 * 2 == 30 tris.
	opts = DefaultMeshBillboardOptions()
	opts.Layout = "clump"
	opts.Cards = 5
	opts.SubdivY = 3
	opts.Bend = 0.2
	_, rep, err = BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("clump: %v", err)
	}
	if rep.Cards != 5 || rep.SubdivY != 3 || rep.Vertices != 5*4*2 || rep.Triangles != 30 {
		t.Fatalf("clump report: %+v", rep)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-6 {
		t.Fatalf("clump should be grounded at Y=0, got BoundsMin[1]=%g", rep.BoundsMin[1])
	}
}

func TestMeshBillboardNormalsAndWindColors(t *testing.T) {
	// NormalMode="up": all normals (0, 1, 0), WindColors=true: bottom R=0, top R=1.
	opts := DefaultMeshBillboardOptions()
	opts.Layout = "cross"
	opts.SubdivY = 2
	opts.NormalMode = "up"
	opts.WindColors = true

	built, _, err := BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("up normals: %v", err)
	}
	part := built.Drawables[0].Parts[0]
	for i, n := range part.Mesh.Normals {
		if math.Abs(float64(n.X)) > 1e-6 || math.Abs(float64(n.Y-1)) > 1e-6 || math.Abs(float64(n.Z)) > 1e-6 {
			t.Fatalf("vert %d: expected up normal (0,1,0), got (%g,%g,%g)", i, n.X, n.Y, n.Z)
		}
	}
	if len(part.VertexColors) != len(part.Mesh.Positions) {
		t.Fatalf("expected %d vertex colors, got %d", len(part.Mesh.Positions), len(part.VertexColors))
	}
	for i, p := range part.Mesh.Positions {
		c := part.VertexColors[i]
		expected := float64(p.Y) / opts.Height
		if math.Abs(float64(c.X)-expected) > 1e-5 ||
			math.Abs(float64(c.Y)-expected) > 1e-5 ||
			math.Abs(float64(c.Z)-expected) > 1e-5 ||
			math.Abs(float64(c.W)-1.0) > 1e-5 {
			t.Fatalf("vert %d (y=%g): expected wind color %g, got (%g,%g,%g,%g)", i, p.Y, expected, c.X, c.Y, c.Z, c.W)
		}
	}

	// NormalMode="radial": normals point outward from center (0, Height/2, 0).
	opts.NormalMode = "radial"
	builtRad, _, err := BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("radial normals: %v", err)
	}
	partRad := builtRad.Drawables[0].Parts[0]
	cy := float32(opts.Height * 0.5)
	for i, p := range partRad.Mesh.Positions {
		n := partRad.Mesh.Normals[i]
		dx, dy, dz := float64(p.X), float64(p.Y-cy), float64(p.Z)
		dot := dx*float64(n.X) + dy*float64(n.Y) + dz*float64(n.Z)
		if dot <= 0 {
			t.Fatalf("vert %d: radial normal (%g,%g,%g) not pointing outward from center (dot=%g)", i, n.X, n.Y, n.Z, dot)
		}
		nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(nLen-1.0) > 1e-5 {
			t.Fatalf("vert %d: radial normal not unit length (%g)", i, nLen)
		}
	}

	// NormalMode="face" on single flat card: all normals (0, 0, 1).
	optsFace := DefaultMeshBillboardOptions()
	optsFace.Layout = "single"
	optsFace.NormalMode = "face"
	optsFace.WindColors = false
	builtFace, _, err := BuildMeshBillboard(optsFace)
	if err != nil {
		t.Fatalf("face normals: %v", err)
	}
	partFace := builtFace.Drawables[0].Parts[0]
	for i, n := range partFace.Mesh.Normals {
		if math.Abs(float64(n.X)) > 1e-6 || math.Abs(float64(n.Y)) > 1e-6 || math.Abs(float64(n.Z-1)) > 1e-6 {
			t.Fatalf("vert %d: expected face normal (0,0,1), got (%g,%g,%g)", i, n.X, n.Y, n.Z)
		}
	}
	if len(partFace.VertexColors) != 0 {
		t.Fatalf("expected no vertex colors when WindColors=false, got %d", len(partFace.VertexColors))
	}
}

func TestMeshBillboardBackfaces(t *testing.T) {
	opts := DefaultMeshBillboardOptions()
	opts.Layout = "star"
	opts.Cards = 3
	opts.SubdivY = 2
	opts.NormalMode = "face"

	_, repSingle, err := BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("front only: %v", err)
	}

	opts.Backfaces = true
	builtBack, repBack, err := BuildMeshBillboard(opts)
	if err != nil {
		t.Fatalf("with backfaces: %v", err)
	}

	if repBack.Triangles != repSingle.Triangles*2 {
		t.Fatalf("expected doubled triangles: got %d, want %d", repBack.Triangles, repSingle.Triangles*2)
	}
	if repBack.Vertices != repSingle.Vertices*2 {
		t.Fatalf("expected doubled vertices: got %d, want %d", repBack.Vertices, repSingle.Vertices*2)
	}

	// Verify back-facing vertices have inverted normals relative to front vertices.
	part := builtBack.Drawables[0].Parts[0]
	vertsPerCard := (opts.SubdivY + 1) * 2
	for card := 0; card < opts.Cards; card++ {
		frontStart := card * vertsPerCard * 2
		backStart := frontStart + vertsPerCard
		for v := 0; v < vertsPerCard; v++ {
			fn := part.Mesh.Normals[frontStart+v]
			bn := part.Mesh.Normals[backStart+v]
			if math.Abs(float64(fn.X+bn.X)) > 1e-5 ||
				math.Abs(float64(fn.Y+bn.Y)) > 1e-5 ||
				math.Abs(float64(fn.Z+bn.Z)) > 1e-5 {
				t.Fatalf("card %d vert %d: back normal (%g,%g,%g) is not inverse of front (%g,%g,%g)",
					card, v, bn.X, bn.Y, bn.Z, fn.X, fn.Y, fn.Z)
			}
		}
	}
}

func TestMeshBillboardDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "clump_a.glb")
	outB := filepath.Join(dir, "clump_b.glb")
	outSeed2 := filepath.Join(dir, "clump_seed2.glb")

	opts := DefaultMeshBillboardOptions()
	opts.Layout = "clump"
	opts.Cards = 6
	opts.SubdivY = 3
	opts.Bend = 0.25
	opts.Spread = 0.4
	opts.NormalMode = "radial"
	opts.BaseColor = "#55aa44"
	opts.MaterialName = "fern_card"
	opts.Seed = 42
	opts.WindColors = true

	repA, err := WriteMeshBillboardGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBillboardGLB A: %v", err)
	}
	repB, err := WriteMeshBillboardGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBillboardGLB B: %v", err)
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}
	if repA.Triangles != repB.Triangles || repA.Vertices != repB.Vertices {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	opts.Seed = 99
	if _, err := WriteMeshBillboardGLB(outSeed2, opts); err != nil {
		t.Fatalf("WriteMeshBillboardGLB seed2: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("different seeds should produce different clump geometry")
	}

	// GLB round-trip check via gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Meshes) != 1 || len(g.Meshes[0].Primitives) != 1 {
		t.Fatalf("expected 1 mesh with 1 primitive, got %d meshes", len(g.Meshes))
	}
	prim := g.Meshes[0].Primitives[0]
	for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0", "COLOR_0"} {
		if _, ok := prim.Attributes[attr]; !ok {
			t.Fatalf("GLB primitive missing attribute %s", attr)
		}
	}
	if len(g.Materials) != 1 {
		t.Fatalf("expected 1 material, got %d", len(g.Materials))
	}
	mat := g.Materials[0]
	if mat.Name != "fern_card" || !mat.DoubleSided || mat.AlphaMode != "MASK" {
		t.Fatalf("unexpected material: name=%q doubleSided=%v alphaMode=%q", mat.Name, mat.DoubleSided, mat.AlphaMode)
	}
}

func TestMeshBillboardInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshBillboardOptions)
	}{
		{"bad layout", func(o *MeshBillboardOptions) { o.Layout = "grid" }},
		{"negative cards", func(o *MeshBillboardOptions) { o.Cards = -1 }},
		{"single cards mismatch", func(o *MeshBillboardOptions) { o.Layout = "single"; o.Cards = 2 }},
		{"cross cards mismatch", func(o *MeshBillboardOptions) { o.Layout = "cross"; o.Cards = 3 }},
		{"star cards too low", func(o *MeshBillboardOptions) { o.Layout = "star"; o.Cards = 1 }},
		{"star cards too high", func(o *MeshBillboardOptions) { o.Layout = "star"; o.Cards = 13 }},
		{"clump cards too low", func(o *MeshBillboardOptions) { o.Layout = "clump"; o.Cards = 1 }},
		{"clump cards too high", func(o *MeshBillboardOptions) { o.Layout = "clump"; o.Cards = 17 }},
		{"zero width", func(o *MeshBillboardOptions) { o.Width = 0 }},
		{"negative height", func(o *MeshBillboardOptions) { o.Height = -1 }},
		{"nan width", func(o *MeshBillboardOptions) { o.Width = math.NaN() }},
		{"subdiv too low", func(o *MeshBillboardOptions) { o.SubdivY = 0 }},
		{"subdiv too high", func(o *MeshBillboardOptions) { o.SubdivY = 9 }},
		{"bend too low", func(o *MeshBillboardOptions) { o.Bend = -1.5 }},
		{"bend too high", func(o *MeshBillboardOptions) { o.Bend = 1.5 }},
		{"negative spread", func(o *MeshBillboardOptions) { o.Spread = -0.1 }},
		{"bad normal mode", func(o *MeshBillboardOptions) { o.NormalMode = "tangent" }},
		{"bad color", func(o *MeshBillboardOptions) { o.BaseColor = "#xyz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBillboardOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshBillboard(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBillboardGLB("", DefaultMeshBillboardOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
