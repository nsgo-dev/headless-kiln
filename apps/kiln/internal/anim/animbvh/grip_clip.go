package animbvh

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// closeFingers closes the fingers of every hand of g round what it holds, for the whole clip: a hand with finger joints and a weapon or a prop with a socket_grip node hanging from it, and the other hand of a weapon held in both, whose fingers close as far as the first's. A hand whose fingers reach nothing keeps the clip's own.
func closeFingers(doc *gltf.Document, g *gaitPose, held [2]*heldWeapon) {
	for i := range g.det.Hands {
		h := g.det.Hands[i]
		if h.Hand < 0 || h.Lower < 0 || len(h.Fingers) == 0 {
			continue
		}
		tris := heldTriangles(doc, g, h.Hand, held[i])
		if len(tris) == 0 {
			continue
		}
		_, fingers, ok := heldPose(doc, i, tris)
		if !ok {
			continue
		}
		g.det.Grip[i] = turnsOf(g.rp, &h, fingers)
		if o := g.det.Hands[1-i]; held[1-i] == nil && len(o.Fingers) > 0 && g.bothHands() {
			g.det.Grip[1-i] = turnsOf(g.rp, &o, fingers)
		}
	}
}

// heldPose is the pose of the fingers of side's hand of doc closed round tris, and how far each curls; ok is false for a hand without finger joints and for one fewer than two of whose fingers reach the prop.
func heldPose(doc *gltf.Document, side int, tris [][3][3]float64) (pose *scenelod.PoseAsset, fingers []GripFinger, ok bool) {
	if len(tris) == 0 {
		return nil, nil, false
	}
	pose, rep, err := HandPose(doc, GripOptions{Hands: []int{side}, Prop: tris, Skin: DefaultGripSkin, Name: "held"})
	if err != nil {
		return nil, nil, false
	}
	touching := 0
	for _, f := range rep.Hands[0].Fingers {
		if f.Contact && f.Finger != "Thumb" {
			touching++
		}
	}
	return pose, rep.Hands[0].Fingers, touching >= 2
}

// HeldFingers is the pose of the finger joints of side's hand of doc, 0 the left and 1 the right, closed round tris, what it holds; ok is false for a hand that cannot hold it, without finger joints or out of their reach.
func HeldFingers(doc *gltf.Document, side int, tris [][3][3]float64) (*scenelod.PoseAsset, bool) {
	pose, _, ok := heldPose(doc, side, tris)
	return pose, ok
}

// turnsOf is how far each finger joint of h turns from rest, curled as fingers says.
func turnsOf(rp *animclipedit.RigPose, h *animcore.HandRig, fingers []GripFinger) map[int]math3d.Quat {
	out := map[int]math3d.Quat{}
	for _, fr := range h.Fingers {
		k := slices.IndexFunc(fingers, func(f GripFinger) bool { return f.Finger == fr.Name })
		if k < 0 {
			continue
		}
		for n, q := range fingerTurns(rp, h, fr, fingers[k]) {
			out[fr.Joints[n]] = q
		}
	}
	return out
}

// bothHands reports whether both hands of the clip are on one weapon.
func (g *gaitPose) bothHands() bool {
	if g.Act != nil && g.Act.strike != nil {
		s := g.Act.strike
		return s.hasOff && (s.weapon.kind == WeaponTwoHand || s.weapon.kind == WeaponSpear)
	}
	return slices.ContainsFunc(g.carries, func(c *carry) bool { return c.two != nil })
}

// heldTriangles are the triangles of what hangs from the hand joint: its weapon, or else the children that carry a socket_grip node.
func heldTriangles(doc *gltf.Document, g *gaitPose, hand int, w *heldWeapon) [][3][3]float64 {
	if w != nil {
		if w.prim >= 0 {
			return nil
		}
		tris, _ := PropTriangles(doc, w.node)
		return tris
	}
	for ni := range doc.Nodes {
		if doc.Nodes[ni].Parent != hand {
			continue
		}
		if tris, socket := PropTriangles(doc, ni); socket != nil {
			return tris
		}
	}
	return nil
}

// HeldLine is a stretch of a long prop in a hand, such as a sword's blade or a spear's shaft: a line from A to B in the hand joint's frame and how far the prop's bulk stands off it, in metres.
type HeldLine struct {
	Name   string
	A, B   math3d.Vec3
	Radius float64
}

// HeldLines returns the blade of the weapon or other long prop in the hand joint of the arm upper, lower, hand of doc's rig, from its guard to its tip, and what of its shaft runs on behind the hand; none for an empty hand or one that holds something broad.
func HeldLines(doc *gltf.Document, rp *animclipedit.RigPose, upper, lower, hand int) []HeldLine {
	arm := animcore.GaitArm{Upper: upper, Lower: lower, Hand: hand, Shoulder: -1, Length: float64(rp.RestG[lower].Pos.Sub(rp.RestG[upper].Pos).Len() + rp.RestG[hand].Pos.Sub(rp.RestG[lower].Pos).Len())}
	w := findHeldWeapon(doc, rp, arm)
	if w == nil {
		return nil
	}
	// The weapon is measured without the armature's scale, which the pose has.
	own := rp.RestG[hand].Inverse()
	free := unscaled(rp.RestG[hand])
	at := func(d float64) math3d.Vec3 {
		return own.TransformPoint(free.TransformPoint(w.grip.Add(w.blade.Scale(float32(d)))))
	}
	thick := 0.15 * w.halfWide
	if tris, _ := PropTriangles(doc, w.node); w.prim < 0 && len(tris) > 0 {
		a, b := free.TransformPoint(w.grip), free.TransformPoint(w.grip.Add(w.blade.Scale(float32(w.length))))
		var d []float64
		for _, tri := range tris {
			for _, p := range tri {
				d = append(d, segDist(tvec(p[0], p[1], p[2]), a, b))
			}
		}
		thick = percentile(d, 0.5)
	}
	out := []HeldLine{{Name: w.name, A: at(0.15 * w.length), B: at(w.length), Radius: thick}}
	if behind := 0.25 * arm.Length; w.back > behind {
		out = append(out, HeldLine{Name: w.name, A: at(-behind), B: at(-w.back), Radius: thick})
	}
	return out
}
