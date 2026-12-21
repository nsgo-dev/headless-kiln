package scenemultires

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// testCube is a cube of half-size h with its own vertices and a UV cell per face, laid out in three columns and two rows.
func testCube(h float32) render3d.Mesh {
	type face struct{ n, u, v math3d.Vec3 }
	faces := []face{
		{math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{X: -1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}},
		{math3d.Vec3{Y: -1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Z: -1}, math3d.Vec3{X: -1}, math3d.Vec3{Y: 1}},
	}
	const pad = 0.03
	var m render3d.Mesh
	for f, fc := range faces {
		col, row := float32(f%3), float32(f/3)
		base := uint32(len(m.Positions))
		for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := fc.n.Add(fc.u.Scale(c[0])).Add(fc.v.Scale(c[1])).Scale(h)
			m.Positions = append(m.Positions, p)
			cu, cv := (c[0]+1)/2, (c[1]+1)/2
			m.UVs = append(m.UVs, math3d.Vec2{X: (col + pad + cu*(1-2*pad)) / 3, Y: (row + pad + (1-cv)*(1-2*pad)) / 2})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// testBumpRadius is the bumpy sphere's radius in the direction (theta, phi).
func testBumpRadius(theta, phi float64) float64 {
	return 1 + 0.06*math.Sin(3*theta)*math.Cos(4*phi)
}

// testBumpySphere is a latitude-longitude sphere whose radius testBumpRadius modulates.
func testBumpySphere(rings, segs int) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= rings; i++ {
		theta := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(segs)
			r := testBumpRadius(theta, phi)
			m.Positions = append(m.Positions, math3d.Vec3{
				X: float32(r * math.Sin(theta) * math.Cos(phi)),
				Y: float32(r * math.Cos(theta)),
				Z: float32(-r * math.Sin(theta) * math.Sin(phi)),
			})
		}
	}
	row := uint32(segs + 1)
	for i := range uint32(rings) {
		for j := range uint32(segs) {
			a, b := i*row+j, i*row+j+1
			c, d := a+row, b+row
			if i > 0 {
				m.Indices = append(m.Indices, a, c, b)
			}
			if i < uint32(rings)-1 {
				m.Indices = append(m.Indices, b, c, d)
			}
		}
	}
	return m
}

func testBuilt(name string, m render3d.Mesh) *scenemodel.Built {
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: name, Node: scene3d.NewNode(name), Parts: []scenemodel.Part{{Mesh: m}}}}}
}

func testTarget() *scenemodel.Built { return testBuilt("high", testBumpySphere(96, 192)) }

func captureTest(t *testing.T, levels int) (*Layer, CaptureReport) {
	t.Helper()
	layer, rep, err := Capture(testBuilt("cage", testCube(0.8)), testTarget(), CaptureOptions{Levels: levels})
	if err != nil {
		t.Fatal(err)
	}
	return layer, rep
}

func reconstructTest(t *testing.T, cage render3d.Mesh, layer *Layer, level int) render3d.Mesh {
	t.Helper()
	b := testBuilt("cage", cage)
	if _, err := Reconstruct(b, layer, level); err != nil {
		t.Fatal(err)
	}
	return b.Drawables[0].Parts[0].Mesh
}

// surfaceDistances is the largest distance from pts to the surface of m.
func surfaceDistance(t *testing.T, m render3d.Mesh, pts [][3]float64) float64 {
	t.Helper()
	bvh, err := sceneassembly.NewHighPolyBVH(testBuilt("m", m))
	if err != nil {
		t.Fatal(err)
	}
	far := 0.0
	for _, d := range closestDistances(bvh, pts) {
		far = max(far, d)
	}
	return far
}

func positions(m render3d.Mesh) [][3]float64 {
	out := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		out[i] = scenecore3.V64(p)
	}
	return out
}

func TestCaptureReconstructMatchesTarget(t *testing.T) {
	const levels = 4
	layer, rep := captureTest(t, levels)
	if len(rep.Levels) != levels || rep.CageTriangles != 12 {
		t.Fatalf("report %+v", rep)
	}
	for i, lr := range rep.Levels {
		if lr.Triangles != 12<<(2*(i+1)) {
			t.Errorf("level %d has %d triangles, want %d", lr.Level, lr.Triangles, 12<<(2*(i+1)))
		}
		// A ray through the target's pole vertex can slip between its triangles and take the closest point instead.
		if lr.Misses > lr.Vertices/20 {
			t.Errorf("level %d: %d of %d cage rays missed the target", lr.Level, lr.Misses, lr.Vertices)
		}
		if i > 0 && !(lr.MaxDisplacement < rep.Levels[i-1].MaxDisplacement) {
			t.Errorf("level %d displaces up to %g, level %d up to %g; a finer level should hold only finer detail", lr.Level, lr.MaxDisplacement, i, rep.Levels[i-1].MaxDisplacement)
		}
		if lr.MaxError > 1e-5 {
			t.Errorf("level %d vertices lie up to %g from the target", lr.Level, lr.MaxError)
		}
	}
	first, last := rep.Levels[0], rep.Levels[levels-1]
	if !(last.MaxTargetError < first.MaxTargetError/4) || last.MaxTargetError > 0.03 || last.MeanTargetError > 0.005 {
		t.Errorf("target error went from %g (mean %g) at level 1 to %g (mean %g) at level %d, want a largest under 0.03 and a quarter of level 1's and a mean under 0.005", first.MaxTargetError, first.MeanTargetError, last.MaxTargetError, last.MeanTargetError, levels)
	}

	// The layer survives its file, and the cage and layer alone rebuild the level on the target.
	var buf bytes.Buffer
	if err := Encode(&buf, layer); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := reconstructTest(t, testCube(0.8), decoded, levels)
	want := reconstructTest(t, testCube(0.8), layer, levels)
	if len(got.Positions) != len(want.Positions) {
		t.Fatalf("decoded layer rebuilt %d vertices, want %d", len(got.Positions), len(want.Positions))
	}
	for i := range got.Positions {
		if got.Positions[i] != want.Positions[i] {
			t.Fatalf("vertex %d rebuilt from the file at %v, from the layer at %v", i, got.Positions[i], want.Positions[i])
		}
	}
	target, err := sceneassembly.NewHighPolyBVH(testTarget())
	if err != nil {
		t.Fatal(err)
	}
	onTarget := 0.0
	for _, d := range closestDistances(target, positions(got)) {
		onTarget = max(onTarget, d)
	}
	if onTarget > 1e-5 {
		t.Errorf("rebuilt level %d vertices lie up to %g from the target", levels, onTarget)
	}
	if d := surfaceDistance(t, got, targetSamples(target)); d > last.MaxTargetError+1e-6 {
		t.Errorf("target lies up to %g from the rebuilt level %d", d, levels)
	}
	if got.Indices == nil || len(got.Normals) != len(got.Positions) || len(got.UVs) != len(got.Positions) {
		t.Errorf("rebuilt level lost its indices, normals or UVs")
	}

	// Level 0 is the cage.
	cage := reconstructTest(t, testCube(0.8), layer, 0)
	for i, p := range testCube(0.8).Positions {
		if cage.Positions[i] != p {
			t.Fatalf("level 0 moved vertex %d", i)
		}
	}
}

func TestReconstructFollowsPosedCage(t *testing.T) {
	layer, _ := captureTest(t, 2)
	rest := reconstructTest(t, testCube(0.8), layer, 2)
	rot := math3d.RotateY(float32(math.Pi / 3))
	move := math3d.Translate(math3d.Vec3{X: 0.5, Y: -1, Z: 2})
	pose := move.Mul(rot)
	posed := testCube(0.8)
	for i, p := range posed.Positions {
		posed.Positions[i] = pose.TransformPoint(p)
	}
	got := reconstructTest(t, posed, layer, 2)
	for i, p := range rest.Positions {
		want := pose.TransformPoint(p)
		if d := want.Sub(got.Positions[i]).Len(); d > 1e-5 {
			t.Fatalf("vertex %d of the posed cage's level 2 is %g from the posed rest level", i, d)
		}
	}
}

// Two instances of one mesh under different transforms capture different detail, so each rebuilt level needs a MeshID of its own or the glTF export writes the second with the first one's geometry.
func TestReconstructSeparatesSharedMeshes(t *testing.T) {
	cage := func() *scenemodel.Built {
		b := testBuilt("a", testCube(0.8))
		turned := scene3d.NewNode("b")
		turned.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(math.Pi/2)))
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: "b", Node: turned, Parts: []scenemodel.Part{{Mesh: testCube(0.8)}}})
		b.Meshes = 1
		return b
	}
	layer, _, err := Capture(cage(), testTarget(), CaptureOptions{Levels: 2})
	if err != nil {
		t.Fatal(err)
	}
	b := cage()
	if _, err := Reconstruct(b, layer, 2); err != nil {
		t.Fatal(err)
	}
	a, c := b.Drawables[0].Parts[0], b.Drawables[1].Parts[0]
	if a.MeshID == c.MeshID {
		t.Fatalf("both rebuilt instances keep MeshID %d", a.MeshID)
	}
	if b.Meshes <= int(max(a.MeshID, c.MeshID)) {
		t.Errorf("Meshes is %d, below MeshIDs %d and %d", b.Meshes, a.MeshID, c.MeshID)
	}
	same := true
	for i := range a.Mesh.Positions {
		if a.Mesh.Positions[i] != c.Mesh.Positions[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("the turned instance rebuilt the same level as the other; the test cannot tell the meshes apart")
	}
	_, rep, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Meshes != 2 {
		t.Errorf("the glTF export wrote %d meshes for two different rebuilt levels, want 2", rep.Meshes)
	}
}

func TestCaptureDeterministic(t *testing.T) {
	encode := func() []byte {
		layer, _ := captureTest(t, 3)
		var buf bytes.Buffer
		if err := Encode(&buf, layer); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	a, b := encode(), encode()
	if !bytes.Equal(a, b) {
		t.Fatal("two captures of the same cage and target wrote different layer files")
	}
	if !bytes.Contains(a, []byte(`"format": "kiln-multires"`)) {
		t.Fatalf("layer file does not name its format:\n%.200s", a)
	}
}

func TestReconstructRefusesOtherCage(t *testing.T) {
	layer, _ := captureTest(t, 1)
	other := testCube(0.8)
	other.Indices[1], other.Indices[2] = other.Indices[2], other.Indices[1]
	if _, err := Reconstruct(testBuilt("cage", other), layer, 1); err == nil || !strings.Contains(err.Error(), "topology") {
		t.Fatalf("Reconstruct over another topology: %v", err)
	}
	if _, err := Reconstruct(testBuilt("cage", testCube(0.8)), layer, 2); err == nil {
		t.Fatal("Reconstruct accepted a level the layer does not hold")
	}
}

func TestDecodeRefusesBadFiles(t *testing.T) {
	layer, _ := captureTest(t, 1)
	var buf bytes.Buffer
	if err := Encode(&buf, layer); err != nil {
		t.Fatal(err)
	}
	good := buf.String()
	for name, bad := range map[string]string{
		"version": strings.Replace(good, `"version": 1`, `"version": 2`, 1),
		"format":  strings.Replace(good, `"format": "kiln-multires"`, `"format": "other"`, 1),
		"unknown": strings.Replace(good, `"levels": 1,`, `"levels": 1, "extra": true,`, 1),
		"count":   strings.Replace(good, `"vertices": 26`, `"vertices": 25`, 1),
		// 12 times this count wraps to 8 bytes, which once slipped past the length check and panicked in make.
		"overflow": `{"format": "kiln-multires", "version": 1, "frame": "edge-tangent", "levels": 1, "parts": [{"object": "cage", "part": 0, "vertices": 8, "triangles": 12, "topology": "x", "levels": [{"vertices": 1537228672809129302, "displacement": "AAAAAAAAAAA="}]}]}`,
	} {
		if bad == good {
			t.Fatalf("%s: the replacement did not apply", name)
		}
		if _, err := Decode(strings.NewReader(bad)); err == nil {
			t.Errorf("%s: Decode accepted a bad layer file", name)
		}
	}
}

func TestCaptureRefusesSkinnedCage(t *testing.T) {
	b := testBuilt("cage", testCube(0.8))
	b.Drawables[0].Parts[0].Skin = &scenemodel.PartSkin{}
	if _, _, err := Capture(b, testTarget(), CaptureOptions{Levels: 1}); err == nil || !strings.Contains(err.Error(), "skinned") {
		t.Fatalf("Capture over a skinned cage: %v", err)
	}
}

func TestCaptureRefusesLevelThatWouldWeld(t *testing.T) {
	// A small triangle far from the cage: every ray misses it, so the closest-point fallback snaps many vertices onto its corners.
	far := render3d.Mesh{Positions: []math3d.Vec3{{X: 5, Y: -0.01}, {X: 5, Y: 0.01}, {X: 5, Z: 0.01}}, Indices: []uint32{0, 1, 2}}
	opts := CaptureOptions{Levels: 2, CageOffset: 0.01, MaxRayDist: 0.01}
	if _, _, err := Capture(testBuilt("cage", testCube(0.8)), testBuilt("high", far), opts); err == nil || !strings.Contains(err.Error(), "weld") {
		t.Fatalf("Capture of a level whose vertices collapse: %v", err)
	}
	// The finest level is never subdivided, so it may collapse.
	opts.Levels = 1
	if _, _, err := Capture(testBuilt("cage", testCube(0.8)), testBuilt("high", far), opts); err != nil {
		t.Fatalf("Capture of one level: %v", err)
	}
}
