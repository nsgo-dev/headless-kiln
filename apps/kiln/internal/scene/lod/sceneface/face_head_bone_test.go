package sceneface

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// figure is a small skinned character: a torso, two arms and two legs of ellipsoids and an egg of a head with a nose and a fold between the lips, standing 1.74 m tall facing +Z.
type figure struct {
	neck   bool   // part the head from the torso with a neck
	bun    bool   // stand a bun out of the back of the head, farther than the nose stands out of the front
	turn   int    // quarter turns about +Y of the whole character, skeleton and all
	head   string // the head bone's name, "head" when empty
	crown  bool   // weight only the crown's flat top to the head bone
	jaw    bool   // weight the head from its lips down to the body, as a rig whose neck blends high does
	noSkin bool
}

// build returns the figure and each vertex's weight on the head bone.
func (f figure) build(t *testing.T) (*scenemodel.Built, []float64) {
	t.Helper()
	turn := func(p [3]float64) math3d.Vec3 {
		for range f.turn {
			p[0], p[2] = p[2], -p[0]
		}
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	name := f.head
	if name == "" {
		name = "head"
	}
	root := scene3d.NewNode("figure")
	joints := []*scene3d.Node{}
	for _, j := range []struct {
		name string
		at   [3]float64
	}{{"pelvis", [3]float64{0, 0.92, 0}}, {"spine", [3]float64{0, 1.12, 0}}, {name, [3]float64{0, 1.46, 0}}, {"upperarm_l", [3]float64{0.2, 1.4, 0}}, {"upperarm_r", [3]float64{-0.2, 1.4, 0}}, {"thigh_l", [3]float64{0.1, 0.9, 0}}, {"thigh_r", [3]float64{-0.1, 0.9, 0}}} {
		n := scene3d.NewNode(j.name)
		n.SetPosition(turn(j.at))
		if err := root.AddChild(n); err != nil {
			t.Fatal(err)
		}
		joints = append(joints, n)
	}
	var m render3d.Mesh
	skin := &scenemodel.PartSkin{}
	var onHead []float64
	shell := func(c, r [3]float64, lat, lon int, joint uint16, bump func(d [3]float64) float64) {
		base := uint32(len(m.Positions))
		for i := 0; i <= lat; i++ {
			th := math.Pi * float64(i) / float64(lat)
			for j := range lon {
				ph := 2 * math.Pi * float64(j) / float64(lon)
				d := [3]float64{math.Sin(th) * math.Sin(ph), math.Cos(th), math.Sin(th) * math.Cos(ph)}
				b := bump(d)
				p := [3]float64{c[0] + d[0]*(r[0]+b), c[1] + d[1]*(r[1]+b), c[2] + d[2]*(r[2]+b)}
				m.Positions = append(m.Positions, turn(p))
				w := 0.0
				if joint == 2 {
					w = 1
					if f.crown && p[1] < c[1]+0.999*r[1] {
						w = 0
					}
					if f.jaw && p[1] < c[1]-0.42*r[1] {
						w = 0
					}
				}
				skin.Joints = append(skin.Joints, [4]uint16{joint, 1})
				if joint == 2 {
					skin.Weights = append(skin.Weights, math3d.Vec4{X: float32(w), Y: float32(1 - w)})
				} else {
					skin.Weights = append(skin.Weights, math3d.Vec4{X: 1})
				}
				onHead = append(onHead, w)
			}
		}
		for i := range lat {
			for j := range lon {
				a, b := base+uint32(i*lon+j), base+uint32(i*lon+(j+1)%lon)
				c, d := a+uint32(lon), b+uint32(lon)
				m.Indices = append(m.Indices, a, c, b, b, c, d)
			}
		}
	}
	smooth := func([3]float64) float64 { return 0 }
	// The shoulders are as wide as the head where it sinks into them, so its outline narrows into no neck.
	shell([3]float64{0, 1.2, 0}, [3]float64{0.17, 0.4, 0.13}, 24, 32, 1, smooth)
	for s, x := range []float64{0.1, -0.1} {
		shell([3]float64{2.3 * x, 1.2, 0}, [3]float64{0.05, 0.2, 0.05}, 12, 16, uint16(3+s), smooth)
		shell([3]float64{x, 0.48, 0.01}, [3]float64{0.08, 0.48, 0.08}, 24, 16, uint16(5+s), smooth)
	}
	at := 1.61
	if f.neck {
		at = 1.72
		shell([3]float64{0, 1.56, 0}, [3]float64{0.05, 0.12, 0.05}, 16, 24, 1, smooth)
	}
	nose, bun := scenesculpt.Unit3([3]float64{0, -0.2, 1}), scenesculpt.Unit3([3]float64{0, 0.1, -1})
	shell([3]float64{0, at, 0}, [3]float64{0.09, 0.13, 0.11}, 64, 64, 2, func(d [3]float64) float64 {
		b := 0.026 * math.Exp(-math.Pow(scenesculpt.Dist3(d, nose)/0.12, 2))
		if d[2] > 0 {
			// The lips part in a crease across the face, 0.48 of the head's half height below its middle.
			b -= 0.015 * math.Exp(-math.Pow((d[1]+0.48)/0.05, 2)-math.Pow(d[0]/0.35, 2))
		}
		if f.bun {
			b += 0.05 * math.Exp(-math.Pow(scenesculpt.Dist3(d, bun)/0.2, 2))
		}
		return b
	})
	m.Normals = VertexNormals(m.Positions, m.Indices)
	for i := range m.Normals {
		m.Normals[i] = m.Normals[i].Norm()
	}
	geo := scene3d.NewNode("body")
	if err := root.AddChild(geo); err != nil {
		t.Fatal(err)
	}
	d := &scenemodel.Drawable{Node: geo, Object: "figure", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1}}}
	if !f.noSkin {
		sk := &scenemodel.Skin{Name: "figure", Joints: joints}
		for _, j := range joints {
			inv, ok := j.WorldMatrix().Inverse()
			if !ok {
				t.Fatal("singular joint")
			}
			sk.InverseBind = append(sk.InverseBind, inv)
		}
		d.Skin, d.Parts[0].Skin = sk, skin
	}
	return &scenemodel.Built{Objects: map[string]*scene3d.Node{"figure": root}, Drawables: []*scenemodel.Drawable{d}, Meshes: 1, Materials: 1}, onHead
}

// checkOnHead holds every target of names on b to moving vertices the head bone carries and no other.
func checkOnHead(t *testing.T, b *scenemodel.Built, onHead []float64, names []string) {
	t.Helper()
	ts := b.Drawables[0].MorphTargets(0)
	if len(ts) != len(names) {
		t.Fatalf("%d targets, want %d", len(ts), len(names))
	}
	for _, tg := range ts {
		moved := 0
		for v, d := range tg.Positions {
			if d == (math3d.Vec3{}) {
				continue
			}
			if moved++; onHead[v] < headCarried {
				t.Errorf("%s moves %v, which the head bone does not carry", tg.Name, b.Drawables[0].Parts[0].Mesh.Positions[v])
				break
			}
		}
		if moved == 0 {
			t.Errorf("%s moves nothing", tg.Name)
		}
	}
}

// TestFaceOnHeadBoneWithoutNeck puts the ARKit set on characters whose head sits on the torso with no neck to part them, under the head bone names of several conventions and facing either way: the face is the head's, on the side the skeleton faces, and every shape moves only vertices the head bone carries, from AddFaceShapes, from AddRiggedFaceShapes and from MixFaceShapes alike.
func TestFaceOnHeadBoneWithoutNeck(t *testing.T) {
	for _, c := range []struct {
		name  string
		fig   figure
		front string
	}{
		{"head", figure{}, "+z"},
		{"facing -z", figure{turn: 2}, "-z"},
		{"3ds max biped", figure{head: "Bip01 Head"}, "+z"},
		{"mixamo", figure{head: "mixamorig:Head"}, "+z"},
		{"rigify", figure{head: "DEF-spine.006"}, "+z"},
		{"skull", figure{head: "Skull"}, "+z"},
	} {
		t.Run(c.name, func(t *testing.T) {
			check := func(lm *FaceLandmarks) {
				t.Helper()
				// The nose points 0.2 below level from the head's middle at 1.61 m and the lips part at about 1.547 m.
				if lm.Front != c.front || math.Abs(lm.Nose-1.58) > 0.02 || math.Abs(lm.Mouth-1.545) > 0.02 || lm.Eyes < 1.59 || lm.Eyes > 1.68 || math.Abs(lm.HalfWidth-0.09) > 0.02 {
					t.Errorf("face %+v, want the head's, facing %s", lm, c.front)
				}
				if !slices.Contains(lm.Measured, "nose") || !slices.Contains(lm.Measured, "mouth") || lm.HeadBone == "" || lm.Doubt != "" {
					t.Errorf("face %+v, want the nose and mouth measured on the head bone's vertices, with no doubt", lm)
				}
			}
			b, onHead := c.fig.build(t)
			_, lm, err := AddFaceShapes(b, []string{"arkit"})
			if err != nil {
				t.Fatal(err)
			}
			check(lm)
			checkOnHead(t, b, onHead, scenecore1.ARKitShapeNames)
			if rep, err := CheckShapeSet(b, "arkit"); err != nil || rep.OffHead != nil {
				t.Errorf("shape check: %v, %+v off the head", err, rep.OffHead)
			}

			b, onHead = c.fig.build(t)
			if _, lm, err = AddRiggedFaceShapes(b, []string{"arkit"}, SkeletonFront(b)); err != nil {
				t.Fatal(err)
			}
			check(lm)
			checkOnHead(t, b, onHead, scenecore1.ARKitShapeNames)

			b, onHead = c.fig.build(t)
			ds, lm, err := MixFaceShapes(b, []FaceShapeMix{{Name: "talk", Of: []FaceShapeWeight{{"jawOpen", 1}, {"mouthSmileLeft", 1}}}}, 1)
			if err != nil {
				t.Fatal(err)
			}
			check(lm)
			if _, err := AddShapeDeltas(b, ds, false); err != nil {
				t.Fatal(err)
			}
			checkOnHead(t, b, onHead, []string{"talk"})
		})
	}
}

// TestFaceWithNeckKeepsItsShapes puts the ARKit set on a character with a neck, whose face the whole surface shows: skinned, even with its lips weighted to the neck, it gets the very targets it gets without its skeleton.
func TestFaceWithNeckKeepsItsShapes(t *testing.T) {
	plain, _ := figure{neck: true, noSkin: true}.build(t)
	_, p, err := AddFaceShapes(plain, []string{"arkit", "visemes"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []figure{{neck: true}, {neck: true, jaw: true}} {
		skinned, onHead := f.build(t)
		_, a, err := AddFaceShapes(skinned, []string{"arkit", "visemes"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(a.Measured, "neck") || a.HeadBone != "" || !reflect.DeepEqual(a, p) {
			t.Errorf("%+v: face %+v skinned, %+v without the skeleton; want one face above a measured neck", f, a, p)
		}
		if !reflect.DeepEqual(skinned.Drawables[0].MorphTargets(0), plain.Drawables[0].MorphTargets(0)) {
			t.Errorf("%+v: the skinned character's targets differ", f)
		}
		low := math.Inf(1)
		for v, w := range onHead {
			if w >= headCarried {
				low = min(low, float64(skinned.Drawables[0].Parts[0].Mesh.Positions[v].Y))
			}
		}
		if (a.Mouth < low) != f.jaw {
			t.Errorf("%+v: the mouth at %.4f, the head bone's vertices from %.4f up", f, a.Mouth, low)
		}
	}
}

// TestFaceSideFromSkeleton finds the face of a character whose bun stands out farther than its nose on the side its skeleton faces, where the profile alone puts it on the bun.
func TestFaceSideFromSkeleton(t *testing.T) {
	for _, c := range []struct {
		fig   figure
		front string
	}{{figure{neck: true, bun: true}, "+z"}, {figure{neck: true, bun: true, turn: 2}, "-z"}, {figure{bun: true}, "+z"}} {
		b, _ := c.fig.build(t)
		_, lm, err := AddFaceShapes(b, []string{"arkit"})
		if err != nil {
			t.Fatal(err)
		}
		if lm.Front != c.front {
			t.Errorf("%+v: face on %s, want %s", c.fig, lm.Front, c.front)
		}
	}
}

// TestFaceDoubt says so when the face found is likely misplaced: off a head bone that carries no more than the crown, or on a character facing along X.
func TestFaceDoubt(t *testing.T) {
	for _, f := range []figure{{crown: true}, {neck: true, turn: 1}} {
		b, _ := f.build(t)
		_, lm, err := AddFaceShapes(b, []string{"arkit"})
		if err != nil {
			t.Fatal(err)
		}
		if lm.Doubt == "" {
			t.Errorf("%+v: face %+v raises no doubt", f, lm)
		}
	}
}

// TestCheckShapeSetOffHead names the shapes of a set that move the body rather than the head.
func TestCheckShapeSetOffHead(t *testing.T) {
	b, _ := figure{}.build(t)
	at := func(y float64) func([3]float64) [3]float64 {
		return RegionShapeDelta([]scenecore1.ShapeRegion{{Center: [3]float64{0, y, 0.1}, Radius: 0.1, Move: [3]float64{0, -0.02, 0}}})
	}
	if _, err := AddShapeDeltas(b, []ShapeDelta{{Name: "jawOpen", Delta: at(1.0)}, {Name: "mouthClose", Delta: at(1.62)}, {Name: "belly", Delta: at(1.0)}}, false); err != nil {
		t.Fatal(err)
	}
	rep, err := CheckShapeSet(b, "arkit")
	if err != nil {
		t.Fatal(err)
	}
	if want := (&ShapesOffHead{Bone: "head", Shapes: []string{"jawOpen"}}); !reflect.DeepEqual(rep.OffHead, want) {
		t.Errorf("off the head %+v, want %+v", rep.OffHead, want)
	}
}
