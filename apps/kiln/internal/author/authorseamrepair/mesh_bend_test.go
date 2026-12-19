package authorseamrepair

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

// --- kiln meshbend tests ---

// mbndMakeStripBuilt builds a subdivided rectangular strip along axisIdx in [-halfLen, +halfLen]
// with cross-section thickness in [-thick/2, +thick/2] on the other two axes.
// Vertex index layout: for segment s in [0..segs], 4 corners in order (b-,c-), (b+,c-), (b+,c+), (b-,c+).
func mbndMakeStripBuilt(axisIdx int, length, thick float64, segs int) *scenemodel.Built {
	halfL := 0.5 * length
	halfT := 0.5 * thick
	bIdx := (axisIdx + 1) % 3
	cIdx := (axisIdx + 2) % 3

	positions := make([]math3d.Vec3, 0, (segs+1)*4)
	for s := 0; s <= segs; s++ {
		t := float64(s) / float64(segs)
		coordA := -halfL + t*length
		corners := [4][2]float64{
			{-halfT, -halfT},
			{+halfT, -halfT},
			{+halfT, +halfT},
			{-halfT, +halfT},
		}
		for _, cr := range corners {
			var v [3]float64
			v[axisIdx] = coordA
			v[bIdx] = cr[0]
			v[cIdx] = cr[1]
			positions = append(positions, math3d.Vec3{
				X: float32(v[0]),
				Y: float32(v[1]),
				Z: float32(v[2]),
			})
		}
	}

	var indices []uint32
	for s := 0; s < segs; s++ {
		base0 := uint32(s * 4)
		base1 := uint32((s + 1) * 4)
		for side := uint32(0); side < 4; side++ {
			next := (side + 1) % 4
			a0, a1 := base0+side, base0+next
			b0, b1 := base1+side, base1+next
			indices = append(indices, a0, b0, b1, a0, b1, a1)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("strip")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"strip": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "strip",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "road",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.4, Z: 0.4, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mbndRingCenter(positions []math3d.Vec3, seg int) [3]float64 {
	var sum [3]float64
	base := seg * 4
	for k := range 4 {
		p := positions[base+k]
		sum[0] += float64(p.X)
		sum[1] += float64(p.Y)
		sum[2] += float64(p.Z)
	}
	return [3]float64{sum[0] / 4, sum[1] / 4, sum[2] / 4}
}

func TestMeshBend90And180Arcs(t *testing.T) {
	const (
		length = 4.0
		thick  = 0.2
		segs   = 64
	)

	for _, angle := range []float64{90, 180, -90} {
		built := mbndMakeStripBuilt(0, length, thick, segs)
		opts := DefaultMeshBendOptions()
		opts.Axis = "x"
		opts.BendAxis = "y"
		opts.Angle = angle

		rep, err := BendMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("angle=%.0f: BendMeshBuilt: %v", angle, err)
		}
		if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != (segs+1)*4 {
			t.Fatalf("angle=%.0f: unexpected counts: %+v", angle, rep)
		}
		if rep.Axis != "x" || rep.BendAxis != "y" || rep.AngleDeg != angle {
			t.Fatalf("angle=%.0f: unexpected report header: %+v", angle, rep)
		}

		theta := angle * (math.Pi / 180.0)
		expectedR := length / theta
		if math.Abs(rep.Radius-math.Abs(expectedR)) > 1e-4 {
			t.Fatalf("angle=%.0f: radius got %.6f want %.6f", angle, rep.Radius, math.Abs(expectedR))
		}

		pos := built.Drawables[0].Parts[0].Mesh.Positions
		// Measure polyline arc length along the centerline.
		arcLen := 0.0
		prev := mbndRingCenter(pos, 0)
		for s := 1; s <= segs; s++ {
			cur := mbndRingCenter(pos, s)
			dx, dy, dz := cur[0]-prev[0], cur[1]-prev[1], cur[2]-prev[2]
			arcLen += math.Sqrt(dx*dx + dy*dy + dz*dz)
			prev = cur
		}
		if math.Abs(arcLen-length) > 0.01 {
			t.Fatalf("angle=%.0f: centerline arc length got %.5f want %.5f", angle, arcLen, length)
		}

		// Verify endpoints curve cleanly toward +Y (angle > 0) or -Y (angle < 0).
		endPos := mbndRingCenter(pos, segs)
		wantX := expectedR * math.Sin(theta/2)
		wantY := expectedR * (1 - math.Cos(theta/2))
		if math.Abs(endPos[0]-wantX) > 1e-3 || math.Abs(endPos[1]-wantY) > 1e-3 {
			t.Fatalf("angle=%.0f: +end got (%.4f, %.4f) want (%.4f, %.4f)", angle, endPos[0], endPos[1], wantX, wantY)
		}

		startPos := mbndRingCenter(pos, 0)
		if math.Abs(startPos[0]+wantX) > 1e-3 || math.Abs(startPos[1]-wantY) > 1e-3 {
			t.Fatalf("angle=%.0f: -end got (%.4f, %.4f) want (%.4f, %.4f)", angle, startPos[0], startPos[1], -wantX, wantY)
		}

		// Verify recomputed normals are unit-length.
		normals := built.Drawables[0].Parts[0].Mesh.Normals
		if len(normals) != len(pos) {
			t.Fatalf("angle=%.0f: expected %d normals, got %d", angle, len(pos), len(normals))
		}
		for i, n := range normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("angle=%.0f: vertex %d normal not unit: len=%.5f", angle, i, l)
			}
		}
	}
}

func TestMeshBendZeroAngleIdentity(t *testing.T) {
	built := mbndMakeStripBuilt(0, 4.0, 0.2, 16)
	orig := append([]math3d.Vec3(nil), built.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshBendOptions()
	opts.Angle = 0
	rep, err := BendMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BendMeshBuilt zero angle: %v", err)
	}
	if rep.MaxDisplacement != 0 || rep.Radius != 0 {
		t.Fatalf("expected zero displacement and radius for Angle=0, got %+v", rep)
	}
	got := built.Drawables[0].Parts[0].Mesh.Positions
	for i := range orig {
		if got[i] != orig[i] {
			t.Fatalf("vertex %d changed at Angle=0: orig=%v got=%v", i, orig[i], got[i])
		}
	}
}

func TestMeshBendLimitsTangentEnds(t *testing.T) {
	const (
		length = 4.0
		thick  = 0.2
		segs   = 40
	)
	built := mbndMakeStripBuilt(0, length, thick, segs)
	opts := DefaultMeshBendOptions()
	opts.Axis = "x"
	opts.BendAxis = "y"
	opts.Angle = 90
	opts.LimitMin = 0.25
	opts.LimitMax = 0.75

	rep, err := BendMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("BendMeshBuilt limits: %v", err)
	}

	activeLen := length * (opts.LimitMax - opts.LimitMin) // 2.0
	theta := opts.Angle * (math.Pi / 180.0)
	expectedR := activeLen / theta
	if math.Abs(rep.Radius-expectedR) > 1e-4 {
		t.Fatalf("radius got %.6f want %.6f", rep.Radius, expectedR)
	}

	pos := built.Drawables[0].Parts[0].Mesh.Positions
	// Segments 30..40 are beyond LimitMax (u in [1.0, 2.0]), so they must form a straight line
	// along the unit tangent (cos(pi/4), sin(pi/4)).
	capPos := mbndRingCenter(pos, 30)
	endPos := mbndRingCenter(pos, 40)
	dx := endPos[0] - capPos[0]
	dy := endPos[1] - capPos[1]
	segLen := math.Hypot(dx, dy)
	if math.Abs(segLen-1.0) > 1e-3 {
		t.Fatalf("upper straight extension length got %.5f want 1.0", segLen)
	}
	wantDir := math.Sqrt(0.5)
	if math.Abs(dx/segLen-wantDir) > 1e-3 || math.Abs(dy/segLen-wantDir) > 1e-3 {
		t.Fatalf("upper extension direction got (%.4f, %.4f) want (%.4f, %.4f)", dx/segLen, dy/segLen, wantDir, wantDir)
	}

	// Midpoint of upper straight extension must lie strictly on the straight line between capPos and endPos.
	midExt := mbndRingCenter(pos, 35)
	wantMidX := 0.5 * (capPos[0] + endPos[0])
	wantMidY := 0.5 * (capPos[1] + endPos[1])
	if math.Abs(midExt[0]-wantMidX) > 1e-3 || math.Abs(midExt[1]-wantMidY) > 1e-3 {
		t.Fatalf("upper extension not straight: mid=(%.4f,%.4f) want=(%.4f,%.4f)", midExt[0], midExt[1], wantMidX, wantMidY)
	}

	// Segments 0..10 are before LimitMin (u in [-2.0, -1.0]) and must form a symmetric straight extension.
	loStart := mbndRingCenter(pos, 0)
	loCap := mbndRingCenter(pos, 10)
	loDx := loCap[0] - loStart[0]
	loDy := loCap[1] - loStart[1]
	loLen := math.Hypot(loDx, loDy)
	if math.Abs(loLen-1.0) > 1e-3 {
		t.Fatalf("lower straight extension length got %.5f want 1.0", loLen)
	}
	if math.Abs(loDx/loLen-wantDir) > 1e-3 || math.Abs(loDy/loLen+wantDir) > 1e-3 {
		t.Fatalf("lower extension direction got (%.4f, %.4f) want (%.4f, %.4f)", loDx/loLen, loDy/loLen, wantDir, -wantDir)
	}
}

func TestMeshBendAllAxisPairs(t *testing.T) {
	cases := []struct {
		axis     string
		bendAxis string
		wantBend string
		axisIdx  int
		bendIdx  int
		thirdIdx int
	}{
		{axis: "x", bendAxis: "y", wantBend: "y", axisIdx: 0, bendIdx: 1, thirdIdx: 2},
		{axis: "x", bendAxis: "z", wantBend: "z", axisIdx: 0, bendIdx: 2, thirdIdx: 1},
		{axis: "y", bendAxis: "z", wantBend: "z", axisIdx: 1, bendIdx: 2, thirdIdx: 0},
		{axis: "X", bendAxis: "", wantBend: "y", axisIdx: 0, bendIdx: 1, thirdIdx: 2},
		{axis: "Y", bendAxis: "", wantBend: "z", axisIdx: 1, bendIdx: 2, thirdIdx: 0},
		{axis: "Z", bendAxis: "", wantBend: "y", axisIdx: 2, bendIdx: 1, thirdIdx: 0},
	}

	for _, tc := range cases {
		built := mbndMakeStripBuilt(tc.axisIdx, 4.0, 0.2, 32)
		origPos := append([]math3d.Vec3(nil), built.Drawables[0].Parts[0].Mesh.Positions...)

		opts := DefaultMeshBendOptions()
		opts.Axis = tc.axis
		opts.BendAxis = tc.bendAxis
		opts.Angle = 90

		rep, err := BendMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("pair %s->%s: %v", tc.axis, tc.bendAxis, err)
		}
		if rep.BendAxis != tc.wantBend {
			t.Fatalf("pair %s->%q: bendAxis got %q want %q", tc.axis, tc.bendAxis, rep.BendAxis, tc.wantBend)
		}
		if rep.MaxDisplacement < 0.5 {
			t.Fatalf("pair %s->%s: expected displacement > 0.5, got %.4f", tc.axis, rep.BendAxis, rep.MaxDisplacement)
		}

		// The third (unchanged) axis must remain untouched for every vertex.
		gotPos := built.Drawables[0].Parts[0].Mesh.Positions
		for i := range origPos {
			o := [3]float32{origPos[i].X, origPos[i].Y, origPos[i].Z}
			g := [3]float32{gotPos[i].X, gotPos[i].Y, gotPos[i].Z}
			if math.Abs(float64(g[tc.thirdIdx]-o[tc.thirdIdx])) > 1e-5 {
				t.Fatalf("pair %s->%s: vertex %d third axis %d changed: %.5f -> %.5f",
					tc.axis, rep.BendAxis, i, tc.thirdIdx, o[tc.thirdIdx], g[tc.thirdIdx])
			}
		}
	}
}

func TestMeshBendDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "road.glb")
	out1 := filepath.Join(dir, "road-bent-1.glb")
	out2 := filepath.Join(dir, "road-bent-2.glb")

	built := mbndMakeStripBuilt(0, 6.0, 0.3, 32)
	inBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, inBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshBendOptions()
	opts.Axis = "x"
	opts.BendAxis = "z"
	opts.Angle = 90

	rep1, err := BendMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("BendMeshGLB 1: %v", err)
	}
	rep2, err := BendMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("BendMeshGLB 2: %v", err)
	}

	rep1Cmp, rep2Cmp := rep1, rep2
	rep1Cmp.Output, rep2Cmp.Output = "", ""
	if rep1Cmp != rep2Cmp {
		t.Fatalf("reports differ:\n  1: %+v\n  2: %+v", rep1Cmp, rep2Cmp)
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

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("output GLB has no mesh primitives")
	}
	posAccIdx, ok := doc.Meshes[0].Primitives[0].Attributes["POSITION"]
	if !ok {
		t.Fatalf("output GLB primitive missing POSITION attribute")
	}
	acc := doc.Accessors[posAccIdx]
	if len(acc.Min) != 3 || len(acc.Max) != 3 {
		t.Fatalf("output GLB POSITION accessor missing Min/Max bounds")
	}
	for k := range 3 {
		if math.Abs(float64(acc.Min[k])-rep1.BoundsMin[k]) > 1e-3 || math.Abs(float64(acc.Max[k])-rep1.BoundsMax[k]) > 1e-3 {
			t.Fatalf("accessor bounds[%d] = [%.4f, %.4f], report = [%.4f, %.4f]",
				k, acc.Min[k], acc.Max[k], rep1.BoundsMin[k], rep1.BoundsMax[k])
		}
	}
}

func TestMeshBendValidationErrors(t *testing.T) {
	built := mbndMakeStripBuilt(0, 2.0, 0.2, 4)

	if _, err := BendMeshBuilt(nil, DefaultMeshBendOptions()); err == nil {
		t.Error("expected error for nil built scene")
	}

	badCases := []MeshBendOptions{
		{Axis: "x", BendAxis: "x", Angle: 90, LimitMin: 0, LimitMax: 1},
		{Axis: "y", BendAxis: "y", Angle: 90, LimitMin: 0, LimitMax: 1},
		{Axis: "w", BendAxis: "y", Angle: 90, LimitMin: 0, LimitMax: 1},
		{Axis: "x", BendAxis: "w", Angle: 90, LimitMin: 0, LimitMax: 1},
		{Axis: "x", BendAxis: "y", Angle: 361, LimitMin: 0, LimitMax: 1},
		{Axis: "x", BendAxis: "y", Angle: -361, LimitMin: 0, LimitMax: 1},
		{Axis: "x", BendAxis: "y", Angle: math.NaN(), LimitMin: 0, LimitMax: 1},
		{Axis: "x", BendAxis: "y", Angle: math.Inf(1), LimitMin: 0, LimitMax: 1},
		{Axis: "x", BendAxis: "y", Angle: 90, LimitMin: 0.5, LimitMax: 0.5},
		{Axis: "x", BendAxis: "y", Angle: 90, LimitMin: 0.8, LimitMax: 0.2},
		{Axis: "x", BendAxis: "y", Angle: 90, LimitMin: -0.1, LimitMax: 1.0},
		{Axis: "x", BendAxis: "y", Angle: 90, LimitMin: 0.0, LimitMax: 1.1},
	}
	for i, tc := range badCases {
		if _, err := BendMeshBuilt(built, tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
