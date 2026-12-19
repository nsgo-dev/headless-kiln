package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mqntMakeSphereBuilt(rings, segments int, radius float64) *scenemodel.Built {
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		for s := 0; s <= segments; s++ {
			u := float64(s) / float64(segments)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(radius * ny),
				Z: float32(radius * nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			uvs = append(uvs, math3d.Vec2{
				X: float32(u),
				Y: float32(v),
			})
		}
	}

	stride := uint32(segments + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segments; s++ {
			a := uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r != 0 {
				indices = append(indices, a, c, b)
			}
			if r != rings-1 {
				indices = append(indices, b, c, d)
			}
		}
	}

	m := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("sphere")
	root.AddChild(node)
	node.LocalBounds = m.Bounds()
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sphere": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "sphere",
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

func TestMeshQuantizePosBitsCoarseVsFine(t *testing.T) {
	b4 := mqntMakeSphereBuilt(16, 32, 1.0)
	opts4 := DefaultMeshQuantizeOptions()
	opts4.PosBits = 4
	rep4, err := QuantizeMeshBuilt(b4, opts4)
	if err != nil {
		t.Fatalf("QuantizeMeshBuilt(PosBits=4): %v", err)
	}

	b12 := mqntMakeSphereBuilt(16, 32, 1.0)
	opts12 := DefaultMeshQuantizeOptions()
	opts12.PosBits = 12
	rep12, err := QuantizeMeshBuilt(b12, opts12)
	if err != nil {
		t.Fatalf("QuantizeMeshBuilt(PosBits=12): %v", err)
	}

	if rep4.MaxPosError <= rep12.MaxPosError {
		t.Fatalf("expected PosBits=4 MaxPosError (%g) > PosBits=12 MaxPosError (%g)",
			rep4.MaxPosError, rep12.MaxPosError)
	}
	if rep4.UniquePositionsAfter >= rep12.UniquePositionsAfter {
		t.Fatalf("expected PosBits=4 UniquePositionsAfter (%d) < PosBits=12 UniquePositionsAfter (%d)",
			rep4.UniquePositionsAfter, rep12.UniquePositionsAfter)
	}
	if rep4.RMSPosError <= 0 || rep4.RMSPosError > rep4.MaxPosError+1e-9 {
		t.Fatalf("invalid RMSPosError: rms=%g max=%g", rep4.RMSPosError, rep4.MaxPosError)
	}

	// Unit sphere has span 2.0 on each axis. Theoretical Euclidean half-step bound:
	// 0.5 * sqrt(3) * (span / (2^bits - 1)).
	bound4 := 0.5 * math.Sqrt(3.0) * (2.0 / float64((1<<4)-1))
	bound12 := 0.5 * math.Sqrt(3.0) * (2.0 / float64((1<<12)-1))
	if rep4.MaxPosError > bound4+1e-5 {
		t.Fatalf("PosBits=4 MaxPosError %g exceeds theoretical half-step bound %g", rep4.MaxPosError, bound4)
	}
	if rep12.MaxPosError > bound12+1e-5 {
		t.Fatalf("PosBits=12 MaxPosError %g exceeds theoretical half-step bound %g", rep12.MaxPosError, bound12)
	}
}

func TestMeshQuantizeGridStep(t *testing.T) {
	b := mqntMakeSphereBuilt(12, 24, 1.37)
	opts := DefaultMeshQuantizeOptions()
	opts.GridStep = 0.25
	opts.RecomputeNormals = true

	rep, err := QuantizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("QuantizeMeshBuilt(GridStep=0.25): %v", err)
	}
	if rep.GridStep != 0.25 {
		t.Fatalf("expected GridStep=0.25 in report, got %v", rep.GridStep)
	}

	m := b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		for _, c := range []float64{float64(p.X), float64(p.Y), float64(p.Z)} {
			snapped := math.Round(c/0.25) * 0.25
			if math.Abs(c-snapped) > 1e-6 {
				t.Fatalf("vertex %d coord %g not snapped to 0.25 grid (nearest %g)", i, c, snapped)
			}
		}
	}
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("expected recomputed normals for all %d vertices, got %d", len(m.Positions), len(m.Normals))
	}
}

func TestMeshQuantizeUVBits(t *testing.T) {
	b := mqntMakeSphereBuilt(13, 29, 1.0)
	opts := DefaultMeshQuantizeOptions()
	opts.PosBits = 0 // disable position quantization, test UV quantization only
	opts.UVBits = 8

	rep, err := QuantizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("QuantizeMeshBuilt(UVBits=8): %v", err)
	}
	if rep.MaxPosError != 0 {
		t.Fatalf("expected MaxPosError=0 when PosBits=0, got %g", rep.MaxPosError)
	}
	maxExpectedUVErr := 0.5/255.0 + 1e-6
	if rep.MaxUVError > maxExpectedUVErr {
		t.Fatalf("MaxUVError %g exceeds 0.5/255 + 1e-6 (%g)", rep.MaxUVError, maxExpectedUVErr)
	}

	m := b.Drawables[0].Parts[0].Mesh
	for i, uv := range m.UVs {
		for _, c := range []float64{float64(uv.X), float64(uv.Y)} {
			q := math.Round(c*255.0) / 255.0
			if math.Abs(c-q) > 1e-6 {
				t.Fatalf("vertex %d UV coord %g not snapped to 1/255 grid (nearest %g)", i, c, q)
			}
		}
	}
}

func TestMeshQuantizeDropDegenerate(t *testing.T) {
	b := mqntMakeSphereBuilt(16, 32, 1.0)
	opts := DefaultMeshQuantizeOptions()
	opts.GridStep = 1.0
	opts.DropDegenerate = true

	rep, err := QuantizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("QuantizeMeshBuilt(GridStep=1.0): %v", err)
	}
	if rep.DroppedDegenerate == 0 {
		t.Fatalf("expected coarse GridStep=1.0 to collapse and drop degenerate triangles, got 0 dropped")
	}
	if rep.OutputTriangles != rep.InputTriangles-rep.DroppedDegenerate {
		t.Fatalf("triangle accounting mismatch: in=%d out=%d dropped=%d",
			rep.InputTriangles, rep.OutputTriangles, rep.DroppedDegenerate)
	}

	// Verify all remaining triangles have strictly positive area.
	m := b.Drawables[0].Parts[0].Mesh
	for tri := 0; tri < len(m.Indices)/3; tri++ {
		i0, i1, i2 := m.Indices[tri*3], m.Indices[tri*3+1], m.Indices[tri*3+2]
		_, area := mqntTriNormalArea(
			mqntVec3To64(m.Positions[i0]),
			mqntVec3To64(m.Positions[i1]),
			mqntVec3To64(m.Positions[i2]),
		)
		if area <= mqntAreaEps {
			t.Fatalf("degenerate triangle %d survived DropDegenerate=true (area=%g)", tri, area)
		}
	}
}

func TestMeshQuantizeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outA := filepath.Join(dir, "out-a.glb")
	outB := filepath.Join(dir, "out-b.glb")

	b := mqntMakeSphereBuilt(10, 20, 1.0)
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshQuantizeOptions()
	opts.PosBits = 6
	opts.UVBits = 8
	opts.RecomputeNormals = true

	repA, err := QuantizeMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("QuantizeMeshGLB A: %v", err)
	}
	repB, err := QuantizeMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("QuantizeMeshGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB output, bytes differed (%d vs %d)", len(bytesA), len(bytesB))
	}
	if repA.MaxPosError != repB.MaxPosError || repA.RMSPosError != repB.RMSPosError ||
		repA.OutputTriangles != repB.OutputTriangles || repA.UniquePositionsAfter != repB.UniquePositionsAfter {
		t.Fatalf("reports differed between identical runs: %+v vs %+v", repA, repB)
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load quantized GLB: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB has no mesh primitives")
	}
}

func TestMeshQuantizeInvalidOptions(t *testing.T) {
	b := mqntMakeSphereBuilt(6, 12, 1.0)

	cases := []struct {
		name string
		edit func(*MeshQuantizeOptions)
	}{
		{"negative pos-bits", func(o *MeshQuantizeOptions) { o.PosBits = -1 }},
		{"pos-bits too high", func(o *MeshQuantizeOptions) { o.PosBits = 17 }},
		{"negative grid", func(o *MeshQuantizeOptions) { o.GridStep = -0.1 }},
		{"nan grid", func(o *MeshQuantizeOptions) { o.GridStep = math.NaN() }},
		{"inf grid", func(o *MeshQuantizeOptions) { o.GridStep = math.Inf(1) }},
		{"negative uv-bits", func(o *MeshQuantizeOptions) { o.UVBits = -1 }},
		{"uv-bits too high", func(o *MeshQuantizeOptions) { o.UVBits = 17 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshQuantizeOptions()
			tc.edit(&opts)
			if _, err := QuantizeMeshBuilt(b, opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := QuantizeMeshBuilt(nil, DefaultMeshQuantizeOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	if _, err := QuantizeMeshGLB("", "out.glb", DefaultMeshQuantizeOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := QuantizeMeshGLB("in.glb", "", DefaultMeshQuantizeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
