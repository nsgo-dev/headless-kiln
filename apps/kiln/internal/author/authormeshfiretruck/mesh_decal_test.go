package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdclMakeGroundPlaneBuilt(size float32) *scenemodel.Built {
	h := size * 0.5
	positions := []math3d.Vec3{
		{X: -h, Y: 0, Z: h},
		{X: h, Y: 0, Z: h},
		{X: h, Y: 0, Z: -h},
		{X: -h, Y: 0, Z: -h},
	}
	normals := []math3d.Vec3{
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	uvs := []math3d.Vec2{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 1, Y: 1},
		{X: 0, Y: 1},
	}
	indices := []uint32{0, 1, 2, 0, 2, 3}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ground")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ground": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ground",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "ground_mat",
					BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
					Roughness: 0.8,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mdclMakeUnitCubeBuilt() *scenemodel.Built {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{v3(0, 0, 1), [4]math3d.Vec3{v3(-0.5, -0.5, 0.5), v3(0.5, -0.5, 0.5), v3(0.5, 0.5, 0.5), v3(-0.5, 0.5, 0.5)}},
		{v3(0, 0, -1), [4]math3d.Vec3{v3(0.5, -0.5, -0.5), v3(-0.5, -0.5, -0.5), v3(-0.5, 0.5, -0.5), v3(0.5, 0.5, -0.5)}},
		{v3(1, 0, 0), [4]math3d.Vec3{v3(0.5, -0.5, 0.5), v3(0.5, -0.5, -0.5), v3(0.5, 0.5, -0.5), v3(0.5, 0.5, 0.5)}},
		{v3(-1, 0, 0), [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(-0.5, -0.5, 0.5), v3(-0.5, 0.5, 0.5), v3(-0.5, 0.5, -0.5)}},
		{v3(0, 1, 0), [4]math3d.Vec3{v3(-0.5, 0.5, 0.5), v3(0.5, 0.5, 0.5), v3(0.5, 0.5, -0.5), v3(-0.5, 0.5, -0.5)}},
		{v3(0, -1, 0), [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(0.5, -0.5, -0.5), v3(0.5, -0.5, 0.5), v3(-0.5, -0.5, 0.5)}},
	}
	uvsQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvsQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cube")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "cube_mat",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
					Roughness: 0.7,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshDecalGroundPlaneClipAndUVs(t *testing.T) {
	built := mdclMakeGroundPlaneBuilt(4.0)
	opts := DefaultMeshDecalOptions()
	opts.Origin = [3]float64{0, 0, 0}
	opts.Direction = [3]float64{0, -1, 0}
	opts.Width = 1.0
	opts.Height = 1.0
	opts.Depth = 1.0
	opts.Offset = 0.01

	rep, err := ProjectMeshDecalBuilt(built, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecalBuilt: %v", err)
	}
	if rep.SurfaceTriangles != 2 {
		t.Fatalf("SurfaceTriangles = %d, want 2", rep.SurfaceTriangles)
	}
	if rep.DecalTriangles < 2 {
		t.Fatalf("DecalTriangles = %d, want >= 2", rep.DecalTriangles)
	}
	if rep.ClippedTriangles != 2 {
		t.Fatalf("ClippedTriangles = %d, want 2", rep.ClippedTriangles)
	}
	if rep.RejectedAngle != 0 {
		t.Fatalf("RejectedAngle = %d, want 0", rep.RejectedAngle)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 standalone decal drawable/part, got %d drawables", len(built.Drawables))
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	if len(mesh.Positions) != rep.DecalVertices || len(mesh.UVs) != rep.DecalVertices || len(mesh.Normals) != rep.DecalVertices {
		t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d rep=%d",
			len(mesh.Positions), len(mesh.Normals), len(mesh.UVs), rep.DecalVertices)
	}

	minX, maxX := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	minU, maxU := math.Inf(1), math.Inf(-1)
	minV, maxV := math.Inf(1), math.Inf(-1)
	for i, p := range mesh.Positions {
		if math.Abs(float64(p.Y)-0.01) > 1e-5 {
			t.Fatalf("vert[%d].Y = %v, want 0.01", i, p.Y)
		}
		if float64(p.X) < minX {
			minX = float64(p.X)
		}
		if float64(p.X) > maxX {
			maxX = float64(p.X)
		}
		if float64(p.Z) < minZ {
			minZ = float64(p.Z)
		}
		if float64(p.Z) > maxZ {
			maxZ = float64(p.Z)
		}

		uv := mesh.UVs[i]
		if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
			t.Fatalf("vert[%d] UV out of [0,1]^2: %+v", i, uv)
		}
		if float64(uv.X) < minU {
			minU = float64(uv.X)
		}
		if float64(uv.X) > maxU {
			maxU = float64(uv.X)
		}
		if float64(uv.Y) < minV {
			minV = float64(uv.Y)
		}
		if float64(uv.Y) > maxV {
			maxV = float64(uv.Y)
		}
	}
	if math.Abs(minX-(-0.5)) > 1e-5 || math.Abs(maxX-0.5) > 1e-5 ||
		math.Abs(minZ-(-0.5)) > 1e-5 || math.Abs(maxZ-0.5) > 1e-5 {
		t.Fatalf("XZ bounds = [%v, %v] x [%v, %v], want [-0.5, 0.5] x [-0.5, 0.5]", minX, maxX, minZ, maxZ)
	}
	if math.Abs(minU) > 1e-5 || math.Abs(maxU-1) > 1e-5 ||
		math.Abs(minV) > 1e-5 || math.Abs(maxV-1) > 1e-5 {
		t.Fatalf("UV bounds = [%v, %v] x [%v, %v], want [0, 1] x [0, 1]", minU, maxU, minV, maxV)
	}
}

func TestMeshDecalCubeMaxAngleRejectsSidesAndBottom(t *testing.T) {
	built := mdclMakeUnitCubeBuilt()
	opts := DefaultMeshDecalOptions()
	opts.Origin = [3]float64{0, 0.5, 0}
	opts.Direction = [3]float64{0, -1, 0}
	opts.Width = 2.0
	opts.Height = 2.0
	opts.Depth = 2.0
	opts.MaxAngle = 60.0
	opts.Offset = 0.005

	rep, err := ProjectMeshDecalBuilt(built, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecalBuilt: %v", err)
	}
	if rep.SurfaceTriangles != 12 {
		t.Fatalf("SurfaceTriangles = %d, want 12", rep.SurfaceTriangles)
	}
	if rep.RejectedAngle != 10 {
		t.Fatalf("RejectedAngle = %d, want 10 (4 sides + bottom)", rep.RejectedAngle)
	}
	if rep.DecalTriangles != 2 {
		t.Fatalf("DecalTriangles = %d, want 2 (top face only)", rep.DecalTriangles)
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	for i, p := range mesh.Positions {
		if math.Abs(float64(p.Y)-0.505) > 1e-5 {
			t.Fatalf("vert[%d].Y = %v, want 0.505 (top face + offset)", i, p.Y)
		}
	}
}

func TestMeshDecalRollDeg45(t *testing.T) {
	built := mdclMakeGroundPlaneBuilt(4.0)
	opts := DefaultMeshDecalOptions()
	opts.Origin = [3]float64{0, 0, 0}
	opts.Direction = [3]float64{0, -1, 0}
	opts.Width = 1.0
	opts.Height = 1.0
	opts.Depth = 1.0
	opts.RollDeg = 45.0
	opts.Offset = 0.002

	rep, err := ProjectMeshDecalBuilt(built, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecalBuilt: %v", err)
	}
	if rep.DecalTriangles < 2 {
		t.Fatalf("DecalTriangles = %d, want >= 2", rep.DecalTriangles)
	}

	// A 1x1 square rotated by 45 degrees has half-diagonal sqrt(2)/2 along world X and Z.
	wantHalf := math.Sqrt2 * 0.5
	if math.Abs(rep.BoundsMin[0]-(-wantHalf)) > 1e-4 || math.Abs(rep.BoundsMax[0]-wantHalf) > 1e-4 ||
		math.Abs(rep.BoundsMin[2]-(-wantHalf)) > 1e-4 || math.Abs(rep.BoundsMax[2]-wantHalf) > 1e-4 {
		t.Fatalf("rotated bounds = min %v max %v, want XZ in [%.4f, %.4f]",
			rep.BoundsMin, rep.BoundsMax, -wantHalf, wantHalf)
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	for i, uv := range mesh.UVs {
		if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
			t.Fatalf("rolled vert[%d] UV out of [0,1]^2: %+v", i, uv)
		}
	}
}

func TestMeshDecalIncludeSurfaceAndMaterial(t *testing.T) {
	built := mdclMakeGroundPlaneBuilt(4.0)
	opts := DefaultMeshDecalOptions()
	opts.MaterialName = "scorch_mark"
	opts.Color = "#ff0000"
	opts.IncludeSurface = true

	rep, err := ProjectMeshDecalBuilt(built, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecalBuilt: %v", err)
	}
	if !rep.IncludeSurface {
		t.Fatalf("expected IncludeSurface=true in report")
	}
	if len(built.Drawables) != 2 {
		t.Fatalf("Drawables = %d, want 2 (surface + decal)", len(built.Drawables))
	}
	if built.Drawables[0].Object != "ground" {
		t.Fatalf("first drawable = %q, want ground", built.Drawables[0].Object)
	}
	decalPart := built.Drawables[1].Parts[0]
	if decalPart.Material.Name != "scorch_mark" {
		t.Fatalf("decal material name = %q, want scorch_mark", decalPart.Material.Name)
	}
	if decalPart.Material.BaseColor.X < 0.99 || decalPart.Material.BaseColor.Y > 0.01 || decalPart.Material.BaseColor.Z > 0.01 {
		t.Fatalf("decal BaseColor = %+v, want linear red", decalPart.Material.BaseColor)
	}
}

func TestMeshDecalGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "ground.glb")
	out1 := filepath.Join(dir, "decal1.glb")
	out2 := filepath.Join(dir, "decal2.glb")

	glbIn, _, err := sceneexportglb.ExportGLB(mdclMakeGroundPlaneBuilt(4.0), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshDecalOptions()
	opts.Width = 1.2
	opts.Height = 0.8
	opts.RollDeg = 30
	opts.Offset = 0.01
	opts.Color = "#336699"

	rep1, err := ProjectMeshDecalGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecalGLB run 1: %v", err)
	}
	rep2, err := ProjectMeshDecalGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecalGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.DecalTriangles != rep2.DecalTriangles || rep1.DecalVertices != rep2.DecalVertices {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	// Round-trip reload the exported GLB.
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "decal1.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("reload decal1.glb: %v", err)
	}
	if len(ds) > 0 {
		for _, d := range ds {
			if d.Severity == "error" {
				t.Fatalf("reload diagnostic error: %s", d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		t.Fatalf("reloaded scene unexpected: %+v", sc)
	}
	reloadedMesh := sc.Built.Drawables[0].Parts[0].Mesh
	if len(reloadedMesh.Indices)/3 != rep1.DecalTriangles {
		t.Fatalf("reloaded triangles = %d, want %d", len(reloadedMesh.Indices)/3, rep1.DecalTriangles)
	}
}

func TestMeshDecalInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshDecalOptions)
	}{
		{"zero direction", func(o *MeshDecalOptions) { o.Direction = [3]float64{0, 0, 0} }},
		{"non-positive width", func(o *MeshDecalOptions) { o.Width = 0 }},
		{"negative height", func(o *MeshDecalOptions) { o.Height = -1 }},
		{"non-positive depth", func(o *MeshDecalOptions) { o.Depth = 0 }},
		{"negative offset", func(o *MeshDecalOptions) { o.Offset = -0.001 }},
		{"zero max-angle", func(o *MeshDecalOptions) { o.MaxAngle = 0 }},
		{"max-angle > 180", func(o *MeshDecalOptions) { o.MaxAngle = 181 }},
		{"invalid color", func(o *MeshDecalOptions) { o.Color = "red" }},
		{"NaN origin", func(o *MeshDecalOptions) { o.Origin[0] = math.NaN() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDecalOptions()
			tc.mutate(&opts)
			if _, err := ProjectMeshDecalBuilt(mdclMakeGroundPlaneBuilt(4.0), opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := ProjectMeshDecalBuilt(nil, DefaultMeshDecalOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	if _, err := ProjectMeshDecalGLB("", "out.glb", DefaultMeshDecalOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := ProjectMeshDecalGLB("in.glb", "", DefaultMeshDecalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
