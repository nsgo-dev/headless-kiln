package animbvh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// How a relaxed arm hangs, in degrees from straight down: the upper arm at least hangMin out, and at most hangMax on a model whose arms were built farther out than that. The forearm hangs up to hangKink closer to straight down than the upper arm, as an elbow lets it, so a stout body does not hold its hands far from its sides.
const (
	hangMin = 8.0
	// hangStill is hangMin for an arm at rest.
	hangStill = 5.0
	hangMax   = 60.0
	hangKink  = 22.0
)

// armPoint is a point of an arm's skin at rest, fore when it moves with the forearm or the hand and hand when with the hand.
type armPoint struct {
	at         math3d.Vec3
	fore, hand bool
}

// sideField is how far the body reaches out to one side, by height and depth: the farthest its triangles go out in each cell of a grid seen from that side.
type sideField struct {
	cell       float64
	y0, z0     float64
	rows, cols int
	out        []float32
}

func (f *sideField) at(y, z float64) float64 {
	r, c := int(math.Floor((y-f.y0)/f.cell)), int(math.Floor((z-f.z0)/f.cell))
	if r < 0 || r >= f.rows || c < 0 || c >= f.cols {
		return math.Inf(-1)
	}
	return float64(f.out[r*f.cols+c])
}

// newSideField draws tris, each three corners of the body, as seen from side.
func newSideField(tris [][3]math3d.Vec3, side, cell float64) *sideField {
	f := &sideField{cell: cell}
	if len(tris) == 0 {
		return f
	}
	lo, hi := tris[0][0], tris[0][0]
	for _, t := range tris {
		for _, p := range t {
			lo, hi = math3d.Vec3{Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}, math3d.Vec3{Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
	}
	f.y0, f.z0 = float64(lo.Y), float64(lo.Z)
	f.rows, f.cols = int((float64(hi.Y)-f.y0)/cell)+1, int((float64(hi.Z)-f.z0)/cell)+1
	if f.rows > 4096 || f.cols > 4096 {
		return &sideField{cell: cell}
	}
	f.out = make([]float32, f.rows*f.cols)
	for i := range f.out {
		f.out[i] = float32(math.Inf(-1))
	}
	put := func(y, z, x float64) {
		r, c := min(f.rows-1, max(0, int((y-f.y0)/cell))), min(f.cols-1, max(0, int((z-f.z0)/cell)))
		f.out[r*f.cols+c] = max(f.out[r*f.cols+c], float32(x))
	}
	for _, t := range tris {
		var y, z, x [3]float64
		for k, p := range t {
			y[k], z[k], x[k] = float64(p.Y), float64(p.Z), side*float64(p.X)
			put(y[k], z[k], x[k])
		}
		area := (y[1]-y[0])*(z[2]-z[0]) - (y[2]-y[0])*(z[1]-z[0])
		if math.Abs(area) < 1e-12 {
			continue
		}
		r0, r1 := int((min(y[0], y[1], y[2])-f.y0)/cell), int((max(y[0], y[1], y[2])-f.y0)/cell)
		c0, c1 := int((min(z[0], z[1], z[2])-f.z0)/cell), int((max(z[0], z[1], z[2])-f.z0)/cell)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				cy, cz := f.y0+(float64(r)+0.5)*cell, f.z0+(float64(c)+0.5)*cell
				u := ((cy-y[0])*(z[2]-z[0]) - (y[2]-y[0])*(cz-z[0])) / area
				v := ((y[1]-y[0])*(cz-z[0]) - (cy-y[0])*(z[1]-z[0])) / area
				if u >= 0 && v >= 0 && u+v <= 1 {
					put(cy, cz, x[0]+u*(x[1]-x[0])+v*(x[2]-x[0]))
				}
			}
		}
	}
	return f
}

// restParts splits the skin and everything hung from the bones of doc, at rest, into the body's triangles and each arm's points, by arm. Hair, which gives way, is part of the body only with hair, and what skip reports is left out, by node and primitive: a weapon, which its hand carries clear of the body.
func restParts(doc *gltf.Document, rp *animclipedit.RigPose, arms []animcore.GaitArm, hair bool, skip func(node, prim int) bool) (body [][3]math3d.Vec3, points [][]armPoint) {
	const (
		partBody = -1
		partNone = -2
	)
	points = make([][]armPoint, len(arms))
	soft := map[int]bool{}
	for _, chain := range RigChains(rp.Rig) {
		if chain.kind != "Skirt" && !hair {
			for _, j := range chain.Joints {
				soft[j] = true
			}
		}
	}
	// part is the arm joint j moves with, and whether it is past the elbow and past the wrist.
	part := func(j int) (arm int, fore, hand bool) {
		if soft[j] {
			return partNone, false, false
		}
		for i, a := range arms {
			fore, hand := false, false
			for p := j; p >= 0; p = rp.Parents[p] {
				hand = hand || p == a.Hand
				if p == a.Lower || p == a.Hand {
					fore = true
				}
				if p == a.Upper {
					return i, fore, hand
				}
				if p == a.Shoulder {
					// The collar and the shoulder's cap turn with neither.
					return partNone, false, false
				}
			}
		}
		return partBody, false, false
	}
	add := func(prim *gltf.Primitive, at func(v int) (math3d.Vec3, int, bool)) {
		if prim.Mode != gltf.ModeTriangles {
			return
		}
		pos := make([]math3d.Vec3, len(prim.Positions))
		of := make([]int, len(prim.Positions))
		for v := range prim.Positions {
			p, j, ok := at(v)
			pos[v], of[v] = p, partNone
			if !ok {
				continue
			}
			i, fore, hand := part(j)
			of[v] = i
			if i < 0 {
				continue
			}
			a := arms[i]
			if !fore && a.Lower >= 0 {
				// By the shoulder an arm always lies against the body.
				bone := rp.RestG[a.Lower].Pos.Sub(rp.RestG[a.Upper].Pos)
				if along := float64(p.Sub(rp.RestG[a.Upper].Pos).Dot(bone)); along < 0.5*float64(bone.LenSq()) {
					continue
				}
			}
			points[i] = append(points[i], armPoint{p, fore, hand})
		}
		corner := func(k int) int {
			if prim.Indices == nil {
				return k
			}
			return int(prim.Indices[k])
		}
		n := len(prim.Indices)
		if prim.Indices == nil {
			n = len(prim.Positions)
		}
		for k := 0; k+2 < n; k += 3 {
			a, b, c := corner(k), corner(k+1), corner(k+2)
			if max(a, b, c) < len(of) && of[a] == partBody && of[b] == partBody && of[c] == partBody {
				body = append(body, [3]math3d.Vec3{pos[a], pos[b], pos[c]})
			}
		}
	}
	joint := map[int]int{}
	for ni := range doc.Nodes {
		if j, ok := rp.Rig.BoneIndex(doc.Nodes[ni].Name); ok {
			joint[ni] = j
		}
	}
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
			continue
		}
		if n.Skin < 0 {
			j := -1
			for p := ni; p >= 0 && j < 0; p = doc.Nodes[p].Parent {
				if k, ok := joint[p]; ok {
					j = k
				}
			}
			if j < 0 {
				continue
			}
			for pi := range doc.Meshes[n.Mesh].Primitives {
				prim := &doc.Meshes[n.Mesh].Primitives[pi]
				if skip(ni, pi) {
					continue
				}
				add(prim, func(v int) (math3d.Vec3, int, bool) {
					return n.WorldMatrix.TransformPoint(prim.Positions[v]), j, true
				})
			}
			continue
		}
		if n.Skin >= len(doc.Skins) {
			continue
		}
		sk := &doc.Skins[n.Skin]
		mats := make([]math3d.Mat4, len(sk.Joints))
		for i, at := range sk.Joints {
			ibm := math3d.Mat4Identity()
			if i < len(sk.InverseBindMatrices) {
				ibm = sk.InverseBindMatrices[i]
			}
			mats[i] = doc.Nodes[at].WorldMatrix.Mul(ibm)
		}
		for pi := range doc.Meshes[n.Mesh].Primitives {
			prim := &doc.Meshes[n.Mesh].Primitives[pi]
			if skip(ni, pi) || len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
				continue
			}
			add(prim, func(v int) (math3d.Vec3, int, bool) {
				js, ws := prim.Joints0[v], prim.Weights0[v]
				w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				var at math3d.Vec3
				best, sum := -1, float32(0)
				for k := range 4 {
					if w[k] > 0 && int(js[k]) < len(mats) {
						at = at.Add(mats[js[k]].TransformPoint(prim.Positions[v]).Scale(w[k]))
						sum += w[k]
						if best < 0 || w[k] > w[best] {
							best = k
						}
					}
				}
				if best < 0 {
					return at, 0, false
				}
				j, ok := joint[sk.Joints[js[best]]]
				return at.Scale(1 / sum), j, ok
			})
		}
	}
	return body, points
}

// tiltOut is how far in degrees d leans out to side from straight down.
func tiltOut(d math3d.Vec3, side float64) float64 {
	return math.Atan2(side*float64(d.X), -float64(d.Y)) * 180 / math.Pi
}

// hangEven is how many degrees apart the two arms may come out and still hang alike: a skeleton a few millimetres off the middle of its body, or an uneven scan, parts them by this much, and a bag or a scabbard on one hip by more.
const hangEven = 5.0

// armHang is how one arm hangs: its upper arm and its forearm in degrees out from straight down, the upper arm at most most. pose sets the arm so, and is nil for an arm without a place to hang.
type armHang struct {
	tilt, fore, most float64
	pose             func(tilt, fore float64)
}

// relaxArms sets how each arm hangs at ease: brought down from the T-pose or A-pose it was modelled in until it hangs beside the body, as close as the body and what it wears let it through a stride, and never farther out than it was built. Arms that come out nearly alike hang alike, both like the wider one. S is the leg length.
func relaxArms(doc *gltf.Document, rp *animclipedit.RigPose, arms []animcore.GaitArm, S float64, still bool, skip func(node, prim int) bool) {
	body, points := restParts(doc, rp, arms, false, skip)
	deg := math.Pi / 180
	margin, closest, swings := 0.025*S, hangMin, []float64{-18, 0, 18}
	if still {
		// An arm at rest all but touches the body, and above the elbow lies pressed against it.
		margin, closest, swings = 0.008*S, hangStill, []float64{0}
	}
	for _, chain := range RigChains(rp.Rig) {
		if chain.kind == "Skirt" {
			// Cloth swings.
			margin = 0.05 * S
			break
		}
	}
	hangs := make([]armHang, len(arms))
	for i := range arms {
		a := &arms[i]
		aim := a.Lower
		if aim < 0 {
			aim = a.Hand
		}
		if aim < 0 {
			continue
		}
		shoulder, elbow := rp.RestG[a.Upper].Pos, rp.RestG[aim].Pos
		dir := elbow.Sub(shoulder)
		if dir.LenSq() < 1e-12 {
			continue
		}
		built := math.Acos(min(1, max(-1, -float64(dir.Norm().Y)))) / deg
		if built <= closest {
			continue
		}
		field := newSideField(body, a.Side, 0.02*S)
		// press is how deep the upper arm gives way to the body, by how thick it is.
		press, above := 0.0, 0
		for _, p := range points[i] {
			if !p.fore {
				at := p.at.Sub(shoulder)
				press += 0.4 * float64(at.Sub(dir.Scale(at.Dot(dir)/dir.LenSq())).Len())
				above++
			}
		}
		press /= float64(max(above, 1))
		hang := func(tilt float64) math3d.Quat {
			return animcore.QuatFromTo(dir, math3d.Vec3{X: float32(a.Side * math.Sin(tilt*deg)), Y: float32(-math.Cos(tilt * deg))})
		}
		// clear reports whether the arm so hung keeps off the body as it swings, looking at the forearm or the upper arm; a few points, such as a buckle's, may come nearer.
		clear := func(h, kink math3d.Quat, fore bool) bool {
			if len(field.out) == 0 {
				return true
			}
			total, near, margin := 0, 0, margin
			if still && !fore {
				margin = -press
			}
			bend := h.Inverse().Mul(animcore.RotX(-14 * deg)).Mul(kink).Mul(h)
			for _, swing := range swings {
				q := animcore.RotX(swing * deg).Mul(h)
				for _, p := range points[i] {
					if p.fore != fore {
						continue
					}
					at := p.at
					if fore && a.Lower >= 0 {
						at = elbow.Add(bend.RotateVec3(at.Sub(elbow)))
					}
					at = shoulder.Add(q.RotateVec3(at.Sub(shoulder)))
					total++
					if a.Side*float64(at.X)-field.at(float64(at.Y), float64(at.Z)) < margin {
						near++
					}
				}
			}
			return near*60 <= total
		}
		most := min(built, hangMax)
		if built > 55 {
			a.Hang = hang(most)
		}
		// When nothing closer clears, an A-pose arm keeps the angle it was modelled at, beside the body it was modelled on.
	search:
		for tilt := closest; tilt <= most; tilt++ {
			h := hang(tilt)
			if !clear(h, math3d.QuatIdentity(), false) {
				continue
			}
			if a.Lower < 0 || a.Hand < 0 {
				hangs[i] = armHang{tilt, tilt, most, func(tilt, _ float64) { a.Hang = hang(tilt) }}
				break
			}
			kinked := func(h math3d.Quat, fore float64) math3d.Quat {
				turn := fore - tiltOut(h.RotateVec3(rp.RestG[a.Hand].Pos.Sub(elbow)), a.Side)
				if math.Abs(turn) <= 0.5 {
					return math3d.QuatIdentity()
				}
				return animcore.RotZ(a.Side * turn * deg)
			}
			kink := hangKink
			if still {
				kink = hangKink / 2
			}
			for fore := max(closest, tilt-kink); fore <= tilt+8; fore++ {
				if clear(h, kinked(h, fore), true) {
					hangs[i] = armHang{tilt, fore, most, func(tilt, fore float64) {
						a.Hang = hang(tilt)
						a.Fore = kinked(a.Hang, fore)
					}}
					break search
				}
			}
		}
	}
	if len(hangs) == 2 && hangs[0].pose != nil && hangs[1].pose != nil {
		l, r := &hangs[0], &hangs[1]
		if math.Abs(l.tilt-r.tilt) <= hangEven && math.Abs(l.fore-r.fore) <= hangEven {
			tilt, fore := max(l.tilt, r.tilt), max(l.fore, r.fore)
			l.tilt, r.tilt = min(tilt, l.most), min(tilt, r.most)
			l.fore, r.fore = fore, fore
		}
	}
	for _, h := range hangs {
		if h.pose != nil {
			h.pose(h.tilt, h.fore)
		}
	}
}
