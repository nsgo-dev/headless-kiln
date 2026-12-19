package authormeshchair

import (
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

// mtwsMakePrismBuilt builds a subdivided square prism along axisIdx ("x"=0, "y"=1, "z"=2)
// spanning [axisStart, axisStart+length] with `steps` segments and square cross-section
// centered at (cU, cV) with half-width `halfW`.
func mtwsMakePrismBuilt(axisIdx int, axisStart, length, cU, cV, halfW float64, steps int) *scenemodel.Built {
	uIdx := (axisIdx + 1) % 3
	vIdx := (axisIdx + 2) % 3

	corners := [4][2]float64{
		{-halfW, -halfW},
		{+halfW, -halfW},
		{+halfW, +halfW},
		{-halfW, +halfW},
	}

	positions := make([]math3d.Vec3, 0, (steps+1)*4)
	uvs := make([]math3d.Vec2, 0, (steps+1)*4)
	for s := 0; s <= steps; s++ {
		frac := float64(s) / float64(steps)
		aVal := axisStart + frac*length
		for c := range 4 {
			var p [3]float64
			p[axisIdx] = aVal
			p[uIdx] = cU + corners[c][0]
			p[vIdx] = cV + corners[c][1]
			positions = append(positions, math3d.Vec3{
				X: float32(p[0]),
				Y: float32(p[1]),
				Z: float32(p[2]),
			})
			uvs = append(uvs, math3d.Vec2{
				X: float32(c) / 4.0,
				Y: float32(frac),
			})
		}
	}

	var indices []uint32
	for s := 0; s < steps; s++ {
		base := uint32(s * 4)
		next := uint32((s + 1) * 4)
		for c := range 4 {
			cNext := uint32((c + 1) % 4)
			v0 := base + uint32(c)
			v1 := base + cNext
			v2 := next + cNext
			v3 := next + uint32(c)
			indices = append(indices, v0, v1, v2, v0, v2, v3)
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		UVs:       uvs,
		Indices:   indices,
	}
	mtwsRecalcSmoothNormals(&mesh)
	_ = mesh.GenerateTangents()

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prism")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prism": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prism",
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "pillar",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.6,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mtwsVec3Array(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func TestMeshTwistAxes90And180(t *testing.T) {
	axes := []struct {
		name string
		idx  int
	}{
		{"x", 0},
		{"Y", 1},
		{"z", 2},
	}
	angles := []float64{90.0, 180.0}

	for _, ax := range axes {
		for _, angle := range angles {
			t.Run(ax.name+"_"+string(rune('0'+int(angle/90))), func(t *testing.T) {
				const steps = 8
				b := mtwsMakePrismBuilt(ax.idx, 0, 4.0, 0, 0, 1.0, steps)
				orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

				opts := DefaultMeshTwistOptions()
				opts.Axis = ax.name
				opts.Angle = angle

				rep, err := TwistMeshBuilt(b, opts)
				if err != nil {
					t.Fatalf("TwistMeshBuilt: %v", err)
				}
				if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != (steps+1)*4 {
					t.Fatalf("unexpected counts: %+v", rep)
				}
				if rep.MaxDisplacement <= 0 {
					t.Fatalf("expected positive MaxDisplacement, got %v", rep.MaxDisplacement)
				}

				uIdx := (ax.idx + 1) % 3
				vIdx := (ax.idx + 2) % 3
				rad := angle * math.Pi / 180.0
				cosA, sinA := math.Cos(rad), math.Sin(rad)

				got := b.Drawables[0].Parts[0].Mesh.Positions
				// Bottom ring (s=0, t=0) must remain unrotated.
				for i := range 4 {
					o := mtwsVec3Array(orig[i])
					g := mtwsVec3Array(got[i])
					for k := range 3 {
						if math.Abs(g[k]-o[k]) > 1e-5 {
							t.Fatalf("bottom vert %d moved on axis %d: %v -> %v", i, k, o[k], g[k])
						}
					}
				}
				// Top ring (s=steps, t=1) must rotate by exactly angle.
				topStart := steps * 4
				for i := topStart; i < topStart+4; i++ {
					o := mtwsVec3Array(orig[i])
					g := mtwsVec3Array(got[i])
					wantU := o[uIdx]*cosA - o[vIdx]*sinA
					wantV := o[uIdx]*sinA + o[vIdx]*cosA
					if math.Abs(g[ax.idx]-o[ax.idx]) > 1e-5 ||
						math.Abs(g[uIdx]-wantU) > 1e-5 ||
						math.Abs(g[vIdx]-wantV) > 1e-5 {
						t.Fatalf("top vert %d mismatch: got %v, want axis=%v u=%v v=%v",
							i, g, o[ax.idx], wantU, wantV)
					}
				}
				// Radial distance from twist axis must be preserved for every vertex.
				for i := range orig {
					o := mtwsVec3Array(orig[i])
					g := mtwsVec3Array(got[i])
					rOrig := math.Hypot(o[uIdx], o[vIdx])
					rGot := math.Hypot(g[uIdx], g[vIdx])
					if math.Abs(rGot-rOrig) > 1e-5 {
						t.Fatalf("vert %d radial distance changed: %v -> %v", i, rOrig, rGot)
					}
					if math.Abs(g[ax.idx]-o[ax.idx]) > 1e-5 {
						t.Fatalf("vert %d axis coordinate changed: %v -> %v", i, o[ax.idx], g[ax.idx])
					}
				}
			})
		}
	}
}

func TestMeshTwistDeformLimits(t *testing.T) {
	const steps = 10
	b := mtwsMakePrismBuilt(1, 0, 10.0, 0, 0, 1.0, steps)
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshTwistOptions()
	opts.Axis = "y"
	opts.Angle = 90.0
	opts.LimitMin = 0.2
	opts.LimitMax = 0.8

	rep, err := TwistMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("TwistMeshBuilt: %v", err)
	}
	if rep.LimitMin != 0.2 || rep.LimitMax != 0.8 {
		t.Fatalf("unexpected limits in report: %+v", rep)
	}

	got := b.Drawables[0].Parts[0].Mesh.Positions
	// Rings s=0,1,2 (y=0,1,2 <= 0.2*10) must remain unrotated (theta = 0).
	for s := 0; s <= 2; s++ {
		for c := range 4 {
			i := s*4 + c
			o := mtwsVec3Array(orig[i])
			g := mtwsVec3Array(got[i])
			if math.Abs(g[0]-o[0]) > 1e-5 || math.Abs(g[1]-o[1]) > 1e-5 || math.Abs(g[2]-o[2]) > 1e-5 {
				t.Fatalf("ring %d vert %d below LimitMin moved: %v -> %v", s, i, o, g)
			}
		}
	}
	// Rings s=8,9,10 (y=8,9,10 >= 0.8*10) must be rigidly rotated by +90 deg around Y:
	// (x', z') = (z, -x) because u=Z, v=X => z' = -x, x' = z.
	for s := 8; s <= 10; s++ {
		for c := range 4 {
			i := s*4 + c
			o := mtwsVec3Array(orig[i])
			g := mtwsVec3Array(got[i])
			wantX := o[2]
			wantZ := -o[0]
			if math.Abs(g[0]-wantX) > 1e-5 || math.Abs(g[1]-o[1]) > 1e-5 || math.Abs(g[2]-wantZ) > 1e-5 {
				t.Fatalf("ring %d vert %d above LimitMax not rigidly rotated: got %v, want (%v,%v,%v)",
					s, i, g, wantX, o[1], wantZ)
			}
		}
	}
	// Midpoint ring s=5 (y=5, t=0.5) must be rotated by 45 deg.
	rad45 := math.Pi / 4.0
	cos45, sin45 := math.Cos(rad45), math.Sin(rad45)
	for c := range 4 {
		i := 5*4 + c
		o := mtwsVec3Array(orig[i])
		g := mtwsVec3Array(got[i])
		wantZ := o[2]*cos45 - o[0]*sin45
		wantX := o[2]*sin45 + o[0]*cos45
		if math.Abs(g[0]-wantX) > 1e-5 || math.Abs(g[2]-wantZ) > 1e-5 {
			t.Fatalf("mid ring vert %d mismatch: got %v, want x=%v z=%v", i, g, wantX, wantZ)
		}
	}
}

func TestMeshTwistCurves(t *testing.T) {
	const steps = 4 // rings at t = 0, 0.25, 0.5, 0.75, 1.0
	curves := []struct {
		name string
		fn   func(float64) float64
	}{
		{"linear", func(t float64) float64 { return t }},
		{"smooth", func(t float64) float64 { return t * t * (3 - 2*t) }},
		{"ease-in", func(t float64) float64 { return t * t }},
	}

	for _, tc := range curves {
		t.Run(tc.name, func(t *testing.T) {
			b := mtwsMakePrismBuilt(1, 0, 4.0, 0, 0, 1.0, steps)
			orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

			opts := DefaultMeshTwistOptions()
			opts.Axis = "y"
			opts.Angle = 120.0
			opts.Curve = tc.name

			rep, err := TwistMeshBuilt(b, opts)
			if err != nil {
				t.Fatalf("TwistMeshBuilt(%s): %v", tc.name, err)
			}
			if rep.Curve != tc.name {
				t.Fatalf("report curve = %q, want %q", rep.Curve, tc.name)
			}

			got := b.Drawables[0].Parts[0].Mesh.Positions
			for s := 0; s <= steps; s++ {
				frac := float64(s) / float64(steps)
				theta := (120.0 * math.Pi / 180.0) * tc.fn(frac)
				cosT, sinT := math.Cos(theta), math.Sin(theta)
				for c := range 4 {
					i := s*4 + c
					o := mtwsVec3Array(orig[i])
					g := mtwsVec3Array(got[i])
					wantZ := o[2]*cosT - o[0]*sinT
					wantX := o[2]*sinT + o[0]*cosT
					if math.Abs(g[0]-wantX) > 1e-5 || math.Abs(g[2]-wantZ) > 1e-5 {
						t.Fatalf("curve %s ring %d vert %d: got (%v,%v), want (%v,%v)",
							tc.name, s, i, g[0], g[2], wantX, wantZ)
					}
				}
			}
		})
	}
}

func TestMeshTwistCenterVsOriginPivot(t *testing.T) {
	// Place prism off-origin at X=5, Z=3.
	bCenter := mtwsMakePrismBuilt(1, 0, 2.0, 3.0, 5.0, 1.0, 4) // axis=Y => u=Z(3.0), v=X(5.0)
	orig := append([]math3d.Vec3(nil), bCenter.Drawables[0].Parts[0].Mesh.Positions...)

	optsCenter := DefaultMeshTwistOptions()
	optsCenter.Angle = 180.0
	optsCenter.Center = true
	if _, err := TwistMeshBuilt(bCenter, optsCenter); err != nil {
		t.Fatalf("TwistMeshBuilt(center=true): %v", err)
	}
	// With Center=true, distance from (5, 3) is preserved (always sqrt(2)).
	for i, p := range bCenter.Drawables[0].Parts[0].Mesh.Positions {
		r := math.Hypot(float64(p.X)-5.0, float64(p.Z)-3.0)
		if math.Abs(r-math.Sqrt2) > 1e-5 {
			t.Fatalf("center=true vert %d radial dist from center = %v, want %v", i, r, math.Sqrt2)
		}
	}

	bOrigin := mtwsMakePrismBuilt(1, 0, 2.0, 3.0, 5.0, 1.0, 4)
	optsOrigin := DefaultMeshTwistOptions()
	optsOrigin.Angle = 180.0
	optsOrigin.Center = false
	if _, err := TwistMeshBuilt(bOrigin, optsOrigin); err != nil {
		t.Fatalf("TwistMeshBuilt(center=false): %v", err)
	}
	// With Center=false, distance from (0, 0) is preserved and top ring flips to (-x, -z).
	topStart := 4 * 4
	for i := topStart; i < topStart+4; i++ {
		o := orig[i]
		g := bOrigin.Drawables[0].Parts[0].Mesh.Positions[i]
		if math.Abs(float64(g.X+o.X)) > 1e-4 || math.Abs(float64(g.Z+o.Z)) > 1e-4 {
			t.Fatalf("center=false top vert %d: got %+v, want negated XZ of %+v", i, g, o)
		}
	}
}

func TestMeshTwistDeterminismAndZeroAngle(t *testing.T) {
	opts := DefaultMeshTwistOptions()
	opts.Axis = "y"
	opts.Angle = 135.0
	opts.Curve = "smooth"
	opts.LimitMin = 0.1
	opts.LimitMax = 0.9

	b1 := mtwsMakePrismBuilt(1, 0, 3.0, 0, 0, 0.5, 6)
	b2 := mtwsMakePrismBuilt(1, 0, 3.0, 0, 0, 0.5, 6)

	r1, err := TwistMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := TwistMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("reports differ: %+v vs %+v", r1, r2)
	}
	p1 := b1.Drawables[0].Parts[0].Mesh.Positions
	p2 := b2.Drawables[0].Parts[0].Mesh.Positions
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("position %d differs: %+v vs %+v", i, p1[i], p2[i])
		}
	}

	// Zero angle is allowed and produces zero displacement.
	bZero := mtwsMakePrismBuilt(1, 0, 2.0, 0, 0, 1.0, 4)
	optsZero := DefaultMeshTwistOptions()
	optsZero.Angle = 0
	rZero, err := TwistMeshBuilt(bZero, optsZero)
	if err != nil {
		t.Fatalf("zero angle: %v", err)
	}
	if rZero.MaxDisplacement != 0 {
		t.Fatalf("zero angle MaxDisplacement = %v, want 0", rZero.MaxDisplacement)
	}
}

func TestMeshTwistInvalidOptions(t *testing.T) {
	b := mtwsMakePrismBuilt(1, 0, 2.0, 0, 0, 1.0, 2)

	if _, err := TwistMeshBuilt(nil, DefaultMeshTwistOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badOpts := []MeshTwistOptions{
		{Axis: "w", Angle: 90, LimitMin: 0, LimitMax: 1, Curve: "linear"},
		{Axis: "y", Angle: 4000, LimitMin: 0, LimitMax: 1, Curve: "linear"},
		{Axis: "y", Angle: -4000, LimitMin: 0, LimitMax: 1, Curve: "linear"},
		{Axis: "y", Angle: math.NaN(), LimitMin: 0, LimitMax: 1, Curve: "linear"},
		{Axis: "y", Angle: math.Inf(1), LimitMin: 0, LimitMax: 1, Curve: "linear"},
		{Axis: "y", Angle: 90, LimitMin: -0.1, LimitMax: 1, Curve: "linear"},
		{Axis: "y", Angle: 90, LimitMin: 0, LimitMax: 1.1, Curve: "linear"},
		{Axis: "y", Angle: 90, LimitMin: 0.5, LimitMax: 0.5, Curve: "linear"},
		{Axis: "y", Angle: 90, LimitMin: 0.7, LimitMax: 0.3, Curve: "linear"},
		{Axis: "y", Angle: 90, LimitMin: 0, LimitMax: 1, Curve: "cubic"},
	}
	for i, opts := range badOpts {
		if _, err := TwistMeshBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := TwistMeshGLB("", "out.glb", DefaultMeshTwistOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := TwistMeshGLB("in.glb", "", DefaultMeshTwistOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}

func TestMeshTwistGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "column.glb")
	outPath := filepath.Join(dir, "column-twisted.glb")

	b := mtwsMakePrismBuilt(1, 0, 4.0, 0, 0, 0.5, 8)
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshTwistOptions()
	opts.Axis = "y"
	opts.Angle = 180.0
	opts.Curve = "smooth"
	opts.LimitMin = 0.1
	opts.LimitMax = 0.9

	rep, err := TwistMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TwistMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.PrimitivesProcessed != 1 || rep.MaxDisplacement <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}
