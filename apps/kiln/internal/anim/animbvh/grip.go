package animbvh

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// GripSocket is the node of a held prop that goes into the palm: its +Y runs from the little finger toward the index finger, the axis a fist closes round, and its +Z from the wrist toward the knuckles, as the weapon generator and kiln viewmodel place it.
const GripSocket = "socket_grip"

// Hand pose presets: a hand shape each, set without a prop.
const (
	HandFist          = "fist"
	HandRelaxed       = "relaxed"
	HandPoint         = "point"
	HandPinch         = "pinch"
	HandPistol        = "pistol"
	HandRifleForegrip = "rifle_foregrip"
	HandSword         = "sword"
	HandTorch         = "torch"
)

// HandPresets lists the presets in the order kiln grip documents them.
var HandPresets = []string{HandFist, HandRelaxed, HandPoint, HandPinch, HandPistol, HandRifleForegrip, HandSword, HandTorch}

// handPresetCurl is each preset's curl of the thumb, index, middle, ring and little finger as a share of the detail layer's fist (fingerFist, thumbFist), so fist is the gait's closed hand and relaxed its hanging one. The thumb's fist barely bends it, so the presets that wrap it round a handle take several times as much.
var handPresetCurl = map[string][5]float64{
	HandFist:          {1, 1, 1, 1, 1},
	HandRelaxed:       {animcore.RelaxedCurl, animcore.RelaxedCurl, animcore.RelaxedCurl, animcore.RelaxedCurl, animcore.RelaxedCurl},
	HandPoint:         {1, 0, 1, 1, 1},
	HandPinch:         {3, 0.9, 0.5, 0.4, 0.35},
	HandPistol:        {2, 0.45, 1.05, 1.05, 1.05},
	HandRifleForegrip: {2.5, 0.75, 0.75, 0.75, 0.75},
	HandSword:         {3, 0.95, 0.95, 1, 1.05},
	HandTorch:         {2.5, 0.85, 0.85, 0.9, 0.95},
}

// gripOpenFinger and gripOpenThumb are how far in degrees each joint of a finger and of the thumb may open back before curling, to clear a prop it lies in at rest.
var (
	gripOpenFinger = []float64{30, 20, 10}
	gripOpenThumb  = []float64{30, 30, 20}
)

// gripMaxFinger and gripMaxThumb are how far in degrees each joint of a finger and of the thumb may turn while gripping, about a person's range: past the fist, which stops short so the hand's skin does not pass through itself.
var (
	gripMaxFinger = []float64{90, 100, 80}
	gripMaxThumb  = []float64{35, 50, 70}
)

// DefaultGripSkin is the gap in metres a gripping finger stops at from the prop's surface.
const DefaultGripSkin = 0.002

// HandSides names the hands as GripOptions.Hands indexes them.
var HandSides = []string{"left", "right"}

// GripOptions configures Grip.
type GripOptions struct {
	// Hands are the hands to pose, 0 the left and 1 the right; a prop is held in one.
	Hands []int
	// Preset names one of HandPresets; empty when Prop is set.
	Preset string
	// Prop holds the held prop's triangles in the rig's model space at its rest pose.
	Prop [][3][3]float64
	// Skin is the gap in metres a finger stops at from the prop; MaxCurl scales how far each joint may turn (1 when 0).
	Skin, MaxCurl float64
	// Name is the pose's name; Source the rig file's.
	Name, Source string
}

// GripReport is what Grip posed.
type GripReport struct {
	Preset string     `json:"preset,omitempty"`
	Hands  []GripHand `json:"hands"`
	Bones  int        `json:"bones"`
	Skin   float64    `json:"skin,omitempty"`
	// Probes says what a gripping finger collides with: "skin", its skinned vertices, or "bones", bone points with a radius where a finger joint weighs no vertex.
	Probes string `json:"probes,omitempty"`
}

// GripHand is one posed hand.
type GripHand struct {
	Side    string       `json:"side"`
	Fingers []GripFinger `json:"fingers"`
}

// GripFinger is one finger's curl in degrees per joint from the hand out (negative opened back) and, gripping, whether it first opened to clear a prop it lay in at rest, whether it touched the prop, the joint whose segment touched first, and its gap to the prop in metres when it stopped.
type GripFinger struct {
	Finger  string    `json:"finger"`
	Curl    []float64 `json:"curl"`
	Opened  bool      `json:"opened,omitempty"`
	Contact bool      `json:"contact"`
	Joint   string    `json:"joint,omitempty"`
	Gap     *float64  `json:"gap,omitempty"`
}

// GripPlacement is where a prop's origin goes in the rig's model space when its socket_grip node is put in the palm.
type GripPlacement struct {
	Translation [3]float64 `json:"translation"`
	Rotation    [4]float64 `json:"rotation"`
	Scale       [3]float64 `json:"scale"`
	// Radius is the handle's radius at the socket, the distance from the socket to the prop's surface, in metres.
	Radius float64 `json:"radius"`
}

// handPose is a rig's hand detail layer: the fingers newDetail finds and the skinned surface of each finger joint.
type handPose struct {
	doc *gltf.Document
	Rp  *animclipedit.RigPose `json:"-" yaml:"-" xml:"-"`
	Det *animclipedit.Detail  `json:"-" yaml:"-" xml:"-"`
	// probes are the rest model-space points of the skin weighted mostly to each joint.
	probes map[int][]Vec
}

func NewHandPose(doc *gltf.Document) (*handPose, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, fmt.Errorf("grip: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	h := &handPose{doc: doc, Rp: rp, Det: animclipedit.NewDetail(doc, rp, nil)}
	h.probes = skinProbes(doc)
	return h, nil
}

// hand returns side's hand, or an error naming the bones it lacks.
func (h *handPose) hand(side int) (*animcore.HandRig, error) {
	hr := &h.Det.Hands[side]
	if hr.Hand < 0 || hr.Lower < 0 || len(hr.Fingers) == 0 {
		s := []string{"Left", "Right"}[side]
		return nil, fmt.Errorf("grip: the rig has no %s hand with fingers; it needs the VRM bones %sHand, %sLowerArm and the finger joints (%sIndexProximal, %sThumbMetacarpal and the rest)", HandSides[side], s, s, s, s)
	}
	return hr, nil
}

// skinProbes returns the rest model-space position of every skinned vertex whose heaviest weight, at least half, is on one joint, by that joint's node. A joint with many is thinned to at most maxProbes, evenly through its vertices.
func skinProbes(doc *gltf.Document) map[int][]Vec {
	const maxProbes = 400
	out := map[int][]Vec{}
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || n.Skin < 0 || n.Skin >= len(doc.Skins) {
			continue
		}
		sk := &doc.Skins[n.Skin]
		mats := make([]math3d.Mat4, len(sk.Joints))
		for i, j := range sk.Joints {
			ibm := math3d.Mat4Identity()
			if i < len(sk.InverseBindMatrices) {
				ibm = sk.InverseBindMatrices[i]
			}
			mats[i] = doc.Nodes[j].WorldMatrix.Mul(ibm)
		}
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			if len(pr.Joints0) != len(pr.Positions) || len(pr.Weights0) != len(pr.Positions) {
				continue
			}
			for v, p := range pr.Positions {
				js, ws := pr.Joints0[v], pr.Weights0[v]
				w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				best, sum := 0, float32(0)
				for k := range 4 {
					sum += w[k]
					if w[k] > w[best] {
						best = k
					}
				}
				if sum <= 0 || w[best] < 0.5*sum || int(js[best]) >= len(mats) {
					continue
				}
				var at Vec
				for k := range 4 {
					if w[k] > 0 && int(js[k]) < len(mats) {
						at = at.Add(VecOf(mats[js[k]].TransformPoint(p)).Scale(float64(w[k] / sum)))
					}
				}
				j := sk.Joints[js[best]]
				out[j] = append(out[j], at)
			}
		}
	}
	for j, ps := range out {
		if len(ps) > maxProbes {
			thin := make([]Vec, maxProbes)
			for i := range thin {
				thin[i] = ps[i*len(ps)/maxProbes]
			}
			out[j] = thin
		}
	}
	return out
}

// HandPose poses o.Hands of doc's rig in o.Preset, or round o.Prop in the one hand o.Hands names, and returns the pose as a pose library asset of the finger joints' local rotations.
func HandPose(doc *gltf.Document, o GripOptions) (*scenelod.PoseAsset, GripReport, error) {
	rep := GripReport{Preset: o.Preset}
	if len(o.Hands) == 0 {
		return nil, rep, errors.New("grip: no hand to pose")
	}
	gripping := o.Prop != nil
	if gripping == (o.Preset != "") {
		return nil, rep, errors.New("grip: give either a preset or a prop")
	}
	if gripping && len(o.Hands) != 1 {
		return nil, rep, errors.New("grip: a prop is held in one hand")
	}
	if !gripping {
		if _, ok := handPresetCurl[o.Preset]; !ok {
			return nil, rep, fmt.Errorf("grip: unknown hand preset %q (want %s)", o.Preset, strings.Join(HandPresets, ", "))
		}
	}
	if o.MaxCurl == 0 {
		o.MaxCurl = 1
	}
	if math.IsNaN(o.MaxCurl) || o.MaxCurl < 0 || o.MaxCurl > 2 {
		return nil, rep, fmt.Errorf("grip: max curl must be in (0, 2], got %g", o.MaxCurl)
	}
	if math.IsNaN(o.Skin) || o.Skin < 0 {
		return nil, rep, fmt.Errorf("grip: skin must be >= 0, got %g", o.Skin)
	}
	h, err := NewHandPose(doc)
	if err != nil {
		return nil, rep, err
	}
	local := slices.Clone(h.Rp.RestLocal)
	var posed []int
	for _, side := range o.Hands {
		hr, err := h.hand(side)
		if err != nil {
			return nil, rep, err
		}
		gh := GripHand{Side: HandSides[side]}
		for _, fr := range hr.Fingers {
			var angles []float64
			gf := GripFinger{Finger: fr.Name}
			if gripping {
				angles = h.gripFinger(fr, o, &gf)
			} else {
				c := handPresetCurl[o.Preset][slices.Index(animcore.DetailFingers, fr.Name)]
				for _, f := range fr.Fist {
					angles = append(angles, c*f)
				}
			}
			for k, j := range fr.Joints {
				h.Det.Turn(local, j, math3d.QuatFromAxisAngle(fr.Axes[k], float32(angles[k])))
				gf.Curl = append(gf.Curl, animcore.R6(angles[k]*180/math.Pi))
				posed = append(posed, j)
			}
			gh.Fingers = append(gh.Fingers, gf)
		}
		rep.Hands = append(rep.Hands, gh)
	}
	if gripping {
		rep.Skin = o.Skin
		rep.Probes = "skin"
		for _, side := range o.Hands {
			for _, fr := range h.Det.Hands[side].Fingers {
				for _, j := range fr.Joints {
					if len(h.probes[j]) == 0 {
						rep.Probes = "bones"
					}
				}
			}
		}
	}
	asset := &scenelod.PoseAsset{Version: scenelod.PoseAssetVersion, Name: o.Name, Source: o.Source, Bones: map[string]scenelod.BonePose{}}
	for _, j := range posed {
		asset.Bones[doc.Nodes[j].Name] = scenelod.RotationBonePose(local[j].Rot)
	}
	rep.Bones = len(asset.Bones)
	return asset, rep, nil
}

// gripProbe is a point of a finger segment and the radius round it the finger's surface reaches.
type gripProbe struct {
	p Vec
	r float64
}

// gripTri is a prop triangle with its bounds.
type gripTri struct {
	a, b, c  Vec
	min, max Vec
}

// gripFinger curls fr round the prop and returns each joint's angle in radians. Each joint in turn from the hand out curls until a segment it moves comes within the skin gap of the prop, as a hand closing on a handle lays the first segment of each finger against it and wraps the rest round, and a finger lying in the prop at rest first opens out of it. A segment of the skin weighted to its joint probes with those vertices; one without moves bone points from its joint to the next with a fifth of its length for the finger's radius.
func (h *handPose) gripFinger(fr animcore.FingerRig, o GripOptions, rep *GripFinger) []float64 {
	n := len(fr.Joints)
	maxDeg := gripMaxFinger
	if fr.Name == "Thumb" {
		maxDeg = gripMaxThumb
	}
	pivot := make([]Vec, n)
	axes := make([]Vec, n)
	limit := make([]float64, n)
	for k, j := range fr.Joints {
		pivot[k] = VecOf(h.Rp.RestG[j].Pos)
		axes[k] = VecOf(fr.Axes[k]).Norm()
		limit[k] = maxDeg[k] * o.MaxCurl * math.Pi / 180
	}
	probes := make([][]gripProbe, n)
	for k, j := range fr.Joints {
		for _, p := range h.probes[j] {
			probes[k] = append(probes[k], gripProbe{p: p})
		}
		if len(probes[k]) > 0 {
			continue
		}
		var tip Vec
		switch {
		case k+1 < n:
			tip = pivot[k+1]
		case k > 0:
			tip = pivot[k].Add(pivot[k].Sub(pivot[k-1]).Scale(0.75))
		default:
			continue
		}
		seg := tip.Sub(pivot[k])
		for s := range 5 {
			probes[k] = append(probes[k], gripProbe{p: pivot[k].Add(seg.Scale(float64(s) / 4)), r: 0.2 * seg.Len()})
		}
	}
	// Only the prop's triangles within the finger's reach can stop it.
	reach := 0.0
	for k := range probes {
		for _, p := range probes[k] {
			reach = max(reach, p.p.Sub(pivot[0]).Len()+p.r)
		}
	}
	reach += o.Skin + 1e-3
	var tris []gripTri
	for _, t := range o.Prop {
		g := gripTri{a: t[0], b: t[1], c: t[2]}
		for i := range 3 {
			g.min[i] = min(t[0][i], t[1][i], t[2][i])
			g.max[i] = max(t[0][i], t[1][i], t[2][i])
		}
		if boxDist(pivot[0], g.min, g.max) <= reach {
			tris = append(tris, g)
		}
	}
	gaps := func(theta []float64) []float64 {
		out := make([]float64, n)
		rot := identity3()
		origin := pivot[0]
		for k := range n {
			if k > 0 {
				origin = origin.Add(rot.Apply(pivot[k].Sub(pivot[k-1])))
			}
			rot = rot.Mul(axisAngle3(axes[k], theta[k]))
			g := math.Inf(1)
			for _, p := range probes[k] {
				at := origin.Add(rot.Apply(p.p.Sub(pivot[k])))
				g = min(g, propDist(at, tris, g+p.r)-p.r)
			}
			out[k] = g
		}
		return out
	}
	// lever is how far the farthest probe a joint moves sits from it.
	lever := make([]float64, n)
	for k := range n {
		for m := k; m < n; m++ {
			for _, p := range probes[m] {
				lever[k] = max(lever[k], p.p.Sub(pivot[k]).Len()+p.r)
			}
		}
	}
	// A step moves no probe more than a quarter of the skin gap, so none passes through a surface between two steps.
	chord := 0.25 * max(o.Skin, 1e-3)
	theta := make([]float64, n)
	rest := gaps(theta)
	thr := make([]float64, n)
	for k := range n {
		thr[k] = min(o.Skin, rest[k])
	}
	// A finger the prop already reaches into at rest, as a thumb lying across the palm does a handle, first opens, all its joints back together, just until every segment clears the skin gap, and curls from there; one that cannot clear it curls from rest without coming any closer.
	if slices.Min(rest) < o.Skin {
		openDeg := gripOpenFinger
		if fr.Name == "Thumb" {
			openDeg = gripOpenThumb
		}
		open := func(f float64) []float64 {
			th := make([]float64, n)
			for k := range n {
				th[k] = -f * openDeg[k] * math.Pi / 180
			}
			return th
		}
		clear := func(f float64) bool { return slices.Min(gaps(open(f))) >= o.Skin }
		sweep := 0.0
		for k := range n {
			sweep += openDeg[k] * math.Pi / 180 * lever[k]
		}
		df := chord / max(sweep, 1e-9)
		for f := df; f < 1+df; f += df {
			f = min(f, 1)
			if !clear(f) {
				continue
			}
			lo, hi := f-df, f
			for range 40 {
				if mid := (lo + hi) / 2; clear(mid) {
					hi = mid
				} else {
					lo = mid
				}
			}
			theta = open(hi)
			for k := range n {
				thr[k] = o.Skin
			}
			rep.Opened = true
			break
		}
	}
	// Each joint in turn from the hand out curls alone, the joints past it held as they are, until it brings a segment it moves within its threshold; a segment already nearer keeps the gap it had when the joint started.
	touched := -1
	for k := range n {
		if limit[k] <= 0 || theta[k] >= limit[k] {
			continue
		}
		start := gaps(theta)
		blocked := func(th []float64) int {
			g := gaps(th)
			for m := k; m < n; m++ {
				if g[m] < min(thr[m], start[m])-1e-9 {
					return m
				}
			}
			return -1
		}
		turn := func(a float64) []float64 {
			th := slices.Clone(theta)
			th[k] = min(a, limit[k])
			return th
		}
		step := chord / max(lever[k], 1e-9)
		for theta[k] < limit[k] {
			next := theta[k] + step
			if blocked(turn(next)) < 0 {
				theta = turn(next)
				continue
			}
			lo, hi := theta[k], next
			for range 40 {
				if mid := (lo + hi) / 2; blocked(turn(mid)) < 0 {
					lo = mid
				} else {
					hi = mid
				}
			}
			if touched < 0 {
				touched = blocked(turn(hi))
			}
			theta = turn(lo)
			break
		}
	}
	if touched >= 0 {
		rep.Contact = true
		rep.Joint = h.Rp.Rig.BoneName(fr.Joints[touched])
		g := slices.Min(gaps(theta))
		g = animcore.R6(g)
		rep.Gap = &g
	}
	return theta
}

// propDist returns the distance from p to the nearest of tris, or limit when none is nearer.
func propDist(p Vec, tris []gripTri, limit float64) float64 {
	best := limit
	for i := range tris {
		t := &tris[i]
		if boxDist(p, t.min, t.max) >= best {
			continue
		}
		best = min(best, closestOnTriangle(p, t.a, t.b, t.c).Sub(p).Len())
	}
	return best
}

// boxDist returns the distance from p to the box lo..hi, 0 inside it.
func boxDist(p, lo, hi Vec) float64 {
	var d Vec
	for i := range 3 {
		d[i] = max(lo[i]-p[i], 0, p[i]-hi[i])
	}
	return d.Len()
}

// closestOnTriangle returns the point of triangle abc nearest p (Ericson, Real-Time Collision Detection, 5.1.5).
func closestOnTriangle(p, a, b, c Vec) Vec {
	ab, ac, ap := b.Sub(a), c.Sub(a), p.Sub(a)
	d1, d2 := ab.Dot(ap), ac.Dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := p.Sub(b)
	d3, d4 := ab.Dot(bp), ac.Dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return a.Add(ab.Scale(d1 / (d1 - d3)))
	}
	cp := p.Sub(c)
	d5, d6 := ab.Dot(cp), ac.Dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return a.Add(ac.Scale(d2 / (d2 - d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return b.Add(c.Sub(b).Scale((d4 - d3) / ((d4 - d3) + (d5 - d6))))
	}
	den := 1 / (va + vb + vc)
	return a.Add(ab.Scale(vb * den)).Add(ac.Scale(vc * den))
}

func identity3() mat3 { return mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} }

// axisAngle3 is the rotation by angle radians about the unit axis a.
func axisAngle3(a Vec, angle float64) mat3 {
	c, s := math.Cos(angle), math.Sin(angle)
	t := 1 - c
	x, y, z := a[0], a[1], a[2]
	return mat3{
		{t*x*x + c, t*x*y - s*z, t*x*z + s*y},
		{t*x*y + s*z, t*y*y + c, t*y*z - s*x},
		{t*x*z - s*y, t*y*z + s*x, t*z*z + c},
	}
}

// PropTriangles returns the triangles of the meshes of doc's node root and its descendants, or of every node when root is -1, in model space, followed by the model-space matrix of doc's socket_grip node when it has one.
func PropTriangles(doc *gltf.Document, root int) ([][3][3]float64, *math3d.Mat4) {
	in := func(ni int) bool {
		for p := ni; p >= 0; p = doc.Nodes[p].Parent {
			if p == root {
				return true
			}
		}
		return root < 0
	}
	var tris [][3][3]float64
	var socket *math3d.Mat4
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Name == GripSocket && socket == nil && in(ni) {
			m := n.WorldMatrix
			socket = &m
		}
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || !in(ni) {
			continue
		}
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			if pr.Mode != gltf.ModeTriangles {
				continue
			}
			idx := pr.Indices
			if idx == nil {
				for i := range pr.Positions {
					idx = append(idx, uint32(i))
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				var tri [3][3]float64
				for k := range 3 {
					if int(idx[t+k]) >= len(pr.Positions) {
						continue
					}
					tri[k] = VecOf(n.WorldMatrix.TransformPoint(pr.Positions[idx[t+k]]))
				}
				tris = append(tris, tri)
			}
		}
	}
	return tris, socket
}

// PlaceGripProp moves tris, a prop in model space whose socket_grip node has the model-space matrix socket, into side's palm of doc's rig at rest: the socket's +Y along the knuckles from the little finger to the index, its +Z from the wrist toward the knuckles, and its origin over the palm a quarter of a finger's first segment short of the knuckles, as far off the palm as the prop's surface is from the socket plus the skin gap. It returns the moved triangles and where the prop's origin went.
func PlaceGripProp(doc *gltf.Document, side int, tris [][3][3]float64, socket math3d.Mat4, skin float64) ([][3][3]float64, GripPlacement, error) {
	var place GripPlacement
	h, err := NewHandPose(doc)
	if err != nil {
		return nil, place, err
	}
	hr, err := h.hand(side)
	if err != nil {
		return nil, place, err
	}
	inv, ok := socket.Inverse()
	if !ok {
		return nil, place, fmt.Errorf("grip: the prop's %s node has a singular matrix", GripSocket)
	}
	// The handle's radius: how far the socket is from the prop's surface.
	local := make([]gripTri, len(tris))
	for i, t := range tris {
		for k := range 3 {
			p := VecOf(inv.TransformPoint(math3d.Vec3{X: float32(t[k][0]), Y: float32(t[k][1]), Z: float32(t[k][2])}))
			switch k {
			case 0:
				local[i].a = p
			case 1:
				local[i].b = p
			default:
				local[i].c = p
			}
		}
		for d := range 3 {
			local[i].min[d] = min(local[i].a[d], local[i].b[d], local[i].c[d])
			local[i].max[d] = max(local[i].a[d], local[i].b[d], local[i].c[d])
		}
	}
	radius := propDist(Vec{}, local, math.Inf(1))
	if math.IsInf(radius, 1) {
		return nil, place, errors.New("grip: the prop has no triangles")
	}
	along, across, palm := VecOf(hr.Along), VecOf(hr.Across), VecOf(hr.Palm)
	var knuckles Vec
	var phalanx float64
	count := 0
	palmJoints := []int{hr.Hand}
	for _, fr := range hr.Fingers {
		if fr.Name == "Thumb" {
			continue
		}
		palmJoints = append(palmJoints, fr.Joints[0])
		knuckles = knuckles.Add(VecOf(h.Rp.RestG[fr.Joints[0]].Pos))
		phalanx += VecOf(h.Rp.RestG[fr.Joints[1]].Pos).Sub(VecOf(h.Rp.RestG[fr.Joints[0]].Pos)).Len()
		count++
	}
	if count == 0 {
		return nil, place, fmt.Errorf("grip: the %s hand has no fingers besides the thumb", HandSides[side])
	}
	knuckles, phalanx = knuckles.Scale(1/float64(count)), phalanx/float64(count)
	// A power grip holds a handle across the palm just short of the knuckles, where the palm creases.
	centre := knuckles.Sub(along.Scale(0.25 * phalanx))
	// The palm's skin stands off the bones by the most the skin of the hand and of the fingers' first segments does in a band across the palm under the handle, the thumb left out.
	thick := 0.0
	found := false
	for _, j := range palmJoints {
		for _, p := range h.probes[j] {
			if d := p.Sub(centre); math.Abs(d.Dot(along)) <= 0.5*phalanx && d.Len() <= 2*phalanx {
				thick = max(thick, d.Dot(palm))
				found = true
			}
		}
	}
	if !found {
		thick = 0.4 * phalanx
	}
	origin := centre.Add(palm.Scale(thick + radius + skin))
	y, z := across, along
	x := y.Cross(z).Norm()
	m := math3d.Mat4FromCols(
		math3d.Vec4{X: float32(x[0]), Y: float32(x[1]), Z: float32(x[2])},
		math3d.Vec4{X: float32(y[0]), Y: float32(y[1]), Z: float32(y[2])},
		math3d.Vec4{X: float32(z[0]), Y: float32(z[1]), Z: float32(z[2])},
		math3d.Vec4{X: float32(origin[0]), Y: float32(origin[1]), Z: float32(origin[2]), W: 1},
	)
	moved := make([][3][3]float64, len(local))
	for i, t := range local {
		for k, p := range [3]Vec{t.a, t.b, t.c} {
			moved[i][k] = origin.Add(x.Scale(p[0])).Add(y.Scale(p[1])).Add(z.Scale(p[2]))
		}
	}
	pos, rot, scl, ok := m.Mul(inv).Decompose()
	if !ok {
		return nil, place, fmt.Errorf("grip: the prop's %s node cannot be placed", GripSocket)
	}
	rot = rot.Norm()
	if rot.W < 0 {
		rot = math3d.Quat{X: -rot.X, Y: -rot.Y, Z: -rot.Z, W: -rot.W}
	}
	place = GripPlacement{
		Translation: [3]float64{animcore.R6(float64(pos.X)), animcore.R6(float64(pos.Y)), animcore.R6(float64(pos.Z))},
		Rotation:    [4]float64{animcore.R6(float64(rot.X)), animcore.R6(float64(rot.Y)), animcore.R6(float64(rot.Z)), animcore.R6(float64(rot.W))},
		Scale:       [3]float64{animcore.R6(float64(scl.X)), animcore.R6(float64(scl.Y)), animcore.R6(float64(scl.Z))},
		Radius:      animcore.R6(radius),
	}
	return moved, place, nil
}

// OverrideClip returns doc's clip named clip with the rotation curves of the pose's bones replaced by a hold of the pose over the whole clip, every other curve and event kept, so a hand pose rides on a body clip as an override layer.
func OverrideClip(doc *gltf.Document, clip string, pose *scenelod.PoseAsset) (scenecore4.GLBNodeAnimation, []string, error) {
	var none scenecore4.GLBNodeAnimation
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == clip })
	if ai < 0 {
		var have []string
		for _, a := range doc.Animations {
			if a.Name != "" && !slices.Contains(have, a.Name) {
				have = append(have, a.Name)
			}
		}
		return none, nil, fmt.Errorf("grip: the model has no clip %q (it has %v)", clip, have)
	}
	a := &doc.Animations[ai]
	if len(a.Pointers) > 0 {
		return none, nil, fmt.Errorf("grip: clip %q animates material, light or camera properties, which the override would drop", clip)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, nil, fmt.Errorf("grip: %w", err)
	}
	rots := map[int]math3d.Quat{}
	var names []string
	for name, bp := range pose.Bones {
		j, ok := rig.BoneIndex(name)
		if !ok || bp.Quaternion == nil {
			continue
		}
		q := bp.Quaternion
		rots[j] = math3d.Quat{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2]), W: float32(q[3])}.Norm()
		names = append(names, name)
	}
	if len(rots) == 0 {
		return none, nil, errors.New("grip: no bone of the pose is in the rig")
	}
	slices.Sort(names)
	dur := float32(a.Duration)
	an := scenecore4.GLBNodeAnimation{Name: a.Name, Times: []float32{0, dur}}
	for _, ch := range a.Channels {
		if _, ok := rots[ch.TargetNode]; ok && ch.Path == gltf.PathRotation {
			continue
		}
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: ch.TargetNode, Path: string(ch.Path), Values: slices.Clone(ch.Values), Times: slices.Clone(ch.Times), Interpolation: string(ch.Interpolation)})
	}
	for _, name := range names {
		j, _ := rig.BoneIndex(name)
		q := rots[j]
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: j, Path: "rotation", Values: []float32{q.X, q.Y, q.Z, q.W, q.X, q.Y, q.Z, q.W}})
	}
	c, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, nil, fmt.Errorf("grip: %w", err)
	}
	for _, ev := range c.Events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: ev.Time, Name: ev.Name, Payload: ev.Payload, Data: ev.Data})
	}
	return an, names, nil
}
