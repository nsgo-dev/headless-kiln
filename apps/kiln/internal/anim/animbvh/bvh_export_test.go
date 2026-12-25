package animbvh

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func bvhTestNode(name string, pos math3d.Vec3, rot math3d.Quat, children ...int) gltf.Node {
	return gltf.Node{Name: name, Parent: -1, Children: children, Translation: pos, Rotation: rot, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Mesh: -1, Skin: -1, Camera: -1, Light: -1}
}

func quatKeys(qs ...math3d.Quat) []float32 {
	var out []float32
	for _, q := range qs {
		out = append(out, q.X, q.Y, q.Z, q.W)
	}
	return out
}

// bvhTestDoc is a rotated, half-scale Armature node holding a branching skin (Hips > Spine > Head, Hips > Leg > Foot, Spine > Arm) whose joints rest turned, and a two-second clip that moves the hips, bends the spine, swings the leg, spins the arm 720 degrees about its bone and, with stretch, slides the head along its bone.
func bvhTestDoc(stretch bool) *gltf.Document {
	id := math3d.QuatIdentity()
	nodes := []gltf.Node{
		bvhTestNode("Armature", math3d.Vec3{X: 0.5, Z: -0.25}, math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 0.6), 1),
		bvhTestNode("Hips", math3d.Vec3{Y: 1.8}, math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 0.2), 2, 4),
		bvhTestNode("Spine", math3d.Vec3{Y: 0.5}, math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, -0.3), 3, 6),
		bvhTestNode("Head", math3d.Vec3{Y: 0.6}, id),
		bvhTestNode("Leg", math3d.Vec3{X: 0.2, Y: -0.1}, math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi), 5),
		bvhTestNode("Foot", math3d.Vec3{Y: 0.9}, math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 0.4)),
		bvhTestNode("Arm", math3d.Vec3{X: 0.3, Y: 0.4}, math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, -math.Pi/2)),
	}
	nodes[0].Scale = math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
	times := []float32{0, 0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2}
	var hips, spine, leg, arm, head []float32
	for i, ts := range times {
		u := float64(ts)
		hips = append(hips, float32(0.1*u), float32(1.8+0.05*math.Sin(3*u)), float32(0.4*u))
		spine = append(spine, quatKeys(nodes[2].Rotation.Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(0.5*math.Sin(2*u)))))...)
		leg = append(leg, quatKeys(nodes[4].Rotation.Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 0.6, Z: 0.8}, float32(1.1*math.Sin(1.7*u)))))...)
		// 720 degrees in eight 90-degree steps, about the arm's own +Y.
		arm = append(arm, quatKeys(nodes[6].Rotation.Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(i)*math.Pi/2)))...)
		head = append(head, 0, float32(0.6+0.1*u), float32(0.05*u))
	}
	ch := func(node int, path gltf.TargetPath, vals []float32, stride int) gltf.AnimationChannel {
		return gltf.AnimationChannel{TargetNode: node, Path: path, Interpolation: gltf.InterpolationLinear, Times: times, Values: vals, Stride: stride}
	}
	chans := []gltf.AnimationChannel{
		ch(1, gltf.PathTranslation, hips, 3),
		ch(2, gltf.PathRotation, spine, 4),
		ch(4, gltf.PathRotation, leg, 4),
		ch(6, gltf.PathRotation, arm, 4),
	}
	if stretch {
		chans = append(chans, ch(3, gltf.PathTranslation, head, 3))
	}
	return &gltf.Document{
		Nodes:      nodes,
		Skins:      []gltf.Skin{{Joints: []int{1, 2, 3, 4, 5, 6}, Skeleton: -1}},
		Animations: []gltf.Animation{{Name: "move", Duration: 2, Channels: chans}, {Name: "other", Duration: 1, Channels: chans[:1]}},
	}
}

// glbWorld returns the clip's world joint positions by node name at time t, from NSGo Game's player.
func glbWorld(t *testing.T, doc *gltf.Document, clip int, at float64) map[string]math3d.Vec3 {
	t.Helper()
	p, err := anim3d.NewPlayer(doc)
	if err != nil {
		t.Fatal(err)
	}
	p.SetLoop(false)
	if err := p.Play(clip); err != nil {
		t.Fatal(err)
	}
	p.Seek(time.Duration(math.Round(at * float64(time.Second))))
	out := map[string]math3d.Vec3{}
	for i, n := range doc.Nodes {
		out[n.Name] = p.WorldTransform(i).TransformPoint(math3d.Vec3{})
	}
	return out
}

// bvhWorld poses a parsed BVH at frame f and returns its joints' positions by name.
func bvhWorld(b *BVH, f int) map[string]math3d.Vec3 {
	g := make([]math3d.Transform, len(b.Joints))
	out := map[string]math3d.Vec3{}
	for j, jt := range b.Joints {
		l := b.Local(j, f)
		if jt.Parent >= 0 {
			g[j] = g[jt.Parent].Mul(l)
		} else {
			g[j] = l
		}
		out[jt.Name] = g[j].Pos
	}
	return out
}

func exportParse(t *testing.T, doc *gltf.Document, o BVHExportOptions) ([]byte, *BVH, BVHExportReport) {
	t.Helper()
	data, rep, err := ExportBVH(doc, o)
	if err != nil {
		t.Fatalf("ExportBVH(%+v): %v", o, err)
	}
	b, err := ParseBVH(data)
	if err != nil {
		t.Fatalf("ParseBVH: %v\n%s", err, data)
	}
	return data, b, rep
}

// TestExportBVHRoundTrip exports the clip in every rotate mode, with and without root-transform-only, reads it back with ParseBVH and finds every joint where the glTF player puts it at every frame, within 1e-4 m.
func TestExportBVHRoundTrip(t *testing.T) {
	for _, stretch := range []bool{true, false} {
		doc := bvhTestDoc(stretch)
		for _, mode := range BVHRotateModes {
			o := BVHExportOptions{Clip: "move", RotateMode: mode, FPS: 12, RootTransformOnly: !stretch}
			_, b, rep := exportParse(t, doc, o)
			if rep.Frames != 25 || len(b.Motion) != 25 || rep.Root != "Hips" || len(rep.Joints) != 6 || rep.EndSites != 3 {
				t.Fatalf("%s: report %+v, %d frames parsed", mode, rep, len(b.Motion))
			}
			worst := 0.0
			for f := range b.Motion {
				want := glbWorld(t, doc, 0, float64(f)/12)
				got := bvhWorld(b, f)
				for _, name := range rep.Joints {
					if d := float64(got[name].Sub(want[name]).Len()); d > worst {
						worst = d
					}
				}
			}
			if worst > 1e-4 {
				t.Errorf("stretch %v, mode %s: joints up to %.3g m from the clip's, want within 1e-4", stretch, mode, worst)
			}
		}
	}
}

// TestExportBVHChannels writes position channels on every joint by default and on the root alone with RootTransformOnly, rotation channels in the chosen order, native being Blender's ZYX for quaternion bones.
func TestExportBVHChannels(t *testing.T) {
	doc := bvhTestDoc(false)
	count := func(data []byte, s string) int { return strings.Count(string(data), s) }
	data, _, rep := exportParse(t, doc, BVHExportOptions{Clip: "move"})
	if n := count(data, "CHANNELS 6 Xposition Yposition Zposition Zrotation Xrotation Yrotation\n"); n != 6 || rep.Channels != 36 || rep.RotateMode != "ZXY" {
		t.Errorf("default: %d six-channel ZXY joints, %d channels, mode %s; want 6, 36, ZXY", n, rep.Channels, rep.RotateMode)
	}
	data, b, rep := exportParse(t, doc, BVHExportOptions{Clip: "move", RootTransformOnly: true, RotateMode: "native"})
	if count(data, "CHANNELS 6") != 1 || count(data, "CHANNELS 3 Zrotation Yrotation Xrotation\n") != 5 || rep.Channels != 21 {
		t.Errorf("root-transform-only native:\n%s", data[:bytes.Index(data, []byte("MOTION"))])
	}
	if b.Joints[0].Channels[0] != "Xposition" || len(b.Joints[0].Channels) != 6 {
		t.Errorf("root channels %v", b.Joints[0].Channels)
	}
	for _, j := range b.Joints[1:] {
		if len(j.Channels) != 3 || strings.HasSuffix(j.Channels[0], "position") {
			t.Errorf("%s channels %v, want three rotations", j.Name, j.Channels)
		}
	}
}

// TestExportBVHContinuity spins the arm 720 degrees about its bone: its Euler angles never jump between frames, and the spin accumulates to two whole turns rather than wrapping.
func TestExportBVHContinuity(t *testing.T) {
	doc := bvhTestDoc(false)
	for _, mode := range BVHRotateModes {
		_, b, _ := exportParse(t, doc, BVHExportOptions{Clip: "move", RotateMode: mode, FPS: 24})
		arm := -1
		for j, jt := range b.Joints {
			if jt.Name == "Arm" {
				arm = j
			}
		}
		first := b.Joints[arm].first
		var total float64
		for f := 1; f < len(b.Motion); f++ {
			for c := 3; c < 6; c++ {
				d := b.Motion[f][first+c] - b.Motion[f-1][first+c]
				if math.Abs(d) > 180 {
					t.Fatalf("%s: frame %d channel %s jumps %.2f degrees", mode, f, b.Joints[arm].Channels[c], d)
				}
			}
		}
		for c := 3; c < 6; c++ {
			total = math.Max(total, math.Abs(b.Motion[len(b.Motion)-1][first+c]-b.Motion[0][first+c]))
		}
		if total < 700 {
			t.Errorf("%s: the arm's angles change by at most %.1f degrees over a 720-degree spin", mode, total)
		}
	}
}

// TestExportBVHEndSite puts a leaf's End Site along its own +Y at its distance from its parent, in model axes, and OFFSETs at the rest heads relative to their parents.
func TestExportBVHEndSite(t *testing.T) {
	id := math3d.QuatIdentity()
	nodes := []gltf.Node{
		bvhTestNode("Root", math3d.Vec3{Y: 1}, id, 1),
		// Turned -90 degrees about Z, so its +Y points along model +X.
		bvhTestNode("Arm", math3d.Vec3{Y: 2}, math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, -math.Pi/2)),
	}
	doc := &gltf.Document{
		Nodes: nodes,
		Skins: []gltf.Skin{{Joints: []int{0, 1}, Skeleton: 0}},
		Animations: []gltf.Animation{{Name: "still", Duration: 1, Channels: []gltf.AnimationChannel{
			{TargetNode: 0, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: []float32{0, 1}, Values: quatKeys(id, id), Stride: 4},
		}}},
	}
	data, rep, err := ExportBVH(doc, BVHExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := "HIERARCHY\nROOT Root\n{\n\tOFFSET 0.000000 1.000000 0.000000\n\tCHANNELS 6 Xposition Yposition Zposition Zrotation Xrotation Yrotation\n\tJOINT Arm\n\t{\n\t\tOFFSET 0.000000 2.000000 0.000000\n\t\tCHANNELS 6 Xposition Yposition Zposition Zrotation Xrotation Yrotation\n\t\tEnd Site\n\t\t{\n\t\t\tOFFSET 2.000000 0.000000 0.000000\n\t\t}\n\t}\n}\nMOTION\nFrames: 31\nFrame Time: 0.033333\n0.000000 1.000000 0.000000 0.000000 0.000000 0.000000 0.000000 2.000000 0.000000 0.000000 0.000000 0.000000\n"
	if !strings.HasPrefix(string(data), want) || rep.Clip != "still" || rep.EndSites != 1 {
		t.Errorf("got\n%s\nwant prefix\n%s", data[:min(len(data), len(want)+40)], want)
	}
}

// TestExportBVHScale writes lengths in the chosen unit times -scale, leaving angles alone, and the same options give the same bytes.
func TestExportBVHScale(t *testing.T) {
	doc := bvhTestDoc(true)
	m, bm, _ := exportParse(t, doc, BVHExportOptions{Clip: "move", FPS: 8})
	cm, bcm, rep := exportParse(t, doc, BVHExportOptions{Clip: "move", FPS: 8, Unit: "cm", Scale: 2})
	if rep.Unit != "cm" || rep.Scale != 2 {
		t.Errorf("report %+v", rep)
	}
	for j := range bm.Joints {
		for k := range 3 {
			if d := bcm.Joints[j].Offset[k] - 200*bm.Joints[j].Offset[k]; math.Abs(d) > 1e-3 {
				t.Errorf("%s offset %v, want 200x %v", bm.Joints[j].Name, bcm.Joints[j].Offset, bm.Joints[j].Offset)
			}
		}
	}
	for f := range bm.Motion {
		for c, v := range bm.Motion[f] {
			want := v
			if c%6 < 3 {
				want = 200 * v
			}
			if math.Abs(bcm.Motion[f][c]-want) > 2e-4 {
				t.Fatalf("frame %d channel %d: %v, want %v", f, c, bcm.Motion[f][c], want)
			}
		}
	}
	again, _, _ := exportParse(t, doc, BVHExportOptions{Clip: "move", FPS: 8})
	if !bytes.Equal(m, again) || bytes.Equal(m, cm) {
		t.Error("the same options wrote different bytes")
	}
}

// TestExportBVHRange samples from Start to End at FPS, and refuses ranges outside the clip.
func TestExportBVHRange(t *testing.T) {
	doc := bvhTestDoc(false)
	_, b, rep := exportParse(t, doc, BVHExportOptions{Clip: "move", FPS: 10, Start: 0.5, End: 1.5})
	if rep.Frames != 11 || rep.Start != 0.5 || math.Abs(rep.End-1.5) > 1e-9 || math.Abs(b.FrameTime-0.1) > 1e-9 {
		t.Fatalf("report %+v, frame time %v", rep, b.FrameTime)
	}
	want := glbWorld(t, doc, 0, 0.5)["Head"]
	if got := bvhWorld(b, 0)["Head"]; got.Sub(want).Len() > 1e-4 {
		t.Errorf("first frame head at %v, want the clip's at 0.5s %v", got, want)
	}
	if _, _, err := ExportBVH(doc, BVHExportOptions{Clip: "move", End: 3}); !errors.Is(err, ErrBVHExportInput) {
		t.Errorf("range past the clip: %v", err)
	}
}

// TestExportBVHInputErrors names what the model lacks: a skin, the clip asked for, a pick among several clips, or the root.
func TestExportBVHInputErrors(t *testing.T) {
	doc := bvhTestDoc(false)
	for _, c := range []struct {
		doc  *gltf.Document
		o    BVHExportOptions
		want string
	}{
		{&gltf.Document{Nodes: doc.Nodes, Animations: doc.Animations}, BVHExportOptions{}, "no skin"},
		{doc, BVHExportOptions{Clip: "dance"}, `no clip "dance" (clips: move, other)`},
		{doc, BVHExportOptions{}, "has 2 clips (move, other); name one with -clip"},
		{doc, BVHExportOptions{Clip: "move", Root: "Tail"}, `no skin joint "Tail"`},
	} {
		_, _, err := ExportBVH(c.doc, c.o)
		if !errors.Is(err, ErrBVHExportInput) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: error %v, want one containing %q", c.o, err, c.want)
		}
	}
	if _, rep, err := ExportBVH(doc, BVHExportOptions{Clip: "1", Root: "Spine"}); err != nil || rep.Clip != "other" || rep.Root != "Spine" || len(rep.Joints) != 3 {
		t.Errorf("clip by index under Spine: %+v %v", rep, err)
	}
}

// TestEulerFromMat composes the decomposed angles back to the matrix for every order, including at gimbal lock.
func TestEulerFromMat(t *testing.T) {
	for _, order := range []string{"XYZ", "XZY", "YXZ", "YZX", "ZXY", "ZYX"} {
		for _, in := range []Vec{{0.3, -0.7, 2.1}, {-2.5, 1.2, 0.4}, {1, math.Pi / 2, 0.5}, {0.2, -math.Pi / 2, -1}} {
			r := axisRot(bvhAxisIndex[order[0]], in[0]).Mul(axisRot(bvhAxisIndex[order[1]], in[1])).Mul(axisRot(bvhAxisIndex[order[2]], in[2]))
			e := eulerFromMat(r, order, Vec{}, false)
			back := axisRot(bvhAxisIndex[order[0]], e[0]).Mul(axisRot(bvhAxisIndex[order[1]], e[1])).Mul(axisRot(bvhAxisIndex[order[2]], e[2]))
			for i := range 3 {
				for j := range 3 {
					if math.Abs(back[i][j]-r[i][j]) > 1e-9 {
						t.Fatalf("%s %v: decomposed %v recomposes to %v, want %v", order, in, e, back, r)
					}
				}
			}
		}
	}
}

// TestParseBVHDuration checks that a motion longer than a day, as a damaged frame time makes it, is refused.
func TestParseBVHDuration(t *testing.T) {
	const rig = "HIERARCHY\nROOT hip\n{\nOFFSET 0 0 0\nCHANNELS 3 Xposition Yposition Zposition\nEnd Site\n{\nOFFSET 0 1 0\n}\n}\nMOTION\nFrames: 2\nFrame Time: %v\n0 0 0\n0 1 0\n"
	if _, err := ParseBVH(fmt.Appendf(nil, rig, 3600)); err != nil {
		t.Errorf("two hours: %v", err)
	}
	if _, err := ParseBVH(fmt.Appendf(nil, rig, 2147483647)); err == nil || !strings.Contains(err.Error(), "hours: want at most 24") {
		t.Errorf("a frame of 68 years: %v", err)
	}
}
