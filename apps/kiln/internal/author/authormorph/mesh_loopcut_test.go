package authormorph

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// loopCutEdgeUse counts how often each position edge is used per direction, so tests can check watertightness and T-junctions.
func loopCutEdgeUse(m render3d.Mesh) (closed bool, boundaryLen float64) {
	ids := authormeshchair.BuildPositionIDs(m.Positions)
	dir := map[[2]uint32]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := ids[m.Indices[i+k]], ids[m.Indices[i+(k+1)%3]]
			dir[[2]uint32{a, b}]++
		}
	}
	closed = true
	for e, n := range dir {
		back := dir[[2]uint32{e[1], e[0]}]
		if n != 1 || back > 1 {
			closed = false
		}
		if back == 0 {
			closed = false
			boundaryLen += math.Sqrt(authormeshchair.Vec3DistSq64(m.Positions[slices.Index(ids, e[0])], m.Positions[slices.Index(ids, e[1])]))
		}
	}
	return closed, boundaryLen
}

func loopCutNewVerts(before, after render3d.Mesh) []int {
	var out []int
	for i := len(before.Positions); i < len(after.Positions); i++ {
		out = append(out, i)
	}
	return out
}

func TestLoopCutCubeMiddleRing(t *testing.T) {
	cube := makeUVCubeMesh()
	out, rep, err := LoopCutMesh(cube, LoopCutOptions{Axis: "y", At: 0, Cuts: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Four side faces, each with its own UV island: 2 new vertices and 2 more triangles per face.
	if len(out.Positions) != 32 || len(out.Indices)/3 != 20 {
		t.Fatalf("verts=%d tris=%d, want 32 and 20", len(out.Positions), len(out.Indices)/3)
	}
	if rep.Rings != 1 || rep.ClosedRings != 1 || rep.EdgesCut != 4 || rep.VerticesBefore != 24 || rep.VerticesAfter != 32 || rep.TrianglesBefore != 12 || rep.TrianglesAfter != 20 {
		t.Fatalf("report %+v", rep)
	}
	if closed, _ := loopCutEdgeUse(out); !closed {
		t.Fatal("cut cube is not watertight")
	}
	for _, i := range loopCutNewVerts(cube, out) {
		p := out.Positions[i]
		if p.Y != 0 || math.Abs(float64(p.X)) != 0.5 || math.Abs(float64(p.Z)) != 0.5 {
			t.Fatalf("new vertex %d at %v, want a cube corner column at y=0", i, p)
		}
	}
	if subdivSignedVolume(out) < 0.999 || subdivSignedVolume(out) > 1.001 {
		t.Fatalf("volume %v changed", subdivSignedVolume(out))
	}
}

func TestLoopCutEvenSpacingAndSlide(t *testing.T) {
	cube := makeUVCubeMesh()
	ys := func(m render3d.Mesh) []float32 {
		var v []float32
		for _, i := range loopCutNewVerts(cube, m) {
			if !slices.Contains(v, m.Positions[i].Y) {
				v = append(v, m.Positions[i].Y)
			}
		}
		slices.Sort(v)
		return v
	}
	out, rep, err := LoopCutMesh(cube, LoopCutOptions{Axis: "y", At: 0.1, Cuts: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := ys(out); !reflect.DeepEqual(got, []float32{-0.25, 0, 0.25}) {
		t.Fatalf("cuts at %v, want [-0.25 0 0.25]", got)
	}
	if len(out.Indices)/3 != 12+4*6 || rep.EdgesCut != 4 {
		t.Fatalf("tris=%d report %+v", len(out.Indices)/3, rep)
	}
	if closed, _ := loopCutEdgeUse(out); !closed {
		t.Fatal("3-cut cube is not watertight")
	}

	for _, tc := range []struct {
		slide float64
		want  float32
	}{{0.5, 0.25}, {-0.5, -0.25}, {1, 0.5}} {
		out, _, err := LoopCutMesh(cube, LoopCutOptions{Axis: "y", At: 0, Cuts: 1, Slide: tc.slide})
		if err != nil {
			t.Fatal(err)
		}
		if got := ys(out); !reflect.DeepEqual(got, []float32{tc.want}) {
			t.Fatalf("slide %v put the loop at %v, want %v", tc.slide, got, tc.want)
		}
	}
}

func TestLoopCutSmoothnessBulgesOutward(t *testing.T) {
	cube := makeUVCubeMesh()
	out, _, err := LoopCutMesh(cube, LoopCutOptions{Axis: "y", At: 0, Smoothness: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range loopCutNewVerts(cube, out) {
		p := out.Positions[i]
		if math.Abs(float64(p.Y)) > 1e-6 || math.Abs(float64(p.X)) <= 0.5 || math.Abs(float64(p.Z)) <= 0.5 {
			t.Fatalf("smoothed vertex %v should bulge past the cube's sides at y=0", p)
		}
	}
	if closed, _ := loopCutEdgeUse(out); !closed {
		t.Fatal("smoothed cut is not watertight")
	}
}

// loopCutAttrGrid is a 3x2 quad grid in XZ whose attributes are affine in position, so interpolated values are exact.
func loopCutAttrGrid() (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	m := makePlanarTestGrid(3, 2, 0, 0, 3, 2)
	var vcols []math3d.Vec4
	skin := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		m.UVs[len(vcols)] = math3d.Vec2{X: p.X / 3, Y: p.Z / 2}
		vcols = append(vcols, math3d.Vec4{X: p.X / 3, Y: p.Z / 2, Z: 0.5, W: 1})
		skin.Joints = append(skin.Joints, [4]uint16{0, 1})
		skin.Weights = append(skin.Weights, math3d.Vec4{X: 1 - p.X/3, Y: p.X / 3})
	}
	return m, vcols, skin
}

func TestLoopCutInterpolatesAttributesOpenRing(t *testing.T) {
	m, vcols, skin := loopCutAttrGrid()
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Parts: []scenemodel.Part{{Mesh: m, VertexColors: vcols, Skin: skin}}}}}
	// The edge nearest (1.5, 0, 0) runs along X; its ring crosses both rows of quads.
	rep, err := loopCutDrawables(b, LoopCutOptions{Near: [3]float64{1.4, 0, 0}, NearSet: true, Cuts: 1, Slide: 0.2}, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rings != 1 || rep.ClosedRings != 0 || rep.EdgesCut != 3 {
		t.Fatalf("report %+v", rep)
	}
	p := b.Drawables[0].Parts[0]
	if len(p.Mesh.Positions) != 12+3 || len(p.Mesh.Indices)/3 != 12+4 {
		t.Fatalf("verts=%d tris=%d", len(p.Mesh.Positions), len(p.Mesh.Indices)/3)
	}
	_, lenBefore := loopCutEdgeUse(m)
	if _, lenAfter := loopCutEdgeUse(p.Mesh); math.Abs(lenAfter-lenBefore) > 1e-5 {
		t.Fatalf("boundary length %v -> %v: cut left a T-junction", lenBefore, lenAfter)
	}
	for i := 12; i < 15; i++ {
		pos := p.Mesh.Positions[i]
		if math.Abs(float64(pos.X)-1.6) > 1e-6 {
			t.Fatalf("slide 0.2 from x=1 to 2 should land at 1.6, got %v", pos)
		}
		near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-6 }
		uv, vc, w := p.Mesh.UVs[i], p.VertexColors[i], p.Skin.Weights[i]
		if !near(uv.X, pos.X/3) || !near(uv.Y, pos.Z/2) || !near(vc.X, pos.X/3) || !near(vc.Y, pos.Z/2) {
			t.Fatalf("vertex %d at %v: uv %v color %v not interpolated", i, pos, uv, vc)
		}
		jw := map[uint16]float32{}
		for k, wk := range [4]float32{w.X, w.Y, w.Z, w.W} {
			jw[p.Skin.Joints[i][k]] += wk
		}
		if !near(jw[0], 1-pos.X/3) || !near(jw[1], pos.X/3) {
			t.Fatalf("vertex %d skin %v %v not interpolated", i, p.Skin.Joints[i], w)
		}
		if n := p.Mesh.Normals[i]; n != (math3d.Vec3{Y: 1}) {
			t.Fatalf("normal %v", n)
		}
	}
}

func TestLoopCutStopsAtTriangleWithoutTJunction(t *testing.T) {
	// One quad (two triangles) beside a lone triangle sharing the quad's right edge.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0}, {X: 1}, {X: 1, Z: 1}, {Z: 1}, {X: 2, Z: 0.5}},
		Indices:   []uint32{0, 3, 2, 0, 2, 1, 1, 2, 4},
	}
	out, rep, err := LoopCutMesh(m, LoopCutOptions{Near: [3]float64{0, 0, 0.5}, NearSet: true, Cuts: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rings != 1 || rep.EdgesCut != 2 || len(out.Positions) != 9 || len(out.Indices)/3 != 6+3 {
		t.Fatalf("report %+v verts=%d tris=%d", rep, len(out.Positions), len(out.Indices)/3)
	}
	_, lenBefore := loopCutEdgeUse(m)
	if _, lenAfter := loopCutEdgeUse(out); math.Abs(lenAfter-lenBefore) > 1e-5 {
		t.Fatalf("boundary length %v -> %v: the triangle was not split", lenBefore, lenAfter)
	}
}

func TestLoopCutWorldSpaceSelectionAndMultipleRings(t *testing.T) {
	// A cube with 2x2 quads per face: the plane x = 0.1 crosses one ring around X.
	cube := makePlanarTestSubdivCube(1, 2)
	out, rep, err := LoopCutMesh(cube, LoopCutOptions{Axis: "x", At: 0.1, Cuts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rings != 1 || rep.ClosedRings != 1 || rep.EdgesCut != 8 {
		t.Fatalf("report %+v", rep)
	}
	if closed, _ := loopCutEdgeUse(out); !closed {
		t.Fatal("not watertight")
	}
	for _, i := range loopCutNewVerts(cube, out) {
		if x := out.Positions[i].X; x != 0.25 {
			t.Fatalf("new vertex x=%v, want 0.25", x)
		}
	}
}

func TestLoopCutDeterministicAndErrors(t *testing.T) {
	cube := makePlanarTestSubdivCube(1, 3)
	opts := LoopCutOptions{Axis: "z", At: 0.05, Cuts: 2, Slide: -0.3, Smoothness: 0.5}
	a, ra, err := LoopCutMesh(cube, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, rb, err := LoopCutMesh(cube, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) || ra != rb {
		t.Fatal("loop cut is not deterministic")
	}

	for _, tc := range []struct {
		opts LoopCutOptions
		want string
	}{
		{LoopCutOptions{Axis: "w"}, "axis"},
		{LoopCutOptions{Axis: "x", Cuts: -1}, "cuts"},
		{LoopCutOptions{Axis: "x", Slide: 1.5}, "slide"},
		{LoopCutOptions{Axis: "x", Smoothness: math.Inf(1)}, "smoothness"},
		{LoopCutOptions{Axis: "x", At: 5}, "no quad edge crosses"},
	} {
		if _, _, err := LoopCutMesh(cube, tc.opts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%+v: err %v, want %q", tc.opts, err, tc.want)
		}
	}
}

func TestLoopCutCarriesMorphTargets(t *testing.T) {
	cube := makeUVCubeMesh()
	d := &scenemodel.Drawable{Object: "cube", Parts: []scenemodel.Part{{Mesh: cube}}}
	deltas := make([]math3d.Vec3, len(cube.Positions))
	for i, p := range cube.Positions {
		deltas[i] = math3d.Vec3{Y: p.Y}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "stretch", Positions: deltas}}); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}
	if _, err := loopCutDrawables(b, LoopCutOptions{Axis: "y", At: 0, Slide: 0.5}, false); err != nil {
		t.Fatal(err)
	}
	targets := d.MorphTargets(0)
	if len(targets) != 1 || len(targets[0].Positions) != 32 {
		t.Fatalf("morph targets %+v", targets)
	}
	for i := 24; i < 32; i++ {
		if got := targets[0].Positions[i].Y; math.Abs(float64(got)-0.25) > 1e-6 {
			t.Fatalf("delta %d = %v, want 0.25 at the slid loop", i, got)
		}
	}
}

// loopCutCubeOfTwo is makeUVCubeMesh as two parts of one object, its top its own.
func loopCutCubeOfTwo() *scenemodel.Drawable {
	cube := makeUVCubeMesh()
	d := &scenemodel.Drawable{Object: "cube", Parts: make([]scenemodel.Part, 2)}
	for i := 0; i < len(cube.Indices); i += 3 {
		t := cube.Indices[i : i+3]
		k := 0
		if cube.Positions[t[0]].Y+cube.Positions[t[1]].Y+cube.Positions[t[2]].Y > 1.4 {
			k = 1
		}
		m := &d.Parts[k].Mesh
		for _, v := range t {
			m.Indices = append(m.Indices, uint32(len(m.Positions)))
			m.Positions = append(m.Positions, cube.Positions[v])
			m.UVs = append(m.UVs, cube.UVs[v])
		}
		// Weld each face's two triangles, as the cube has them.
		if n := len(m.Indices); n%6 == 0 {
			for a := n - 3; a < n; a++ {
				for b := n - 6; b < n-3; b++ {
					if m.Positions[m.Indices[a]] == m.Positions[m.Indices[b]] {
						m.Indices[a] = m.Indices[b]
					}
				}
			}
		}
	}
	return d
}

func TestLoopCutRunsOnFromOneMaterialToTheNext(t *testing.T) {
	for _, opts := range []LoopCutOptions{
		{NearSet: true, Near: [3]float64{0.5, 0.45, 0}},
		{NearSet: true, Near: [3]float64{0, 0.5, 0.5}, Cuts: 2, Slide: 0.3, Smoothness: 1},
		{Axis: "x", At: 0.1},
		{Offset: 0.1},
		{Offset: 0.1, Seams: true},
	} {
		whole, want, err := LoopCutMesh(makeUVCubeMesh(), opts)
		if err != nil {
			t.Fatal(err)
		}
		d := loopCutCubeOfTwo()
		for pi := range d.Parts {
			// The shape key lifts every vertex by its height.
			m := d.Parts[pi].Mesh
			deltas := make([]math3d.Vec3, len(m.Positions))
			for i, p := range m.Positions {
				deltas[i] = math3d.Vec3{Y: p.Y}
			}
			if err := d.SetMorphTargets(pi, []scenemodel.MorphTarget{{Name: "stretch", Positions: deltas}}); err != nil {
				t.Fatal(err)
			}
		}
		got, err := loopCutDrawables(&scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}, opts, false)
		if err != nil {
			t.Fatal(err)
		}
		if got.Rings != want.Rings || got.ClosedRings != want.ClosedRings || got.EdgesCut != want.EdgesCut || got.TrianglesAfter != want.TrianglesAfter {
			t.Errorf("%+v: two materials give %+v, one gives %+v", opts, got, want)
		}
		var all render3d.Mesh
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.UVs) != len(m.Positions) {
				t.Fatalf("%+v: part %d has %d UVs for %d vertices", opts, pi, len(m.UVs), len(m.Positions))
			}
			for _, v := range m.Indices {
				all.Indices = append(all.Indices, v+uint32(len(all.Positions)))
			}
			all.Positions = append(all.Positions, m.Positions...)
			if opts.Smoothness == 0 {
				for i, v := range d.MorphTargets(pi)[0].Positions {
					if math.Abs(float64(v.Y-m.Positions[i].Y)) > 1e-6 {
						t.Fatalf("%+v: part %d lifts %v by %v", opts, pi, m.Positions[i], v.Y)
					}
				}
			}
		}
		if closed, _ := loopCutEdgeUse(all); !closed {
			t.Errorf("%+v: the loops leave the two materials open where they meet", opts)
		}
		if a, b := subdivSignedVolume(all), subdivSignedVolume(whole); math.Abs(a-b) > 1e-6 {
			t.Errorf("%+v: volume %v, want %v", opts, a, b)
		}
	}
}
