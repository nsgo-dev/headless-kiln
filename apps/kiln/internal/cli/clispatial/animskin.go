package clispatial

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Thresholds of the skin checks of check -anim-contacts.
const (
	// skinCollapseRatio is the share of its rest cross-section below which the skin around a joint counts as collapsed: linear blend skinning shrinks a ring weighted half to each side of a joint to cos(θ/2) of its width when the joint twists by θ about its length. The ring's outline comes from its least blended vertices, so a sculpted elbow reaches 40% near a 120° twist.
	SkinCollapseRatio = 0.4
	// skinRingWeight is the least weight a vertex gives both a joint and its parent to lie on the joint's ring, and skinRingShare the least the two give together.
	skinRingWeight = 0.25
	skinRingShare  = 0.75
	// skinRingMin is the fewest vertices a ring needs to be measured.
	skinRingMin = 8
)

// animSkinCollapse is a joint around which the skin shrinks below skinCollapseRatio of its rest cross-section: the frames, the least share and its frame, and the surface it was measured on.
type animSkinCollapse struct {
	Joint    string   `json:"joint"`
	Parent   string   `json:"parent"`
	Surface  string   `json:"surface"`
	Frames   [][2]int `json:"frames"`
	MinRatio float64  `json:"minRatio"`
	MinFrame int      `json:"minFrame"`
}

// animSkinIntersect is a pair of triangle groups of one skinned object, each the triangles one joint weighs most, that do not intersect at rest but do in some frames: the frames, the most triangle pairs crossing in one frame, that frame and a point where two cross.
type animSkinIntersect struct {
	Object   string         `json:"object"`
	SurfaceA string         `json:"surfaceA"`
	JointA   string         `json:"jointA"`
	SurfaceB string         `json:"surfaceB"`
	JointB   string         `json:"jointB"`
	Frames   [][2]int       `json:"frames"`
	MaxPairs int            `json:"maxPairs"`
	MaxFrame int            `json:"maxFrame"`
	Point    scenecore2.Vec `json:"point"`
}

// skinRing is the vertices of one surface weighted between joint and its parent.
type skinRing struct {
	surf, joint, parent int
	verts               []int
	restArea            float64
}

// skinGroup is the triangles of one surface that one joint weighs most.
type skinGroup struct {
	surf, joint int
	tris        []int
	// per frame
	bounds cadcore.BBox
	bvh    *cadcore.TriBVH
	bvhTri []cadcore.BVHTri
}

// skinCheck is the state of the skin checks of one skin over the frames of a clip.
type skinCheck struct {
	pose      *scenetemple.SkinPose
	restPos   []math3d.Vec3
	restRot   []math3d.Quat
	restDirP  []math3d.Vec3 // per joint, from its parent to it at rest
	restDirJ  []math3d.Vec3 // per joint, from it to its first child at rest, else restDirP
	rings     []*skinRing
	groups    []*skinGroup
	pairs     [][2]int // group pairs compared
	restHit   map[[2]int]bool
	collapsed map[int]*skinCollapseHit // by ring index
	hits      map[[2]int]*skinHit
	hitOrder  [][2]int
}

type skinCollapseHit struct {
	frames []int
	ratio  float64
	frame  int
}

type skinHit struct {
	frames []int
	pairs  int
	frame  int
	point  cadcore.Vec3
}

// newSkinChecks prepares the skin checks of every skin of sc at its current pose, which they take as rest.
func newSkinChecks(sc *sceneclothedit1.Scene) []*skinCheck {
	var out []*skinCheck
	for _, p := range scenetemple.SkinPoses(sc) {
		k := &skinCheck{pose: p, restPos: slices.Clone(p.JointPos), restRot: slices.Clone(p.JointRot), restHit: map[[2]int]bool{}, collapsed: map[int]*skinCollapseHit{}, hits: map[[2]int]*skinHit{}}
		nj := len(p.Joints)
		k.restDirP = make([]math3d.Vec3, nj)
		k.restDirJ = make([]math3d.Vec3, nj)
		child := make([]int, nj)
		for i := range child {
			child[i] = -1
		}
		for i, j := range p.Joints {
			if j.Parent >= 0 && j.Parent < nj && child[j.Parent] < 0 {
				child[j.Parent] = i
			}
		}
		for i, j := range p.Joints {
			if j.Parent >= 0 && j.Parent < nj {
				k.restDirP[i] = k.restPos[i].Sub(k.restPos[j.Parent])
			}
			k.restDirJ[i] = k.restDirP[i]
			if c := child[i]; c >= 0 {
				k.restDirJ[i] = k.restPos[c].Sub(k.restPos[i])
			}
		}
		w := make([]float32, nj) // per joint weight of one vertex or triangle, cleared after use
		var used []int
		for si, sf := range p.Surfaces {
			byJoint := map[int]*skinRing{}
			for v := range sf.Verts {
				used = used[:0]
				for e, ji := range sf.Joints[v] {
					if int(ji) < nj && sf.Weights[v][e] > 0 {
						if w[ji] == 0 {
							used = append(used, int(ji))
						}
						w[ji] += sf.Weights[v][e]
					}
				}
				for _, ji := range used {
					pj := p.Joints[ji].Parent
					if pj < 0 || pj >= nj || w[ji] < skinRingWeight || w[pj] < skinRingWeight || w[ji]+w[pj] < skinRingShare {
						continue
					}
					r := byJoint[ji]
					if r == nil {
						r = &skinRing{surf: si, joint: ji, parent: pj}
						byJoint[ji] = r
					}
					r.verts = append(r.verts, v)
				}
				for _, ji := range used {
					w[ji] = 0
				}
			}
			for ji := range nj {
				if r := byJoint[ji]; r != nil && len(r.verts) >= skinRingMin {
					if r.restArea = k.ringArea(r); r.restArea > 1e-12 {
						k.rings = append(k.rings, r)
					}
				}
			}
			byGroup := map[int]*skinGroup{}
			for t, tri := range sf.Tris {
				best := -1
				used = used[:0]
				for _, v := range tri {
					for e, ji := range sf.Joints[v] {
						if int(ji) >= nj || !(sf.Weights[v][e] > 0) {
							continue
						}
						used = append(used, int(ji))
						w[ji] += sf.Weights[v][e]
						if best < 0 || w[ji] > w[best] || (w[ji] == w[best] && int(ji) < best) {
							best = int(ji)
						}
					}
				}
				for _, ji := range used {
					w[ji] = 0
				}
				if best < 0 {
					continue
				}
				g := byGroup[best]
				if g == nil {
					g = &skinGroup{surf: si, joint: best}
					byGroup[best] = g
				}
				g.tris = append(g.tris, t)
			}
			for ji := range nj {
				if g := byGroup[ji]; g != nil {
					k.groups = append(k.groups, g)
				}
			}
		}
		related := func(a, b int) bool {
			return a == b || p.Joints[a].Parent == b || p.Joints[b].Parent == a
		}
		for i, a := range k.groups {
			for j := i + 1; j < len(k.groups); j++ {
				if b := k.groups[j]; a.surf != b.surf || !related(a.joint, b.joint) {
					k.pairs = append(k.pairs, [2]int{i, j})
				}
			}
		}
		for gp := range k.intersections() {
			k.restHit[gp] = true
		}
		out = append(out, k)
	}
	return out
}

// ringArea is the area of the convex hull of ring r's vertices at the current pose, projected on the plane across the joint: the plane whose normal bisects the parent's and the joint's directions, each turned from rest with its joint.
func (k *skinCheck) ringArea(r *skinRing) float64 {
	p := k.pose
	turn := func(j int, d math3d.Vec3) math3d.Vec3 {
		return p.JointRot[j].Mul(k.restRot[j].Conj()).RotateVec3(d)
	}
	unit := func(v math3d.Vec3) (math3d.Vec3, bool) {
		l := v.Len()
		if !(l > 1e-9) {
			return v, false
		}
		return v.Scale(1 / l), true
	}
	dp, okP := unit(turn(r.parent, k.restDirP[r.joint]))
	dj, okJ := unit(turn(r.joint, k.restDirJ[r.joint]))
	var n math3d.Vec3
	var ok bool
	switch {
	case okP && okJ:
		if n, ok = unit(dp.Add(dj)); !ok {
			n = dj
		}
	case okJ:
		n = dj
	case okP:
		n = dp
	default:
		return 0
	}
	// An orthonormal basis of the plane across n.
	ref := math3d.Vec3{X: 1}
	if math.Abs(float64(n.X)) > 0.9 {
		ref = math3d.Vec3{Y: 1}
	}
	u, _ := unit(ref.Sub(n.Scale(ref.Dot(n))))
	v := n.Cross(u)
	pts := make([][2]float64, len(r.verts))
	sf := p.Surfaces[r.surf]
	for i, vi := range r.verts {
		q := sf.Verts[vi]
		pts[i] = [2]float64{q[0]*float64(u.X) + q[1]*float64(u.Y) + q[2]*float64(u.Z), q[0]*float64(v.X) + q[1]*float64(v.Y) + q[2]*float64(v.Z)}
	}
	return HullArea(pts)
}

// hullArea is the area of the convex hull of pts, by Andrew's monotone chain.
func HullArea(pts [][2]float64) float64 {
	if len(pts) < 3 {
		return 0
	}
	pts = slices.Clone(pts)
	slices.SortFunc(pts, func(a, b [2]float64) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	cross := func(o, a, b [2]float64) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	hull := make([][2]float64, 0, 2*len(pts))
	for _, pass := range [2]bool{false, true} {
		start := len(hull)
		for i := range pts {
			q := pts[i]
			if pass {
				q = pts[len(pts)-1-i]
			}
			for len(hull) >= start+2 && cross(hull[len(hull)-2], hull[len(hull)-1], q) <= 0 {
				hull = hull[:len(hull)-1]
			}
			hull = append(hull, q)
		}
		hull = hull[:len(hull)-1]
	}
	area := 0.0
	for i := range hull {
		a, b := hull[i], hull[(i+1)%len(hull)]
		area += a[0]*b[1] - b[0]*a[1]
	}
	return math.Abs(area) / 2
}

// intersections returns, for every compared group pair whose triangles cross at the current pose, how many triangle pairs cross and a point where two do. Triangles that share a vertex are not compared.
func (k *skinCheck) intersections() map[[2]int]*skinHit {
	for _, g := range k.groups {
		sf := k.pose.Surfaces[g.surf]
		g.bounds = cadcore.EmptyBBox()
		g.bvh = nil
		g.bvhTri = g.bvhTri[:0]
		for _, t := range g.tris {
			var vs [3]cadcore.Vec3
			bb := cadcore.EmptyBBox()
			for c, vi := range sf.Tris[t] {
				q := sf.Verts[vi]
				vs[c] = cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}
				bb.Expand(vs[c])
			}
			g.bounds.Expand(bb.Min)
			g.bounds.Expand(bb.Max)
			g.bvhTri = append(g.bvhTri, cadcore.BVHTri{V: vs, Bounds: bb, Index: t})
		}
	}
	out := map[[2]int]*skinHit{}
	for _, gp := range k.pairs {
		a, b := k.groups[gp[0]], k.groups[gp[1]]
		if !bboxOverlap(a.bounds, b.bounds) {
			continue
		}
		if a.bvh == nil {
			a.bvh = cadcore.NewTriBVH(a.bvhTri)
		}
		if b.bvh == nil {
			b.bvh = cadcore.NewTriBVH(b.bvhTri)
		}
		same := a.surf == b.surf
		ta, tb := k.pose.Surfaces[a.surf].Tris, k.pose.Surfaces[b.surf].Tris
		var h *skinHit
		for _, op := range a.bvh.OverlapPairs(b.bvh, 0) {
			x, y := a.bvhTri[op[0]], b.bvhTri[op[1]]
			if same && shareVertex(ta[x.Index], tb[y.Index]) {
				continue
			}
			pt, ok := cadcore.TrisIntersect(x.V, y.V)
			if !ok {
				continue
			}
			if h == nil {
				h = &skinHit{point: pt}
				out[gp] = h
			}
			h.pairs++
		}
	}
	return out
}

func bboxOverlap(a, b cadcore.BBox) bool {
	return a.Min.X <= b.Max.X && b.Min.X <= a.Max.X && a.Min.Y <= b.Max.Y && b.Min.Y <= a.Max.Y && a.Min.Z <= b.Max.Z && b.Min.Z <= a.Max.Z
}

func shareVertex(a, b [3]int32) bool {
	for _, x := range a {
		if x == b[0] || x == b[1] || x == b[2] {
			return true
		}
	}
	return false
}

// frame measures frame n at the scene's current pose.
func (k *skinCheck) frame(n int) {
	k.pose.Update()
	for ri, r := range k.rings {
		ratio := k.ringArea(r) / r.restArea
		if ratio >= SkinCollapseRatio {
			continue
		}
		h := k.collapsed[ri]
		if h == nil {
			h = &skinCollapseHit{ratio: math.Inf(1)}
			k.collapsed[ri] = h
		}
		h.frames = append(h.frames, n)
		if ratio < h.ratio {
			h.ratio, h.frame = ratio, n
		}
	}
	for gp, fh := range k.intersections() {
		if k.restHit[gp] {
			continue
		}
		h := k.hits[gp]
		if h == nil {
			h = &skinHit{}
			k.hits[gp] = h
			k.hitOrder = append(k.hitOrder, gp)
		}
		h.frames = append(h.frames, n)
		if fh.pairs > h.pairs {
			h.pairs, h.frame, h.point = fh.pairs, n, fh.point
		}
	}
}

// skinFindings reports what the skin checks found over the clip's frames, as sweep warnings located on the track that turns the joint, or else the nearest of its ancestor joints a track turns. Crossings between two parts of one object, such as a garment and the body under it, make one finding per pair of parts.
func skinFindings(c *animimport.Clip, checks []*skinCheck) ([]animSkinCollapse, []animSkinIntersect, []diag.Diagnostic) {
	collapses, intersects := []animSkinCollapse{}, []animSkinIntersect{}
	var ds []diag.Diagnostic
	for _, k := range checks {
		joints := k.pose.Joints
		// turned is the joint j or the nearest of its ancestors a track turns, -1 when none is.
		turned := func(j int) int {
			for x, n := j, 0; x >= 0 && n <= len(joints); x, n = joints[x].Parent, n+1 {
				if len(c.AnimatedBy(joints[x].ID)) > 0 {
					return x
				}
			}
			return -1
		}
		// The worst ring of each joint, over every surface.
		worst := map[int]int{}
		var order []int
		for ri := range k.rings {
			h := k.collapsed[ri]
			if h == nil {
				continue
			}
			j := k.rings[ri].joint
			if w, ok := worst[j]; !ok {
				worst[j] = ri
				order = append(order, j)
			} else if h.ratio < k.collapsed[w].ratio {
				worst[j] = ri
			}
		}
		slices.Sort(order)
		for _, j := range order {
			r, h := k.rings[worst[j]], k.collapsed[worst[j]]
			jid, pid := joints[r.joint].ID, joints[r.parent].ID
			collapses = append(collapses, animSkinCollapse{Joint: jid, Parent: pid, Surface: k.pose.Surfaces[r.surf].Name, Frames: diag.Ranges(h.frames), MinRatio: math.Round(h.ratio*1000) / 1000, MinFrame: h.frame})
			at := jid
			if t := turned(r.joint); t >= 0 {
				at = joints[t].ID
			}
			ds = append(ds, c.Warning(diag.CodeSkinCollapse, at,
				fmt.Sprintf("the skin between %q and %q collapses in %d of %d frames: its cross-section shrinks to %.0f%% of its rest size at frame %d, as linear blend skinning pinches a joint turned far about its length", pid, jid, len(h.frames), c.Frames, math.Round(h.ratio*100), h.frame),
				fmt.Sprintf("turn %q less about its length (a twist under about 90°), or spread the twist along the limb over joints that each turn part of it", jid), h.frames))
		}

		// One finding per joint pair of a surface, and per pair of surfaces.
		type finding struct {
			gp     [2]int // the group pair with the most crossings
			frames []int
			h      *skinHit
		}
		var found []*finding
		bySurf := map[[2]int]*finding{}
		for _, gp := range k.hitOrder {
			h := k.hits[gp]
			a, b := k.groups[gp[0]], k.groups[gp[1]]
			if a.surf == b.surf {
				found = append(found, &finding{gp: gp, frames: h.frames, h: h})
				continue
			}
			key := [2]int{a.surf, b.surf}
			f := bySurf[key]
			if f == nil {
				f = &finding{gp: gp, h: h}
				bySurf[key] = f
				found = append(found, f)
			} else if h.pairs > f.h.pairs {
				f.gp, f.h = gp, h
			}
			f.frames = append(f.frames, h.frames...)
		}
		for _, f := range found {
			slices.Sort(f.frames)
			f.frames = slices.Compact(f.frames)
			a, b := k.groups[f.gp[0]], k.groups[f.gp[1]]
			ja, jb := joints[a.joint].ID, joints[b.joint].ID
			sa, sb := k.pose.Surfaces[a.surf].Name, k.pose.Surfaces[b.surf].Name
			h := f.h
			intersects = append(intersects, animSkinIntersect{Object: k.pose.Object, SurfaceA: sa, JointA: ja, SurfaceB: sb, JointB: jb, Frames: diag.Ranges(f.frames), MaxPairs: h.pairs, MaxFrame: h.frame, Point: V6(h.point)})
			// Name first the joint a track turns, and locate the finding on that track.
			first, second := b, a
			if turned(b.joint) < 0 && turned(a.joint) >= 0 {
				first, second = a, b
			}
			at := joints[first.joint].ID
			if t := turned(first.joint); t >= 0 {
				at = joints[t].ID
			}
			j1, j2 := joints[first.joint].ID, joints[second.joint].ID
			s1, s2 := k.pose.Surfaces[first.surf].Name, k.pose.Surfaces[second.surf].Name
			var msg, fix string
			if a.surf == b.surf {
				msg = fmt.Sprintf("%q: the skin weighted to %q passes through the skin weighted to %q", k.pose.Object, j1, j2)
				fix = fmt.Sprintf("key %q so that the skin of %q clears %q in those frames", at, j1, j2)
			} else {
				msg = fmt.Sprintf("%q: part %q passes through part %q, most where one is weighted to %q and the other to %q", k.pose.Object, s1, s2, j1, j2)
				fix = fmt.Sprintf("keep %q farther from %q where they cross (for an assembly part, a larger conformOffset), or give both the same weights there (transferSkinFrom)", s1, s2)
			}
			ds = append(ds, c.Warning(diag.CodeSkinSelfIntersect, at,
				fmt.Sprintf("%s in %d of %d frames, though apart at rest; %d triangle pairs cross at frame %d, one at %s", msg, len(f.frames), c.Frames, h.pairs, h.frame, clicore.FmtVec(V6(h.point))),
				fix, f.frames))
		}
	}
	return collapses, intersects, ds
}
