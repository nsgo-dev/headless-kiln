package authornormal

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func marrModMakeBoxBuilt(minX, minY, minZ, maxX, maxY, maxZ float32) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ},
		{X: maxX, Y: minY, Z: minZ},
		{X: maxX, Y: maxY, Z: minZ},
		{X: minX, Y: maxY, Z: minZ},
		{X: minX, Y: minY, Z: maxZ},
		{X: maxX, Y: minY, Z: maxZ},
		{X: maxX, Y: maxY, Z: maxZ},
		{X: minX, Y: maxY, Z: maxZ},
	}
	normals := make([]math3d.Vec3, len(positions))
	tangents := make([]math3d.Vec4, len(positions))
	uvs := make([]math3d.Vec2, len(positions))
	for i := range positions {
		normals[i] = math3d.Vec3{X: 1, Y: 0, Z: 0}
		tangents[i] = math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}
		uvs[i] = math3d.Vec2{X: float32(i) * 0.125, Y: 0.5}
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		4, 6, 5, 4, 7, 6,
		0, 4, 5, 0, 5, 1,
		3, 2, 6, 3, 6, 7,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Tangents:  tangents,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.85,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func marrModAssertClose(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol=%g)", label, got, want, tol)
	}
}

func TestMeshArrayModLinear(t *testing.T) {
	b := marrModMakeBoxBuilt(0, 0, 0, 1, 1, 1)
	opts := MeshArrayModOptions{
		Mode:  "linear",
		Count: 4,
	}

	rep, err := ArrayMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ArrayMeshBuilt(linear): %v", err)
	}
	if rep.Mode != "linear" || rep.PrimitivesProcessed != 1 || rep.InstancesCreated != 4 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.VerticesBefore != 8 || rep.VerticesAfter != 32 {
		t.Fatalf("expected vertices 8->32, got %d->%d", rep.VerticesBefore, rep.VerticesAfter)
	}
	if rep.TrianglesBefore != 8 || rep.TrianglesAfter != 32 {
		t.Fatalf("expected triangles 8->32, got %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	// Default Relative=(1,0,0) expands X extent from [0,1] to [0,4].
	marrModAssertClose(t, "minX", rep.BoundsMin[0], 0.0, 1e-5)
	marrModAssertClose(t, "maxX", rep.BoundsMax[0], 4.0, 1e-5)
	marrModAssertClose(t, "minY", rep.BoundsMin[1], 0.0, 1e-5)
	marrModAssertClose(t, "maxY", rep.BoundsMax[1], 1.0, 1e-5)
	marrModAssertClose(t, "minZ", rep.BoundsMin[2], 0.0, 1e-5)
	marrModAssertClose(t, "maxZ", rep.BoundsMax[2], 1.0, 1e-5)

	part := b.Drawables[0].Parts[0]
	if len(part.Mesh.UVs) != 32 || len(part.Mesh.Normals) != 32 || len(part.Mesh.Tangents) != 32 {
		t.Fatalf("attributes not duplicated: uvs=%d normals=%d tangents=%d", len(part.Mesh.UVs), len(part.Mesh.Normals), len(part.Mesh.Tangents))
	}
	if part.Material.Name != "stone" {
		t.Fatalf("material name lost: %q", part.Material.Name)
	}
}

func TestMeshArrayModRadial(t *testing.T) {
	b := marrModMakeBoxBuilt(-0.5, -0.5, -0.5, 0.5, 0.5, 0.5)
	opts := DefaultMeshArrayModOptions()
	opts.Mode = "radial"
	opts.Count = 6
	opts.Radius = 3.0
	opts.Axis = "y"
	opts.AlignTangent = true

	rep, err := ArrayMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ArrayMeshBuilt(radial): %v", err)
	}
	if rep.Mode != "radial" || rep.InstancesCreated != 6 {
		t.Fatalf("unexpected radial report: %+v", rep)
	}
	if rep.TrianglesAfter != rep.TrianglesBefore*6 {
		t.Fatalf("expected 6x triangles, got %d->%d", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	// Symmetric bounds around origin in X and Z.
	marrModAssertClose(t, "symX", rep.BoundsMin[0]+rep.BoundsMax[0], 0.0, 1e-5)
	marrModAssertClose(t, "symZ", rep.BoundsMin[2]+rep.BoundsMax[2], 0.0, 1e-5)
	marrModAssertClose(t, "maxX", rep.BoundsMax[0], 3.5, 1e-5)
	marrModAssertClose(t, "minX", rep.BoundsMin[0], -3.5, 1e-5)

	// Instance 3 is at 180 deg around Y, so its normal (1,0,0) should rotate to (-1,0,0).
	part := b.Drawables[0].Parts[0]
	n3 := part.Mesh.Normals[3*8]
	marrModAssertClose(t, "inst3 normal.X", float64(n3.X), -1.0, 1e-5)
	marrModAssertClose(t, "inst3 normal.Z", float64(n3.Z), 0.0, 1e-5)
	tg3 := part.Mesh.Tangents[3*8]
	marrModAssertClose(t, "inst3 tangent.Z", float64(tg3.Z), -1.0, 1e-5)
}

func TestMeshArrayModGrid(t *testing.T) {
	b := marrModMakeBoxBuilt(0, 0, 0, 2, 1, 3)
	opts := MeshArrayModOptions{
		Mode: "grid",
		Cols: 2,
		Rows: 3,
	}

	rep, err := ArrayMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ArrayMeshBuilt(grid): %v", err)
	}
	if rep.Mode != "grid" || rep.InstancesCreated != 6 {
		t.Fatalf("expected 6 grid instances, got %+v", rep)
	}
	if rep.TrianglesAfter != rep.TrianglesBefore*6 || rep.VerticesAfter != rep.VerticesBefore*6 {
		t.Fatalf("expected 6x geometry, got verts %d->%d tris %d->%d",
			rep.VerticesBefore, rep.VerticesAfter, rep.TrianglesBefore, rep.TrianglesAfter)
	}
	// Default Relative=(1,0,1): width 2 * 2 cols = 4, depth 3 * 3 rows = 9.
	marrModAssertClose(t, "minX", rep.BoundsMin[0], 0.0, 1e-5)
	marrModAssertClose(t, "maxX", rep.BoundsMax[0], 4.0, 1e-5)
	marrModAssertClose(t, "minZ", rep.BoundsMin[2], 0.0, 1e-5)
	marrModAssertClose(t, "maxZ", rep.BoundsMax[2], 9.0, 1e-5)
}

func TestMeshArrayModStepRotAndScale(t *testing.T) {
	b := marrModMakeBoxBuilt(0, 0, 0, 1, 2, 1)
	opts := DefaultMeshArrayModOptions()
	opts.Mode = "linear"
	opts.Count = 3
	opts.Offset = [3]float64{0, 2, 0}
	opts.StepRotY = 90.0
	opts.StepScale = 0.5
	opts.HasStepScale = true

	rep, err := ArrayMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ArrayMeshBuilt(step rot/scale): %v", err)
	}
	if rep.InstancesCreated != 3 {
		t.Fatalf("expected 3 instances, got %d", rep.InstancesCreated)
	}

	part := b.Drawables[0].Parts[0]
	// Copy 1: rotated +90 deg around Y, scaled by 0.5, translated by (0,2,0).
	// Vertex (1,2,0) -> scaled (0.5,1,0) -> rotY(+90) (0,1,-0.5) -> translated (0,3,-0.5).
	v1 := part.Mesh.Positions[1*8+2]
	marrModAssertClose(t, "copy1.X", float64(v1.X), 0.0, 1e-5)
	marrModAssertClose(t, "copy1.Y", float64(v1.Y), 3.0, 1e-5)
	marrModAssertClose(t, "copy1.Z", float64(v1.Z), -0.5, 1e-5)

	// Copy 1 normal (1,0,0) rotated +90 deg around Y -> (0,0,-1).
	n1 := part.Mesh.Normals[1*8]
	marrModAssertClose(t, "copy1 normal.X", float64(n1.X), 0.0, 1e-5)
	marrModAssertClose(t, "copy1 normal.Z", float64(n1.Z), -1.0, 1e-5)

	// Copy 2: scale = 0.25, height = 2 * 0.25 = 0.5, translated by Y=4 -> max Y = 4.5.
	marrModAssertClose(t, "maxY", rep.BoundsMax[1], 4.5, 1e-5)
}

func TestMeshArrayModJitterDeterminism(t *testing.T) {
	makeRun := func(seed int64) []math3d.Vec3 {
		b := marrModMakeBoxBuilt(0, 0, 0, 1, 1, 1)
		opts := DefaultMeshArrayModOptions()
		opts.Mode = "linear"
		opts.Count = 5
		opts.Jitter = 0.25
		opts.Seed = seed
		if _, err := ArrayMeshBuilt(b, opts); err != nil {
			t.Fatalf("ArrayMeshBuilt(seed=%d): %v", seed, err)
		}
		return b.Drawables[0].Parts[0].Mesh.Positions
	}

	p1 := makeRun(42)
	p2 := makeRun(42)
	p3 := makeRun(99)

	if len(p1) != len(p2) || len(p1) != len(p3) {
		t.Fatalf("position count mismatch: %d, %d, %d", len(p1), len(p2), len(p3))
	}
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("same seed not deterministic at vertex %d: %v != %v", i, p1[i], p2[i])
		}
	}
	differs := false
	for i := range p1 {
		if p1[i] != p3[i] {
			differs = true
			break
		}
	}
	if !differs {
		t.Fatalf("different seeds produced identical jittered positions")
	}
}

func TestMeshArrayModInvalidOptions(t *testing.T) {
	if _, err := ArrayMeshBuilt(nil, DefaultMeshArrayModOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	cases := []struct {
		name string
		mod  func(*MeshArrayModOptions)
	}{
		{"bad mode", func(o *MeshArrayModOptions) { o.Mode = "spiral" }},
		{"bad axis", func(o *MeshArrayModOptions) { o.Axis = "w" }},
		{"count negative", func(o *MeshArrayModOptions) { o.Count = -1 }},
		{"count too large", func(o *MeshArrayModOptions) { o.Count = 257 }},
		{"cols too large", func(o *MeshArrayModOptions) { o.Cols = 65 }},
		{"rows negative", func(o *MeshArrayModOptions) { o.Rows = -2 }},
		{"negative radius", func(o *MeshArrayModOptions) { o.Radius = -0.5 }},
		{"arc zero explicit", func(o *MeshArrayModOptions) { o.ArcDeg = 0; o.HasArc = true }},
		{"arc out of range", func(o *MeshArrayModOptions) { o.ArcDeg = 400 }},
		{"step-scale too small", func(o *MeshArrayModOptions) { o.StepScale = 0.05; o.HasStepScale = true }},
		{"step-scale too large", func(o *MeshArrayModOptions) { o.StepScale = 5.5; o.HasStepScale = true }},
		{"negative jitter", func(o *MeshArrayModOptions) { o.Jitter = -0.1 }},
		{"nan offset", func(o *MeshArrayModOptions) { o.Offset[0] = math.NaN() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := marrModMakeBoxBuilt(0, 0, 0, 1, 1, 1)
			opts := DefaultMeshArrayModOptions()
			tc.mod(&opts)
			if _, err := ArrayMeshBuilt(b, opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestMeshArrayModGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")

	src := marrModMakeBoxBuilt(0, 0, 0, 1, 1, 1)
	glb, _, err := sceneexportglb.ExportGLB(src, nil)
	if err != nil {
		t.Fatalf("export src glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write src glb: %v", err)
	}

	opts := DefaultMeshArrayModOptions()
	opts.Mode = "linear"
	opts.Count = 3

	rep, err := ArrayMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ArrayMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.InstancesCreated != 3 {
		t.Fatalf("unexpected GLB report: %+v", rep)
	}
	marrModAssertClose(t, "maxX", rep.BoundsMax[0], 3.0, 1e-5)

	loaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(outPath)), filepath.Base(outPath), scenecore2.ImportOptions{})
	if err != nil || len(ds) > 0 && loaded == nil {
		t.Fatalf("reload output glb: err=%v ds=%v", err, ds)
	}
	if len(loaded.Built.Drawables) != 1 || len(loaded.Built.Drawables[0].Parts) != 1 {
		t.Fatalf("expected single draw-call primitive, got drawables=%d", len(loaded.Built.Drawables))
	}
	if got := len(loaded.Built.Drawables[0].Parts[0].Mesh.Positions); got != 24 {
		t.Fatalf("expected 24 vertices after reload, got %d", got)
	}
}
