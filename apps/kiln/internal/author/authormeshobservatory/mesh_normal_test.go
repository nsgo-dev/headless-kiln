package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mnrmModMakeIndexedCubeBuilt(inverted bool) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0}, // 0
		{X: 1, Y: 0, Z: 0}, // 1
		{X: 1, Y: 1, Z: 0}, // 2
		{X: 0, Y: 1, Z: 0}, // 3
		{X: 0, Y: 0, Z: 1}, // 4
		{X: 1, Y: 0, Z: 1}, // 5
		{X: 1, Y: 1, Z: 1}, // 6
		{X: 0, Y: 1, Z: 1}, // 7
	}
	indices := []uint32{
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Z
		1, 0, 3, 1, 3, 2,
		// +X
		5, 1, 2, 5, 2, 6,
		// -X
		0, 4, 7, 0, 7, 3,
		// +Y
		7, 6, 2, 7, 2, 3,
		// -Y
		0, 1, 5, 0, 5, 4,
	}
	if inverted {
		for t := 0; t < len(indices); t += 3 {
			indices[t+1], indices[t+2] = indices[t+2], indices[t+1]
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}
	return mnrmModWrapMesh("cube", render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	})
}

func mnrmModWrapMesh(name string, mesh render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: name,
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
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

func mnrmModSignedVolume(m *render3d.Mesh) float64 {
	tc := mnrmModTriCount(m)
	vol := 0.0
	for t := range tc {
		i0, i1, i2 := mnrmModTriIndices(m, t)
		p0 := mnrmModVec3To64(m.Positions[i0])
		p1 := mnrmModVec3To64(m.Positions[i1])
		p2 := mnrmModVec3To64(m.Positions[i2])
		vol += mnrmModDot3(p0, mnrmModCross3(p1, p2)) / 6.0
	}
	return vol
}

func TestMeshNormalFlatCube(t *testing.T) {
	b := mnrmModMakeIndexedCubeBuilt(false)
	opts := DefaultMeshNormalOptions()
	opts.Mode = "flat"

	rep, err := EditMeshNormalsBuilt(b, opts)
	if err != nil {
		t.Fatalf("EditMeshNormalsBuilt flat: %v", err)
	}
	if rep.InputVertices != 8 || rep.OutputVertices != 36 || rep.Triangles != 12 || rep.SplitVertices != 28 {
		t.Fatalf("unexpected flat report: %+v", rep)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	for tri := range 12 {
		i0, i1, i2 := mnrmModTriIndices(m, tri)
		p0 := mnrmModVec3To64(m.Positions[i0])
		p1 := mnrmModVec3To64(m.Positions[i1])
		p2 := mnrmModVec3To64(m.Positions[i2])
		fn, ok := mnrmModNormalize3(mnrmModCross3(mnrmModSub3(p1, p0), mnrmModSub3(p2, p0)))
		if !ok {
			t.Fatalf("degenerate triangle %d", tri)
		}
		for _, vi := range []uint32{i0, i1, i2} {
			vn := mnrmModVec3To64(m.Normals[vi])
			d := mnrmModDot3(vn, fn)
			if math.Abs(d-1.0) > 1e-5 {
				t.Fatalf("tri %d vert %d normal %v does not match face normal %v (dot=%v)", tri, vi, vn, fn, d)
			}
		}
	}
}

func TestMeshNormalAutoSmoothCube(t *testing.T) {
	// Angle = 35 deg: 90-deg cube edges must stay sharp (each vertex normal matches its face normal).
	bSharp := mnrmModMakeIndexedCubeBuilt(false)
	optsSharp := DefaultMeshNormalOptions()
	optsSharp.Mode = "autosmooth"
	optsSharp.SmoothAngle = 35

	repSharp, err := EditMeshNormalsBuilt(bSharp, optsSharp)
	if err != nil {
		t.Fatalf("autosmooth 35: %v", err)
	}
	if repSharp.OutputVertices != 24 || repSharp.SplitVertices != 16 {
		t.Fatalf("expected 24 vertices (16 split) for sharp cube, got %+v", repSharp)
	}
	mSharp := &bSharp.Drawables[0].Parts[0].Mesh
	for tri := range 12 {
		i0, i1, i2 := mnrmModTriIndices(mSharp, tri)
		p0 := mnrmModVec3To64(mSharp.Positions[i0])
		p1 := mnrmModVec3To64(mSharp.Positions[i1])
		p2 := mnrmModVec3To64(mSharp.Positions[i2])
		fn, _ := mnrmModNormalize3(mnrmModCross3(mnrmModSub3(p1, p0), mnrmModSub3(p2, p0)))
		for _, vi := range []uint32{i0, i1, i2} {
			d := mnrmModDot3(mnrmModVec3To64(mSharp.Normals[vi]), fn)
			if math.Abs(d-1.0) > 1e-5 {
				t.Fatalf("sharp autosmooth tri %d vert %d dot=%v, want 1", tri, vi, d)
			}
		}
	}

	// Angle = 100 deg: 90-deg cube edges smooth together -> corner normals ~normalize(±1, ±1, ±1).
	bSmooth := mnrmModMakeIndexedCubeBuilt(false)
	optsSmooth := DefaultMeshNormalOptions()
	optsSmooth.Mode = "autosmooth"
	optsSmooth.SmoothAngle = 100

	repSmooth, err := EditMeshNormalsBuilt(bSmooth, optsSmooth)
	if err != nil {
		t.Fatalf("autosmooth 100: %v", err)
	}
	if repSmooth.OutputVertices != 8 || repSmooth.SplitVertices != 0 {
		t.Fatalf("expected 8 vertices (0 split) for smooth cube, got %+v", repSmooth)
	}
	mSmooth := &bSmooth.Drawables[0].Parts[0].Mesh
	invSqrt3 := 1.0 / math.Sqrt(3)
	for i, p := range mSmooth.Positions {
		ex := invSqrt3
		if p.X < 0.5 {
			ex = -invSqrt3
		}
		ey := invSqrt3
		if p.Y < 0.5 {
			ey = -invSqrt3
		}
		ez := invSqrt3
		if p.Z < 0.5 {
			ez = -invSqrt3
		}
		n := mSmooth.Normals[i]
		if math.Abs(float64(n.X)-ex) > 1e-4 || math.Abs(float64(n.Y)-ey) > 1e-4 || math.Abs(float64(n.Z)-ez) > 1e-4 {
			t.Fatalf("corner %d at %v: got normal %v, want (%v,%v,%v)", i, p, n, ex, ey, ez)
		}
	}
}

func TestMeshNormalWeightedVsSmoothBevel(t *testing.T) {
	// Large flat quad in XZ plane (y=0, x in [0, 2], z in [0, 2], area=4, normal=(0,1,0))
	// adjacent to a narrow 45-degree bevel strip (width ~0.05 along x in [2, 2.035], y in [0, -0.035]).
	makeBevel := func() *scenemodel.Built {
		positions := []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},          // 0
			{X: 0, Y: 0, Z: 2},          // 1
			{X: 2, Y: 0, Z: 2},          // 2 (shared edge)
			{X: 2, Y: 0, Z: 0},          // 3 (shared edge)
			{X: 2.035, Y: -0.035, Z: 2}, // 4 (bevel outer)
			{X: 2.035, Y: -0.035, Z: 0}, // 5 (bevel outer)
		}
		indices := []uint32{
			// Large flat quad (+Y normal)
			0, 1, 2, 0, 2, 3,
			// Narrow 45-degree bevel strip (normalize(1,1,0) normal)
			3, 2, 4, 3, 4, 5,
		}
		return mnrmModWrapMesh("bevel", render3d.Mesh{
			Positions: positions,
			Normals:   make([]math3d.Vec3, len(positions)),
			Indices:   indices,
		})
	}

	bWeighted := makeBevel()
	optsW := DefaultMeshNormalOptions()
	optsW.Mode = "weighted"
	optsW.WeightPower = 3
	if _, err := EditMeshNormalsBuilt(bWeighted, optsW); err != nil {
		t.Fatalf("weighted: %v", err)
	}

	bSmooth := makeBevel()
	optsS := DefaultMeshNormalOptions()
	optsS.Mode = "smooth"
	if _, err := EditMeshNormalsBuilt(bSmooth, optsS); err != nil {
		t.Fatalf("smooth: %v", err)
	}

	mW := &bWeighted.Drawables[0].Parts[0].Mesh
	mS := &bSmooth.Drawables[0].Parts[0].Mesh
	flatN := [3]float64{0, 1, 0}

	for _, sharedIdx := range []int{2, 3} {
		dotW := mnrmModDot3(mnrmModVec3To64(mW.Normals[sharedIdx]), flatN)
		dotS := mnrmModDot3(mnrmModVec3To64(mS.Normals[sharedIdx]), flatN)
		if dotW <= 0.999 {
			t.Fatalf("shared vertex %d weighted normal %v not strongly aligned with flat face (dot=%v)", sharedIdx, mW.Normals[sharedIdx], dotW)
		}
		if dotW <= dotS+0.05 {
			t.Fatalf("shared vertex %d weighted dot (%v) should be much closer to flat face than smooth dot (%v)", sharedIdx, dotW, dotS)
		}
	}
}

func TestMeshNormalRadialCube(t *testing.T) {
	b := mnrmModMakeIndexedCubeBuilt(false)
	opts := DefaultMeshNormalOptions()
	opts.Mode = "radial"

	if _, err := EditMeshNormalsBuilt(b, opts); err != nil {
		t.Fatalf("radial: %v", err)
	}
	m := &b.Drawables[0].Parts[0].Mesh
	center := [3]float64{0.5, 0.5, 0.5}
	for i, p := range m.Positions {
		want, _ := mnrmModNormalize3(mnrmModSub3(mnrmModVec3To64(p), center))
		got := mnrmModVec3To64(m.Normals[i])
		if d := mnrmModDot3(got, want); math.Abs(d-1.0) > 1e-5 {
			t.Fatalf("radial vert %d: got %v, want %v (dot=%v)", i, got, want, d)
		}
	}
}

func TestMeshNormalRecalcOutsideInvertedCube(t *testing.T) {
	b := mnrmModMakeIndexedCubeBuilt(true)
	m := &b.Drawables[0].Parts[0].Mesh
	if volBefore := mnrmModSignedVolume(m); volBefore >= 0 {
		t.Fatalf("expected negative initial volume, got %v", volBefore)
	}

	opts := DefaultMeshNormalOptions()
	opts.Mode = "flat"
	opts.RecalcOutside = true
	rep, err := EditMeshNormalsBuilt(b, opts)
	if err != nil {
		t.Fatalf("recalc-outside: %v", err)
	}
	if rep.FlippedComponents != 1 || rep.FlippedTriangles != 12 {
		t.Fatalf("expected 1 flipped component and 12 flipped triangles, got %+v", rep)
	}
	if volAfter := mnrmModSignedVolume(m); math.Abs(volAfter-1.0) > 1e-5 {
		t.Fatalf("expected positive volume +1.0 after recalc-outside, got %v", volAfter)
	}
}

func TestMeshNormalFlipReversesWinding(t *testing.T) {
	b := mnrmModMakeIndexedCubeBuilt(false)
	m := &b.Drawables[0].Parts[0].Mesh
	if volBefore := mnrmModSignedVolume(m); math.Abs(volBefore-1.0) > 1e-5 {
		t.Fatalf("expected +1.0 initial volume, got %v", volBefore)
	}

	opts := DefaultMeshNormalOptions()
	opts.Mode = "flat"
	opts.Flip = true
	rep, err := EditMeshNormalsBuilt(b, opts)
	if err != nil {
		t.Fatalf("flip: %v", err)
	}
	if rep.FlippedTriangles != 12 {
		t.Fatalf("expected 12 flipped triangles, got %+v", rep)
	}
	if volAfter := mnrmModSignedVolume(m); math.Abs(volAfter+1.0) > 1e-5 {
		t.Fatalf("expected -1.0 volume after flip, got %v", volAfter)
	}

	// Radial mode with Flip also negates radial normals.
	bRad := mnrmModMakeIndexedCubeBuilt(false)
	optsRad := DefaultMeshNormalOptions()
	optsRad.Mode = "radial"
	optsRad.Flip = true
	if _, err := EditMeshNormalsBuilt(bRad, optsRad); err != nil {
		t.Fatalf("radial flip: %v", err)
	}
	mRad := &bRad.Drawables[0].Parts[0].Mesh
	center := [3]float64{0.5, 0.5, 0.5}
	for i, p := range mRad.Positions {
		outDir, _ := mnrmModNormalize3(mnrmModSub3(mnrmModVec3To64(p), center))
		got := mnrmModVec3To64(mRad.Normals[i])
		if d := mnrmModDot3(got, outDir); math.Abs(d+1.0) > 1e-5 {
			t.Fatalf("flipped radial vert %d: dot=%v, want -1", i, d)
		}
	}
}

func TestMeshNormalDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	b := mnrmModMakeIndexedCubeBuilt(true)
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshNormalOptions()
	opts.Mode = "autosmooth"
	opts.SmoothAngle = 35
	opts.WeightPower = 2.5
	opts.RecalcOutside = true

	rep1, err := EditMeshNormalsGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("EditMeshNormalsGLB run 1: %v", err)
	}
	rep2, err := EditMeshNormalsGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("EditMeshNormalsGLB run 2: %v", err)
	}

	if rep1.OutputVertices != rep2.OutputVertices || rep1.FlippedComponents != 1 || rep1.Triangles != 12 {
		t.Fatalf("unexpected reports: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("non-deterministic GLB output: %d vs %d bytes", len(b1), len(b2))
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshNormalInvalidOptions(t *testing.T) {
	b := mnrmModMakeIndexedCubeBuilt(false)

	cases := []struct {
		name string
		opts MeshNormalOptions
	}{
		{"bad mode", MeshNormalOptions{Mode: "bogus", SmoothAngle: 35, WeightPower: 2}},
		{"negative angle", MeshNormalOptions{Mode: "autosmooth", SmoothAngle: -1, WeightPower: 2}},
		{"angle over 180", MeshNormalOptions{Mode: "autosmooth", SmoothAngle: 181, WeightPower: 2}},
		{"nan angle", MeshNormalOptions{Mode: "autosmooth", SmoothAngle: math.NaN(), WeightPower: 2}},
		{"negative weight power", MeshNormalOptions{Mode: "weighted", SmoothAngle: 35, WeightPower: -0.5}},
		{"weight power over 10", MeshNormalOptions{Mode: "weighted", SmoothAngle: 35, WeightPower: 11}},
		{"inf weight power", MeshNormalOptions{Mode: "weighted", SmoothAngle: 35, WeightPower: math.Inf(1)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := EditMeshNormalsBuilt(b, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := EditMeshNormalsBuilt(nil, DefaultMeshNormalOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	if _, err := EditMeshNormalsGLB("", "out.glb", DefaultMeshNormalOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := EditMeshNormalsGLB("in.glb", "", DefaultMeshNormalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// Flat shading splits vertices and remaps morph targets onto them, as the former kiln topo -op flat did.
func TestMeshNormalFlatKeepsMorphTargets(t *testing.T) {
	b := mnrmModMakeIndexedCubeBuilt(false)
	d := b.Drawables[0]
	n := len(d.Parts[0].Mesh.Positions)
	deltas := make([]math3d.Vec3, n)
	normals := make([]math3d.Vec3, n)
	for i := range n {
		deltas[i] = math3d.Vec3{Y: float32(i)}
		normals[i] = math3d.Vec3{X: float32(i)}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "lift", Positions: deltas, Normals: normals}}); err != nil {
		t.Fatal(err)
	}
	orig := append([]math3d.Vec3(nil), d.Parts[0].Mesh.Positions...)
	opts := DefaultMeshNormalOptions()
	opts.Mode = "flat"
	if _, err := EditMeshNormalsBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	m := d.Parts[0].Mesh
	targets := d.MorphTargets(0)
	if len(m.Positions) != 36 || len(targets) != 1 || targets[0].Name != "lift" || len(targets[0].Positions) != 36 || len(targets[0].Normals) != 36 {
		t.Fatalf("morph targets after flat shading: %d vertices, %+v", len(m.Positions), targets)
	}
	// Each split vertex carries the deltas of the corner it was split from.
	for i, p := range m.Positions {
		src := slices.Index(orig, p)
		if targets[0].Positions[i] != deltas[src] || targets[0].Normals[i] != normals[src] {
			t.Fatalf("vertex %d from corner %d: deltas %v %v, want %v %v", i, src, targets[0].Positions[i], targets[0].Normals[i], deltas[src], normals[src])
		}
	}
}
