package animconstraints

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// ikcTestGLB builds Root > B0 > B1 > B2 > B3, four bones a metre long along +Y with B3's tail virtual, a Ball and a Pole beside Root, and the clip "wave": B1 bends about z by 10 then 30 degrees over 1 s and Ball turns 30 degrees about z.
func ikcTestGLB(t *testing.T, skinned ...bool) []byte {
	t.Helper()
	var bin []byte
	var views, accessors []map[string]any
	add := func(vals []float32, typ string, minmax bool) int {
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
		comps := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4}[typ]
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(vals) / comps, "type": typ}
		if minmax {
			acc["min"], acc["max"] = []float32{slices.Min(vals)}, []float32{slices.Max(vals)}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	keys := add([]float32{0, 1}, "SCALAR", true)
	zq := func(deg float64) []float32 {
		h := deg * math.Pi / 360
		return []float32{0, 0, float32(math.Sin(h)), float32(math.Cos(h))}
	}
	bend := add(append(zq(10), zq(30)...), "VEC4", false)
	ball := add(append(zq(0), zq(30)...), "VEC4", false)
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 5, 6}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1}},
			{"name": "B0", "children": []int{2}},
			{"name": "B1", "translation": []float32{0, 1, 0}, "children": []int{3}},
			{"name": "B2", "translation": []float32{0, 1, 0}, "children": []int{4}},
			{"name": "B3", "translation": []float32{0, 1, 0}},
			{"name": "Ball", "translation": []float32{1.5, 2.5, 0.5}},
			{"name": "Pole", "translation": []float32{3, 2, 0}},
		},
		"animations": []map[string]any{{
			"name": "wave",
			"samplers": []map[string]any{
				{"input": keys, "output": bend, "interpolation": "LINEAR"},
				{"input": keys, "output": ball, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 2, "path": "rotation"}},
				{"sampler": 1, "target": map[string]any{"node": 5, "path": "rotation"}},
			},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	if len(skinned) > 0 && skinned[0] {
		doc["skins"] = []map[string]any{{"joints": []int{1, 2, 3, 4}}}
	}
	return asttPackTestGLB(t, doc, bin)
}

func ikcRule(t *testing.T, rule string) animrootmotion.IKConstraint {
	t.Helper()
	c, err := animrootmotion.ParseIKChainRule(rule)
	if err != nil {
		t.Fatalf("%s: %v", rule, err)
	}
	return c
}

func ikcRun(t *testing.T, o animrootmotion.IKChainOptions) ([]byte, animrootmotion.IKChainReport) {
	t.Helper()
	if o.FPS == 0 {
		o.FPS = 10
	}
	out, rep, err := animrootmotion.ApplyIKChains(ikcTestGLB(t), o)
	if err != nil {
		t.Fatal(err)
	}
	return out, rep
}

// ikcPoseAt returns the pose of clip of glb at time at.
func ikcPoseAt(t *testing.T, glb []byte, clip string, at float64) *animrootmotion.DrvPose {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	ai := animcore.FindAnimationIndex(doc, clip)
	if ai < 0 {
		t.Fatalf("no clip %q", clip)
	}
	p := animrootmotion.NewDrvPose(doc)
	p.Reset()
	for _, ch := range doc.Animations[ai].Channels {
		p.Set(ch.TargetNode, ch.Path, animcore.SampleOrigChannelFlat(ch, float32(at)))
	}
	return p
}

func ikcWorld(p *animrootmotion.DrvPose, node int) animrootmotion.V3 {
	m := p.WorldMatrix(node)
	return animrootmotion.V3{m[12], m[13], m[14]}
}

// ikcTestTail is B3's virtual tail in world space.
func ikcTestTail(p *animrootmotion.DrvPose) animrootmotion.V3 {
	return animrootmotion.XformPoint(p.WorldMatrix(4), animrootmotion.V3{0, 1, 0})
}

var ikcTimes = []float64{0, 0.25, 0.5, 0.75, 1}

func TestIKChainReachesReachableTarget(t *testing.T) {
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball")}})
	c := rep.Constraints[0]
	if c.Solver != "dls" || !slices.Equal(c.Bones, []string{"B0", "B1", "B2", "B3"}) || c.FramesSolved != rep.Frames || c.MaxResidual > 1e-3 {
		t.Fatalf("report %+v", c)
	}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		if d := animrootmotion.V3len(animrootmotion.V3sub(ikcTestTail(p), ikcWorld(p, 5))); d > 1e-3 {
			t.Errorf("t=%g: tail %.4g from Ball", at, d)
		}
	}
}

func TestIKChainUnreachablePointsStraight(t *testing.T) {
	goal := animrootmotion.V3{3, 9, 2}
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=3,9,2")}})
	if r := rep.Constraints[0].MaxResidual; r < 5 {
		t.Fatalf("residual %g for an unreachable target", r)
	}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		root := ikcWorld(p, 1)
		dir := animrootmotion.V3sub(goal, root)
		dir = animrootmotion.V3scale(dir, 1/animrootmotion.V3len(dir))
		pts := []animrootmotion.V3{root, ikcWorld(p, 2), ikcWorld(p, 3), ikcWorld(p, 4), ikcTestTail(p)}
		for i := 1; i < len(pts); i++ {
			seg := animrootmotion.V3sub(pts[i], pts[i-1])
			if ang := math.Acos(min(1, animrootmotion.V3dot(seg, dir)/animrootmotion.V3len(seg))); ang > 1e-3 {
				t.Errorf("t=%g bone %d is %.3g rad off the line to the target", at, i-1, ang)
			}
		}
	}
}

func TestIKChainPoleSetsBendPlane(t *testing.T) {
	for _, side := range []float64{1, -1} {
		rule := "tip=B3; chain=4; target=0,2.5,0; pole=" + strings.Join([]string{ikcF(5 * side), "2", ikcF(1)}, ",")
		out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, rule)}})
		if rep.Constraints[0].MaxResidual > 1e-3 {
			t.Fatalf("side %g: residual %g", side, rep.Constraints[0].MaxResidual)
		}
		for _, at := range ikcTimes {
			p := ikcPoseAt(t, out, "wave", at)
			root := ikcWorld(p, 1)
			u := animrootmotion.V3sub(ikcTestTail(p), root)
			u = animrootmotion.V3scale(u, 1/animrootmotion.V3len(u))
			perp := func(v animrootmotion.V3) animrootmotion.V3 {
				return animrootmotion.V3sub(v, animrootmotion.V3scale(u, animrootmotion.V3dot(v, u)))
			}
			var bend animrootmotion.V3
			for _, n := range []int{2, 3, 4} {
				bend = animrootmotion.V3add(bend, perp(animrootmotion.V3sub(ikcWorld(p, n), root)))
			}
			want := perp(animrootmotion.V3sub(animrootmotion.V3{5 * side, 2, 1}, root))
			if cos := animrootmotion.V3dot(bend, want) / (animrootmotion.V3len(bend) * animrootmotion.V3len(want)); cos < 0.999 {
				t.Errorf("side %g t=%g: bend is %.3g rad off the pole plane", side, at, math.Acos(min(1, cos)))
			}
		}
	}
}

func ikcF(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func TestIKChainRotationLimitsHold(t *testing.T) {
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=2,1,0; limit=* z:-25,25 x:-5,5")}})
	c := rep.Constraints[0]
	if c.LimitHits == 0 || len(c.LimitedBones) == 0 {
		t.Fatalf("no limit hits reported: %+v", c)
	}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		for n := 1; n <= 4; n++ {
			e := animrootmotion.QuatToEuler(animrootmotion.QuatMul64(animrootmotion.QuatConj64(p.RestR[n]), p.R[n]).Norm(), "xyz")
			lim := [3]float64{5, 0, 25}
			for a := range 3 {
				if a != 1 && math.Abs(e[a])*180/math.Pi > lim[a]+1e-3 {
					t.Errorf("t=%g bone B%d axis %c at %.5g degrees, limit %g", at, n-1, 'x'+a, e[a]*180/math.Pi, lim[a])
				}
			}
		}
	}
}

func TestIKChainStretchReachesFarTarget(t *testing.T) {
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; use-tail=false; chain=3; target=1,5,0; stretch=1")}})
	c := rep.Constraints[0]
	if c.MaxResidual > 1e-3 || c.MaxStretch <= 1 {
		t.Fatalf("report %+v", c)
	}
	if !slices.Contains(rep.Channels, "B3/translation") || !slices.Contains(rep.Channels, "B1/translation") {
		t.Fatalf("channels %v, want the stretched segments' ends", rep.Channels)
	}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		if d := animrootmotion.V3len(animrootmotion.V3sub(ikcWorld(p, 4), animrootmotion.V3{1, 5, 0})); d > 1e-3 {
			t.Errorf("t=%g: B3's head %.4g from the target", at, d)
		}
	}
}

func ikcClipChannels(t *testing.T, glb []byte, clip string) []gltf.AnimationChannel {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc.Animations[animcore.FindAnimationIndex(doc, clip)].Channels
}

func TestIKChainInfluence(t *testing.T) {
	in := ikcTestGLB(t)
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball; influence=0")}})
	if len(rep.Channels) != 0 || rep.Constraints[0].FramesSolved != 0 {
		t.Fatalf("influence 0 drove %v", rep.Channels)
	}
	a, b := ikcClipChannels(t, in, "wave"), ikcClipChannels(t, out, "wave")
	if len(a) != len(b) {
		t.Fatalf("%d channels, want %d", len(b), len(a))
	}
	for i := range a {
		if a[i].TargetNode != b[i].TargetNode || a[i].Path != b[i].Path || !slices.Equal(a[i].Times, b[i].Times) || !slices.Equal(a[i].Values, b[i].Values) {
			t.Errorf("channel %d changed under influence 0", i)
		}
	}

	full, _ := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball")}})
	half, _ := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball; influence=0.5")}})
	fk := ikcPoseAt(t, in, "wave", 0.5)
	pf, ph := ikcPoseAt(t, full, "wave", 0.5), ikcPoseAt(t, half, "wave", 0.5)
	for n := 1; n <= 4; n++ {
		want := animcore.QuatSlerp64(fk.R[n], pf.R[n], 0.5).Norm()
		if d := math.Abs(want.Dot(ph.R[n])); d < 1-1e-6 {
			t.Errorf("B%d: half influence is not halfway between the clip and the solve (dot %v)", n-1, d)
		}
	}

	keyed, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball; influence=0:0,1:1")}})
	if p := ikcPoseAt(t, keyed, "wave", 0); math.Abs(p.R[2].Dot(ikcPoseAt(t, in, "wave", 0).R[2])) < 1-1e-6 {
		t.Error("keyed influence 0 at t=0 moved B1")
	}
	if p := ikcPoseAt(t, keyed, "wave", 1); animrootmotion.V3len(animrootmotion.V3sub(ikcTestTail(p), ikcWorld(p, 5))) > 1e-3 {
		t.Error("keyed influence 1 at t=1 does not reach Ball")
	}
	if rep.Constraints[0].FramesSolved != rep.Frames-1 {
		t.Errorf("framesSolved %d of %d, want all but t=0", rep.Constraints[0].FramesSolved, rep.Frames)
	}
}

func TestIKChainTwoBoneMatchesAnalytic(t *testing.T) {
	c := ikcRule(t, "tip=B3; use-tail=false; chain=2; target=1.2,2.4,0.3; pole=2,2,1; pole-angle=15")
	ana, ra := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{c}})
	dls, rd := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{c}, ForceDLS: true})
	if ra.Constraints[0].Solver != "two-bone" || rd.Constraints[0].Solver != "dls" {
		t.Fatalf("solvers %s and %s", ra.Constraints[0].Solver, rd.Constraints[0].Solver)
	}
	if ra.Constraints[0].MaxResidual > 1e-3 || rd.Constraints[0].MaxResidual > 1e-3 {
		t.Fatalf("residuals %g and %g", ra.Constraints[0].MaxResidual, rd.Constraints[0].MaxResidual)
	}
	for _, at := range ikcTimes {
		pa, pd := ikcPoseAt(t, ana, "wave", at), ikcPoseAt(t, dls, "wave", at)
		for _, n := range []int{3, 4} {
			if d := animrootmotion.V3len(animrootmotion.V3sub(ikcWorld(pa, n), ikcWorld(pd, n))); d > 1e-3 {
				t.Errorf("t=%g node %d: analytic and iterative solves %.4g apart", at, n, d)
			}
		}
	}
}

// TestIKChainTwoBoneMatchesConstraint holds a two-bone chain to the existing two_bone_ik clip constraint, which calls the same anim3d.SolveTwoBoneIK.
func TestIKChainTwoBoneMatchesConstraint(t *testing.T) {
	glb := ikcTestGLB(t, true)
	ik, _, err := animrootmotion.ApplyIKChains(glb, animrootmotion.IKChainOptions{FPS: 10, Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; use-tail=false; chain=2; target=1.2,2.4,0.3; pole=2,2,1; pole-angle=15")}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	an, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "wave", FPS: 10, Constraints: []BoneConstraint{{Type: ConstraintTwoBoneIK, Bone: "B3", TargetPos: &[3]float64{1.2, 2.4, 0.3}, PolePos: &[3]float64{2, 2, 1}, PoleAngle: 15}}})
	if err != nil {
		t.Fatal(err)
	}
	an.Name = "con"
	con, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range ikcTimes {
		pa, pc := ikcPoseAt(t, ik, "wave", at), ikcPoseAt(t, con, "con", at)
		for _, n := range []int{3, 4} {
			if d := animrootmotion.V3len(animrootmotion.V3sub(ikcWorld(pa, n), ikcWorld(pc, n))); d > 1e-4 {
				t.Errorf("t=%g node %d: ikchain and two_bone_ik %.4g apart", at, n, d)
			}
		}
	}
}

func TestIKChainRotationWeight(t *testing.T) {
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball; rotation-weight=1")}})
	if rep.Constraints[0].MaxResidual > 1e-3 {
		t.Fatalf("residual %g", rep.Constraints[0].MaxResidual)
	}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		_, tip, _ := animrootmotion.MatDecompose(p.WorldMatrix(4))
		_, ball, _ := animrootmotion.MatDecompose(p.WorldMatrix(5))
		if d := animrootmotion.V3len(animrootmotion.QuatLog64(animrootmotion.QuatMul64(ball, animrootmotion.QuatConj64(tip)))); d > 1e-3 {
			t.Errorf("t=%g: tip %.4g rad from Ball's orientation", at, d)
		}
	}
}

func TestIKChainNewClipAndPath(t *testing.T) {
	c := ikcRule(t, "tip=B3; chain=0; target=0:1,3,0|1:-1,3,0")
	out, rep := ikcRun(t, animrootmotion.IKChainOptions{NewClip: "reach", Frames: 11, FPS: 10, Constraints: []animrootmotion.IKConstraint{c}})
	if !rep.Created || rep.Frames != 11 || rep.Clip != "reach" || len(rep.Constraints[0].Bones) != 5 {
		t.Fatalf("report %+v", rep)
	}
	for _, at := range []float64{0, 0.5, 1} {
		p := ikcPoseAt(t, out, "reach", at)
		want := animrootmotion.V3{1 - 2*at, 3, 0}
		if d := animrootmotion.V3len(animrootmotion.V3sub(ikcTestTail(p), want)); d > 1e-3 {
			t.Errorf("t=%g: tail %.4g from the path", at, d)
		}
	}
	if len(ikcClipChannels(t, out, "wave")) != 2 {
		t.Error("the existing clip changed")
	}
}

func TestIKChainDeterministic(t *testing.T) {
	o := animrootmotion.IKChainOptions{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=Ball; pole=Pole; stiffness=B1 x:0.5 z:0.3; limit=B2 z:-40,40")}}
	a, _ := ikcRun(t, o)
	b, _ := ikcRun(t, o)
	if !bytes.Equal(a, b) {
		t.Error("two runs differ")
	}
}

func TestIKChainYAML(t *testing.T) {
	src := `iks:
  - name: arm
    tip: B3
    chain: 4
    target: {path: [{time: 0, point: [1, 2.5, 0]}, {time: 1, point: [0, 2.5, 1]}]}
    pole: Pole
    poleAngle: 10
    influence: [{time: 0, value: 1}, {time: 1, value: 0.5}]
    bones:
      "*": {limit: {z: [-60, 60]}}
      B1: {stiffness: {x: 0.2}, lock: [y], stretch: 0.1}
`
	cs, err := animrootmotion.ParseIKChainYAML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Name != "arm" || len(cs[0].Target.Path) != 2 || cs[0].Pole.Node != "Pole" || cs[0].Iterations != animrootmotion.IKDefaultIterations || cs[0].Bones["B1"].Stiffness.X != 0.2 {
		t.Fatalf("parsed %+v", cs)
	}
	if _, rep := ikcRun(t, animrootmotion.IKChainOptions{Constraints: cs}); rep.Constraints[0].FramesSolved == 0 {
		t.Fatal("nothing solved")
	}
	for _, bad := range []string{
		"[]",
		"- {tip: B3}",
		"- {tip: B3, target: Ball, sideways: 1}",
		"- {tip: B3, target: {node: Ball, spin: 1}}",
		"- {tip: B3, target: Ball, influence: 2}",
		"- {tip: B3, target: Ball, bones: {B1: {limit: {z: [30, -30]}}}}",
		"- {tip: B3, target: Ball, bones: {B1: {stiffness: {x: 1}}}}",
		"- {tip: B3, target: [1, 2, 3], rotationWeight: 1}",
	} {
		if _, err := animrootmotion.ParseIKChainYAML([]byte(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestIKChainErrors(t *testing.T) {
	for _, bad := range []string{
		"chain=2; target=Ball",
		"tip=B3; chain=-1; target=Ball",
		"tip=B3; target=Ball; spin=1",
		"tip=B3; target=Ball; limit=B1 w:0,1",
		"tip=B3; target=Ball; use-tail=maybe",
		"tip=B3; target=Ball; influence=0:1,0.5",
		"tip=B3",
	} {
		if _, err := animrootmotion.ParseIKChainRule(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	glb := ikcTestGLB(t)
	for _, o := range []animrootmotion.IKChainOptions{
		{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=Nope; target=Ball")}},
		{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=4; target=B1")}},
		{Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; chain=2; target=Ball; limit=B0 z:0,1")}},
		{Clip: "nope", Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; target=Ball")}},
		{NewClip: "wave", Frames: 2, FPS: 10, Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; target=Ball")}},
		{NewClip: "x", FPS: 10, Constraints: []animrootmotion.IKConstraint{ikcRule(t, "tip=B3; target=Ball")}},
	} {
		if _, _, err := animrootmotion.ApplyIKChains(glb, o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}
