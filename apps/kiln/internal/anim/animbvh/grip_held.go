package animbvh

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// PlaceHeldProp returns where the origin of a prop goes in the model space of doc's rig at rest when node, side's hand, holds it by its socket_grip node, whose model-space matrix is socket. A hand with fingers holds it in the palm, as PlaceGripProp puts it, and palm is true. A hand without them, or whose finger joints lie in a plain lump, has it through its middle: the socket's +Z from the forearm out along the hand and its +Y as near to the way the character faces, +Z, as that leaves, or up for a hand that itself points forward. ok is false when the hand has no parent joint to tell which way it points.
func PlaceHeldProp(doc *gltf.Document, node, side int, tris [][3][3]float64, socket math3d.Mat4) (place GripPlacement, palm, ok bool, err error) {
	if h, err := NewHandPose(doc); err == nil && h.Det.Hands[side].Hand == node {
		for _, fr := range h.Det.Hands[side].Fingers {
			if fr.Name != "Thumb" {
				_, place, err := PlaceGripProp(doc, side, tris, socket, DefaultGripSkin)
				return place, h.lump(&h.Det.Hands[side]) == nil, err == nil, err
			}
		}
	}
	parent := doc.Nodes[node].Parent
	if parent < 0 {
		return place, false, false, nil
	}
	at := VecOf(doc.Nodes[node].WorldMatrix.TransformPoint(math3d.Vec3{}))
	along := at.Sub(VecOf(doc.Nodes[parent].WorldMatrix.TransformPoint(math3d.Vec3{})))
	if along.Len() < 1e-6 {
		return place, false, false, nil
	}
	y, z, at := throughHand(at, along, skinProbes(doc)[node])
	inv, err := gripInverse(socket)
	if err != nil {
		return place, false, false, err
	}
	place, ok = gripPlacement(y, z, at, inv)
	if !ok {
		return place, false, false, fmt.Errorf("grip: the prop's %s node cannot be placed", GripSocket)
	}
	return place, false, true, nil
}

// throughHand is how a handle goes through a hand that points along from its wrist, covered by skin: its +Y and +Z and where its middle is.
func throughHand(wrist, along Vec, skin []Vec) (y, z, at Vec) {
	z = along.Norm()
	up := Vec{0, 0, 1}
	if math.Abs(z.Dot(up)) > 0.9 {
		up = Vec{0, 1, 0}
	}
	y = up.Sub(z.Scale(z.Dot(up))).Norm()
	if len(skin) == 0 {
		return y, z, wrist
	}
	return y, z, handMiddle(skin, wrist, y, z)
}

// lump is the skin of hr's hand and fingers when it is a plain lump, as a mannequin's ball of a hand is, whatever finger joints kiln rig -fingers put in it, and nil when it has fingers, or a mitten, to close: where those would be, the lump is about as thick as it is wide. A thumb held out beside the palm is no part of its thickness.
func (h *handPose) lump(hr *animcore.HandRig) []Vec {
	skin := slices.Clone(h.probes[hr.Hand])
	var thumb []Vec
	for _, fr := range hr.Fingers {
		for _, j := range fr.Joints {
			if fr.Name == "Thumb" {
				thumb = append(thumb, h.probes[j]...)
			} else {
				skin = append(skin, h.probes[j]...)
			}
		}
	}
	if len(skin) < 20 {
		return nil
	}
	wrist, along, across, palm := VecOf(h.Rp.RestG[hr.Hand].Pos), VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	out := make([]float64, len(skin))
	for i, p := range skin {
		out[i] = p.Sub(wrist).Dot(along)
	}
	tip := percentile(out, 0.995)
	var wide, thick []float64
	for i, p := range skin {
		if out[i] > 0.55*tip && out[i] < 0.85*tip {
			wide, thick = append(wide, p.Sub(wrist).Dot(across)), append(thick, p.Sub(wrist).Dot(palm))
		}
	}
	if len(wide) < 8 {
		return nil
	}
	span := func(v []float64) float64 { return percentile(v, 0.98) - percentile(v, 0.02) }
	if span(thick) < 0.7*span(wide) {
		return nil
	}
	return append(skin, thumb...)
}

// handMiddle is the middle of the hand skin covers, from the wrist at wrist out along z: halfway to its tip, and there halfway through it. The mean of its vertices would lie by the wrist, where a ball joint or a cuff has most of them.
func handMiddle(skin []Vec, wrist, y, z Vec) Vec {
	x := y.Cross(z)
	out := make([]float64, len(skin))
	for i, p := range skin {
		out[i] = p.Sub(wrist).Dot(z)
	}
	lo, hi := max(0, percentile(out, 0.02)), percentile(out, 0.995)
	if hi-lo < 1e-6 {
		lo = percentile(out, 0.02)
	}
	mid := (lo + hi) / 2
	var across, over []float64
	for _, half := range []float64{0.2, 0.35, 0.5, math.Inf(1)} {
		across, over = across[:0], over[:0]
		for i, p := range skin {
			if math.Abs(out[i]-mid) <= half*(hi-lo) || math.IsInf(half, 1) {
				across, over = append(across, p.Sub(wrist).Dot(x)), append(over, p.Sub(wrist).Dot(y))
			}
		}
		if len(across) >= 4 {
			break
		}
	}
	middle := func(v []float64) float64 { return (percentile(v, 0.05) + percentile(v, 0.95)) / 2 }
	return wrist.Add(z.Scale(mid)).Add(x.Scale(middle(across))).Add(y.Scale(middle(over)))
}

// gripInverse returns the inverse of a prop's socket_grip matrix without its scale, so a prop modelled in centimetres under a scaled root keeps the size it has in its file.
func gripInverse(socket math3d.Mat4) (math3d.Mat4, error) {
	if pos, rot, _, ok := socket.Decompose(); ok {
		if inv, ok := math3d.TRS(pos, rot, math3d.Vec3One()).Inverse(); ok {
			return inv, nil
		}
	}
	return math3d.Mat4{}, fmt.Errorf("grip: the prop's %s node has a sheared or singular matrix", GripSocket)
}

// gripPlacement returns where a prop's origin goes when its socket_grip node, whose inverse matrix is inv, goes to origin with its +Y along y and its +Z along z.
func gripPlacement(y, z, origin Vec, inv math3d.Mat4) (GripPlacement, bool) {
	x := y.Cross(z).Norm()
	m := math3d.Mat4FromCols(
		math3d.Vec4{X: float32(x[0]), Y: float32(x[1]), Z: float32(x[2])},
		math3d.Vec4{X: float32(y[0]), Y: float32(y[1]), Z: float32(y[2])},
		math3d.Vec4{X: float32(z[0]), Y: float32(z[1]), Z: float32(z[2])},
		math3d.Vec4{X: float32(origin[0]), Y: float32(origin[1]), Z: float32(origin[2]), W: 1},
	)
	pos, rot, scl, ok := m.Mul(inv).Decompose()
	if !ok {
		return GripPlacement{}, false
	}
	rot = rot.Norm()
	if rot.W < 0 {
		rot = math3d.Quat{X: -rot.X, Y: -rot.Y, Z: -rot.Z, W: -rot.W}
	}
	return GripPlacement{
		Translation: [3]float64{animcore.R6(float64(pos.X)), animcore.R6(float64(pos.Y)), animcore.R6(float64(pos.Z))},
		Rotation:    [4]float64{animcore.R6(float64(rot.X)), animcore.R6(float64(rot.Y)), animcore.R6(float64(rot.Z)), animcore.R6(float64(rot.W))},
		Scale:       [3]float64{animcore.R6(float64(scl.X)), animcore.R6(float64(scl.Y)), animcore.R6(float64(scl.Z))},
	}, true
}

// HeldSocket is the socket_grip a prop without one is held by: its origin, or the middle of its handle where handleFrame finds one the origin lies outside, its +Y toward the index finger, and its +Z along its blade's width, so a sword or an axe modelled facing sideways goes into the hand edge first, the bit of an axe leading. A prop that is not a long flat blade above that point keeps its own axes.
func HeldSocket(tris [][3][3]float64) math3d.Mat4 {
	if socket, ok := HandleSocket(tris); ok {
		return socket
	}
	return bladeTurn(tris)
}

// HandleSocket is HeldSocket of a prop with a handle, and ok is false where handleFrame finds none.
func HandleSocket(tris [][3][3]float64) (math3d.Mat4, bool) {
	tris = LargestPiece(tris)
	frame, ok := handleFrame(tris)
	if !ok {
		return frame, false
	}
	inv, ok := frame.Inverse()
	if !ok {
		return frame, false
	}
	moved := make([][3][3]float64, len(tris))
	for i, tri := range tris {
		for k, p := range tri {
			moved[i][k] = VecOf(inv.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}))
		}
	}
	return frame.Mul(bladeTurn(moved)), true
}

// bladeTurn turns a prop held at its origin about +Y so its blade's width, the wider side leading, lies along +Z.
func bladeTurn(tris [][3][3]float64) math3d.Mat4 {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, tri := range tris {
		for _, p := range tri {
			lo, hi = min(lo, p[1]), max(hi, p[1])
		}
	}
	if !(hi > 0) || -lo > 0.5*hi {
		return math3d.Mat4Identity()
	}
	// The blade is what lies past the guard.
	var area, xx, zz, xz float64
	for _, tri := range tris {
		if (tri[0][1]+tri[1][1]+tri[2][1])/3 < 0.35*hi {
			continue
		}
		a := VecOf(math3d.Vec3{X: float32(tri[1][0] - tri[0][0]), Y: float32(tri[1][1] - tri[0][1]), Z: float32(tri[1][2] - tri[0][2])})
		b := VecOf(math3d.Vec3{X: float32(tri[2][0] - tri[0][0]), Y: float32(tri[2][1] - tri[0][1]), Z: float32(tri[2][2] - tri[0][2])})
		w := a.Cross(b).Len()
		area += w
		for _, p := range tri {
			xx, zz, xz = xx+w*p[0]*p[0], zz+w*p[2]*p[2], xz+w*p[0]*p[2]
		}
	}
	if area == 0 {
		return math3d.Mat4Identity()
	}
	turn := 0.5 * math.Atan2(2*xz, zz-xx)
	mean, diff := (xx+zz)/2, math.Hypot((xx-zz)/2, xz)
	if mean-diff > 0.25*(mean+diff) {
		return math3d.Mat4Identity()
	}
	if q := math.Round(turn/(math.Pi/2)) * math.Pi / 2; math.Abs(turn-q) < 0.05 {
		turn = q
	}
	// The wider side leads: the bit of an axe, either edge of a sword.
	s, c := math.Sincos(turn)
	var front, back float64
	for _, tri := range tris {
		for _, p := range tri {
			d := p[0]*s + p[2]*c
			front, back = max(front, d), max(back, -d)
		}
	}
	if front+back > 0.6*(hi-lo) {
		return math3d.Mat4Identity()
	}
	if back > 1.3*front {
		turn += math.Pi
	}
	return math3d.RotateY(float32(turn))
}
