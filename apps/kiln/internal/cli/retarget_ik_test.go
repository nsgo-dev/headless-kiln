package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
)

// patchGLBNodes rewrites the GLB at path, letting edit change its nodes' JSON and keeping its BIN chunk.
func patchGLBNodes(t *testing.T, path string, edit func(nodes []map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := binary.LittleEndian.Uint32(data[12:16])
	var doc map[string]any
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(doc["nodes"])
	var nodes []map[string]any
	if err := json.Unmarshal(raw, &nodes); err != nil {
		t.Fatal(err)
	}
	edit(nodes)
	doc["nodes"] = nodes
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	rest := data[20+jLen:]
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, [3]uint32{0x46546C67, 2, uint32(12 + 8 + len(jb) + len(rest))})
	_ = binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(jb)), 0x4E4F534A})
	out.Write(jb)
	out.Write(rest)
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// scaleGLBNodeTranslations multiplies the rest translation of each named node by its factor.
func scaleGLBNodeTranslations(t *testing.T, path string, factors map[string]float64) {
	t.Helper()
	patchGLBNodes(t, path, func(nodes []map[string]any) {
		for _, n := range nodes {
			f, ok := factors[n["name"].(string)]
			if !ok {
				continue
			}
			tr := n["translation"].([]any)
			for i := range tr {
				tr[i] = tr[i].(float64) * f
			}
		}
	})
}

// retargetIKRun runs retarget with -json and extra flags, returning the parsed report.
func retargetIKRun(t *testing.T, from, to, out string, extra ...string) retargetResult {
	t.Helper()
	args := append([]string{"retarget", "-from", from, "-to", to, "-o", out, "-json"}, extra...)
	code, stdout, stderr := runCapture(t, args...)
	if code != ExitOK {
		t.Fatalf("retarget %v: exit %d\n%s\n%s", extra, code, stdout, stderr)
	}
	var res retargetResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	return res
}

// footSlideDuringPlants poses clip 0 of path at its keys and returns the largest horizontal distance either named foot travels while the source foot is planted, the frames whose source foot height is within 2 cm of its lowest and whose source speed is under 0.1 m/s.
func footSlideDuringPlants(t *testing.T, srcPath, path string, feet [2]string) float64 {
	t.Helper()
	src, out := loadModelDoc(t, srcPath), loadModelDoc(t, path)
	times := clipKeyTimes(out, 0)
	worst := 0.0
	for _, foot := range feet {
		sp, tp := nodeWorldPath(t, src, 0, foot, times), nodeWorldPath(t, out, 0, foot, times)
		minY := math.Inf(1)
		for _, p := range sp {
			minY = min(minY, float64(p.Y))
		}
		var run float64
		for k := 1; k < len(times); k++ {
			dt := float64(times[k] - times[k-1])
			planted := float64(sp[k].Y) < minY+0.02 && float64(sp[k].Sub(sp[k-1]).Len())/dt < 0.1
			if !planted {
				run = 0
				continue
			}
			run += math.Hypot(float64(tp[k].X-tp[k-1].X), float64(tp[k].Z-tp[k-1].Z))
			worst = max(worst, run)
		}
	}
	return worst
}

func loadModelDoc(t *testing.T, path string) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// clipKeyTimes returns the key times of the first channel of animation ai.
func clipKeyTimes(doc *gltf.Document, ai int) []float32 {
	return doc.Animations[ai].Channels[0].Times
}

// nodeWorldPath returns the world position of node name at each time of animation ai.
func nodeWorldPath(t *testing.T, doc *gltf.Document, ai int, name string, times []float32) []math3d.Vec3 {
	t.Helper()
	ms := nodeWorldMatrices(t, doc, ai, name, times)
	out := make([]math3d.Vec3, len(ms))
	for i, m := range ms {
		out[i] = math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}
	}
	return out
}

// nodeWorldMatrices returns the world matrix of node name at each time of animation ai.
func nodeWorldMatrices(t *testing.T, doc *gltf.Document, ai int, name string, times []float32) []math3d.Mat4 {
	t.Helper()
	n := -1
	for i, node := range doc.Nodes {
		if node.Name == name {
			n = i
		}
	}
	if n < 0 {
		t.Fatalf("no node %q", name)
	}
	rest := make([]gltf.Node, len(doc.Nodes))
	copy(rest, doc.Nodes)
	out := make([]math3d.Mat4, len(times))
	for i, tm := range times {
		copy(doc.Nodes, rest)
		doc.Animations[ai].Apply(doc, tm)
		if err := doc.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		out[i] = doc.Nodes[n].WorldMatrix
	}
	copy(doc.Nodes, rest)
	return out
}

// writePlantedWalkGLB writes the test rig walking forward at 0.6 m/s, each foot planted at one spot through its half of the cycle, with the leg angles solved so the planted foot does not move.
func writePlantedWalkGLB(t *testing.T, path string) {
	t.Helper()
	rig := filepath.Join(t.TempDir(), "rig.glb")
	writeTestRigGLB(t, rig, "unity", 1.0, 1.0, nil)
	base, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	node := func(name string) int {
		for i, n := range doc.Nodes {
			if n.Name == name {
				return i
			}
		}
		t.Fatalf("no node %q", name)
		return -1
	}
	const (
		keys    = 31
		speed   = 0.6
		hipY    = 0.97
		segment = 0.45
	)
	rotX := func(rad float64) []float32 {
		q := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rad)).Norm()
		return []float32{q.X, q.Y, q.Z, q.W}
	}
	// footAt is where a foot stands at time u: planted at plant through [from, from+0.5], else swinging between the plants around it.
	footAt := func(u, from, plant float64) (y, z float64) {
		switch {
		case u >= from && u <= from+0.5:
			return 0.05, plant
		case u > from+0.5:
			s := (u - from - 0.5) / 0.5
			return 0.05 + 0.1*math.Sin(math.Pi*s), plant + speed*(3*s*s-2*s*s*s)
		default:
			s := (u - from + 0.5) / 0.5
			return 0.05 + 0.1*math.Sin(math.Pi*s), plant - speed + speed*(3*s*s-2*s*s*s)
		}
	}
	an := scenecore4.GLBNodeAnimation{Name: "walk"}
	hips := scenecore2.GLBNodeChannel{Node: node("Hips"), Path: "translation"}
	legs := map[string]*scenecore2.GLBNodeChannel{}
	for _, n := range []string{"LeftUpperLeg", "LeftLowerLeg", "RightUpperLeg", "RightLowerLeg"} {
		legs[n] = &scenecore2.GLBNodeChannel{Node: node(n), Path: "rotation"}
	}
	for k := range keys {
		u := float64(k) / (keys - 1)
		an.Times = append(an.Times, float32(u))
		hz := speed * u
		hips.Values = append(hips.Values, 0, hipY, float32(hz))
		for _, side := range []struct {
			prefix      string
			from, plant float64
		}{{"Left", 0, 0.15}, {"Right", 0.5, 0.45}} {
			fy, fz := footAt(u, side.from, side.plant)
			dy, dz := hipY-0.05-fy, fz-hz
			l := math.Min(math.Hypot(dy, dz), 2*segment-1e-6)
			phi := math.Atan2(dz, dy)
			alpha := math.Acos(l / (2 * segment))
			legs[side.prefix+"UpperLeg"].Values = append(legs[side.prefix+"UpperLeg"].Values, rotX(-(phi + alpha))...)
			legs[side.prefix+"LowerLeg"].Values = append(legs[side.prefix+"LowerLeg"].Values, rotX(2*alpha)...)
		}
	}
	an.Channels = append(an.Channels, hips)
	for _, n := range []string{"LeftUpperLeg", "LeftLowerLeg", "RightUpperLeg", "RightLowerLeg"} {
		an.Channels = append(an.Channels, *legs[n])
	}
	out, _, err := scenecore6.AppendGLBAnimations(base, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRetargetIKFeet retargets a walk whose feet stay planted onto a character with legs 20% longer at the same hip height, so the hip scale of 1 leaves the longer strides sliding unless -ik feet pins them.
func TestRetargetIKFeet(t *testing.T) {
	dir := t.TempDir()
	walk, target := filepath.Join(dir, "walk.glb"), filepath.Join(dir, "long.glb")
	writePlantedWalkGLB(t, walk)
	writeTestRigGLB(t, target, "unity", 1.0, 1.2, nil)
	feet := [2]string{"LeftFoot", "RightFoot"}

	plain := retargetIKRun(t, walk, target, filepath.Join(dir, "plain.glb"))
	if plain.Clips[0].FeetIK != nil {
		t.Fatal("feetIK reported without -ik")
	}
	before := footSlideDuringPlants(t, walk, filepath.Join(dir, "plain.glb"), feet)

	out := filepath.Join(dir, "ik.glb")
	res := retargetIKRun(t, walk, target, out, "-ik", "feet", "-keep-contacts")
	after := footSlideDuringPlants(t, walk, out, feet)
	fk := res.Clips[0].FeetIK
	t.Logf("plain slide %.4f, ik slide %.4f, report %+v", before, after, *fk)
	if before < 0.02 {
		t.Fatalf("plain retarget slides only %.4f m during plants; the fixture should slide", before)
	}
	if after > 0.005 {
		t.Fatalf("-ik feet leaves %.4f m of slide during plants (plain %.4f)", after, before)
	}
	if fk.Contacts == 0 || fk.MaxSlideBefore < 0.02 || fk.MaxSlideAfter > 0.005 {
		t.Fatalf("report %+v", *fk)
	}
	if fk.Events == 0 || res.Clips[0].Events < fk.Events {
		t.Fatalf("-keep-contacts wrote %d events, clip has %d", fk.Events, res.Clips[0].Events)
	}

	again := filepath.Join(dir, "ik2.glb")
	retargetIKRun(t, walk, target, again, "-ik", "feet", "-keep-contacts")
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Fatal("-ik feet output differs between identical runs")
	}
}

// writeTwoHandGLB writes the test rig, with extra joints under the head, and a clip that holds both hands together in front of the chest, as on a two-handed weapon, while the chest turns.
func writeTwoHandGLB(t *testing.T, path string, extra ...string) {
	t.Helper()
	rig := filepath.Join(t.TempDir(), "rig.glb")
	writeTestRigGLB(t, rig, "unity", 1.0, 1.0, extra)
	base, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	node := func(name string) int {
		for i, n := range doc.Nodes {
			if n.Name == name {
				return i
			}
		}
		t.Fatalf("no node %q", name)
		return -1
	}
	quat := func(axis math3d.Vec3, deg float64) []float32 {
		q := math3d.QuatFromAxisAngle(axis, float32(deg*math.Pi/180)).Norm()
		return []float32{q.X, q.Y, q.Z, q.W}
	}
	const keys = 21
	an := scenecore4.GLBNodeAnimation{Name: "aim"}
	chans := map[string][]float32{}
	for k := range keys {
		u := float64(k) / (keys - 1)
		an.Times = append(an.Times, float32(u))
		// Upper arms swing forward; forearms fold inward so the hands meet near the middle.
		chans["Chest"] = append(chans["Chest"], quat(math3d.Vec3{Y: 1}, 25*math.Sin(2*math.Pi*u))...)
		chans["LeftUpperArm"] = append(chans["LeftUpperArm"], quat(math3d.Vec3{Y: 1}, -70)...)
		chans["LeftLowerArm"] = append(chans["LeftLowerArm"], quat(math3d.Vec3{Y: 1}, -60+10*math.Sin(2*math.Pi*u))...)
		chans["RightUpperArm"] = append(chans["RightUpperArm"], quat(math3d.Vec3{Y: 1}, 80)...)
		chans["RightLowerArm"] = append(chans["RightLowerArm"], quat(math3d.Vec3{Y: 1}, 40)...)
	}
	for _, name := range []string{"Chest", "LeftUpperArm", "LeftLowerArm", "RightUpperArm", "RightLowerArm"} {
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: node(name), Path: "rotation", Values: chans[name]})
	}
	out, _, err := scenecore6.AppendGLBAnimations(base, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRetargetIKHands retargets a two-handed hold onto a character whose forearms are 30% longer: the plain retarget pulls the hands apart, and -ik hands puts the left hand back where the source holds it in the right hand's space.
func TestRetargetIKHands(t *testing.T) {
	dir := t.TempDir()
	src, target := filepath.Join(dir, "aim.glb"), filepath.Join(dir, "longarms.glb")
	writeTwoHandGLB(t, src)
	writeTestRigGLB(t, target, "unity", 1.0, 1.0, nil)
	scaleGLBNodeTranslations(t, target, map[string]float64{"LeftHand": 1.3, "RightHand": 1.3})

	gap := func(path string) float64 {
		doc := loadModelDoc(t, path)
		times := clipKeyTimes(doc, 0)
		l, r := nodeWorldPath(t, doc, 0, "LeftHand", times), nodeWorldPath(t, doc, 0, "RightHand", times)
		srcDoc := loadModelDoc(t, src)
		sl, sr := nodeWorldPath(t, srcDoc, 0, "LeftHand", times), nodeWorldPath(t, srcDoc, 0, "RightHand", times)
		worst := 0.0
		for k := range times {
			worst = max(worst, math.Abs(float64(l[k].Sub(r[k]).Len()-sl[k].Sub(sr[k]).Len())))
		}
		return worst
	}
	plainOut := filepath.Join(dir, "plain.glb")
	retargetIKRun(t, src, target, plainOut)
	ikOut := filepath.Join(dir, "ik.glb")
	res := retargetIKRun(t, src, target, ikOut, "-ik", "hands")
	hk := res.Clips[0].HandsIK
	before, after := gap(plainOut), gap(ikOut)
	t.Logf("hand distance error plain %.4f, ik %.4f, report %+v", before, after, *hk)
	if before < 0.03 {
		t.Fatalf("plain retarget keeps the hands within %.4f m; the fixture should pull them apart", before)
	}
	if after > 0.005 {
		t.Fatalf("-ik hands leaves the hand distance off by %.4f m (plain %.4f)", after, before)
	}
	if hk.Target != "source-relative" || len(hk.Hands) != 1 || hk.Hands[0] != "LeftHand" || hk.MaxGapBefore < 0.03 || hk.MaxGapAfter > 0.005 {
		t.Fatalf("report %+v", *hk)
	}
}

// TestRetargetIKProp holds a prop hung from the head: both hands keep where the source holds them in the prop's space, though the target's forearms are longer.
func TestRetargetIKProp(t *testing.T) {
	dir := t.TempDir()
	src, target, out := filepath.Join(dir, "aim.glb"), filepath.Join(dir, "longarms.glb"), filepath.Join(dir, "ik.glb")
	writeTwoHandGLB(t, src, "Gun")
	writeTestRigGLB(t, target, "unity", 1.0, 1.0, []string{"Gun"})
	scaleGLBNodeTranslations(t, target, map[string]float64{"LeftHand": 1.3, "RightHand": 1.3})
	res := retargetIKRun(t, src, target, out, "-ik", "hands", "-hand-target", "prop=Gun")
	hk := res.Clips[0].HandsIK
	if hk.Target != "prop=Gun" || len(hk.Hands) != 2 || hk.MaxGapBefore < 0.03 || hk.MaxGapAfter > 0.005 {
		t.Fatalf("report %+v", *hk)
	}
	srcDoc, outDoc := loadModelDoc(t, src), loadModelDoc(t, out)
	times := clipKeyTimes(outDoc, 0)
	for _, hand := range []string{"LeftHand", "RightHand"} {
		sg, sh := nodeWorldMatrices(t, srcDoc, 0, "Gun", times), nodeWorldPath(t, srcDoc, 0, hand, times)
		tg, th := nodeWorldMatrices(t, outDoc, 0, "Gun", times), nodeWorldPath(t, outDoc, 0, hand, times)
		for k := range times {
			sInv, _ := sg[k].Inverse()
			tInv, _ := tg[k].Inverse()
			if d := sInv.TransformPoint(sh[k]).Sub(tInv.TransformPoint(th[k])).Len(); d > 0.005 {
				t.Fatalf("%s at %gs is %.4f m from its place on the prop", hand, times[k], d)
			}
		}
	}
	if code, _, _ := runCapture(t, "retarget", "-from", src, "-to", target, "-o", filepath.Join(dir, "x.glb"), "-ik", "hands", "-hand-target", "prop=Sword"); code == ExitOK {
		t.Fatal("a prop neither model has was accepted")
	}
}

func TestRetargetIKUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-ik", "elbows"},
		{"-keep-contacts"},
		{"-ik", "hands", "-keep-contacts"},
		{"-hand-target", "prop=Gun"},
		{"-ik", "hands", "-hand-target", "nearest"},
		{"-ik", "hands", "-hand-target", "prop="},
	} {
		if code, _, _ := runCapture(t, append([]string{"retarget", "-from", "a.glb", "-to", "b.glb"}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// TestRetargetmapAddIKBones renames a walk and a two-handed hold to Unreal names with the mannequin's IK bones, which must hang from an inserted root beside the pelvis, join the skin unweighted and sit on the feet and hands at every baked key.
func TestRetargetmapAddIKBones(t *testing.T) {
	dir := t.TempDir()
	for _, write := range []func(*testing.T, string){writePlantedWalkGLB, func(t *testing.T, p string) { writeTwoHandGLB(t, p) }} {
		in := filepath.Join(dir, "in.glb")
		write(t, in)
		out := filepath.Join(dir, "ue.glb")
		code, stdout, stderr := runCapture(t, "retargetmap", in, "-to", "unreal", "-add-ik-bones", "-o", out, "-json")
		if code != ExitOK {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res retargetmapResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		if res.IKBones == nil || !res.IKBones.InsertedRoot || res.IKBones.Root != "root" || res.IKBones.Clips != 1 || len(res.IKBones.Bones) != 7 {
			t.Fatalf("report %+v", res.IKBones)
		}
		doc := loadModelDoc(t, out)
		parentOf := map[string]string{}
		for _, n := range doc.Nodes {
			for _, c := range n.Children {
				parentOf[doc.Nodes[c].Name] = n.Name
			}
		}
		for child, parent := range map[string]string{
			"pelvis": "root", "ik_foot_root": "root", "ik_foot_l": "ik_foot_root", "ik_foot_r": "ik_foot_root",
			"ik_hand_root": "root", "ik_hand_gun": "ik_hand_root", "ik_hand_l": "ik_hand_gun", "ik_hand_r": "ik_hand_gun",
		} {
			if parentOf[child] != parent {
				t.Errorf("%s hangs from %q, want %q", child, parentOf[child], parent)
			}
		}
		if _, isChild := parentOf["root"]; isChild {
			t.Error("the inserted root has a parent")
		}
		inSkin := map[string]bool{}
		for _, j := range doc.Skins[0].Joints {
			inSkin[doc.Nodes[j].Name] = true
		}
		for _, name := range []string{"root", "ik_foot_root", "ik_foot_l", "ik_foot_r", "ik_hand_root", "ik_hand_gun", "ik_hand_l", "ik_hand_r"} {
			if !inSkin[name] {
				t.Errorf("%s is not a skin joint", name)
			}
		}
		if len(doc.Skins[0].InverseBindMatrices) != len(doc.Skins[0].Joints) {
			t.Fatalf("%d inverse bind matrices for %d joints", len(doc.Skins[0].InverseBindMatrices), len(doc.Skins[0].Joints))
		}
		times := unrealIKTimes(doc)
		if len(times) < 30 {
			t.Fatalf("ik_foot_l has %d keys", len(times))
		}
		for ik, fk := range map[string]string{"ik_foot_l": "foot_l", "ik_foot_r": "foot_r", "ik_hand_gun": "hand_r", "ik_hand_l": "hand_l", "ik_hand_r": "hand_r"} {
			got, want := nodeWorldMatrices(t, doc, 0, ik, times), nodeWorldMatrices(t, doc, 0, fk, times)
			for k := range times {
				if !got[k].ApproxEqual(want[k], 1e-4) {
					t.Fatalf("%s at %gs is %v, %s is %v", ik, times[k], got[k], fk, want[k])
				}
			}
		}

		again := filepath.Join(dir, "ue2.glb")
		runCapture(t, "retargetmap", in, "-to", "unreal", "-add-ik-bones", "-o", again)
		a, _ := os.ReadFile(out)
		b, _ := os.ReadFile(again)
		if !bytes.Equal(a, b) {
			t.Fatal("-add-ik-bones output differs between identical runs")
		}
		if code, _, _ := runCapture(t, "retargetmap", out, "-to", "unreal", "-add-ik-bones", "-o", filepath.Join(dir, "twice.glb")); code == ExitOK {
			t.Fatal("adding the IK bones twice succeeded")
		}
	}
	if code, _, _ := runCapture(t, "retargetmap", "a.glb", "-to", "unity", "-add-ik-bones"); code != ExitUsage {
		t.Fatalf("-add-ik-bones with -to unity: exit %d, want usage", code)
	}
}

// unrealIKTimes returns the key times of the channels animation 0 adds for ik_foot_l.
func unrealIKTimes(doc *gltf.Document) []float32 {
	for _, ch := range doc.Animations[0].Channels {
		if doc.Nodes[ch.TargetNode].Name == "ik_foot_l" {
			return ch.Times
		}
	}
	return nil
}
