package authorseamrepair

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestNoisyIcosphere builds a subdivided icosphere of base radius R with deterministic
// radial high-frequency noise of amplitude amp.
func makeTestNoisyIcosphere(subdiv int, radius, amp float64) render3d.Mesh {
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm3 := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		verts[i] = norm3(v)
	}
	tris := [][3]uint32{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	type edge struct {
		A, B uint32 `json:"-" yaml:"-" xml:"-"`
	}
	for range subdiv {
		midCache := make(map[edge]uint32)
		getMid := func(a, b uint32) uint32 {
			if a > b {
				a, b = b, a
			}
			e := edge{a, b}
			if idx, ok := midCache[e]; ok {
				return idx
			}
			va, vb := verts[a], verts[b]
			m := norm3([3]float64{0.5 * (va[0] + vb[0]), 0.5 * (va[1] + vb[1]), 0.5 * (va[2] + vb[2])})
			idx := uint32(len(verts))
			verts = append(verts, m)
			midCache[e] = idx
			return idx
		}
		next := make([][3]uint32, 0, len(tris)*4)
		for _, t := range tris {
			ab := getMid(t[0], t[1])
			bc := getMid(t[1], t[2])
			ca := getMid(t[2], t[0])
			next = append(next,
				[3]uint32{t[0], ab, ca},
				[3]uint32{t[1], bc, ab},
				[3]uint32{t[2], ca, bc},
				[3]uint32{ab, bc, ca},
			)
		}
		tris = next
	}

	pos := make([]math3d.Vec3, len(verts))
	nrm := make([]math3d.Vec3, len(verts))
	uvs := make([]math3d.Vec2, len(verts))
	for i, v := range verts {
		// Deterministic high-frequency alternating radial noise.
		h := uint64(i)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9
		h ^= h >> 30
		h *= 0xbf58476d1ce4e5b9
		h ^= h >> 27
		noise := (float64(h>>11)/float64(uint64(1)<<53))*2.0 - 1.0
		r := radius + amp*noise
		pos[i] = math3d.Vec3{X: float32(v[0] * r), Y: float32(v[1] * r), Z: float32(v[2] * r)}
		nrm[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		u := 0.5 + math.Atan2(v[2], v[0])/(2*math.Pi)
		vv := 0.5 - math.Asin(math.Max(-1, math.Min(1, v[1])))/math.Pi
		uvs[i] = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	idx := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		idx = append(idx, t[0], t[1], t[2])
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func radialStats(pos []math3d.Vec3) (meanR, stdR float64) {
	if len(pos) == 0 {
		return 0, 0
	}
	radii := make([]float64, len(pos))
	var sum float64
	for i, p := range pos {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		radii[i] = r
		sum += r
	}
	meanR = sum / float64(len(pos))
	var vsum float64
	for _, r := range radii {
		d := r - meanR
		vsum += d * d
	}
	stdR = math.Sqrt(vsum / float64(len(pos)))
	return meanR, stdR
}

func makeTestDisplacedGrid(nx, nz int, size, bumpAmp float64) render3d.Mesh {
	pos := make([]math3d.Vec3, 0, (nx+1)*(nz+1))
	nrm := make([]math3d.Vec3, 0, (nx+1)*(nz+1))
	uvs := make([]math3d.Vec2, 0, (nx+1)*(nz+1))
	for iz := 0; iz <= nz; iz++ {
		fz := float64(iz) / float64(nz)
		z := (fz - 0.5) * size
		for ix := 0; ix <= nx; ix++ {
			fx := float64(ix) / float64(nx)
			x := (fx - 0.5) * size
			// Alternating spikes on interior and border.
			sign := 1.0
			if (ix+iz)%2 == 1 {
				sign = -1.0
			}
			y := bumpAmp * sign
			if ix == 0 || ix == nx || iz == 0 || iz == nz {
				y = 0.25 // distinctive border elevation
			}
			pos = append(pos, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}
	var idx []uint32
	stride := uint32(nx + 1)
	for iz := range nz {
		for ix := range nx {
			a := uint32(iz)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			idx = append(idx, a, c, b, b, c, d)
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestSmoothTaubinVsLaplacianVolumePreservation(t *testing.T) {
	noisy := makeTestNoisyIcosphere(2, 1.0, 0.12)
	origMean, origStd := radialStats(noisy.Positions)

	taubinOpts := DefaultSmoothOptions()
	taubinOpts.Mode = SmoothTaubin
	taubinOpts.Iterations = 15
	taubinOpts.Factor = 0.5
	taubinMesh, taubinRep, err := SmoothMesh(noisy, taubinOpts)
	if err != nil {
		t.Fatalf("SmoothMesh taubin: %v", err)
	}
	taubinMean, taubinStd := radialStats(taubinMesh.Positions)

	lapOpts := DefaultSmoothOptions()
	lapOpts.Mode = SmoothLaplacian
	lapOpts.Iterations = 15
	lapOpts.Factor = 0.5
	lapMesh, lapRep, err := SmoothMesh(noisy, lapOpts)
	if err != nil {
		t.Fatalf("SmoothMesh laplacian: %v", err)
	}
	lapMean, lapStd := radialStats(lapMesh.Positions)

	// Both should significantly reduce radial roughness.
	if taubinStd >= origStd*0.5 {
		t.Fatalf("expected taubin to reduce radial std by >50%%, got orig=%.4f taubin=%.4f", origStd, taubinStd)
	}
	if lapStd >= origStd*0.5 {
		t.Fatalf("expected laplacian to reduce radial std by >50%%, got orig=%.4f lap=%.4f", origStd, lapStd)
	}

	// Taubin must preserve mean radius much better than plain Laplacian.
	taubinShrink := math.Abs(taubinMean - origMean)
	lapShrink := math.Abs(lapMean - origMean)
	if taubinShrink >= lapShrink*0.25 {
		t.Fatalf("expected taubin mean radius drift (%.4f) << laplacian drift (%.4f); orig=%.4f taubin=%.4f lap=%.4f",
			taubinShrink, lapShrink, origMean, taubinMean, lapMean)
	}
	if taubinRep.VerticesMoved == 0 || taubinRep.MeanDisplacement <= 0 || taubinRep.MaxDisplacement <= 0 {
		t.Fatalf("unexpected taubin displacement report: %+v", taubinRep)
	}
	if lapRep.VolumeAfter >= lapRep.VolumeBefore*0.95 {
		t.Fatalf("expected plain laplacian to shrink volume noticeably: before=%.4f after=%.4f", lapRep.VolumeBefore, lapRep.VolumeAfter)
	}

	// Laplacian with PreserveVolume=true should restore volume close to original.
	lapVolOpts := lapOpts
	lapVolOpts.PreserveVolume = true
	_, lapVolRep, err := SmoothMesh(noisy, lapVolOpts)
	if err != nil {
		t.Fatalf("SmoothMesh laplacian preserve-volume: %v", err)
	}
	volErr := math.Abs(lapVolRep.VolumeAfter-lapVolRep.VolumeBefore) / lapVolRep.VolumeBefore
	if volErr > 0.01 {
		t.Fatalf("expected PreserveVolume to restore volume within 1%%, got before=%.4f after=%.4f (err=%.4f)",
			lapVolRep.VolumeBefore, lapVolRep.VolumeAfter, volErr)
	}
}

func TestSmoothHCModePreservesVolumeAndReducesRoughness(t *testing.T) {
	noisy := makeTestNoisyIcosphere(2, 1.0, 0.12)
	_, origStd := radialStats(noisy.Positions)

	opts := DefaultSmoothOptions()
	opts.Mode = SmoothHC
	opts.Iterations = 15
	opts.Factor = 0.5
	opts.Alpha = 0.1
	opts.Beta = 0.5
	out, rep, err := SmoothMesh(noisy, opts)
	if err != nil {
		t.Fatalf("SmoothMesh hc: %v", err)
	}
	_, hcStd := radialStats(out.Positions)

	if hcStd >= origStd*0.6 {
		t.Fatalf("expected hc to reduce radial std significantly, got orig=%.4f hc=%.4f", origStd, hcStd)
	}
	volDrift := math.Abs(rep.VolumeAfter-rep.VolumeBefore) / rep.VolumeBefore
	if volDrift > 0.12 {
		t.Fatalf("expected hc to preserve volume closely, got before=%.4f after=%.4f (drift=%.4f)",
			rep.VolumeBefore, rep.VolumeAfter, volDrift)
	}
	if rep.Mode != SmoothHC || rep.Iterations != 15 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
}

func TestSmoothPinBoundariesExact(t *testing.T) {
	const nx, nz = 6, 6
	grid := makeTestDisplacedGrid(nx, nz, 4.0, 0.4)

	opts := DefaultSmoothOptions()
	opts.Mode = SmoothTaubin
	opts.Iterations = 10
	opts.Factor = 0.5
	opts.PinBoundaries = true
	opts.RecalcNormals = false // keep exact vertex order for 1-to-1 comparison

	out, rep, err := SmoothMesh(grid, opts)
	if err != nil {
		t.Fatalf("SmoothMesh pin-boundaries: %v", err)
	}

	expectedPinned := 2*(nx+1) + 2*(nz-1)
	if rep.BoundaryVerticesPinned != expectedPinned {
		t.Fatalf("expected %d boundary vertices pinned, got %d", expectedPinned, rep.BoundaryVerticesPinned)
	}

	stride := nx + 1
	for iz := 0; iz <= nz; iz++ {
		for ix := 0; ix <= nx; ix++ {
			idx := iz*stride + ix
			isBorder := ix == 0 || ix == nx || iz == 0 || iz == nz
			if isBorder {
				if out.Positions[idx] != grid.Positions[idx] {
					t.Fatalf("border vertex (%d,%d) moved: orig=%v new=%v", ix, iz, grid.Positions[idx], out.Positions[idx])
				}
			}
		}
	}
	if rep.VerticesMoved == 0 {
		t.Fatalf("expected interior vertices to move")
	}
}

func TestSmoothAxesRestrictionYOnly(t *testing.T) {
	grid := makeTestDisplacedGrid(6, 6, 4.0, 0.5)
	opts := DefaultSmoothOptions()
	opts.Mode = SmoothLaplacian
	opts.Iterations = 10
	opts.Factor = 0.5
	opts.Axes = "y"
	opts.PinBoundaries = true
	opts.RecalcNormals = false

	out, rep, err := SmoothMesh(grid, opts)
	if err != nil {
		t.Fatalf("SmoothMesh axes=y: %v", err)
	}

	var maxDY float64
	for i := range grid.Positions {
		op := grid.Positions[i]
		np := out.Positions[i]
		if np.X != op.X || np.Z != op.Z {
			t.Fatalf("vertex %d moved off Y axis: orig=%v new=%v", i, op, np)
		}
		if dy := math.Abs(float64(np.Y - op.Y)); dy > maxDY {
			maxDY = dy
		}
	}
	if maxDY < 0.05 || rep.VerticesMoved == 0 {
		t.Fatalf("expected significant Y movement, got maxDY=%.6f moved=%d", maxDY, rep.VerticesMoved)
	}
}

func TestSmoothWatertightUVSeam(t *testing.T) {
	// Build an open cylinder with a UV seam along angle=0 (column 0 and column segU share exact 3D positions
	// but have distinct UVs 0.0 and 1.0). Add radial noise so seam vertices actually move during smoothing.
	const segU, segV = 12, 6
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	for iv := 0; iv <= segV; iv++ {
		v := float64(iv) / float64(segV)
		y := v * 2.0
		for iu := 0; iu <= segU; iu++ {
			u := float64(iu) / float64(segU)
			ang := float64(iu%segU) * 2.0 * math.Pi / float64(segU)
			// Deterministic radial bump shared by iu=0 and iu=segU.
			bump := 0.0
			if iv > 0 && iv < segV {
				if (iu%segU+iv)%2 == 0 {
					bump = 0.15
				} else {
					bump = -0.15
				}
			}
			r := 1.0 + bump
			x := r * math.Cos(ang)
			z := r * math.Sin(ang)
			pos = append(pos, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			nrm = append(nrm, math3d.Vec3{X: float32(math.Cos(ang)), Z: float32(math.Sin(ang))})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segU + 1)
	for iv := range segV {
		for iu := range segU {
			a := uint32(iv)*stride + uint32(iu)
			b := a + 1
			c := a + stride
			d := c + 1
			idx = append(idx, a, b, c, b, d, c)
		}
	}
	cyl := render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}

	opts := DefaultSmoothOptions()
	opts.Mode = SmoothTaubin
	opts.Iterations = 8
	opts.Factor = 0.5
	opts.PinBoundaries = true
	opts.RecalcNormals = false

	out, rep, err := SmoothMesh(cyl, opts)
	if err != nil {
		t.Fatalf("SmoothMesh seam cylinder: %v", err)
	}
	if rep.VerticesMoved == 0 {
		t.Fatalf("expected interior cylinder vertices to move")
	}

	// Verify every UV seam pair (iu=0 and iu=segU) moved identically and stayed watertight.
	seamMoved := false
	for iv := 1; iv < segV; iv++ {
		i0 := iv*(segU+1) + 0
		i1 := iv*(segU+1) + segU
		p0 := out.Positions[i0]
		p1 := out.Positions[i1]
		if p0 != p1 {
			t.Fatalf("UV seam cracked at row %d: v0=%v v1=%v", iv, p0, p1)
		}
		if p0 != cyl.Positions[i0] {
			seamMoved = true
		}
	}
	if !seamMoved {
		t.Fatalf("expected interior UV seam vertices to move (not be falsely treated as open boundary)")
	}
}

func TestSmoothGLBRoundTripDeterminismAndAttributes(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		m := makeTestNoisyIcosphere(1, 1.0, 0.1)
		n := len(m.Positions)
		colors := make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			colors[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 1.0}
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		}
		root := scene3d.NewNode("root")
		joint := scene3d.NewNode("bone0")
		root.AddChild(joint)
		meshNode := scene3d.NewNode("sphere")
		root.AddChild(meshNode)

		skin := &scenemodel.Skin{
			Joints:      []*scene3d.Node{joint},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
		}
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"sphere": meshNode},
			Drawables: []*scenemodel.Drawable{
				{
					Node:   meshNode,
					Object: "sphere",
					Skin:   skin,
					Parts: []scenemodel.Part{
						{
							Mesh:         m,
							VertexColors: colors,
							Skin: &scenemodel.PartSkin{
								Joints:  joints,
								Weights: weights,
							},
						},
					},
				},
			},
			Skins: []*scenemodel.Skin{skin},
		}
	}

	opts := DefaultSmoothOptions()
	opts.Mode = SmoothTaubin
	opts.Iterations = 6
	opts.Factor = 0.5
	opts.RecalcNormals = true
	opts.HardAngleDeg = 60

	b1 := makeBuilt()
	rep1, err := SmoothBuilt(b1, opts)
	if err != nil {
		t.Fatalf("SmoothBuilt 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2 := makeBuilt()
	rep2, err := SmoothBuilt(b2, opts)
	if err != nil {
		t.Fatalf("SmoothBuilt 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if rep1 != rep2 {
		t.Fatalf("non-deterministic reports:\n1=%+v\n2=%+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(glb1), len(glb2))
	}

	// Verify attributes preserved on smoothed part.
	p1 := b1.Drawables[0].Parts[0]
	if len(p1.Mesh.UVs) != len(p1.Mesh.Positions) {
		t.Fatalf("UVs lost: got %d for %d verts", len(p1.Mesh.UVs), len(p1.Mesh.Positions))
	}
	if len(p1.VertexColors) != len(p1.Mesh.Positions) {
		t.Fatalf("VertexColors lost: got %d for %d verts", len(p1.VertexColors), len(p1.Mesh.Positions))
	}
	if p1.Skin == nil || len(p1.Skin.Joints) != len(p1.Mesh.Positions) || len(p1.Skin.Weights) != len(p1.Mesh.Positions) {
		t.Fatalf("Skin lost or mismatched")
	}

	// Reload GLB via gltf.Load.
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load smoothed GLB: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB has no mesh primitives")
	}
}
