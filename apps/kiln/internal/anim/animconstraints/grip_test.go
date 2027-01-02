package animconstraints

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// cylinderTris returns a capped cylinder of radius r and length l with n sides, its axis along +Y through the origin.
func cylinderTris(r, l float64, n int) [][3][3]float64 {
	var tris [][3][3]float64
	at := func(i int, y float64) [3]float64 {
		a := 2 * math.Pi * float64(i%n) / float64(n)
		return [3]float64{r * math.Cos(a), y, r * math.Sin(a)}
	}
	top, bottom := [3]float64{0, l / 2, 0}, [3]float64{0, -l / 2, 0}
	for i := range n {
		a0, a1 := at(i, -l/2), at(i+1, -l/2)
		b0, b1 := at(i, l/2), at(i+1, l/2)
		tris = append(tris, [3][3]float64{a0, b1, a1}, [3][3]float64{a0, b0, b1}, [3][3]float64{top, b1, b0}, [3][3]float64{bottom, a0, a1})
	}
	return tris
}

// cylinderGap returns the signed distance from p to the capped cylinder of radius r and length l round the axis through o along the unit u: negative inside.
func cylinderGap(p, o, u animbvh.Vec, r, l float64) float64 {
	d := p.Sub(o)
	axial := d.Dot(u)
	radial := d.Sub(u.Scale(axial)).Len()
	dr, dy := radial-r, math.Abs(axial)-l/2
	if dr <= 0 && dy <= 0 {
		return max(dr, dy)
	}
	return math.Hypot(max(dr, 0), max(dy, 0))
}

// posedLocals returns doc's rest local transforms with the pose's rotations set.
func posedLocals(t *testing.T, rp *animclipedit.RigPose, pose *scenelod.PoseAsset) []math3d.Transform {
	t.Helper()
	local := slices.Clone(rp.RestLocal)
	for name, bp := range pose.Bones {
		j, ok := rp.Rig.BoneIndex(name)
		if !ok || bp.Quaternion == nil || bp.Translation != nil || bp.Scale != nil {
			t.Fatalf("pose bone %s: %+v", name, bp)
		}
		q := bp.Quaternion
		local[j].Rot = math3d.Quat{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2]), W: float32(q[3])}
	}
	return local
}

// TestHandPresets poses both hands of a VRM skeleton in every preset: each writes the fifteen finger joints of each hand as a pose that survives the .pose.yaml round trip, fist is the gait's closed hand, point keeps the index finger straight, and every preset curls each finger toward the palm.
func TestHandPresets(t *testing.T) {
	doc := vrmRig(t)
	for _, p := range animbvh.HandPresets {
		asset, rep, err := animbvh.HandPose(doc, animbvh.GripOptions{Hands: []int{0, 1}, Preset: p, Name: p})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if len(asset.Bones) != 30 || rep.Bones != 30 || len(rep.Hands) != 2 {
			t.Fatalf("%s: %d bones, %d hands, want 30 and 2", p, len(asset.Bones), len(rep.Hands))
		}
		data, err := scenelod.MarshalPoseYAML(asset)
		if err != nil {
			t.Fatal(err)
		}
		back, err := scenelod.UnmarshalPoseYAML(data)
		if err != nil || back.Name != p || len(back.Bones) != 30 {
			t.Fatalf("%s: round trip %v %+v", p, err, back)
		}
		for _, h := range rep.Hands {
			for _, f := range h.Fingers {
				for k, c := range f.Curl {
					if c < 0 || f.Contact {
						t.Errorf("%s %s %s joint %d: curl %g contact %t", p, h.Side, f.Finger, k, c, f.Contact)
					}
				}
				if p == animbvh.HandPoint && f.Finger == "Index" && slices.Max(f.Curl) != 0 {
					t.Errorf("point bends the index finger %v", f.Curl)
				}
			}
		}
	}
	// fist is the closed hand the gait's detail layer poses.
	asset, _, err := animbvh.HandPose(doc, animbvh.GripOptions{Hands: []int{0, 1}, Preset: animbvh.HandFist})
	if err != nil {
		t.Fatal(err)
	}
	rig, rp := newHandPoseRig(t, doc)
	local := slices.Clone(rp.RestLocal)
	animclipedit.NewDetail(doc, rp, nil).Apply(local, animcore.DetailState{Hand: [2]float64{1, 1}})
	for name, bp := range asset.Bones {
		j, _ := rig.BoneIndex(name)
		q := bp.Quaternion
		if !local[j].Rot.ApproxEqual(math3d.Quat{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2]), W: float32(q[3])}, 1e-5) && !local[j].Rot.ApproxEqual(math3d.Quat{X: -float32(q[0]), Y: -float32(q[1]), Z: -float32(q[2]), W: -float32(q[3])}, 1e-5) {
			t.Errorf("fist %s: %v, the detail layer's %v", name, q, local[j].Rot)
		}
	}
	// In it the fingers lie side by side and draw together, their ends back at the palm, and the thumb ends before the first two.
	gl, rest := rp.Globals(local), rp.RestG
	for _, side := range []string{"Left", "Right"} {
		at := func(pose []math3d.Transform, bone string) math3d.Vec3 {
			j, ok := rig.BoneIndex(side + bone)
			if !ok {
				t.Fatalf("no %s%s", side, bone)
			}
			return pose[j].Pos
		}
		along := at(rest, "MiddleProximal").Sub(at(rest, "Hand")).Norm()
		across := at(rest, "IndexProximal").Sub(at(rest, "LittleProximal"))
		across = across.Sub(along.Scale(across.Dot(along))).Norm()
		for _, f := range []string{"Index", "Middle", "Ring", "Little"} {
			root, mid, last := at(gl, f+"Proximal"), at(gl, f+"Intermediate"), at(gl, f+"Distal")
			bone := mid.Sub(root).Len()
			if d := last.Sub(mid).Dot(across); d > 0.15*bone || d < -0.15*bone {
				t.Errorf("the second bone of fist %s%s leans %g of its first to the side", side, f, d/bone)
			}
			// The first bone leans to the middle finger and no further than needed to meet it.
			in := mid.Sub(root).Dot(across)
			if f == "Index" {
				in = -in
			} else if f == "Middle" {
				in = max(in, -in)
			}
			if most := map[bool]float32{true: 0.15, false: 0.3}[f == "Middle"]; in > most*bone || f != "Middle" && in < -0.15*bone {
				t.Errorf("the first bone of fist %s%s leans %g of its length to the middle finger", side, f, in/bone)
			}
			if d := last.Sub(mid).Dot(along); d > -0.3*bone {
				t.Errorf("fist %s%s does not come back to the palm: its second bone runs %g of the first along the hand", side, f, d/bone)
			}
		}
		joint, last := at(gl, "ThumbProximal"), at(gl, "ThumbDistal")
		end := last.Add(last.Sub(joint).Scale(0.75))
		if d := end.Sub(at(gl, "IndexIntermediate")).Dot(across); d > 0 {
			t.Errorf("fist %sThumb ends %g m short of the index finger", side, d)
		}
	}
	if _, _, err := animbvh.HandPose(doc, animbvh.GripOptions{Hands: []int{1}, Preset: "claw"}); err == nil || !strings.Contains(err.Error(), "unknown hand preset") {
		t.Errorf("unknown preset: %v", err)
	}
}

// sculptedHands gives the VRM skeleton the joints of sculpted hands of a length, as broad as broad, with skin round every bone and over the palms, and returns where the joints of the same hands sculpted as fists lie, by bone.
func sculptedHands(t *testing.T, length, broad float64) (*gltf.Document, map[string]math3d.Vec3) {
	t.Helper()
	doc := vrmRig(t)
	node := map[string]int{}
	for i := range doc.Nodes {
		node[doc.Nodes[i].Name] = i
	}
	to := func(p [5]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	fist := map[string]math3d.Vec3{}
	var pts []math3d.Vec3
	var joints [][4]uint16
	// wrap puts skin of a joint round the line from a to b.
	wrap := func(joint int, a, b [5]float64) {
		p, q := to(a), to(b)
		dir := q.Sub(p).Norm()
		u := dir.Cross(math3d.Vec3{X: 0.3, Y: 0.2, Z: 0.9}).Norm()
		v := dir.Cross(u)
		for i := range 5 {
			s := float32(i) / 4
			r := float32(a[3]) + s*float32(b[3]-a[3])
			for k := range 12 {
				sin, cos := math.Sincos(math.Pi / 6 * float64(k))
				pts = append(pts, p.Add(q.Sub(p).Scale(s)).Add(u.Scale(r*float32(cos))).Add(v.Scale(r*float32(sin))))
				joints = append(joints, [4]uint16{uint16(joint)})
			}
		}
	}
	one := 1.0
	for _, side := range []string{"Left", "Right"} {
		hand := node[side+"Hand"]
		at := doc.Nodes[hand].WorldMatrix.TransformPoint(math3d.Vec3{})
		wrist := [3]float64{float64(at.X), float64(at.Y), float64(at.Z)}
		pose, ok := scenelay.PoseHand(wrist, [3]float64{wrist[0], wrist[1] - length, wrist[2]}, nil, side == "Right")
		if !ok {
			t.Fatal("no pose")
		}
		for closed, curl := range []*float64{nil, &one} {
			n := 0
			for _, part := range scenelay.Hand("bare", &scenelay.HandSpec{Curl: curl, Broad: &broad}, pose, 0, 0) {
				var names [3]string
				ends := [4]int{0, 2, 4, 6}
				switch part.Kind {
				case scenelay.HandFinger:
					f := []string{"Index", "Middle", "Ring", "Little"}[n]
					names = [3]string{f + "Proximal", f + "Intermediate", f + "Distal"}
					n++
				case scenelay.HandThumb:
					names, ends = [3]string{"ThumbMetacarpal", "ThumbProximal", "ThumbDistal"}, [4]int{0, 1, 3, 5}
				case scenelay.HandPalm:
					// The flesh of the fingers is no part of the palm.
					inside := closed == 0
					for _, p := range part.Points {
						inside = inside && wrist[1]-p[1] < .5*length
					}
					for i := 1; inside && i < len(part.Points); i++ {
						wrap(hand, part.Points[i-1], part.Points[i])
					}
					continue
				default:
					continue
				}
				parent := at
				for k, name := range names {
					p := part.Points[ends[k]]
					if closed == 1 {
						fist[side+name] = to(p)
						continue
					}
					j := node[side+name]
					doc.Nodes[j].Translation = to(p).Sub(parent)
					parent = to(p)
					for i := ends[k] + 1; i <= ends[k+1]; i++ {
						wrap(j, part.Points[i-1], part.Points[i])
					}
				}
			}
		}
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	var skin gltf.Skin
	for i := range doc.Nodes {
		inv, _ := doc.Nodes[i].WorldMatrix.Inverse()
		skin.Joints, skin.InverseBindMatrices = append(skin.Joints, i), append(skin.InverseBindMatrices, inv)
	}
	weights := make([]math3d.Vec4, len(pts))
	for i := range weights {
		weights[i].X = 1
	}
	doc.Skins = []gltf.Skin{skin}
	doc.Meshes = append(doc.Meshes, gltf.Mesh{Name: "hands", Primitives: []gltf.Primitive{{Positions: pts, Joints0: joints, Weights0: weights}}})
	doc.Nodes = append(doc.Nodes, gltf.Node{Name: "hands", Parent: -1, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3One(), Mesh: len(doc.Meshes) - 1, Skin: 0, Camera: -1, Light: -1})
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc, fist
}

// TestFistAsSculpted closes the joints of a sculpted hand into a fist: each comes to where the same hand sculpted as a fist has it, within a few hundredths of the hand's length.
func TestFistAsSculpted(t *testing.T) {
	const length = 0.19
	doc, want := sculptedHands(t, length, 1)
	rig, rp := newHandPoseRig(t, doc)
	local := slices.Clone(rp.RestLocal)
	animclipedit.NewDetail(doc, rp, nil).Apply(local, animcore.DetailState{Hand: [2]float64{1, 1}})
	gl := rp.Globals(local)
	for _, name := range slices.Sorted(maps.Keys(want)) {
		j, ok := rig.BoneIndex(name)
		if !ok {
			t.Fatalf("no %s", name)
		}
		if d := float64(gl[j].Pos.Sub(want[name]).Len()) / length; d > 0.065 {
			t.Errorf("%s of the fist lies %.3f of the hand from the sculpted one", name, d)
		}
	}
}

// TestGripThreeFingers closes a cartoon hand, which has no little finger.
func TestGripThreeFingers(t *testing.T) {
	doc := vrmRig(t)
	for i := range doc.Nodes {
		doc.Nodes[i].Name = strings.Replace(doc.Nodes[i].Name, "Little", "Spare", 1)
	}
	asset, _, err := animbvh.HandPose(doc, animbvh.GripOptions{Hands: []int{0, 1}, Preset: animbvh.HandFist})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"LeftThumbDistal", "LeftIndexProximal", "RightRingDistal"} {
		if _, ok := asset.Bones[name]; !ok {
			t.Errorf("the fist leaves %s", name)
		}
	}
}

// TestGripCylinder grips a cylinder put in the right palm of a bone-only VRM skeleton by its socket: every finger touches it, no bone point of a finger, with the fifth of its segment's length the solver gives a finger without skin, comes inside the cylinder, and each touching finger stops at the skin gap.
func TestGripCylinder(t *testing.T) {
	doc := vrmRig(t)
	const radius, length, skin = 0.012, 0.14, 0.002
	cyl := cylinderTris(radius, length, 48)
	placed, place, err := animbvh.PlaceGripProp(doc, 1, cyl, math3d.Mat4Identity(), skin)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(place.Radius-radius) > 1e-4 {
		t.Errorf("handle radius %g, want %g", place.Radius, radius)
	}
	pose, rep, err := animbvh.HandPose(doc, animbvh.GripOptions{Hands: []int{1}, Prop: placed, Skin: skin, Name: "grip"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Probes != "bones" {
		t.Errorf("probes %q, want bones on a skeleton without skin", rep.Probes)
	}
	o := animbvh.Vec{place.Translation[0], place.Translation[1], place.Translation[2]}
	rot := math3d.Quat{X: float32(place.Rotation[0]), Y: float32(place.Rotation[1]), Z: float32(place.Rotation[2]), W: float32(place.Rotation[3])}
	u := animbvh.VecOf(rot.RotateVec3(math3d.Vec3{Y: 1})).Norm()
	_, rp := newHandPoseRig(t, doc)
	g := rp.Globals(posedLocals(t, rp, pose))
	h, err := animbvh.NewHandPose(doc)
	if err != nil {
		t.Fatal(err)
	}
	const tol = 1e-4
	for _, fr := range h.Det.Hands[1].Fingers {
		var f animbvh.GripFinger
		for _, rf := range rep.Hands[0].Fingers {
			if rf.Finger == fr.Name {
				f = rf
			}
		}
		// A thumb swung round the front of a thin handle may start inside the skin gap, or come to rest on the fingers that closed before it.
		near, touch, far, thumb := skin-tol, skin+tol, skin+tol, fr.Name == "Thumb"
		if thumb {
			near, touch, far = 0, 1.25*skin, 0.006
		}
		if thumb && !f.Contact {
			if f.Swing == 0 {
				t.Errorf("the thumb neither touches the handle nor lies over the fingers on it")
			}
		} else if !f.Contact || f.Gap == nil || *f.Gap < near || *f.Gap > touch {
			t.Errorf("%s: contact %t gap %v, want the skin gap %g", fr.Name, f.Contact, derefGap(f.Gap), skin)
		}
		closest := math.Inf(1)
		n := len(fr.Joints)
		for k, j := range fr.Joints {
			p0 := animbvh.VecOf(rp.RestG[j].Pos)
			var tip animbvh.Vec
			switch {
			case k+1 < n:
				tip = animbvh.VecOf(rp.RestG[fr.Joints[k+1]].Pos)
			default:
				tip = p0.Add(p0.Sub(animbvh.VecOf(rp.RestG[fr.Joints[k-1]].Pos)).Scale(0.75))
			}
			seg := tip.Sub(p0)
			for s := range 5 {
				rest := p0.Add(seg.Scale(float64(s) / 4))
				local := rp.RestG[j].Inverse().TransformPoint(math3d.Vec3{X: float32(rest[0]), Y: float32(rest[1]), Z: float32(rest[2])})
				gap := cylinderGap(animbvh.VecOf(g[j].TransformPoint(local)), o, u, radius, length) - 0.2*seg.Len()
				if gap < -tol {
					t.Errorf("%s joint %d point %d is %.2f mm inside the cylinder", fr.Name, k, s, -1000*gap)
				}
				closest = min(closest, gap)
			}
		}
		if closest < near-tol || closest > far {
			t.Errorf("%s stops %.3f mm off the cylinder, want %.3f", fr.Name, 1000*closest, 1000*skin)
		}
	}
	gripGolden(t, doc, pose)
}

// newHandPoseRig returns doc's rig and its pose helper.
func newHandPoseRig(t *testing.T, doc *gltf.Document) (*anim3d.Rig, *animclipedit.RigPose) {
	t.Helper()
	h, err := animbvh.NewHandPose(doc)
	if err != nil {
		t.Fatal(err)
	}
	return h.Rp.Rig, h.Rp
}

// gripGolden holds every preset's pose and the cylinder grip of the VRM skeleton to testdata/golden/grip.pose.json within goldenTol.
func gripGolden(t *testing.T, d *gltf.Document, grip *scenelod.PoseAsset) {
	t.Helper()
	got := map[string]map[string][4]float64{"grip": quats(grip)}
	for _, p := range animbvh.HandPresets {
		asset, _, err := animbvh.HandPose(d, animbvh.GripOptions{Hands: []int{0, 1}, Preset: p})
		if err != nil {
			t.Fatal(err)
		}
		got[p] = quats(asset)
	}
	path := filepath.Join("testdata", "golden", "grip.pose.json")
	if *update {
		var b strings.Builder
		b.WriteString("{\n")
		names := slices.Sorted(maps.Keys(got))
		for i, p := range names {
			fmt.Fprintf(&b, "  %q: {\n", p)
			bones := slices.Sorted(maps.Keys(got[p]))
			for k, bn := range bones {
				q, _ := json.Marshal(got[p][bn])
				fmt.Fprintf(&b, "    %q: %s", bn, q)
				if k < len(bones)-1 {
					b.WriteByte(',')
				}
				b.WriteByte('\n')
			}
			b.WriteString("  }")
			if i < len(names)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString("}\n")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/anim -run TestGripCylinder -update)", err)
	}
	var want map[string]map[string][4]float64
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(got) {
		t.Fatalf("%d poses in %s, want %d", len(want), path, len(got))
	}
	for p, bones := range got {
		if len(want[p]) != len(bones) {
			t.Errorf("%s: %d bones, golden %d", p, len(bones), len(want[p]))
			continue
		}
		for bn, q := range bones {
			w := want[p][bn]
			for i := range 4 {
				if math.Abs(q[i]-w[i]) > goldenTol {
					t.Errorf("%s %s: %v, golden %v", p, bn, q, w)
					break
				}
			}
		}
	}
}

func quats(p *scenelod.PoseAsset) map[string][4]float64 {
	out := map[string][4]float64{}
	for name, bp := range p.Bones {
		out[name] = *bp.Quaternion
	}
	return out
}

func derefGap(g *float64) any {
	if g == nil {
		return nil
	}
	return *g
}
