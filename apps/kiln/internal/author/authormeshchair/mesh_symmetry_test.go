package authormeshchair

import (
	"bytes"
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

func msymTestBoxMesh(minX, maxX, minY, maxY, minZ, maxZ float32) render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
		u [4]math3d.Vec2
	}
	faces := []faceSpec{
		{
			math3d.Vec3{Z: 1},
			[4]math3d.Vec3{{X: minX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ}},
			[4]math3d.Vec2{{X: 0.1, Y: 0.1}, {X: 0.4, Y: 0.1}, {X: 0.4, Y: 0.4}, {X: 0.1, Y: 0.4}},
		},
		{
			math3d.Vec3{Z: -1},
			[4]math3d.Vec3{{X: maxX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: minZ}, {X: minX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ}},
			[4]math3d.Vec2{{X: 0.1, Y: 0.1}, {X: 0.4, Y: 0.1}, {X: 0.4, Y: 0.4}, {X: 0.1, Y: 0.4}},
		},
		{
			math3d.Vec3{X: 1},
			[4]math3d.Vec3{{X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: maxZ}},
			[4]math3d.Vec2{{X: 0.2, Y: 0.2}, {X: 0.5, Y: 0.2}, {X: 0.5, Y: 0.5}, {X: 0.2, Y: 0.5}},
		},
		{
			math3d.Vec3{X: -1},
			[4]math3d.Vec3{{X: minX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: minZ}},
			[4]math3d.Vec2{{X: 0.2, Y: 0.2}, {X: 0.5, Y: 0.2}, {X: 0.5, Y: 0.5}, {X: 0.2, Y: 0.5}},
		},
		{
			math3d.Vec3{Y: 1},
			[4]math3d.Vec3{{X: minX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: minZ}, {X: minX, Y: maxY, Z: minZ}},
			[4]math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.4, Y: 0.2}, {X: 0.4, Y: 0.5}, {X: 0.1, Y: 0.5}},
		},
		{
			math3d.Vec3{Y: -1},
			[4]math3d.Vec3{{X: minX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: maxZ}, {X: minX, Y: minY, Z: maxZ}},
			[4]math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.4, Y: 0.2}, {X: 0.4, Y: 0.5}, {X: 0.1, Y: 0.5}},
		},
	}

	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, f.u[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func msymTestMergeMeshes(a, b render3d.Mesh) render3d.Mesh {
	out := render3d.Mesh{
		Positions: append(append([]math3d.Vec3{}, a.Positions...), b.Positions...),
		Normals:   append(append([]math3d.Vec3{}, a.Normals...), b.Normals...),
		UVs:       append(append([]math3d.Vec2{}, a.UVs...), b.UVs...),
		Indices:   append([]uint32{}, a.Indices...),
	}
	off := uint32(len(a.Positions))
	for _, idx := range b.Indices {
		out.Indices = append(out.Indices, off+idx)
	}
	return out
}

func msymTestBuiltFromMesh(m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func msymTestSignedVolume(m *render3d.Mesh) float64 {
	var vol6 float64
	tc := len(m.Indices) / 3
	for t := range tc {
		p0 := m.Positions[m.Indices[t*3]]
		p1 := m.Positions[m.Indices[t*3+1]]
		p2 := m.Positions[m.Indices[t*3+2]]
		a := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		b := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		c := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		cr := msymCross3(b, c)
		vol6 += a[0]*cr[0] + a[1]*cr[1] + a[2]*cr[2]
	}
	return vol6 / 6.0
}

func TestMeshSymmetryAsymmetricDiscardAndMirror(t *testing.T) {
	// Cube on x in [0, 1] plus an asymmetric protrusion on x in [-0.8, -0.2].
	rightCube := msymTestBoxMesh(0, 1, 0, 1, 0, 1)
	leftProtrusion := msymTestBoxMesh(-0.8, -0.2, 0.2, 0.8, 0.2, 0.8)
	built := msymTestBuiltFromMesh(msymTestMergeMeshes(rightCube, leftProtrusion))

	opts := DefaultMeshSymmetryOptions()
	opts.Direction = "+x-to--x"
	rep, err := SymmetrizeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("SymmetrizeMeshBuilt: %v", err)
	}

	if rep.InputTriangles != 24 {
		t.Fatalf("InputTriangles = %d, want 24", rep.InputTriangles)
	}
	if rep.KeptHalfTriangles == 0 {
		t.Fatalf("KeptHalfTriangles = 0, want > 0")
	}
	if rep.OutputTriangles != 2*rep.KeptHalfTriangles {
		t.Fatalf("OutputTriangles = %d, want 2 * KeptHalfTriangles (%d)", rep.OutputTriangles, 2*rep.KeptHalfTriangles)
	}
	if math.Abs(rep.BoundsMin[0]+1.0) > 1e-4 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-4 {
		t.Fatalf("X bounds = [%v, %v], want [-1, 1]", rep.BoundsMin[0], rep.BoundsMax[0])
	}
	if math.Abs(rep.BoundsMin[0]+rep.BoundsMax[0]) > 1e-5 {
		t.Fatalf("bounds not symmetric: minX=%v maxX=%v", rep.BoundsMin[0], rep.BoundsMax[0])
	}

	vol := msymTestSignedVolume(&built.Drawables[0].Parts[0].Mesh)
	if math.Abs(vol-2.0) > 1e-4 {
		t.Fatalf("signed volume = %v, want +2.0 (outward watertight box)", vol)
	}
}

func TestMeshSymmetryStraddlingClipAndSnap(t *testing.T) {
	// Box straddling x = 0: x in [-0.3, 1.0], y in [0, 1], z in [0, 1].
	built := msymTestBuiltFromMesh(msymTestBoxMesh(-0.3, 1.0, 0, 1, 0, 1))

	opts := DefaultMeshSymmetryOptions()
	opts.Direction = "+x-to--x"
	rep, err := SymmetrizeMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("SymmetrizeMeshBuilt: %v", err)
	}

	if rep.CenterSnappedVerts == 0 {
		t.Fatalf("CenterSnappedVerts = 0, want > 0")
	}
	if rep.OutputTriangles != 2*rep.KeptHalfTriangles {
		t.Fatalf("OutputTriangles = %d, want %d", rep.OutputTriangles, 2*rep.KeptHalfTriangles)
	}
	if math.Abs(rep.BoundsMin[0]+1.0) > 1e-4 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-4 {
		t.Fatalf("X bounds = [%v, %v], want [-1, 1]", rep.BoundsMin[0], rep.BoundsMax[0])
	}

	mesh := &built.Drawables[0].Parts[0].Mesh
	vol := msymTestSignedVolume(mesh)
	if math.Abs(vol-2.0) > 1e-4 {
		t.Fatalf("signed volume = %v, want +2.0 (watertight symmetric box [-1,1]x[0,1]x[0,1])", vol)
	}

	// Verify all seam vertices sit exactly on x = 0 (zero center-line crack).
	seamCount := 0
	for _, p := range mesh.Positions {
		if math.Abs(float64(p.X)) < 1e-3 {
			if p.X != 0 {
				t.Fatalf("seam vertex not snapped to x=0: %+v", p)
			}
			seamCount++
		}
	}
	if seamCount == 0 {
		t.Fatal("expected seam vertices at x=0")
	}
}

func TestMeshSymmetryUVShiftAndMirror(t *testing.T) {
	t.Run("ShiftUV", func(t *testing.T) {
		built := msymTestBuiltFromMesh(msymTestBoxMesh(0, 1, 0, 1, 0, 1))
		opts := DefaultMeshSymmetryOptions()
		opts.ShiftUV = 1.0
		if _, err := SymmetrizeMeshBuilt(built, opts); err != nil {
			t.Fatalf("SymmetrizeMeshBuilt: %v", err)
		}
		uvs := built.Drawables[0].Parts[0].Mesh.UVs
		half := len(uvs) / 2
		if half == 0 {
			t.Fatal("expected UVs")
		}
		for i := range half {
			got := float64(uvs[half+i].X)
			want := float64(uvs[i].X) + 1.0
			if math.Abs(got-want) > 1e-5 {
				t.Fatalf("mirrored UV[%d].X = %v, want %v", i, got, want)
			}
		}
	})

	t.Run("MirrorUV", func(t *testing.T) {
		built := msymTestBuiltFromMesh(msymTestBoxMesh(0, 1, 0, 1, 0, 1))
		opts := DefaultMeshSymmetryOptions()
		opts.MirrorUV = true
		if _, err := SymmetrizeMeshBuilt(built, opts); err != nil {
			t.Fatalf("SymmetrizeMeshBuilt: %v", err)
		}
		uvs := built.Drawables[0].Parts[0].Mesh.UVs
		half := len(uvs) / 2
		for i := range half {
			got := float64(uvs[half+i].X)
			want := 1.0 - float64(uvs[i].X)
			if math.Abs(got-want) > 1e-5 {
				t.Fatalf("mirrored UV[%d].X = %v, want %v", i, got, want)
			}
		}
	})
}

func TestMeshSymmetryDirectionsAndRecomputeNormals(t *testing.T) {
	t.Run("NegXToPosX", func(t *testing.T) {
		built := msymTestBuiltFromMesh(msymTestBoxMesh(-1.0, 0.3, 0, 1, 0, 1))
		opts := DefaultMeshSymmetryOptions()
		opts.Direction = "-x-to-+x"
		rep, err := SymmetrizeMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("SymmetrizeMeshBuilt: %v", err)
		}
		if math.Abs(rep.BoundsMin[0]+1.0) > 1e-4 || math.Abs(rep.BoundsMax[0]-1.0) > 1e-4 {
			t.Fatalf("X bounds = [%v, %v], want [-1, 1]", rep.BoundsMin[0], rep.BoundsMax[0])
		}
		vol := msymTestSignedVolume(&built.Drawables[0].Parts[0].Mesh)
		if math.Abs(vol-2.0) > 1e-4 {
			t.Fatalf("signed volume = %v, want +2.0", vol)
		}
	})

	t.Run("PosZToNegZ", func(t *testing.T) {
		built := msymTestBuiltFromMesh(msymTestBoxMesh(0, 1, 0, 1, -0.2, 0.8))
		opts := DefaultMeshSymmetryOptions()
		opts.Direction = "+z-to--z"
		rep, err := SymmetrizeMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("SymmetrizeMeshBuilt: %v", err)
		}
		if math.Abs(rep.BoundsMin[2]+0.8) > 1e-4 || math.Abs(rep.BoundsMax[2]-0.8) > 1e-4 {
			t.Fatalf("Z bounds = [%v, %v], want [-0.8, 0.8]", rep.BoundsMin[2], rep.BoundsMax[2])
		}
		vol := msymTestSignedVolume(&built.Drawables[0].Parts[0].Mesh)
		if math.Abs(vol-1.6) > 1e-4 {
			t.Fatalf("signed volume = %v, want +1.6", vol)
		}
	})

	t.Run("RecomputeNormalsAcrossSeam", func(t *testing.T) {
		built := msymTestBuiltFromMesh(msymTestBoxMesh(-0.3, 1.0, 0, 1, 0, 1))
		opts := DefaultMeshSymmetryOptions()
		opts.RecomputeNormals = true
		if _, err := SymmetrizeMeshBuilt(built, opts); err != nil {
			t.Fatalf("SymmetrizeMeshBuilt: %v", err)
		}
		mesh := &built.Drawables[0].Parts[0].Mesh
		if len(mesh.Normals) != len(mesh.Positions) {
			t.Fatalf("normals count %d != positions count %d", len(mesh.Normals), len(mesh.Positions))
		}
		for i, p := range mesh.Positions {
			n := mesh.Normals[i]
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("normal[%d] not unit length: %v", i, nLen)
			}
			if math.Abs(float64(p.X)) < 1e-5 && math.Abs(float64(n.X)) > 1e-3 {
				t.Fatalf("seam vertex normal[%d] has non-zero X=%v (should be smooth across x=0 seam)", i, n.X)
			}
		}
	})
}

func TestMeshSymmetryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	built := msymTestBuiltFromMesh(msymTestBoxMesh(-0.25, 1.0, 0, 1, 0, 1))
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshSymmetryOptions()
	opts.ShiftUV = 1.0
	opts.RecomputeNormals = true

	rep1, err := SymmetrizeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SymmetrizeMeshGLB run 1: %v", err)
	}
	rep2, err := SymmetrizeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("SymmetrizeMeshGLB run 2: %v", err)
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
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.OutputTriangles != rep2.OutputTriangles || rep1.BoundsMin != rep2.BoundsMin || rep1.BoundsMax != rep2.BoundsMax {
		t.Fatalf("report mismatch: %+v vs %+v", rep1, rep2)
	}

	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "out1.glb", scenecore2.ImportOptions{})
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("reload round-trip glb failed: err=%v", err)
	}
	reloadedMesh := &sc.Built.Drawables[0].Parts[0].Mesh
	if len(reloadedMesh.Indices)/3 != rep1.OutputTriangles {
		t.Fatalf("reloaded tris = %d, want %d", len(reloadedMesh.Indices)/3, rep1.OutputTriangles)
	}
}

func TestMeshSymmetryInvalidOptions(t *testing.T) {
	built := msymTestBuiltFromMesh(msymTestBoxMesh(0, 1, 0, 1, 0, 1))

	if _, err := SymmetrizeMeshBuilt(nil, DefaultMeshSymmetryOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badDir := DefaultMeshSymmetryOptions()
	badDir.Direction = "+w-to--w"
	if _, err := SymmetrizeMeshBuilt(built, badDir); err == nil {
		t.Fatal("expected error for invalid direction")
	}

	badWeld := DefaultMeshSymmetryOptions()
	badWeld.WeldEpsilon = -0.01
	if _, err := SymmetrizeMeshBuilt(built, badWeld); err == nil {
		t.Fatal("expected error for negative weld epsilon")
	}

	badOffset := DefaultMeshSymmetryOptions()
	badOffset.Offset = math.NaN()
	if _, err := SymmetrizeMeshBuilt(built, badOffset); err == nil {
		t.Fatal("expected error for NaN offset")
	}

	badShift := DefaultMeshSymmetryOptions()
	badShift.ShiftUV = math.Inf(1)
	if _, err := SymmetrizeMeshBuilt(built, badShift); err == nil {
		t.Fatal("expected error for Inf shift-uv")
	}

	if _, err := SymmetrizeMeshGLB("", "out.glb", DefaultMeshSymmetryOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := SymmetrizeMeshGLB("in.glb", "", DefaultMeshSymmetryOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
