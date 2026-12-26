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
		{"negative uv-grid", func(o *MeshQuantizeOptions) { o.UVGrid = -0.1 }},
		{"nan uv-grid", func(o *MeshQuantizeOptions) { o.UVGrid = math.NaN() }},
		{"uv-bits and uv-grid", func(o *MeshQuantizeOptions) { o.UVBits, o.UVGrid = 8, 0.1 }},
		{"unknown mode", func(o *MeshQuantizeOptions) { o.GridStep, o.Mode = 0.1, "truncate" }},
		{"unknown axis", func(o *MeshQuantizeOptions) { o.GridStep, o.Axes = 0.1, "xyw" }},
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

// mqntQuad returns a tilted quad of two UV sets off every round grid.
func mqntQuad() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0.12, Y: 1.07, Z: -0.23}, {X: 0.88, Y: 1.07, Z: -0.23}, {X: 0.88, Y: 1.93, Z: 0.47}, {X: 0.12, Y: 1.93, Z: 0.47}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0.03, Y: 0.04}, {X: 0.98, Y: 0.04}, {X: 0.98, Y: 0.96}, {X: 0.03, Y: 0.96}},
		UV2s:      []math3d.Vec2{{X: 0.11, Y: 0.12}, {X: 0.49, Y: 0.12}, {X: 0.49, Y: 0.51}, {X: 0.11, Y: 0.51}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
}

// mqntPlacedBuilt returns m drawn by one node at each of places, sharing its vertices.
func mqntPlacedBuilt(m render3d.Mesh, places ...math3d.Vec3) *scenemodel.Built {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}, Meshes: 1, Materials: 1}
	for _, at := range places {
		n := scene3d.NewNode("quad")
		n.SetPosition(at)
		root.AddChild(n)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: "quad", Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}}})
	}
	return b
}

func TestMeshQuantizeModesAndAxes(t *testing.T) {
	for _, c := range []struct {
		mode, axes string
		lo, hi     math3d.Vec3
	}{
		{"", "", math3d.Vec3{X: 0.1, Y: 1.1, Z: -0.2}, math3d.Vec3{X: 0.9, Y: 1.9, Z: 0.5}},
		{"floor", "xyz", math3d.Vec3{X: 0.1, Y: 1, Z: -0.3}, math3d.Vec3{X: 0.8, Y: 1.9, Z: 0.4}},
		{"CEIL", "xyz", math3d.Vec3{X: 0.2, Y: 1.1, Z: -0.2}, math3d.Vec3{X: 0.9, Y: 2, Z: 0.5}},
		{"nearest", "ZX", math3d.Vec3{X: 0.1, Y: 1.07, Z: -0.2}, math3d.Vec3{X: 0.9, Y: 1.93, Z: 0.5}},
	} {
		b := mqntPlacedBuilt(mqntQuad(), math3d.Vec3{})
		opts := MeshQuantizeOptions{GridStep: 0.1, Mode: c.mode, Axes: c.axes}
		// The second pass finds every coordinate on the grid, which floor and ceil leave there.
		for pass := range 2 {
			rep, err := QuantizeMeshBuilt(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			p := b.Drawables[0].Parts[0].Mesh.Positions
			if p[0].Sub(c.lo).Len() > 1e-6 || p[2].Sub(c.hi).Len() > 1e-6 {
				t.Errorf("mode %q axes %q pass %d: %v and %v, want %v and %v", c.mode, c.axes, pass, p[0], p[2], c.lo, c.hi)
			}
			if math.Abs(rep.BoundsMin[1]-float64(c.lo.Y)) > 1e-6 || math.Abs(rep.BoundsMax[2]-float64(c.hi.Z)) > 1e-6 {
				t.Errorf("mode %q axes %q: bounds %v..%v", c.mode, c.axes, rep.BoundsMin, rep.BoundsMax)
			}
		}
	}
}

func TestMeshQuantizeUVGrid(t *testing.T) {
	b := mqntPlacedBuilt(mqntQuad(), math3d.Vec3{})
	if _, err := QuantizeMeshBuilt(b, MeshQuantizeOptions{UVGrid: 1.0 / 16, Mode: "floor"}); err != nil {
		t.Fatal(err)
	}
	m, was := b.Drawables[0].Parts[0].Mesh, mqntQuad()
	for i := range m.Positions {
		if m.Positions[i] != was.Positions[i] {
			t.Errorf("vertex %d moved to %v", i, m.Positions[i])
		}
		for _, uv := range [][2]math3d.Vec2{{m.UVs[i], was.UVs[i]}, {m.UV2s[i], was.UV2s[i]}} {
			want := math3d.Vec2{X: float32(math.Floor(float64(uv[1].X)*16) / 16), Y: float32(math.Floor(float64(uv[1].Y)*16) / 16)}
			if uv[0] != want {
				t.Errorf("UV %v snapped to %v, want %v", uv[1], uv[0], want)
			}
		}
	}
}

// TestMeshQuantizeGround puts the lowest of two nodes that share a mesh on y = 0 and moves the other as far.
func TestMeshQuantizeGround(t *testing.T) {
	b := mqntPlacedBuilt(mqntQuad(), math3d.Vec3{Y: 0.5}, math3d.Vec3{Y: -3})
	rep, err := QuantizeMeshBuilt(b, MeshQuantizeOptions{GridStep: 0.1, Ground: true})
	if err != nil {
		t.Fatal(err)
	}
	// In the scene the quads snap to 1.6..2.4 and -1.9..-1.1.
	for i, want := range [][2]float32{{3.5, 4.3}, {0, 0.8}} {
		d := b.Drawables[i]
		p, world := d.Parts[0].Mesh.Positions, d.Node.WorldMatrix()
		lo, hi := world.TransformPoint(p[0]).Y, world.TransformPoint(p[2]).Y
		if math.Abs(float64(lo-want[0])) > 1e-5 || math.Abs(float64(hi-want[1])) > 1e-5 {
			t.Errorf("node %d spans %v..%v, want %v", i, lo, hi, want)
		}
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 || math.Abs(rep.BoundsMax[1]-4.3) > 1e-5 {
		t.Errorf("bounds %v..%v, want y in 0..4.3", rep.BoundsMin, rep.BoundsMax)
	}
	if b.Drawables[0].Parts[0].MeshID == b.Drawables[1].Parts[0].MeshID {
		t.Error("two nodes whose vertices moved apart still share a mesh")
	}
}

// TestMeshQuantizeSmoothSeams recomputes the normals of a fold whose crease vertices are split: with SmoothSeams both sides of the crease share one.
func TestMeshQuantizeSmoothSeams(t *testing.T) {
	fold := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1}, {X: -1, Z: 1}, {Z: 1}, {}, {}, {Z: 1}, {Y: 1, Z: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	for _, smooth := range []bool{false, true} {
		b := mqntPlacedBuilt(fold, math3d.Vec3{})
		if _, err := QuantizeMeshBuilt(b, MeshQuantizeOptions{GridStep: 0.5, RecomputeNormals: true, SmoothSeams: smooth}); err != nil {
			t.Fatal(err)
		}
		n := b.Drawables[0].Parts[0].Mesh.Normals
		if same := n[2].Sub(n[5]).Len() < 1e-6 && n[3].Sub(n[4]).Len() < 1e-6; same != smooth {
			t.Errorf("SmoothSeams %v: crease normals %v and %v", smooth, n[2], n[5])
		}
		if n[0].Sub(n[1]).Len() > 1e-6 {
			t.Errorf("SmoothSeams %v: flat side normals %v and %v", smooth, n[0], n[1])
		}
	}
}
