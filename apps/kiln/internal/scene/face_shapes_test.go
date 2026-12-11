package scene

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	headLat = 64
	headLon = 64
)

// headMesh is an egg of a head 1.6 m up with a nose on its front, +Z, or on -Z when back is set, mirror-symmetric in X: longitude j and headLon-j are mirror images.
func headMesh(back bool) render3d.Mesh {
	var m render3d.Mesh
	nose := [3]float64{0, -0.2, 1}
	nose = unit3(nose)
	for i := 0; i <= headLat; i++ {
		th := math.Pi * float64(i) / headLat
		for j := range headLon {
			ph := 2 * math.Pi * float64(j) / headLon
			dir := [3]float64{math.Sin(th) * math.Sin(ph), math.Cos(th), math.Sin(th) * math.Cos(ph)}
			// A nose bump and a notch for the lips below it.
			bump := 0.022*math.Exp(-math.Pow(dist3(dir, nose)/0.12, 2)) - 0.004*math.Exp(-math.Pow(dist3(dir, unit3([3]float64{0, -0.55, 1}))/0.06, 2))
			p := [3]float64{dir[0] * (0.075 + bump), 1.6 + dir[1]*(0.11+bump), dir[2] * (0.095 + bump)}
			if back {
				p[0], p[2] = -p[0], -p[2]
			}
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
	}
	for i := range headLat {
		for j := range headLon {
			a, b := uint32(i*headLon+j), uint32(i*headLon+(j+1)%headLon)
			c, d := a+headLon, b+headLon
			m.Indices = append(m.Indices, a, c, b, b, c, d)
		}
	}
	m.Normals = vertexNormals(m.Positions, m.Indices)
	for i := range m.Normals {
		m.Normals[i] = m.Normals[i].Norm()
	}
	return m
}

func mirrorVertex(v int) int {
	i, j := v/headLon, v%headLon
	return i*headLon + (headLon-j)%headLon
}

func faceTargets(t *testing.T, back bool) (*scenemodel.Drawable, *FaceLandmarks, []AddedShape) {
	t.Helper()
	b := colorBuilt(headMesh(back), nil)
	reps, lm, err := AddFaceShapes(b, []string{"arkit", "visemes"})
	if err != nil {
		t.Fatal(err)
	}
	return b.Drawables[0], lm, reps
}

func TestAddFaceShapesNamesAndLandmarks(t *testing.T) {
	d, lm, reps := faceTargets(t, false)
	want := append(slices.Clone(ARKitShapeNames), VisemeShapeNames...)
	if len(ARKitShapeNames) != 52 || len(VisemeShapeNames) != 15 {
		t.Fatalf("%d ARKit and %d viseme names, want 52 and 15", len(ARKitShapeNames), len(VisemeShapeNames))
	}
	if got := d.MorphTargetNames(); !slices.Equal(got, want) {
		t.Fatalf("targets %v, want %v", got, want)
	}
	if lm.Front != "+z" || !slices.Contains(lm.Measured, "nose") {
		t.Fatalf("landmarks %+v: want the +z front and a measured nose", lm)
	}
	if !(lm.Chin < lm.Mouth && lm.Mouth < lm.Nose && lm.Nose < lm.Eyes && lm.Eyes < lm.Brows && lm.Brows < lm.Top) {
		t.Fatalf("landmarks out of order: %+v", lm)
	}
	// The egg's nose points 0.2 below level from 1.6 m.
	if math.Abs(lm.Nose-1.578) > 0.012 {
		t.Errorf("nose at %.4f, want about 1.578", lm.Nose)
	}
	for _, r := range reps {
		if r.Name == "viseme_sil" {
			if r.Vertices != 0 {
				t.Errorf("viseme_sil moves %d vertices", r.Vertices)
			}
			continue
		}
		if r.Vertices == 0 || r.MaxMove <= 0 {
			t.Errorf("%s moves nothing", r.Name)
		}
		if r.MaxMove > 0.06 {
			t.Errorf("%s moves a vertex %.3f m", r.Name, r.MaxMove)
		}
	}
}

// targetDeltas returns the position offsets of target name on the head.
func targetDeltas(t *testing.T, d *scenemodel.Drawable, name string) []math3d.Vec3 {
	t.Helper()
	c := captureMorphs(d)
	if c == nil {
		t.Fatal("cannot read the targets back")
	}
	for _, tg := range c.parts[0].targets {
		if tg.Name == name {
			return tg.Positions
		}
	}
	t.Fatalf("no target %s", name)
	return nil
}

func TestAddFaceShapesLocalized(t *testing.T) {
	d, lm, _ := faceTargets(t, false)
	pos := d.Parts[0].Mesh.Positions
	type region struct {
		name                 string
		side                 float64 // +1 only x > 0, -1 only x < 0, 0 either
		yLo, yHi             float64
		front                bool
		wantDown, wantUp, ok bool
	}
	for _, r := range []region{
		{name: "eyeBlinkLeft", side: 1, yLo: lm.Nose, yHi: lm.Brows + 0.03, front: true},
		{name: "eyeBlinkRight", side: -1, yLo: lm.Nose, yHi: lm.Brows + 0.03, front: true},
		{name: "browInnerUp", yLo: lm.Eyes, yHi: lm.Top, front: true},
		{name: "mouthSmileLeft", side: 1, yLo: lm.Chin, yHi: lm.Eyes, front: true},
		{name: "jawOpen", yLo: -math.MaxFloat64, yHi: lm.Mouth + 0.01},
		{name: "noseSneerRight", side: -1, yLo: lm.Mouth, yHi: lm.Eyes, front: true},
	} {
		dl := targetDeltas(t, d, r.name)
		moved := 0
		for v, dp := range dl {
			if dp.Len() < 1e-7 {
				continue
			}
			moved++
			p := pos[v]
			y := float64(p.Y)
			if (r.side > 0 && p.X < -1e-4) || (r.side < 0 && p.X > 1e-4) || y < r.yLo || y > r.yHi || (r.front && p.Z <= 0) {
				t.Fatalf("%s moves vertex %d at %v, outside its region", r.name, v, p)
			}
		}
		if moved == 0 {
			t.Errorf("%s moves no vertex", r.name)
		}
	}
	// jawOpen drops the chin.
	var chinDrop float32
	for v, dp := range targetDeltas(t, d, "jawOpen") {
		if math.Abs(float64(pos[v].Y)-lm.Chin) < 0.01 && pos[v].Z > 0.05 {
			chinDrop = min(chinDrop, dp.Y)
		}
	}
	if chinDrop > -0.005 {
		t.Errorf("jawOpen lowers the chin by %.4f m, want at least 5 mm", -chinDrop)
	}
}

func TestAddFaceShapesMirror(t *testing.T) {
	d, _, _ := faceTargets(t, false)
	for _, left := range ARKitShapeNames {
		if !strings.HasSuffix(left, "Left") {
			continue
		}
		right := strings.TrimSuffix(left, "Left") + "Right"
		dl, dr := targetDeltas(t, d, left), targetDeltas(t, d, right)
		for v := range dl {
			m := dr[mirrorVertex(v)]
			want := math3d.Vec3{X: -m.X, Y: m.Y, Z: m.Z}
			if e := dl[v].Sub(want).Len(); e > 1e-5 {
				t.Fatalf("%s vertex %d moves %v, but %s moves its mirror image %v", left, v, dl[v], right, m)
			}
		}
	}
}

// TestAddFaceShapesBackFacing checks that a head facing -Z is found facing -Z, with its left at -X.
func TestAddFaceShapesBackFacing(t *testing.T) {
	d, lm, _ := faceTargets(t, true)
	if lm.Front != "-z" {
		t.Fatalf("front %s, want -z", lm.Front)
	}
	pos := d.Parts[0].Mesh.Positions
	for v, dp := range targetDeltas(t, d, "eyeBlinkLeft") {
		if dp.Len() > 1e-7 && (pos[v].X > 1e-4 || pos[v].Z >= 0) {
			t.Fatalf("eyeBlinkLeft moves vertex %d at %v on a -Z face", v, pos[v])
		}
	}
}

func TestRegionShapeDelta(t *testing.T) {
	b := colorBuilt(headMesh(false), nil)
	reps, err := AddShapeDeltas(b, []ShapeDelta{{Name: "bulge", Delta: RegionShapeDelta([]ShapeRegion{{Center: [3]float64{0.075, 1.6, 0}, Radius: 0.03, Move: [3]float64{0.01, 0, 0}}})}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if reps[0].Vertices == 0 || math.Abs(reps[0].MaxMove-0.01) > 0.002 {
		t.Fatalf("bulge %+v, want vertices moved by up to 1 cm", reps[0])
	}
	if _, err := AddShapeDeltas(b, []ShapeDelta{{Name: "none", Delta: RegionShapeDelta([]ShapeRegion{{Center: [3]float64{5, 5, 5}, Radius: 0.1, Move: [3]float64{1, 0, 0}}})}}, false); err == nil {
		t.Fatal("a region off the model was accepted")
	}
	if _, err := AddShapeDeltas(b, []ShapeDelta{{Name: "bulge", Delta: RegionShapeDelta([]ShapeRegion{{Center: [3]float64{0.075, 1.6, 0}, Radius: 0.03, Move: [3]float64{0.01, 0, 0}}})}}, false); err == nil {
		t.Fatal("a second target named bulge was accepted")
	}
}

func TestParseAssemblyShapes(t *testing.T) {
	src := `version: 1
parts:
  - id: head
    model: head.glb
    shapes:
      - preset: arkit
      - preset: arkit
      - name: jawOpen
        regions: [{center: [0, 0, 0], radius: 0.1, move: [0, 1, 0]}]
      - name: dent
        regions: [{center: [0, 0, 0], radius: 0, move: [0, 1, 0]}]
      - name: empty
      - preset: blink
        name: x
`
	_, ds := ParseAssembly("a.assembly.yaml", []byte(src))
	var msgs []string
	for _, d := range ds {
		msgs = append(msgs, d.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{`preset "arkit" is given twice`, `"jawOpen" is also a name the arkit preset adds`, "regions[0].radius must be positive", "shapes[4].regions must list at least one region", "set preset, or name and regions, not both"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
}
