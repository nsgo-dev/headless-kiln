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

func TestSimpleDeformTwist(t *testing.T) {
	pillar := makeTestBeam(0.6, 2.0, 20)
	out, rep, err := BendMesh(pillar, BendOptions{
		Mode:     BendModeTwist,
		Axis:     BendAxisY,
		AngleDeg: 90,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("BendMesh twist: %v", err)
	}
	if rep.Mode != BendModeTwist || rep.Axis != BendAxisY || rep.AngleDeg != 90 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.VerticesTotal != len(pillar.Positions) || rep.VerticesMoved == 0 {
		t.Fatalf("expected moved vertices, got %+v", rep)
	}

	topChecked := 0
	for i, orig := range pillar.Positions {
		p := out.Positions[i]
		if math.Abs(float64(orig.Y)) < 1e-4 {
			if math.Abs(float64(p.X-orig.X)) > 1e-4 || math.Abs(float64(p.Z-orig.Z)) > 1e-4 {
				t.Fatalf("bottom vertex %d moved: orig=%v got=%v", i, orig, p)
			}
		}
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			topChecked++
			// Top cross-section must be rotated 90 degrees relative to bottom: dot((x,z), (x',z')) ≈ 0.
			dot := float64(orig.X)*float64(p.X) + float64(orig.Z)*float64(p.Z)
			if math.Abs(dot) > 1e-4 {
				t.Fatalf("top vertex %d not orthogonal after 90deg twist: orig=%v got=%v dot=%.6f", i, orig, p, dot)
			}
			// Radius in XZ plane must be preserved.
			rBefore := math.Hypot(float64(orig.X), float64(orig.Z))
			rAfter := math.Hypot(float64(p.X), float64(p.Z))
			if math.Abs(rAfter-rBefore) > 1e-4 {
				t.Fatalf("top vertex %d radius changed: before=%.5f after=%.5f", i, rBefore, rAfter)
			}
		}
	}
	if topChecked == 0 {
		t.Fatal("no top vertices checked")
	}
}

func TestSimpleDeformBend(t *testing.T) {
	pillar := makeTestBeam(0.2, 2.0, 24)
	out, rep, err := BendMesh(pillar, BendOptions{
		Mode:     BendModeBend,
		Axis:     BendAxisY,
		AngleDeg: 90,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("BendMesh bend: %v", err)
	}
	if rep.Mode != BendModeBend || rep.Axis != BendAxisY {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.BoundsAfter.Max[1] >= 2.0 {
		t.Fatalf("expected maxY < 2.0 after 90deg bend, got %.4f", rep.BoundsAfter.Max[1])
	}
	if rep.BoundsAfter.Max[0] < 1.0 {
		t.Fatalf("expected significant X displacement after 90deg bend, got maxX=%.4f", rep.BoundsAfter.Max[0])
	}

	// Expected quarter-circle radius R = L / (pi/2) = 4 / pi ≈ 1.2732.
	R := 2.0 / (math.Pi / 2.0)
	var sumX, sumY float64
	var topCount int
	for i, orig := range pillar.Positions {
		p := out.Positions[i]
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			sumX += float64(p.X)
			sumY += float64(p.Y)
			topCount++
		}
	}
	if topCount == 0 {
		t.Fatal("no top vertices found")
	}
	meanX := sumX / float64(topCount)
	meanY := sumY / float64(topCount)
	if math.Abs(meanX-R) > 0.02 || math.Abs(meanY-R) > 0.02 {
		t.Fatalf("bent top centerline = (%.4f, %.4f), want ~(%.4f, %.4f)", meanX, meanY, R, R)
	}
}

func TestSimpleDeformTaperAndLocks(t *testing.T) {
	pillar := makeTestBeam(1.0, 2.0, 12)
	out, rep, err := BendMesh(pillar, BendOptions{
		Mode:      BendModeTaper,
		Axis:      BendAxisY,
		Factor:    -0.5,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("BendMesh taper: %v", err)
	}
	if rep.Mode != BendModeTaper || rep.Factor != -0.5 {
		t.Fatalf("unexpected taper report: %+v", rep)
	}

	maxBotX, maxTopX := 0.0, 0.0
	maxBotZ, maxTopZ := 0.0, 0.0
	for i, orig := range pillar.Positions {
		p := out.Positions[i]
		if math.Abs(float64(orig.Y)) < 1e-4 {
			maxBotX = math.Max(maxBotX, math.Abs(float64(p.X)))
			maxBotZ = math.Max(maxBotZ, math.Abs(float64(p.Z)))
		}
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			maxTopX = math.Max(maxTopX, math.Abs(float64(p.X)))
			maxTopZ = math.Max(maxTopZ, math.Abs(float64(p.Z)))
		}
	}
	if maxTopX >= maxBotX || math.Abs(maxTopX-0.25) > 1e-4 {
		t.Fatalf("expected top X half-width ~0.25 < bottom %.4f, got %.4f", maxBotX, maxTopX)
	}
	if maxTopZ >= maxBotZ || math.Abs(maxTopZ-0.25) > 1e-4 {
		t.Fatalf("expected top Z half-width ~0.25 < bottom %.4f, got %.4f", maxBotZ, maxTopZ)
	}

	// Verify -lock-x keeps X untouched while Z still tapers.
	outLock, _, err := BendMesh(pillar, BendOptions{
		Mode:      BendModeTaper,
		Axis:      BendAxisY,
		Factor:    -0.5,
		FactorSet: true,
		LockX:     true,
	})
	if err != nil {
		t.Fatalf("BendMesh taper lock-x: %v", err)
	}
	for i, orig := range pillar.Positions {
		p := outLock.Positions[i]
		if math.Abs(float64(p.X-orig.X)) > 1e-4 {
			t.Fatalf("lock-x failed at vertex %d: origX=%.4f gotX=%.4f", i, orig.X, p.X)
		}
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 && math.Abs(math.Abs(float64(p.Z))-0.25) > 1e-4 {
			t.Fatalf("unlocked Z did not taper at top vertex %d: gotZ=%.4f", i, p.Z)
		}
	}
}

func TestSimpleDeformStretch(t *testing.T) {
	pillar := makeTestBeam(1.0, 2.0, 20)
	out, rep, err := BendMesh(pillar, BendOptions{
		Mode:      BendModeStretch,
		Axis:      BendAxisY,
		Factor:    0.5,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("BendMesh stretch: %v", err)
	}
	if rep.Mode != BendModeStretch || rep.Factor != 0.5 {
		t.Fatalf("unexpected stretch report: %+v", rep)
	}
	if math.Abs(rep.BoundsAfter.Max[1]-3.0) > 1e-4 {
		t.Fatalf("expected elongated maxY=3.0, got %.4f", rep.BoundsAfter.Max[1])
	}

	// Midpoint (orig Y == 1.0 -> tau == 0) should pinch to 0.5x in XZ, while ends stay at 1.0x.
	midMaxX, endMaxX := 0.0, 0.0
	for i, orig := range pillar.Positions {
		p := out.Positions[i]
		if math.Abs(float64(orig.Y)-1.0) < 1e-4 {
			midMaxX = math.Max(midMaxX, math.Abs(float64(p.X)))
		}
		if math.Abs(float64(orig.Y)-2.0) < 1e-4 {
			endMaxX = math.Max(endMaxX, math.Abs(float64(p.X)))
		}
	}
	if math.Abs(midMaxX-0.25) > 1e-4 {
		t.Fatalf("expected pinched midpoint half-width ~0.25, got %.4f", midMaxX)
	}
	if math.Abs(endMaxX-0.5) > 1e-4 {
		t.Fatalf("expected unpinched top half-width ~0.5, got %.4f", endMaxX)
	}

	// Negative factor squashes along Y and bulges smoothly in XZ.
	squashed, repSq, err := BendMesh(pillar, BendOptions{
		Mode:      BendModeStretch,
		Axis:      BendAxisY,
		Factor:    -0.5,
		FactorSet: true,
	})
	if err != nil {
		t.Fatalf("BendMesh squash: %v", err)
	}
	if math.Abs(repSq.BoundsAfter.Max[1]-1.0) > 1e-4 {
		t.Fatalf("expected squashed maxY=1.0, got %.4f", repSq.BoundsAfter.Max[1])
	}
	bulgeMaxX := 0.0
	for i, orig := range pillar.Positions {
		if math.Abs(float64(orig.Y)-1.0) < 1e-4 {
			bulgeMaxX = math.Max(bulgeMaxX, math.Abs(float64(squashed.Positions[i].X)))
		}
	}
	if math.Abs(bulgeMaxX-0.75) > 1e-4 {
		t.Fatalf("expected bulged midpoint half-width ~0.75, got %.4f", bulgeMaxX)
	}
}

func TestSimpleDeformLimits(t *testing.T) {
	pillar := makeTestBeam(0.6, 2.0, 20)
	modes := []BendMode{BendModeBend, BendModeTwist, BendModeTaper, BendModeStretch}

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			out, rep, err := BendMesh(pillar, BendOptions{
				Mode:      mode,
				Axis:      BendAxisY,
				AngleDeg:  90,
				AngleSet:  true,
				Factor:    0.5,
				FactorSet: true,
				LimitMin:  0.5,
				LimitMax:  1.0,
				LimitsSet: true,
			})
			if err != nil {
				t.Fatalf("BendMesh %s with limits: %v", mode, err)
			}
			if rep.LimitMin != 0.5 || rep.LimitMax != 1.0 {
				t.Fatalf("expected limits [0.5, 1.0], got [%.2f, %.2f]", rep.LimitMin, rep.LimitMax)
			}
			if rep.VerticesMoved == 0 || rep.VerticesMoved >= rep.VerticesTotal {
				t.Fatalf("expected partial vertex movement, got %d/%d", rep.VerticesMoved, rep.VerticesTotal)
			}
			for i, orig := range pillar.Positions {
				if float64(orig.Y) < 1.0-1e-5 {
					p := out.Positions[i]
					if math.Abs(float64(p.X-orig.X)) > 1e-4 ||
						math.Abs(float64(p.Y-orig.Y)) > 1e-4 ||
						math.Abs(float64(p.Z-orig.Z)) > 1e-4 {
						t.Fatalf("lower-half vertex %d moved under limits 0.5,1.0: orig=%v got=%v", i, orig, p)
					}
				}
			}
		})
	}
}

func TestSimpleDeformGLBRoundTripAndDeterminism(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		mesh := makeTestBeam(0.4, 2.0, 16)
		n := len(mesh.Positions)
		vcols := make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			vcols[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 1.0}
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		}
		node := scene3d.NewNode("pillar")
		mat := scenemodel.Material{
			Roughness: 0.35,
			Metallic:  0.15,
		}
		part := scenemodel.Part{
			Mesh:         mesh,
			Material:     mat,
			VertexColors: vcols,
			Skin: &scenemodel.PartSkin{
				Joints:  joints,
				Weights: weights,
			},
		}
		return &scenemodel.Built{
			Drawables: []*scenemodel.Drawable{{
				Node:  node,
				Parts: []scenemodel.Part{part},
			}},
		}
	}

	opts := BendOptions{
		Mode:             BendModeBend,
		Axis:             BendAxisY,
		AngleDeg:         60,
		AngleSet:         true,
		LimitMin:         0.0,
		LimitMax:         1.0,
		LimitsSet:        true,
		RecalcNormals:    true,
		RecalcNormalsSet: true,
		HardAngleDeg:     60,
		HardAngleSet:     true,
	}

	b1 := makeBuilt()
	rep1, err := BendBuilt(b1, opts)
	if err != nil {
		t.Fatalf("BendBuilt 1: %v", err)
	}
	p1 := b1.Drawables[0].Parts[0]
	if len(p1.Mesh.UVs) != len(p1.Mesh.Positions) {
		t.Fatalf("UVs not preserved: %d vs %d", len(p1.Mesh.UVs), len(p1.Mesh.Positions))
	}
	if len(p1.VertexColors) != len(p1.Mesh.Positions) {
		t.Fatalf("VertexColors not preserved: %d vs %d", len(p1.VertexColors), len(p1.Mesh.Positions))
	}
	if p1.Skin == nil || len(p1.Skin.Joints) != len(p1.Mesh.Positions) || len(p1.Skin.Weights) != len(p1.Mesh.Positions) {
		t.Fatalf("Skin not preserved: %+v", p1.Skin)
	}
	if p1.Material.Roughness != 0.35 || p1.Material.Metallic != 0.15 {
		t.Fatalf("Material not preserved: %+v", p1.Material)
	}
	if len(p1.Mesh.Normals) != len(p1.Mesh.Positions) || len(p1.Mesh.Tangents) != len(p1.Mesh.Positions) {
		t.Fatalf("Normals/Tangents missing: normals=%d tangents=%d pos=%d", len(p1.Mesh.Normals), len(p1.Mesh.Tangents), len(p1.Mesh.Positions))
	}
	for i, n := range p1.Mesh.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("normal %d not unit length: %.5f", i, l)
		}
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB has no mesh primitives")
	}

	b2 := makeBuilt()
	rep2, err := BendBuilt(b2, opts)
	if err != nil {
		t.Fatalf("BendBuilt 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if rep1 != rep2 {
		t.Fatalf("BendBuilt report not deterministic: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("ExportGLB bytes not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}

func TestSimpleDeformValidationErrors(t *testing.T) {
	pillar := makeTestBeam(0.5, 2.0, 4)
	cases := []BendOptions{
		{Mode: "skew"},
		{Mode: BendModeBend, Axis: "w"},
		{Mode: BendModeBend, LimitMin: 0.8, LimitMax: 0.2, LimitsSet: true},
		{Mode: BendModeBend, LimitMin: -0.1, LimitMax: 1.0, LimitsSet: true},
		{Mode: BendModeBend, LimitMin: 0.0, LimitMax: 1.2, LimitsSet: true},
		{Mode: BendModeBend, HardAngleDeg: 200, HardAngleSet: true},
		{Mode: BendModeBend, AngleDeg: math.NaN(), AngleSet: true},
		{Mode: BendModeTaper, Factor: math.Inf(1), FactorSet: true},
	}
	for i, tc := range cases {
		if _, _, err := BendMesh(pillar, tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}

// makeTestBeam builds a subdivided vertical rectangular prism along Y in [0, height] centered on X/Z with UVs and normals.
func makeTestBeam(width, height float64, segY int) render3d.Mesh {
	hw := width * 0.5
	ring := [][2]float64{
		{-hw, -hw},
		{hw, -hw},
		{hw, hw},
		{-hw, hw},
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	// Side walls: 4 faces x (segY+1) rings.
	faceNorms := []math3d.Vec3{
		{Z: -1},
		{X: 1},
		{Z: 1},
		{X: -1},
	}
	for f := range 4 {
		pA := ring[f]
		pB := ring[(f+1)%4]
		base := uint32(len(pos))
		for iy := 0; iy <= segY; iy++ {
			v := float64(iy) / float64(segY)
			y := v * height
			pos = append(pos,
				math3d.Vec3{X: float32(pA[0]), Y: float32(y), Z: float32(pA[1])},
				math3d.Vec3{X: float32(pB[0]), Y: float32(y), Z: float32(pB[1])},
			)
			nrm = append(nrm, faceNorms[f], faceNorms[f])
			uvs = append(uvs, math3d.Vec2{X: 0, Y: float32(v)}, math3d.Vec2{X: 1, Y: float32(v)})
		}
		for iy := 0; iy < segY; iy++ {
			r0 := base + uint32(iy*2)
			r1 := r0 + 2
			idx = append(idx, r0, r1+1, r0+1, r0, r1, r1+1)
		}
	}

	// Bottom cap (Y = 0, normal -Y).
	bOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: 0, Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: -1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, bOff+0, bOff+1, bOff+2, bOff+0, bOff+2, bOff+3)

	// Top cap (Y = height, normal +Y).
	tOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: float32(height), Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: 1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, tOff+0, tOff+3, tOff+2, tOff+0, tOff+2, tOff+1)

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}
