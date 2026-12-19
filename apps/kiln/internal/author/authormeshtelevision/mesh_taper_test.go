package authormeshtelevision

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

// mtprMakeColumnBuilt creates a segmented rectangular prism spanning
// x in [-1, 1], y in [0, 4], z in [-1, 1] with segs vertical segments along Y
// (plus a general offset option for testing centering).
func mtprMakeColumnBuilt(segs int, offset math3d.Vec3) *scenemodel.Built {
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	ring := [4][2]float32{
		{-1, -1},
		{1, -1},
		{1, 1},
		{-1, 1},
	}

	for s := range segs + 1 {
		y := float32(s) / float32(segs) * 4.0
		v := float32(s) / float32(segs)
		for i, xz := range ring {
			positions = append(positions, math3d.Vec3{
				X: xz[0] + offset.X,
				Y: y + offset.Y,
				Z: xz[1] + offset.Z,
			})
			l := float32(math.Sqrt(float64(xz[0]*xz[0] + xz[1]*xz[1])))
			normals = append(normals, math3d.Vec3{X: xz[0] / l, Y: 0, Z: xz[1] / l})
			uvs = append(uvs, math3d.Vec2{X: float32(i) / 4.0, Y: v})
		}
	}

	for s := range segs {
		row0 := uint32(s * 4)
		row1 := uint32((s + 1) * 4)
		for i := range uint32(4) {
			next := (i + 1) % 4
			indices = append(indices,
				row0+i, row0+next, row1+next,
				row0+i, row1+next, row1+i,
			)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("column")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"column": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "column",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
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

// mtprMakeUnitBoxBuilt creates a box spanning [0, 2] on all three axes (center at (1, 1, 1)).
func mtprMakeUnitBoxBuilt() *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 2, Y: 0, Z: 0},
		{X: 2, Y: 2, Z: 0},
		{X: 0, Y: 2, Z: 0},
		{X: 0, Y: 0, Z: 2},
		{X: 2, Y: 0, Z: 2},
		{X: 2, Y: 2, Z: 2},
		{X: 0, Y: 2, Z: 2},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "box",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
					},
				},
			},
		},
		Meshes: 1,
	}
}

func TestMeshTaperNarrowAndFlareAxes(t *testing.T) {
	axes := []struct {
		name  string
		idx   int
		other [2]int
	}{
		{"x", 0, [2]int{1, 2}},
		{"y", 1, [2]int{0, 2}},
		{"z", 2, [2]int{0, 1}},
	}

	for _, ax := range axes {
		for _, factor := range []float64{-0.5, 0.5} {
			t.Run(ax.name, func(t *testing.T) {
				b := mtprMakeUnitBoxBuilt()
				opts := DefaultMeshTaperOptions()
				opts.Axis = ax.name
				opts.Factor = factor
				opts.Curve = "linear"

				rep, err := TaperMeshBuilt(b, opts)
				if err != nil {
					t.Fatalf("TaperMeshBuilt(%s, %v): %v", ax.name, factor, err)
				}
				if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 8 {
					t.Fatalf("unexpected counts: %+v", rep)
				}
				if rep.Axis != ax.name || math.Abs(rep.Factor-factor) > 1e-9 {
					t.Fatalf("unexpected report axis/factor: %+v", rep)
				}

				// Box is [0,2]^3 with center (1,1,1).
				// At min end (coord=0), t=0 -> scale=1.0 -> transverse coords remain 0 and 2.
				// At max end (coord=2), t=1 -> scale=1+factor -> transverse coords are 1 +/- (1+factor).
				wantScale := 1.0 + factor
				for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
					coords := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
					if math.Abs(coords[ax.idx]) < 1e-5 {
						for _, oa := range ax.other {
							if math.Abs(math.Abs(coords[oa]-1.0)-1.0) > 1e-5 {
								t.Fatalf("vert %d at min end changed on transverse axis %d: %+v", i, oa, p)
							}
						}
					} else if math.Abs(coords[ax.idx]-2.0) < 1e-5 {
						for _, oa := range ax.other {
							if math.Abs(math.Abs(coords[oa]-1.0)-wantScale) > 1e-5 {
								t.Fatalf("vert %d at max end transverse dist = %v, want %v (pos=%+v)",
									i, math.Abs(coords[oa]-1.0), wantScale, p)
							}
						}
					}
				}
			})
		}
	}
}

func TestMeshTaperCurves(t *testing.T) {
	// Column has 4 segments along y in [0, 4], so vertices sit at t = 0, 0.25, 0.5, 0.75, 1.0.
	// With offset (10, 2, -5), transverse center is (10, _, -5), original half-width is 1.0.
	curves := []struct {
		name string
		fn   func(float64) float64
	}{
		{"linear", func(t float64) float64 { return t }},
		{"smooth", func(t float64) float64 { return t * t * (3.0 - 2.0*t) }},
		{"quadratic", func(t float64) float64 { return t * t }},
		{"bulge", func(t float64) float64 { return math.Sin(math.Pi * t) }},
	}

	const factor = 0.6
	offset := math3d.Vec3{X: 10, Y: 2, Z: -5}

	for _, tc := range curves {
		t.Run(tc.name, func(t *testing.T) {
			b := mtprMakeColumnBuilt(4, offset)
			opts := DefaultMeshTaperOptions()
			opts.Axis = "y"
			opts.Factor = factor
			opts.Curve = tc.name

			rep, err := TaperMeshBuilt(b, opts)
			if err != nil {
				t.Fatalf("TaperMeshBuilt(%s): %v", tc.name, err)
			}
			if rep.Curve != tc.name {
				t.Fatalf("report curve = %q, want %q", rep.Curve, tc.name)
			}

			for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
				u := (float64(p.Y) - 2.0) / 4.0
				wantScale := 1.0 + factor*tc.fn(u)
				gotX := math.Abs(float64(p.X) - 10.0)
				gotZ := math.Abs(float64(p.Z) - (-5.0))
				if math.Abs(gotX-wantScale) > 1e-4 || math.Abs(gotZ-wantScale) > 1e-4 {
					t.Fatalf("curve %s vert %d (t=%.2f): got (|dx|=%.5f, |dz|=%.5f), want %.5f",
						tc.name, i, u, gotX, gotZ, wantScale)
				}
			}
		})
	}
}

func TestMeshTaperLimitsClamping(t *testing.T) {
	// Column has 4 segments along y in [0, 4]: u = 0, 0.25, 0.5, 0.75, 1.0.
	// With LimitMin=0.25, LimitMax=0.75, Factor=-0.5, Curve="linear":
	// u <= 0.25 -> t=0 -> scale=1.0
	// u = 0.50  -> t=0.5 -> scale=0.75
	// u >= 0.75 -> t=1.0 -> scale=0.5
	b := mtprMakeColumnBuilt(4, math3d.Vec3{})
	opts := DefaultMeshTaperOptions()
	opts.Axis = "y"
	opts.Factor = -0.5
	opts.LimitMin = 0.25
	opts.LimitMax = 0.75
	opts.Curve = "linear"

	rep, err := TaperMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("TaperMeshBuilt: %v", err)
	}
	if math.Abs(rep.LimitMin-0.25) > 1e-9 || math.Abs(rep.LimitMax-0.75) > 1e-9 {
		t.Fatalf("unexpected limits in report: %+v", rep)
	}

	wantByY := map[int]float64{
		0: 1.0,
		1: 1.0,
		2: 0.75,
		3: 0.5,
		4: 0.5,
	}
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		yKey := int(math.Round(float64(p.Y)))
		want := wantByY[yKey]
		if math.Abs(math.Abs(float64(p.X))-want) > 1e-5 || math.Abs(math.Abs(float64(p.Z))-want) > 1e-5 {
			t.Fatalf("vert %d at y=%v: got (|x|=%v, |z|=%v), want %v", i, p.Y, math.Abs(float64(p.X)), math.Abs(float64(p.Z)), want)
		}
	}
}

func TestMeshTaperLockAxis(t *testing.T) {
	b := mtprMakeColumnBuilt(4, math3d.Vec3{})
	opts := DefaultMeshTaperOptions()
	opts.Axis = "y"
	opts.Factor = -0.6
	opts.LockAxis = "Z"

	rep, err := TaperMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("TaperMeshBuilt: %v", err)
	}
	if rep.LockAxis != "z" {
		t.Fatalf("expected canonical lockAxis 'z', got %q", rep.LockAxis)
	}

	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		// Z must stay untouched at +/-1.0.
		if math.Abs(math.Abs(float64(p.Z))-1.0) > 1e-5 {
			t.Fatalf("vert %d Z changed despite LockAxis=z: %+v", i, p)
		}
		// X must scale linearly from 1.0 at y=0 to 0.4 at y=4.
		tVal := float64(p.Y) / 4.0
		wantX := 1.0 + (-0.6)*tVal
		if math.Abs(math.Abs(float64(p.X))-wantX) > 1e-5 {
			t.Fatalf("vert %d X=%v, want +/-%v", i, p.X, wantX)
		}
	}
}

func TestMeshTaperNegativeScaleClamped(t *testing.T) {
	b := mtprMakeColumnBuilt(2, math3d.Vec3{})
	opts := DefaultMeshTaperOptions()
	opts.Axis = "y"
	opts.Factor = -2.0 // 1 + (-2)*1 = -1 -> clamped to 0.001

	if _, err := TaperMeshBuilt(b, opts); err != nil {
		t.Fatalf("TaperMeshBuilt: %v", err)
	}
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y)-4.0) < 1e-5 {
			if math.Abs(math.Abs(float64(p.X))-mtprMinScale) > 1e-5 {
				t.Fatalf("vert %d top X not clamped to %v: %+v", i, mtprMinScale, p)
			}
		}
	}
}

func TestMeshTaperDeterminism(t *testing.T) {
	run := func() []math3d.Vec3 {
		b := mtprMakeColumnBuilt(4, math3d.Vec3{X: 1, Y: 2, Z: 3})
		opts := DefaultMeshTaperOptions()
		opts.Axis = "y"
		opts.Factor = 0.45
		opts.Curve = "bulge"
		opts.LimitMin = 0.1
		opts.LimitMax = 0.9
		if _, err := TaperMeshBuilt(b, opts); err != nil {
			t.Fatalf("TaperMeshBuilt: %v", err)
		}
		return b.Drawables[0].Parts[0].Mesh.Positions
	}

	a := run()
	b := run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("non-deterministic output at vert %d: %+v vs %+v", i, a[i], b[i])
		}
	}
}

func TestMeshTaperInvalidOptions(t *testing.T) {
	b := mtprMakeUnitBoxBuilt()

	if _, err := TaperMeshBuilt(nil, DefaultMeshTaperOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badCases := []struct {
		name   string
		mutate func(*MeshTaperOptions)
	}{
		{"bad axis", func(o *MeshTaperOptions) { o.Axis = "w" }},
		{"nan factor", func(o *MeshTaperOptions) { o.Factor = math.NaN() }},
		{"inf factor", func(o *MeshTaperOptions) { o.Factor = math.Inf(1) }},
		{"bad curve", func(o *MeshTaperOptions) { o.Curve = "cubic" }},
		{"limitMin < 0", func(o *MeshTaperOptions) { o.LimitMin = -0.1 }},
		{"limitMax > 1", func(o *MeshTaperOptions) { o.LimitMax = 1.1 }},
		{"limitMin == limitMax", func(o *MeshTaperOptions) { o.LimitMin = 0.5; o.LimitMax = 0.5 }},
		{"limitMin > limitMax", func(o *MeshTaperOptions) { o.LimitMin = 0.8; o.LimitMax = 0.2 }},
		{"nan limitMin", func(o *MeshTaperOptions) { o.LimitMin = math.NaN() }},
		{"bad lockAxis", func(o *MeshTaperOptions) { o.LockAxis = "q" }},
		{"lockAxis equals axis", func(o *MeshTaperOptions) { o.Axis = "y"; o.LockAxis = "Y" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTaperOptions()
			tc.mutate(&opts)
			if _, err := TaperMeshBuilt(b, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := TaperMeshGLB("", "out.glb", DefaultMeshTaperOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := TaperMeshGLB("in.glb", "", DefaultMeshTaperOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}

func TestMeshTaperGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "column.glb")
	outPath := filepath.Join(dir, "column-tapered.glb")

	glb, _, err := sceneexportglb.ExportGLB(mtprMakeColumnBuilt(4, math3d.Vec3{}), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshTaperOptions()
	opts.Axis = "y"
	opts.Factor = -0.5
	opts.Curve = "smooth"

	rep, err := TaperMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TaperMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.PrimitivesProcessed != 1 || rep.VerticesProcessed == 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.MaxDisplacement <= 0 {
		t.Fatalf("expected positive max displacement, got %v", rep.MaxDisplacement)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}
