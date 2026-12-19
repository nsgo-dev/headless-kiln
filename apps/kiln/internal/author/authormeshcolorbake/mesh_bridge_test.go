package authormeshcolorbake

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

// mbrgMakeHalfCylinder creates a cylinder segment with one capped end (at capY)
// and one open boundary ring (at openY), with outward-facing triangle winding.
func mbrgMakeHalfCylinder(cx, cz, radius, capY, openY float64, sides int) render3d.Mesh {
	var pos []math3d.Vec3
	var norm []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	// Ring 0 at capY, Ring 1 at openY.
	for i := 0; i < sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		x := cx + radius*c
		z := cz + radius*s
		u := float32(i) / float32(sides)
		pos = append(pos, math3d.Vec3{X: float32(x), Y: float32(capY), Z: float32(z)})
		norm = append(norm, math3d.Vec3{X: float32(c), Y: 0, Z: float32(s)})
		uvs = append(uvs, math3d.Vec2{X: u, Y: 0})
	}
	for i := 0; i < sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		x := cx + radius*c
		z := cz + radius*s
		u := float32(i) / float32(sides)
		pos = append(pos, math3d.Vec3{X: float32(x), Y: float32(openY), Z: float32(z)})
		norm = append(norm, math3d.Vec3{X: float32(c), Y: 0, Z: float32(s)})
		uvs = append(uvs, math3d.Vec2{X: u, Y: 1})
	}

	// Side wall quads with outward-facing winding.
	// In right-handed Y-up: increasing theta goes clockwise from +Y,
	// so when openY > capY, (cap0, open0, open1) has outward radial normal.
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		c0, c1 := uint32(i), uint32(next)
		o0, o1 := uint32(sides+i), uint32(sides+next)
		if openY > capY {
			indices = append(indices, c0, o0, o1, c0, o1, c1)
		} else {
			indices = append(indices, c0, o1, o0, c0, c1, o1)
		}
	}

	// Cap center at capY so only the openY rim is an open boundary loop.
	capCenter := uint32(len(pos))
	capNY := float32(-1)
	if openY < capY {
		capNY = 1
	}
	pos = append(pos, math3d.Vec3{X: float32(cx), Y: float32(capY), Z: float32(cz)})
	norm = append(norm, math3d.Vec3{X: 0, Y: capNY, Z: 0})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		c0, c1 := uint32(i), uint32(next)
		if openY > capY {
			// Bottom cap faces -Y.
			indices = append(indices, capCenter, c0, c1)
		} else {
			// Top cap faces +Y.
			indices = append(indices, capCenter, c1, c0)
		}
	}

	return render3d.Mesh{
		Positions: pos,
		Normals:   norm,
		UVs:       uvs,
		Indices:   indices,
	}
}

func mbrgMergeMeshes(meshes ...render3d.Mesh) render3d.Mesh {
	var out render3d.Mesh
	for _, m := range meshes {
		base := uint32(len(out.Positions))
		out.Positions = append(out.Positions, m.Positions...)
		out.Normals = append(out.Normals, m.Normals...)
		out.UVs = append(out.UVs, m.UVs...)
		for _, idx := range m.Indices {
			out.Indices = append(out.Indices, base+idx)
		}
	}
	return out
}

func mbrgWrapMeshBuilt(m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pipe")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pipe": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "pipe",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "pipe_mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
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

func mbrgCountOpenBoundaryEdges(m *render3d.Mesh) int {
	tris := mbrgExtractTriangles(m)
	spatialIDs := make([]int, len(m.Positions))
	keyToSpatial := make(map[mbrgPosKey]int, len(m.Positions))
	numSpatial := 0
	for i, p := range m.Positions {
		k := mbrgQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		sid, ok := keyToSpatial[k]
		if !ok {
			sid = numSpatial
			keyToSpatial[k] = sid
			numSpatial++
		}
		spatialIDs[i] = sid
	}
	directed := make(map[mbrgEdgeKey]int, len(tris)*3)
	for _, t := range tris {
		s0, s1, s2 := spatialIDs[t[0]], spatialIDs[t[1]], spatialIDs[t[2]]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		directed[mbrgEdgeKey{s0, s1}]++
		directed[mbrgEdgeKey{s1, s2}]++
		directed[mbrgEdgeKey{s2, s0}]++
	}
	open := 0
	for ek, cnt := range directed {
		if cnt == 1 && directed[mbrgEdgeKey{ek.B, ek.A}] == 0 {
			open++
		}
	}
	return open
}

func TestMeshBridgeTwoCylinderRings(t *testing.T) {
	makeTwoRings := func() *scenemodel.Built {
		bot := mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 12)
		top := mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 12)
		return mbrgWrapMeshBuilt(mbrgMergeMeshes(bot, top))
	}

	// Segments = 1 -> 24 added triangles, 0 open boundary edges.
	b1 := makeTwoRings()
	opts1 := DefaultMeshBridgeOptions()
	rep1, err := BridgeMeshBuilt(b1, opts1)
	if err != nil {
		t.Fatalf("BridgeMeshBuilt(segments=1): %v", err)
	}
	if rep1.DetectedLoops != 2 || rep1.BridgedPairs != 1 || rep1.AddedTriangles != 24 {
		t.Fatalf("unexpected report (segments=1): %+v", rep1)
	}
	if rep1.OutputTriangles != rep1.InputTriangles+24 {
		t.Fatalf("output triangles mismatch: %+v", rep1)
	}
	if open := mbrgCountOpenBoundaryEdges(&b1.Drawables[0].Parts[0].Mesh); open != 0 {
		t.Fatalf("expected 0 open boundary edges after bridge (segments=1), got %d", open)
	}

	// Verify outward normals and valid [0,1] UVs on added bridge vertices.
	m1 := &b1.Drawables[0].Parts[0].Mesh
	if len(m1.UVs) != len(m1.Positions) || len(m1.Normals) != len(m1.Positions) {
		t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", len(m1.Positions), len(m1.Normals), len(m1.UVs))
	}
	for i := len(m1.Positions) - 26; i < len(m1.Positions); i++ {
		p := m1.Positions[i]
		n := m1.Normals[i]
		uv := m1.UVs[i]
		radialDot := float64(p.X)*float64(n.X) + float64(p.Z)*float64(n.Z)
		if radialDot <= 0.5 {
			t.Fatalf("bridge vertex %d normal not outward: pos=%v norm=%v dot=%v", i, p, n, radialDot)
		}
		if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
			t.Fatalf("bridge vertex %d UV out of [0,1]: %v", i, uv)
		}
	}

	// Segments = 4 -> 96 added triangles, 0 open boundary edges.
	b4 := makeTwoRings()
	opts4 := DefaultMeshBridgeOptions()
	opts4.Segments = 4
	rep4, err := BridgeMeshBuilt(b4, opts4)
	if err != nil {
		t.Fatalf("BridgeMeshBuilt(segments=4): %v", err)
	}
	if rep4.DetectedLoops != 2 || rep4.BridgedPairs != 1 || rep4.AddedTriangles != 96 {
		t.Fatalf("unexpected report (segments=4): %+v", rep4)
	}
	if open := mbrgCountOpenBoundaryEdges(&b4.Drawables[0].Parts[0].Mesh); open != 0 {
		t.Fatalf("expected 0 open boundary edges after bridge (segments=4), got %d", open)
	}
}

func TestMeshBridgeDifferentVertexCounts(t *testing.T) {
	for _, segs := range []int{1, 3} {
		bot := mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 8)
		top := mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 12)
		b := mbrgWrapMeshBuilt(mbrgMergeMeshes(bot, top))
		origTris := len(b.Drawables[0].Parts[0].Mesh.Indices) / 3

		opts := DefaultMeshBridgeOptions()
		opts.Segments = segs
		rep, err := BridgeMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("BridgeMeshBuilt(8->12, segs=%d): %v", segs, err)
		}
		if rep.DetectedLoops != 2 || rep.BridgedPairs != 1 || rep.AddedTriangles <= 0 {
			t.Fatalf("unexpected report (segs=%d): %+v", segs, rep)
		}

		m := &b.Drawables[0].Parts[0].Mesh
		if open := mbrgCountOpenBoundaryEdges(m); open != 0 {
			t.Fatalf("expected 0 open boundary edges for 8->12 bridge (segs=%d), got %d", segs, open)
		}

		// Verify zero degenerate added triangles.
		for ti := origTris; ti < len(m.Indices)/3; ti++ {
			p0 := m.Positions[m.Indices[ti*3]]
			p1 := m.Positions[m.Indices[ti*3+1]]
			p2 := m.Positions[m.Indices[ti*3+2]]
			a := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
			bPos := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
			c := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
			area2 := mbrgLen3(mbrgCross3(mbrgSub3(bPos, a), mbrgSub3(c, a)))
			if area2 <= 1e-6 {
				t.Fatalf("degenerate added triangle %d (segs=%d): area2=%g", ti, segs, area2)
			}
		}
	}
}

func TestMeshBridgeSmoothProfile(t *testing.T) {
	midRadius := func(smooth float64) float64 {
		bot := mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 12)
		top := mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 12)
		b := mbrgWrapMeshBuilt(mbrgMergeMeshes(bot, top))
		opts := DefaultMeshBridgeOptions()
		opts.Segments = 4
		opts.Smooth = smooth
		if _, err := BridgeMeshBuilt(b, opts); err != nil {
			t.Fatalf("BridgeMeshBuilt(smooth=%v): %v", smooth, err)
		}
		m := &b.Drawables[0].Parts[0].Mesh
		sumR := 0.0
		cnt := 0
		for _, p := range m.Positions {
			if math.Abs(float64(p.Y)-1.0) < 1e-3 {
				sumR += math.Hypot(float64(p.X), float64(p.Z))
				cnt++
			}
		}
		if cnt == 0 {
			t.Fatalf("no midpoint vertices found at y=1 for smooth=%v", smooth)
		}
		return sumR / float64(cnt)
	}

	rZero := midRadius(0.0)
	rPos := midRadius(0.8)
	rNeg := midRadius(-0.8)

	if math.Abs(rZero-1.0) > 1e-3 {
		t.Fatalf("expected straight mid radius ~1.0 for smooth=0, got %v", rZero)
	}
	if rPos <= rZero+0.1 {
		t.Fatalf("expected smooth>0 to curve outward: rPos=%v rZero=%v", rPos, rZero)
	}
	if rNeg >= rZero-0.1 {
		t.Fatalf("expected smooth<0 to pinch inward: rNeg=%v rZero=%v", rNeg, rZero)
	}
}

func TestMeshBridgeTwist(t *testing.T) {
	avgBridgeEdgeLen := func(twist int) float64 {
		bot := mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 12)
		top := mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 12)
		b := mbrgWrapMeshBuilt(mbrgMergeMeshes(bot, top))
		origTris := len(b.Drawables[0].Parts[0].Mesh.Indices) / 3

		opts := DefaultMeshBridgeOptions()
		opts.Segments = 1
		opts.Twist = twist
		if _, err := BridgeMeshBuilt(b, opts); err != nil {
			t.Fatalf("BridgeMeshBuilt(twist=%d): %v", twist, err)
		}
		m := &b.Drawables[0].Parts[0].Mesh
		total := 0.0
		cnt := 0
		for ti := origTris; ti < len(m.Indices)/3; ti++ {
			p0 := m.Positions[m.Indices[ti*3]]
			p1 := m.Positions[m.Indices[ti*3+1]]
			p2 := m.Positions[m.Indices[ti*3+2]]
			d01 := math.Sqrt(float64((p1.X-p0.X)*(p1.X-p0.X) + (p1.Y-p0.Y)*(p1.Y-p0.Y) + (p1.Z-p0.Z)*(p1.Z-p0.Z)))
			d12 := math.Sqrt(float64((p2.X-p1.X)*(p2.X-p1.X) + (p2.Y-p1.Y)*(p2.Y-p1.Y) + (p2.Z-p1.Z)*(p2.Z-p1.Z)))
			d20 := math.Sqrt(float64((p0.X-p2.X)*(p0.X-p2.X) + (p0.Y-p2.Y)*(p0.Y-p2.Y) + (p0.Z-p2.Z)*(p0.Z-p2.Z)))
			total += d01 + d12 + d20
			cnt += 3
		}
		return total / float64(cnt)
	}

	len0 := avgBridgeEdgeLen(0)
	len3 := avgBridgeEdgeLen(3)
	if len3 <= len0+0.05 {
		t.Fatalf("expected twist=3 to lengthen diagonal bridge edges: twist0=%v twist3=%v", len0, len3)
	}
}

func TestMeshBridgeAllPairs(t *testing.T) {
	makeFourLoops := func() *scenemodel.Built {
		p1Bot := mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 10)
		p1Top := mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 10)
		p2Bot := mbrgMakeHalfCylinder(10, 0, 1.0, -1.0, 0.0, 10)
		p2Top := mbrgMakeHalfCylinder(10, 0, 1.0, 3.0, 2.0, 10)
		return mbrgWrapMeshBuilt(mbrgMergeMeshes(p1Bot, p1Top, p2Bot, p2Top))
	}

	// AllPairs=false bridges only 1 pair.
	bSingle := makeFourLoops()
	repSingle, err := BridgeMeshBuilt(bSingle, DefaultMeshBridgeOptions())
	if err != nil {
		t.Fatalf("BridgeMeshBuilt(allPairs=false): %v", err)
	}
	if repSingle.DetectedLoops != 4 || repSingle.BridgedPairs != 1 || repSingle.AddedTriangles != 20 {
		t.Fatalf("unexpected single-pair report: %+v", repSingle)
	}

	// AllPairs=true bridges both pairs, leaving 0 open boundary edges.
	bAll := makeFourLoops()
	optsAll := DefaultMeshBridgeOptions()
	optsAll.AllPairs = true
	repAll, err := BridgeMeshBuilt(bAll, optsAll)
	if err != nil {
		t.Fatalf("BridgeMeshBuilt(allPairs=true): %v", err)
	}
	if repAll.DetectedLoops != 4 || repAll.BridgedPairs != 2 || repAll.AddedTriangles != 40 {
		t.Fatalf("unexpected all-pairs report: %+v", repAll)
	}
	if open := mbrgCountOpenBoundaryEdges(&bAll.Drawables[0].Parts[0].Mesh); open != 0 {
		t.Fatalf("expected 0 open boundary edges with allPairs=true, got %d", open)
	}
}

func TestMeshBridgeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	bot := mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 12)
	top := mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 12)
	built := mbrgWrapMeshBuilt(mbrgMergeMeshes(bot, top))
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshBridgeOptions()
	opts.Segments = 3
	opts.Smooth = 0.4
	opts.Twist = 1

	rep1, err := BridgeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("BridgeMeshGLB run 1: %v", err)
	}
	rep2, err := BridgeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("BridgeMeshGLB run 2: %v", err)
	}
	if rep1.AddedTriangles != 72 || rep2.AddedTriangles != 72 {
		t.Fatalf("unexpected added triangles: %+v / %+v", rep1, rep2)
	}

	data1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	data2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(data1, data2) {
		t.Fatalf("BridgeMeshGLB output is not deterministic")
	}
	if _, err := gltf.Load(data1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshBridgeErrors(t *testing.T) {
	// Nil scene.
	if _, err := BridgeMeshBuilt(nil, DefaultMeshBridgeOptions()); err == nil {
		t.Fatalf("expected error for nil scene")
	}

	// Fewer than 2 open loops (single open cup has 1 open loop).
	oneLoop := mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 12))
	if _, err := BridgeMeshBuilt(oneLoop, DefaultMeshBridgeOptions()); err == nil {
		t.Fatalf("expected error when fewer than 2 open loops exist")
	}

	// Invalid option ranges.
	twoLoops := mbrgWrapMeshBuilt(mbrgMergeMeshes(
		mbrgMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, 8),
		mbrgMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, 8),
	))
	badOpts := []MeshBridgeOptions{
		{Segments: 0, Smooth: 0},
		{Segments: 65, Smooth: 0},
		{Segments: 1, Smooth: 1.5},
		{Segments: 1, Smooth: -1.5},
		{Segments: 1, Smooth: math.NaN()},
		{Segments: 1, Smooth: math.Inf(1)},
	}
	for i, opts := range badOpts {
		if _, err := BridgeMeshBuilt(twoLoops, opts); err == nil {
			t.Fatalf("case %d: expected error for invalid opts %+v", i, opts)
		}
	}

	// Empty paths / missing file.
	if _, err := BridgeMeshGLB("", "/tmp/out.glb", DefaultMeshBridgeOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BridgeMeshGLB("/tmp/in.glb", "", DefaultMeshBridgeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := BridgeMeshGLB(filepath.Join(t.TempDir(), "missing.glb"), filepath.Join(t.TempDir(), "out.glb"), DefaultMeshBridgeOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
