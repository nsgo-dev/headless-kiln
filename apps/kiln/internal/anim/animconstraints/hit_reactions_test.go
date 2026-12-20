package animconstraints

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// hitClip is a generated hit reaction clip on the VRM test rig, with its key frames' local transforms.
type hitClip struct {
	rep    animcore.GaitReport
	rp     *animclipedit.RigPose
	frames [][]math3d.Transform
	times  []float32
}

func genHit(t *testing.T, o animcore.GaitOptions) hitClip {
	t.Helper()
	doc := vrmRig(t)
	if o.FPS == 0 {
		o.FPS = 30
	}
	an, rep, err := animbvh.Gait(doc, o)
	if err != nil {
		t.Fatalf("%+v: %v", o, err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := animbvh.ClipFrames(rp, an)
	if err != nil {
		t.Fatal(err)
	}
	return hitClip{rep: rep, rp: rp, frames: frames, times: an.Times}
}

// TestHitReactionPoseGoldens holds the hit reactions to testdata/golden/hit_reactions.pose.json within goldenTol on every architecture; the front hit's entry was written before the directions existed, so it pins the default hit unchanged.
func TestHitReactionPoseGoldens(t *testing.T) {
	path := filepath.Join("testdata", "golden", "hit_reactions.pose.json")
	var got []poseGolden
	for _, c := range []struct {
		name string
		o    animcore.GaitOptions
	}{
		{"hit", animcore.GaitOptions{Kind: animcore.GaitHit}},
		{"hit_back", animcore.GaitOptions{Kind: animcore.GaitHit, Dir: "back"}},
		{"hit_left", animcore.GaitOptions{Kind: animcore.GaitHit, Dir: "left"}},
		{"stagger", animcore.GaitOptions{Kind: animbvh.GaitStagger}},
		{"stagger_right", animcore.GaitOptions{Kind: animbvh.GaitStagger, Dir: "right"}},
		{"knockdown", animcore.GaitOptions{Kind: animbvh.GaitKnockdown}},
		{"knockdown_back", animcore.GaitOptions{Kind: animbvh.GaitKnockdown, Dir: "back"}},
		{"getup", animcore.GaitOptions{Kind: animbvh.GaitGetup}},
		{"getup_back", animcore.GaitOptions{Kind: animbvh.GaitGetup, Dir: "back"}},
		{"stun", animcore.GaitOptions{Kind: animbvh.GaitStun}},
	} {
		r := genHit(t, c.o)
		g := poseGolden{Scene: "vrmRig", Cutscene: c.name}
		n := len(r.frames)
		for _, f := range []int{0, n / 6, n / 3, n / 2, 2 * n / 3, n - 1} {
			gl := r.rp.Globals(r.frames[f])
			p := poseAt{T: animcore.R6(float64(r.times[f]))}
			for j, w := range gl {
				q := w.Rot
				if q.W < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				p.Nodes = append(p.Nodes, nodePose{ID: r.rp.Rig.BoneName(j), Pos: [3]float32{w.Pos.X, w.Pos.Y, w.Pos.Z}, Rot: [4]float32{q.X + 0, q.Y + 0, q.Z + 0, q.W + 0}, Scale: [3]float32{w.Scale.X, w.Scale.Y, w.Scale.Z}})
			}
			g.Poses = append(g.Poses, p)
		}
		got = append(got, g)
	}
	if *update {
		var b strings.Builder
		b.WriteString("[\n")
		for i, g := range got {
			b.Write(encodeGolden(t, g))
			if i < len(got)-1 {
				b.WriteString(",\n")
			}
		}
		b.WriteString("]\n")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/anim/animconstraints -run TestHitReactionPoseGoldens -update)", err)
	}
	var want []poseGolden
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(got) {
		t.Fatalf("%s holds %d clips, want %d", path, len(want), len(got))
	}
	for i := range got {
		if bad := comparePoses(got[i], want[i], goldenTol); len(bad) > 0 {
			t.Errorf("%s: %d differences from %s beyond %g (rerun with -update if the change is intended):\n%s", got[i].Cutscene, len(bad), path, goldenTol, strings.Join(bad, "\n"))
		}
	}
}

// pushOf is the way a blow from dir pushes the body, along X and Z.
func pushOf(dir string) (float32, float32) {
	switch dir {
	case "back":
		return 0, 1
	case "left":
		return -1, 0
	case "right":
		return 1, 0
	}
	return 0, -1
}

// frameAt is the frame of c nearest t seconds.
func (c hitClip) frameAt(t float64) int {
	return min(len(c.frames)-1, int(math.Round(t*30)))
}

// assertPlanted fails when a foot of c slides along the ground: over every run of frames it spends on the ground, at its rest height, it holds still, and on each footstep event naming it it is on the ground.
func assertPlanted(t *testing.T, name string, c hitClip) {
	t.Helper()
	if c.rep.PlantError > 1e-5 {
		t.Errorf("%s: plant error %g, want <= 1e-5", name, c.rep.PlantError)
	}
	for _, foot := range []string{"LeftFoot", "RightFoot"} {
		j := boneOf(t, c.rp, foot)
		restY := c.rp.RestG[j].Pos.Y
		var prev *math3d.Vec3
		for f, fr := range c.frames {
			p := c.rp.Globals(fr)[j].Pos
			if math.Abs(float64(p.Y-restY)) > 1e-4 {
				prev = nil
				continue
			}
			if prev != nil && math.Hypot(float64(p.X-prev.X), float64(p.Z-prev.Z)) > 1e-4 {
				t.Errorf("%s: %s slides %v -> %v on the ground at frame %d", name, foot, *prev, p, f)
			}
			prev = &p
		}
		for _, ev := range c.rep.Events {
			if ev.Name != "footstep" || !strings.EqualFold(ev.Payload+"Foot", foot) {
				continue
			}
			if p := c.rp.Globals(c.frames[c.frameAt(ev.Time)])[j].Pos; math.Abs(float64(p.Y-restY)) > 1e-4 {
				t.Errorf("%s: %s is %.4f m off the ground at its footstep at %.4g s", name, foot, p.Y-restY, ev.Time)
			}
		}
	}
}

// assertSame fails when any joint of pose a differs from pose b, shifted by off, by more than tol in position or quaternion component.
func assertSame(t *testing.T, name string, rp *animclipedit.RigPose, a, b []math3d.Transform, off math3d.Vec3, tol float64) {
	t.Helper()
	ga, gb := rp.Globals(a), rp.Globals(b)
	for j := range ga {
		pa, pb := ga[j].Pos, gb[j].Pos.Add(off)
		qa, qb := ga[j].Rot, gb[j].Rot
		if qa.X*qb.X+qa.Y*qb.Y+qa.Z*qb.Z+qa.W*qb.W < 0 {
			qb = math3d.Quat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
		}
		d := max(math.Abs(float64(pa.X-pb.X)), math.Abs(float64(pa.Y-pb.Y)), math.Abs(float64(pa.Z-pb.Z)))
		r := max(math.Abs(float64(qa.X-qb.X)), math.Abs(float64(qa.Y-qb.Y)), math.Abs(float64(qa.Z-qb.Z)), math.Abs(float64(qa.W-qb.W)))
		if d > tol || r > tol {
			t.Errorf("%s: %s differs by %.2g m, %.2g in rotation", name, rp.Rig.BoneName(j), d, r)
		}
	}
}

// TestHitDirections recoils each hit away from its blow, the head and chest moving along the push, steps to catch any blow but one from the front, and returns to the standing pose it started from.
func TestHitDirections(t *testing.T) {
	for _, dir := range animbvh.HitDirs {
		c := genHit(t, animcore.GaitOptions{Kind: animcore.GaitHit, Dir: dir})
		if c.rep.Dir != dir {
			t.Errorf("hit %s: report dir %q", dir, c.rep.Dir)
		}
		ux, uz := pushOf(dir)
		peak := c.frameAt(0.14 * c.rep.Duration)
		for _, bone := range []string{"Head", "UpperChest"} {
			j := boneOf(t, c.rp, bone)
			d := c.rp.Globals(c.frames[peak])[j].Pos.Sub(c.rp.Globals(c.frames[0])[j].Pos)
			if along, across := d.X*ux+d.Z*uz, d.X*uz-d.Z*ux; along < 0.04 || math.Abs(float64(across)) > 0.5*float64(along) {
				t.Errorf("hit %s: %s moves %v at frame %d, want at least 4 cm along the push (%g, %g)", dir, bone, d, peak, ux, uz)
			}
		}
		steps := 0
		for _, ev := range c.rep.Events {
			if ev.Name == "footstep" {
				steps++
			}
		}
		if want := map[bool]int{true: 0, false: 2}[dir == "front"]; steps != want {
			t.Errorf("hit %s: %d footsteps %+v, want %d", dir, steps, c.rep.Events, want)
		}
		assertPlanted(t, "hit "+dir, c)
		assertSame(t, "hit "+dir+" end", c.rp, c.frames[len(c.frames)-1], c.frames[0], math3d.Vec3{}, 1e-4)
	}
}

// TestStagger stumbles two or three steps away from the blow with the feet planted between them, travelling -distance as root motion and ending standing where the feet stop; -in-place stays put.
func TestStagger(t *testing.T) {
	for _, dir := range animbvh.HitDirs {
		c := genHit(t, animcore.GaitOptions{Kind: animbvh.GaitStagger, Dir: dir})
		ux, uz := pushOf(dir)
		want := 3
		if ux != 0 {
			want = 2
		}
		if len(c.rep.Events) != want || c.rep.Distance < 0.3 {
			t.Fatalf("stagger %s: events %+v distance %g, want %d footsteps and a distance", dir, c.rep.Events, c.rep.Distance, want)
		}
		assertPlanted(t, "stagger "+dir, c)
		D := float32(c.rep.Distance)
		assertSame(t, "stagger "+dir+" end", c.rp, c.frames[len(c.frames)-1], c.frames[0], math3d.Vec3{X: D * ux, Z: D * uz}, 1e-3)
		head := boneOf(t, c.rp, "Head")
		hips := boneOf(t, c.rp, "Hips")
		f := c.frameAt(0.16 * c.rep.Duration)
		g := c.rp.Globals(c.frames[f])
		if d := g[head].Pos.Sub(g[hips].Pos).Sub(c.rp.RestG[head].Pos.Sub(c.rp.RestG[hips].Pos)); d.X*ux+d.Z*uz < 0.04 {
			t.Errorf("stagger %s: head leans %v off the hips at frame %d, want along the push", dir, d, f)
		}
		ip := genHit(t, animcore.GaitOptions{Kind: animbvh.GaitStagger, Dir: dir, InPlace: true})
		if !ip.rep.InPlace || ip.rep.Distance != 0 {
			t.Errorf("stagger %s -in-place report %+v", dir, ip.rep)
		}
		assertSame(t, "stagger "+dir+" in place end", ip.rp, ip.frames[len(ip.frames)-1], ip.frames[0], math3d.Vec3{}, 1e-4)
	}
}

// TestKnockdownGetup falls away from each blow, on the back or, from behind, on the face, ends with the hips on the ground after travelling -distance, and the getup for the same -dir starts on its last frame and stands back up.
func TestKnockdownGetup(t *testing.T) {
	stand := genHit(t, animcore.GaitOptions{Kind: animcore.GaitHit})
	for _, dir := range animbvh.HitDirs {
		for _, inPlace := range []bool{false, true} {
			name := "knockdown " + dir
			if inPlace {
				name += " in place"
			}
			kd := genHit(t, animcore.GaitOptions{Kind: animbvh.GaitKnockdown, Dir: dir, InPlace: inPlace})
			if len(kd.rep.Events) != 2 || kd.rep.Events[0].Name != "footstep" || kd.rep.Events[1].Name != "fall_impact" {
				t.Fatalf("%s: events %+v, want a footstep and fall_impact", name, kd.rep.Events)
			}
			assertPlanted(t, name, kd)
			ux, uz := pushOf(dir)
			D := float32(kd.rep.Distance)
			if inPlace != (D == 0) || kd.rep.InPlace != inPlace {
				t.Errorf("%s: distance %g in place %v", name, D, kd.rep.InPlace)
			}
			hips, head := boneOf(t, kd.rp, "Hips"), boneOf(t, kd.rp, "Head")
			start, end := kd.rp.Globals(kd.frames[0]), kd.rp.Globals(kd.frames[len(kd.frames)-1])
			if end[hips].Pos.Y > 0.2 || end[head].Pos.Y > 0.25 {
				t.Errorf("%s: ends with the hips %.3f m and the head %.3f m up, want both on the ground", name, end[hips].Pos.Y, end[head].Pos.Y)
			}
			// On the back the head lies behind the hips, on the face ahead of them.
			if faceDown := dir == "back"; (end[head].Pos.Z > end[hips].Pos.Z) != faceDown {
				t.Errorf("%s: head at Z %.3f, hips at %.3f, want the body lying face %s", name, end[head].Pos.Z, end[hips].Pos.Z, map[bool]string{true: "down", false: "up"}[faceDown])
			}
			if ux != 0 && !inPlace && (end[hips].Pos.X-start[hips].Pos.X)*ux < 0.8*D {
				t.Errorf("%s: hips travel %.3f m along X, want about %.3f m along the push", name, end[hips].Pos.X-start[hips].Pos.X, D*ux)
			}
			gu := genHit(t, animcore.GaitOptions{Kind: animbvh.GaitGetup, Dir: dir})
			assertPlanted(t, "getup "+dir, gu)
			assertSame(t, name+" to getup", kd.rp, kd.frames[len(kd.frames)-1], gu.frames[0], math3d.Vec3{X: D * ux, Z: D * uz}, 1e-4)
			assertSame(t, "getup "+dir+" end", gu.rp, gu.frames[len(gu.frames)-1], stand.frames[0], math3d.Vec3{}, 1e-3)
		}
	}
}

// TestStun loops on the spot: its last frame is its first, the feet never leave the ground and the head sways.
func TestStun(t *testing.T) {
	c := genHit(t, animcore.GaitOptions{Kind: animbvh.GaitStun})
	if len(c.rep.Events) != 0 {
		t.Errorf("stun events %+v, want none", c.rep.Events)
	}
	assertSame(t, "stun seam", c.rp, c.frames[len(c.frames)-1], c.frames[0], math3d.Vec3{}, 1e-4)
	assertPlanted(t, "stun", c)
	head := boneOf(t, c.rp, "Head")
	h0 := c.rp.Globals(c.frames[0])[head].Pos
	sway := 0.0
	for _, fr := range c.frames {
		sway = max(sway, float64(c.rp.Globals(fr)[head].Pos.Sub(h0).Len()))
	}
	if sway < 0.02 {
		t.Errorf("stun head sways %.4f m, want at least 2 cm", sway)
	}
	for _, f := range []string{"LeftFoot", "RightFoot"} {
		j := boneOf(t, c.rp, f)
		for i, fr := range c.frames {
			if p := c.rp.Globals(fr)[j].Pos; !p.ApproxEqual(c.rp.RestG[j].Pos, 1e-4) {
				t.Fatalf("stun frame %d: %s at %v, want rest %v", i, f, p, c.rp.RestG[j].Pos)
			}
		}
	}
}

// TestHitReactionsAboveGround keeps every leg joint, the head and the hands of each hit reaction, in every direction, travelling and in place, above the ground on every frame, within groundSlack of the joint sitting inside the skin that touches it.
func TestHitReactionsAboveGround(t *testing.T) {
	const groundSlack = 0.02
	joints := []string{"Head", "LeftHand", "RightHand"}
	for _, side := range []string{"Left", "Right"} {
		joints = append(joints, side+"UpperLeg", side+"LowerLeg", side+"Foot", side+"Toes")
	}
	for _, kind := range []string{animcore.GaitHit, animbvh.GaitStagger, animbvh.GaitKnockdown, animbvh.GaitGetup, animbvh.GaitStun} {
		for _, dir := range animbvh.HitDirs {
			for _, inPlace := range []bool{false, true} {
				if inPlace && kind != animbvh.GaitStagger && kind != animbvh.GaitKnockdown {
					continue
				}
				c := genHit(t, animcore.GaitOptions{Kind: kind, Dir: dir, InPlace: inPlace})
				for _, name := range joints {
					j := boneOf(t, c.rp, name)
					low, at := float32(math.Inf(1)), 0
					for f, fr := range c.frames {
						if y := c.rp.Globals(fr)[j].Pos.Y; y < low {
							low, at = y, f
						}
					}
					if low < -groundSlack {
						t.Errorf("%s -dir %s in place %v: %s %.3f m below the ground at frame %d", kind, dir, inPlace, name, -low, at)
					}
				}
				if kind == animbvh.GaitStun {
					break
				}
			}
			if kind == animbvh.GaitStun {
				break
			}
		}
	}
}
