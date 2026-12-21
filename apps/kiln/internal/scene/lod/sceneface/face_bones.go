package sceneface

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The kinds of face bone AddFaceBones adds.
const (
	FaceBoneJaw    = "jaw"
	FaceBoneEyes   = "eyes"
	FaceBoneLids   = "lids"
	FaceBoneBrows  = "brows"
	FaceBoneCheeks = "cheeks"
	FaceBoneLips   = "lips"
)

// FaceBoneKinds are the kinds kiln rig -face-bones takes, in the order AddFaceBones adds them.
var FaceBoneKinds = []string{FaceBoneJaw, FaceBoneEyes, FaceBoneLids, FaceBoneBrows, FaceBoneCheeks, FaceBoneLips}

// The eyelid joints AddFaceBones adds under the head, each pivoting at its eye's centre: [side][upper, lower], right first as the eye joints are.
var eyelidJoints = [2][2]string{{"RightUpperEyelid", "RightLowerEyelid"}, {"LeftUpperEyelid", "LeftLowerEyelid"}}

// How AddFaceBones found the mouth line and each eye's forward.
const (
	MouthSeam     = "seam"
	MouthCrease   = "crease"
	MouthGiven    = "given"
	PupilIris     = "iris"
	PupilMaterial = "material"
	PupilHead     = "head"
	// PlacedEyes and PlacedProportion say what placed a brow or cheek joint: the loose eyeballs found in the head, or a head's usual proportions when it has none.
	PlacedEyes       = "eyes"
	PlacedProportion = "proportion"
)

// FaceBonesOptions steer AddFaceBones.
type FaceBonesOptions struct {
	// Kinds are the FaceBoneKinds to add; lids need eyes.
	Kinds []string
	// MouthLine is the mouth line's height in the rig's frame, or nil to find it on the mesh.
	MouthLine *float64
}

// FaceEye is one eye joint AddFaceBones added at the centre of a loose eyeball.
type FaceEye struct {
	Joint  string         `json:"joint"`
	Center scenecore2.Vec `json:"center"`
	Radius float64        `json:"radius"`
	// Forward is the joint's +Z, toward the pupil; Pupil says how it was found: iris (a loose part on the eyeball), material (the eyeball's lesser material) or head (no pupil found, so the head's front).
	Forward scenecore2.Vec `json:"forward"`
	Pupil   string         `json:"pupil"`
	// Vertices are the vertices now bound wholly to the eye: the eyeball's and those of the parts lying on it.
	Vertices int `json:"vertices"`
}

// FaceLid is one eyelid joint AddFaceBones added.
type FaceLid struct {
	Joint    string `json:"joint"`
	Vertices int    `json:"vertices"`
}

// FaceJaw is the jaw joint AddFaceBones added.
type FaceJaw struct {
	Joint string         `json:"joint"`
	Pivot scenecore2.Vec `json:"pivot"`
	// MouthY is the mouth line's height; Mouth says how it was found: seam (the lips' open boundary), crease (the deepest fold below the nose) or given (-mouth-line).
	MouthY  float64           `json:"mouthY"`
	Mouth   string            `json:"mouth"`
	Corners [2]scenecore2.Vec `json:"corners"`
	// Vertices are the vertices that now take some of their weight from the jaw.
	Vertices int `json:"vertices"`
}

// FaceBoneSkip is a kind of face bone AddFaceBones left out, and why.
type FaceBoneSkip struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// FaceBonesReport says what AddFaceBones added and what it left out.
type FaceBonesReport struct {
	Jaw     *FaceJaw       `json:"jaw,omitempty"`
	Eyes    []FaceEye      `json:"eyes,omitempty"`
	Lids    []FaceLid      `json:"lids,omitempty"`
	Brows   []FaceRegion   `json:"brows,omitempty"`
	Cheeks  []FaceRegion   `json:"cheeks,omitempty"`
	Lips    []FaceRegion   `json:"lips,omitempty"`
	Skipped []FaceBoneSkip `json:"skipped,omitempty"`
}

// faceVert is one vertex of a part skinned to the head's skin: the part's index among the face mesh's parts, and the vertex.
type faceVert struct{ k, v int }

// faceHead is a rigged humanoid's head at rest: its skin, the parts that skin deforms with their rest world positions, and the box of the vertices the Head joint carries most of.
type faceHead struct {
	sk    *scenemodel.Skin
	head  int
	m     *FaceMesh
	parts []int // indices into m.parts of the parts skinned to sk
	// share is each vertex's Head weight, per m.parts index.
	share [][]float64
	// lo and hi bound the vertices Head carries at least half of; chin is the lowest of them in front of the head's middle.
	lo, hi [3]float64
	chin   float64
	// taken marks the vertices an eye already binds, so neither lids nor the jaw take them.
	taken map[faceVert]bool
}

func (h *faceHead) Cx() float64 { return (h.lo[0] + h.hi[0]) / 2 }

func (h *faceHead) Cz() float64 { return (h.lo[2] + h.hi[2]) / 2 }

func (h *faceHead) width() float64 { return h.hi[0] - h.lo[0] }

func (h *faceHead) height() float64 { return h.hi[1] - h.chin }

func (h *faceHead) depth() float64 { return h.hi[2] - h.lo[2] }

func (h *faceHead) Pos(fv faceVert) [3]float64 {
	return h.m.World[fv.k][fv.v]
}

// AddFaceBones adds jaw, eye, eyelid, brow, cheek and lip joints under the Head of b, a humanoid kiln rig rigged standing along +Y facing +Z, fitted to the character's own head, and weights its vertices to them so gaze, expressions and talking work by bones rather than blend shapes. Eyes are found as loose, roughly spherical parts in the front of the head, one each side, and bound wholly to their joint; lids as the skin hugging the eyeballs above and below; the jaw from the mouth line, a lip seam or crease on the lower face or o.MouthLine, taking weight from Head below it alone. Brows and cheeks take soft regions of the face's front placed from the eyeballs, or a head's usual proportions when it has none, and the lips soft regions either side of the mouth line and at its corners, the lower lip under Jaw. A kind that needs what the head does not show is skipped and reported, not guessed.
func AddFaceBones(b *scenemodel.Built, o FaceBonesOptions) (*FaceBonesReport, error) {
	want := func(k string) bool { return slices.Contains(o.Kinds, k) }
	if want(FaceBoneLids) && !want(FaceBoneEyes) {
		return nil, errors.New("face bones: lids pivot at the eyes, so they need eyes")
	}
	h, err := restFaceHead(b)
	if err != nil {
		return nil, err
	}
	rep := &FaceBonesReport{}
	have := func(kind string, names ...string) bool {
		for _, n := range names {
			if slices.ContainsFunc(h.sk.Joints, func(j *scene3d.Node) bool { return j != nil && j.Name == n }) {
				rep.Skipped = append(rep.Skipped, FaceBoneSkip{Kind: kind, Reason: fmt.Sprintf("the rig already has a %s joint", n)})
				return true
			}
		}
		return false
	}
	// A node outside the skin that a joint would be named for would make two nodes of one name.
	var names []string
	for _, k := range FaceBoneKinds {
		if want(k) {
			names = append(names, faceBoneNames(k)...)
		}
	}
	if root := rootOf(h.sk.Joints[h.head]); root != nil {
		var clash string
		root.Walk(func(n *scene3d.Node) bool {
			if clash == "" && slices.Contains(names, n.Name) && !slices.Contains(h.sk.Joints, n) {
				clash = n.Name
			}
			return clash == ""
		})
		if clash != "" {
			return nil, fmt.Errorf("face bones: the model already has a node named %s, which a face joint takes; rename the node", clash)
		}
	}

	var eyes []faceEyeball
	eyeY := math.NaN()
	if want(FaceBoneEyes) && !have(FaceBoneEyes, scenecore1.RightEyeJoint, scenecore1.LeftEyeJoint) {
		var why string
		eyes, why = findEyeballs(h)
		if eyes == nil {
			rep.Skipped = append(rep.Skipped, FaceBoneSkip{Kind: FaceBoneEyes, Reason: why})
		}
	}
	if len(eyes) == 2 {
		eyeY = (eyes[0].c[1] + eyes[1].c[1]) / 2
		for _, e := range eyes {
			for _, fv := range e.verts {
				h.taken[fv] = true
			}
		}
	}
	if math.IsNaN(eyeY) {
		// Without eyeballs, the eyes lie about halfway between the chin and the top of the head.
		eyeY = h.chin + 0.55*h.height()
	}

	var mouth *faceMouth
	var mouthWhy string
	if want(FaceBoneJaw) || want(FaceBoneLips) || want(FaceBoneCheeks) {
		mouth, mouthWhy = findMouth(h, eyeY, o.MouthLine)
	}
	var jaw *faceJawFit
	if want(FaceBoneJaw) && !have(FaceBoneJaw, scenecore1.JawJoint) {
		if mouth == nil {
			rep.Skipped = append(rep.Skipped, FaceBoneSkip{Kind: FaceBoneJaw, Reason: mouthWhy})
		} else {
			jaw = fitJaw(h, eyeY, mouth)
		}
	}
	var lids [2][2]map[faceVert]float64
	lidsFound := false
	if want(FaceBoneLids) && len(eyes) == 2 && !have(FaceBoneLids, eyelidJoints[0][0], eyelidJoints[0][1], eyelidJoints[1][0], eyelidJoints[1][1]) {
		var why string
		if lids, why = fitLids(h, eyes); why != "" {
			rep.Skipped = append(rep.Skipped, FaceBoneSkip{Kind: FaceBoneLids, Reason: why})
		} else {
			lidsFound = true
		}
	} else if want(FaceBoneLids) && len(eyes) != 2 && !slices.ContainsFunc(rep.Skipped, func(s FaceBoneSkip) bool { return s.Kind == FaceBoneLids }) {
		rep.Skipped = append(rep.Skipped, FaceBoneSkip{Kind: FaceBoneLids, Reason: "no eye joints were added for the lids to pivot at"})
	}
	// The brows, cheeks and lips are placed before any weight moves, so their pivots sit on the surface Head carries at rest.
	var regionKinds []string
	for _, k := range []string{FaceBoneBrows, FaceBoneCheeks, FaceBoneLips} {
		if !want(k) || have(k, faceBoneNames(k)...) {
			continue
		}
		// Cheeks fall back to the head's proportions when no mouth line is found, but not when a given one is rejected: that would drop the caller's line without a word.
		if mouth == nil && (k == FaceBoneLips || k == FaceBoneCheeks && o.MouthLine != nil) {
			rep.Skipped = append(rep.Skipped, FaceBoneSkip{Kind: k, Reason: mouthWhy})
			continue
		}
		regionKinds = append(regionKinds, k)
	}
	var regions []faceRegionFit
	if len(regionKinds) > 0 {
		var placeEyes []faceEyeball
		if slices.Contains(regionKinds, FaceBoneBrows) || slices.Contains(regionKinds, FaceBoneCheeks) {
			placeEyes = regionEyes(h, eyes)
		}
		regions = fitFaceRegions(h, regionKinds, placeEyes, eyeY, mouth)
	}

	headRot := h.sk.Joints[h.head].WorldTransform().Rot.Norm()
	local := func(world math3d.Quat) math3d.Quat { return headRot.Inverse().Mul(world).Norm() }
	if jaw != nil {
		ji, err := addSkinJoint(h.sk, h.head, scenecore1.JawJoint, scenecore1.V32(jaw.pivot), local(headRot))
		if err != nil {
			return nil, err
		}
		n := 0
		for _, fv := range jaw.order {
			if shiftHeadWeight(h, fv, map[uint16]float64{uint16(ji): jaw.share[fv]}) {
				n++
			}
		}
		rep.Jaw = &FaceJaw{Joint: scenecore1.JawJoint, Pivot: scenescatter.InternalVec(scenecore1.V32(jaw.pivot)), MouthY: scenecore2.R4(jaw.mouthY), Mouth: jaw.how, Corners: [2]scenecore2.Vec{scenescatter.InternalVec(scenecore1.V32(jaw.corners[0])), scenescatter.InternalVec(scenecore1.V32(jaw.corners[1]))}, Vertices: n}
	}
	if len(eyes) == 2 {
		var eyeJ [2]int
		for s, e := range eyes {
			name := [2]string{scenecore1.RightEyeJoint, scenecore1.LeftEyeJoint}[s]
			ji, err := addSkinJoint(h.sk, h.head, name, scenecore1.V32(e.c), local(e.rot))
			if err != nil {
				return nil, err
			}
			eyeJ[s] = ji
			for _, fv := range e.verts {
				p := &h.m.Parts[fv.k].D.Parts[h.m.Parts[fv.k].Pi]
				p.Skin.Joints[fv.v] = [4]uint16{uint16(ji), 0, 0, 0}
				p.Skin.Weights[fv.v] = math3d.Vec4{X: 1}
			}
			rep.Eyes = append(rep.Eyes, FaceEye{Joint: name, Center: scenescatter.InternalVec(scenecore1.V32(e.c)), Radius: scenecore2.R4(e.r), Forward: scenescatter.InternalVec(scenecore1.V32(e.fwd)), Pupil: e.pupil, Vertices: len(e.verts)})
		}
		if lidsFound {
			var lidJ [2][2]int
			for s := range 2 {
				for ul := range 2 {
					ji, err := addSkinJoint(h.sk, h.head, eyelidJoints[s][ul], scenecore1.V32(eyes[s].c), local(eyes[s].rot))
					if err != nil {
						return nil, err
					}
					lidJ[s][ul] = ji
				}
			}
			// Every lid vertex at once, so a vertex both lids or both eyes' lids share takes its weight from Head once.
			counts := map[int]int{}
			for _, fv := range sortedFaceVerts(lidVerts(lids)) {
				add := map[uint16]float64{}
				for s := range 2 {
					for ul := range 2 {
						if w := lids[s][ul][fv]; w > 0 {
							add[uint16(lidJ[s][ul])] += w
						}
					}
				}
				if shiftHeadWeight(h, fv, add) {
					for j := range add {
						counts[int(j)]++
					}
				}
			}
			for s := range 2 {
				for ul := range 2 {
					rep.Lids = append(rep.Lids, FaceLid{Joint: eyelidJoints[s][ul], Vertices: counts[lidJ[s][ul]]})
				}
			}
		}
	}
	if len(regions) > 0 {
		if err := addFaceRegions(h, rep, regions); err != nil {
			return nil, err
		}
	}
	return rep, nil
}

// faceBoneNames are the joints a kind of face bone adds.
func faceBoneNames(kind string) []string {
	switch kind {
	case FaceBoneJaw:
		return []string{scenecore1.JawJoint}
	case FaceBoneEyes:
		return []string{scenecore1.RightEyeJoint, scenecore1.LeftEyeJoint}
	case FaceBoneLids:
		return []string{eyelidJoints[0][0], eyelidJoints[0][1], eyelidJoints[1][0], eyelidJoints[1][1]}
	case FaceBoneBrows:
		return []string{browJoints[0][0], browJoints[0][1], browJoints[1][0], browJoints[1][1]}
	case FaceBoneCheeks:
		return cheekJoints[:]
	case FaceBoneLips:
		return lipJoints[:]
	}
	return nil
}

// rootOf is the topmost ancestor of n.
func rootOf(n *scene3d.Node) *scene3d.Node {
	for n != nil && n.Parent() != nil {
		n = n.Parent()
	}
	return n
}

// restFaceHead gathers the head of b's humanoid skin at rest.
func restFaceHead(b *scenemodel.Built) (*faceHead, error) {
	sk := scenelod.HumanoidSkin(b)
	if sk == nil {
		return nil, errors.New("face bones: the model has no humanoid skin with Hips and Head joints; rig it with kiln rig")
	}
	head := slices.IndexFunc(sk.Joints, func(j *scene3d.Node) bool { return j != nil && j.Name == "Head" })
	h := &faceHead{sk: sk, head: head, m: RestFaceMesh(b), taken: map[faceVert]bool{}}
	h.share = make([][]float64, len(h.m.Parts))
	first := true
	for k, dp := range h.m.Parts {
		p := &dp.D.Parts[dp.Pi]
		if dp.D.Skin != sk || !scenecore2.PartSkinned(dp.D, p) || !scenecore2.SkinLengthsMatch(p) {
			continue
		}
		h.parts = append(h.parts, k)
		h.share[k] = make([]float64, len(p.Mesh.Positions))
		for v := range p.Mesh.Positions {
			for _, e := range scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v]) {
				if int(e.Joint) == head {
					h.share[k][v] = e.Weight
				}
			}
			if h.share[k][v] < 0.5 {
				continue
			}
			w := h.m.World[k][v]
			if first {
				h.lo, h.hi, first = w, w, false
			}
			for a := range 3 {
				h.lo[a], h.hi[a] = min(h.lo[a], w[a]), max(h.hi[a], w[a])
			}
		}
	}
	if first {
		return nil, errors.New("face bones: no vertex follows the Head joint")
	}
	h.chin = h.hi[1]
	for _, k := range h.parts {
		for v, w := range h.m.World[k] {
			if h.share[k][v] >= 0.5 && w[2] > h.Cz() {
				h.chin = min(h.chin, w[1])
			}
		}
	}
	if h.height() <= 0 || h.width() <= 0 || h.depth() <= 0 {
		return nil, errors.New("face bones: the head has no extent")
	}
	return h, nil
}

// faceIsland is one loose part of the skinned mesh: its vertices, welded across parts, so an eyeball drawn as a white and an iris primitive is one.
type faceIsland struct {
	verts []faceVert
}

// faceIslands splits the parts skinned to the head's skin into loose parts.
func faceIslands(h *faceHead) []faceIsland {
	var all render3d.Mesh
	var back []faceVert
	for _, k := range h.parts {
		at := uint32(len(all.Positions))
		p := &h.m.Parts[k].D.Parts[h.m.Parts[k].Pi]
		for v, w := range h.m.World[k] {
			all.Positions = append(all.Positions, scenecore1.V32(w))
			back = append(back, faceVert{k, v})
		}
		n := uint32(len(p.Mesh.Positions))
		if len(p.Mesh.Indices) >= 3 {
			for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
				if c := p.Mesh.Indices[t : t+3]; c[0] < n && c[1] < n && c[2] < n {
					all.Indices = append(all.Indices, at+c[0], at+c[1], at+c[2])
				}
			}
		} else {
			for i := range n / 3 * 3 {
				all.Indices = append(all.Indices, at+i)
			}
		}
	}
	var out []faceIsland
	for _, tris := range scenescatter.MeshLooseIslands(all) {
		seen := map[uint32]bool{}
		var is faceIsland
		for _, t := range tris {
			for c := range 3 {
				i := all.Indices[3*t+c]
				if !seen[i] {
					seen[i] = true
					is.verts = append(is.verts, back[i])
				}
			}
		}
		slices.SortFunc(is.verts, cmpFaceVert)
		out = append(out, is)
	}
	return out
}

func cmpFaceVert(a, b faceVert) int {
	if c := cmp.Compare(a.k, b.k); c != 0 {
		return c
	}
	return cmp.Compare(a.v, b.v)
}

// fitSphere fits a sphere to pts by least squares, returning its centre, radius and the root mean square of the points' distances off it.
func fitSphere(pts [][3]float64) (c [3]float64, r, rms float64, ok bool) {
	if len(pts) < 4 {
		return c, 0, 0, false
	}
	var mean [3]float64
	for _, p := range pts {
		mean = scenecore1.Add3(mean, p)
	}
	mean = scenesculpt.Scale3(mean, 1/float64(len(pts)))
	// With the mean removed the centre c solves (sum q q^T) c = sum |q|^2 q / 2.
	var a [3][3]float64
	var rhs [3]float64
	for _, p := range pts {
		q := scenecore3.Sub3(p, mean)
		qq := scenecore3.Dot3(q, q)
		for i := range 3 {
			for j := range 3 {
				a[i][j] += q[i] * q[j]
			}
			rhs[i] += qq * q[i] / 2
		}
	}
	det := a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) - a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) + a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
	if math.Abs(det) < 1e-30 {
		return c, 0, 0, false
	}
	var x [3]float64
	for col := range 3 {
		m := a
		for row := range 3 {
			m[row][col] = rhs[row]
		}
		x[col] = (m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])) / det
	}
	c = scenecore1.Add3(mean, x)
	for _, p := range pts {
		r += scenesculpt.Dist3(p, c)
	}
	r /= float64(len(pts))
	for _, p := range pts {
		d := scenesculpt.Dist3(p, c) - r
		rms += d * d
	}
	return c, r, math.Sqrt(rms / float64(len(pts))), r > 0
}

// faceEyeball is a loose eyeball found in the head: its centre, radius, the rotation turning +Z toward its pupil, and every vertex bound to it.
type faceEyeball struct {
	c     [3]float64
	r     float64
	fwd   [3]float64
	rot   math3d.Quat
	pupil string
	verts []faceVert
}

// findEyeballs finds one eyeball each side of the head, right then left, or reports why it found none.
func findEyeballs(h *faceHead) ([]faceEyeball, string) {
	type cand struct {
		island int
		c      [3]float64
		r      float64
		n      int
	}
	islands := faceIslands(h)
	pad := 0.03 * h.height()
	inHead := func(p [3]float64) bool {
		return p[0] > h.lo[0]-pad && p[0] < h.hi[0]+pad && p[1] > h.chin-pad && p[1] < h.hi[1]+pad && p[2] > h.lo[2]-pad && p[2] < h.hi[2]+pad
	}
	var sides [2][]cand
	for i, is := range islands {
		if len(is.verts) < 12 {
			continue
		}
		pts := make([][3]float64, len(is.verts))
		lo, hi := h.Pos(is.verts[0]), h.Pos(is.verts[0])
		inside := true
		for j, fv := range is.verts {
			pts[j] = h.Pos(fv)
			inside = inside && inHead(pts[j])
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], pts[j][a]), max(hi[a], pts[j][a])
			}
		}
		if !inside {
			continue
		}
		c, r, rms, ok := fitSphere(pts)
		if !ok || r < 0.01*h.width() || r > 0.2*h.width() || rms > 0.08*r {
			continue
		}
		// At least a hemisphere's worth of the sphere: a flat disc on an eyeball is its iris, not an eyeball.
		if min(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]) < 0.9*r {
			continue
		}
		if c[2] < h.Cz() || c[1] < h.chin+0.3*h.height() {
			continue
		}
		s := -1
		switch {
		case c[0] < h.Cx()-0.5*r:
			s = 0
		case c[0] > h.Cx()+0.5*r:
			s = 1
		}
		if s >= 0 {
			sides[s] = append(sides[s], cand{i, c, r, len(is.verts)})
		}
	}
	if len(sides[0]) == 0 && len(sides[1]) == 0 {
		return nil, "no loose, roughly spherical eyeball in the front of the head; a head with its eyes fused into its surface has none to bind"
	}
	if len(sides[0]) == 0 || len(sides[1]) == 0 {
		return nil, "a loose eyeball was found on one side of the head only"
	}
	var eyes [2]faceEyeball
	used := map[int]bool{}
	for s := range 2 {
		cs := sides[s]
		// The front-most is the eyeball; spheres sharing its centre, such as a cornea over it, go with it.
		slices.SortFunc(cs, func(a, b cand) int {
			if c := cmp.Compare(b.c[2], a.c[2]); c != 0 {
				return c
			}
			return cmp.Compare(b.n, a.n)
		})
		e := faceEyeball{c: cs[0].c, r: cs[0].r}
		for _, o := range cs {
			if scenesculpt.Dist3(o.c, e.c) < 0.5*e.r {
				used[o.island] = true
				e.r = max(e.r, o.r)
				e.verts = append(e.verts, islands[o.island].verts...)
			}
		}
		eyes[s] = e
	}
	if math.Abs(eyes[0].c[1]-eyes[1].c[1]) > max(eyes[0].r, eyes[1].r) || math.Abs(eyes[0].r-eyes[1].r) > 0.35*max(eyes[0].r, eyes[1].r) {
		return nil, "the eyeballs found either side of the head do not match in height or size"
	}
	for s := range eyes {
		e := &eyes[s]
		// Loose parts lying on the eyeball, such as an iris or a pupil disc, turn with it and mark where it looks.
		var iris []faceVert
		for i, is := range islands {
			if used[i] || len(is.verts) == 0 {
				continue
			}
			on := true
			for _, fv := range is.verts {
				if scenesculpt.Dist3(h.Pos(fv), e.c) > 1.1*e.r {
					on = false
					break
				}
			}
			if on {
				used[i] = true
				iris = append(iris, is.verts...)
			}
		}
		e.pupil, e.fwd = PupilHead, [3]float64{0, 0, 1}
		var at [3]float64
		found := false
		if len(iris) > 0 {
			at, found = faceCentroid(h, iris), true
			e.pupil = PupilIris
		} else if p, ok := lesserMaterial(h, e.verts); ok {
			at, found = faceCentroid(h, p), true
			e.pupil = PupilMaterial
		}
		if found {
			if d := scenecore3.Sub3(at, e.c); scenesculpt.Norm3(d) > 0.2*e.r && scenesculpt.Unit3(d)[2] > 0.5 {
				e.fwd = scenesculpt.Unit3(d)
			} else {
				e.pupil = PupilHead
			}
		}
		e.verts = append(e.verts, iris...)
		slices.SortFunc(e.verts, cmpFaceVert)
		e.verts = slices.Compact(e.verts)
		e.rot = math3d.LookRotation(scenecore1.V32(e.fwd).Neg(), math3d.Vec3{Y: 1}).Norm()
	}
	return eyes[:], ""
}

// faceCentroid is the mean rest position of vs.
func faceCentroid(h *faceHead, vs []faceVert) [3]float64 {
	var c [3]float64
	for _, fv := range vs {
		c = scenecore1.Add3(c, h.Pos(fv))
	}
	return scenesculpt.Scale3(c, 1/float64(len(vs)))
}

// lesserMaterial is the vertices of an eyeball drawn with the material fewer of them take, its iris, when it takes more than one.
func lesserMaterial(h *faceHead, vs []faceVert) ([]faceVert, bool) {
	by := map[uint32][]faceVert{}
	var ids []uint32
	for _, fv := range vs {
		id := h.m.Parts[fv.k].D.Parts[h.m.Parts[fv.k].Pi].MaterialID
		if by[id] == nil {
			ids = append(ids, id)
		}
		by[id] = append(by[id], fv)
	}
	if len(ids) < 2 {
		return nil, false
	}
	slices.SortFunc(ids, func(a, b uint32) int {
		if c := cmp.Compare(len(by[a]), len(by[b])); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	return by[ids[0]], true
}

// faceJawFit is where the jaw goes and how much of each vertex's Head weight it takes.
type faceJawFit struct {
	pivot   [3]float64
	mouthY  float64
	how     string
	corners [2][3]float64
	share   map[faceVert]float64
	order   []faceVert
}

// faceMouth is the mouth line the jaw and the lips are fitted to: its height, how it was found (MouthSeam, MouthCrease or MouthGiven), its corners on the surface, right then left, and half its width.
type faceMouth struct {
	y       float64
	how     string
	corners [2][3]float64
	half    float64
}

// findMouth finds the mouth line: given, else the lips' open seam, else the fold between closed lips; nil, with the reason, when there is none.
func findMouth(h *faceHead, eyeY float64, given *float64) (*faceMouth, string) {
	m := &faceMouth{half: 0.18 * h.width()}
	switch {
	case given != nil:
		m.y, m.how = *given, MouthGiven
		if m.y <= h.chin || m.y >= eyeY {
			return nil, fmt.Sprintf("the mouth line at %.4g is not between the chin at %.4g and the eyes at %.4g", m.y, h.chin, eyeY)
		}
	default:
		if y, c, ok := mouthSeam(h, eyeY); ok {
			m.y, m.how, m.corners = y, MouthSeam, c
			m.half = max((c[1][0]-c[0][0])/2, 0.02*h.width())
		} else if y, ok := mouthCrease(h, eyeY); ok {
			m.y, m.how = y, MouthCrease
		} else {
			return nil, "no lip seam or crease on the lower face to take as the mouth line; give it with -mouth-line y=<height>"
		}
	}
	if m.how != MouthSeam {
		front := h.hi[2]
		m.corners = [2][3]float64{{h.Cx() - m.half, m.y, front}, {h.Cx() + m.half, m.y, front}}
		for s, c := range m.corners {
			m.corners[s][2] = surfaceFront(h, c[0], c[1], front)
		}
	}
	return m, ""
}

// fitJaw places the jaw at the jaw hinge behind and above the mouth's corners and shares out the weight below the mouth line.
func fitJaw(h *faceHead, eyeY float64, mouth *faceMouth) *faceJawFit {
	j := &faceJawFit{share: map[faceVert]float64{}, mouthY: mouth.y, how: mouth.how, corners: mouth.corners}
	half := mouth.half
	front := h.hi[2]
	// The hinge sits in front of the ear: behind the corners by nearly half the head's depth and a share of the way up to the eyes.
	cornerZ := min(j.corners[0][2], j.corners[1][2])
	j.pivot = [3]float64{h.Cx(), j.mouthY + 0.4*(eyeY-j.mouthY), min(front-0.45*h.depth(), cornerZ-0.1*h.depth())}
	j.pivot[2] = max(j.pivot[2], h.lo[2]+0.2*h.depth())
	band := 0.15 * (j.mouthY - h.chin)
	neck := 0.25 * (j.mouthY - h.chin)
	d := h.depth()
	for _, k := range h.parts {
		for v, p := range h.m.World[k] {
			fv := faceVert{k, v}
			if h.taken[fv] || h.share[k][v] <= 0 || p[1] >= j.mouthY {
				continue
			}
			// Beyond the corners the line softens into the cheeks.
			b := band + 0.5*max(0, math.Abs(p[0]-h.Cx())-half)
			w := sceneproctex.Smoothstep(0, 1, (j.mouthY-p[1])/b)
			w *= sceneproctex.Smoothstep(j.pivot[2]-0.05*d, j.pivot[2]+0.1*d, p[2])
			// Under the chin only a small band follows the jaw; the neck stays with the head.
			w *= sceneproctex.Smoothstep(h.chin-neck, h.chin, p[1])
			if w > 1e-4 {
				j.share[fv] = w
				j.order = append(j.order, fv)
			}
		}
	}
	return j
}

// surfaceFront is the front-most z of the head's vertices near x, y, or fallback when none is near.
func surfaceFront(h *faceHead, x, y, fallback float64) float64 {
	r := 0.06 * h.height()
	best := math.Inf(-1)
	for _, k := range h.parts {
		for v, p := range h.m.World[k] {
			if h.share[k][v] >= 0.5 && !h.taken[faceVert{k, v}] && math.Abs(p[0]-x) < r && math.Abs(p[1]-y) < r {
				best = max(best, p[2])
			}
		}
	}
	if math.IsInf(best, -1) {
		return fallback
	}
	return best
}

// mouthSeam finds the lips' open boundary: a loop of the mesh's border edges across the middle of the lower face, wider than tall and deep. It returns its mean height and its two ends, right then left.
func mouthSeam(h *faceHead, eyeY float64) (float64, [2][3]float64, bool) {
	var corners [2][3]float64
	tol := max(1e-6, 1e-5*h.height())
	ids := map[scenescatter.WeldPosKey]int{}
	var pos [][3]float64
	var head []bool
	weld := func(fv faceVert) int {
		p := h.Pos(fv)
		key := scenescatter.WeldPosKey{X: int64(math.Round(p[0] / tol)), Y: int64(math.Round(p[1] / tol)), Z: int64(math.Round(p[2] / tol))}
		id, ok := ids[key]
		if !ok {
			id = len(pos)
			ids[key] = id
			pos = append(pos, p)
			head = append(head, false)
		}
		head[id] = head[id] || (h.share[fv.k][fv.v] >= 0.5 && !h.taken[fv])
		return id
	}
	type edge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	count := map[edge]int{}
	var edges []edge
	for _, k := range h.parts {
		p := &h.m.Parts[k].D.Parts[h.m.Parts[k].Pi]
		n := len(p.Mesh.Positions)
		tri := func(t int) [3]int {
			if len(p.Mesh.Indices) >= 3 {
				return [3]int{int(p.Mesh.Indices[3*t]), int(p.Mesh.Indices[3*t+1]), int(p.Mesh.Indices[3*t+2])}
			}
			return [3]int{3 * t, 3*t + 1, 3*t + 2}
		}
		for t := range scenecore2.TriangleCount(p.Mesh) {
			c := tri(t)
			if c[0] >= n || c[1] >= n || c[2] >= n {
				continue
			}
			w := [3]int{weld(faceVert{k, c[0]}), weld(faceVert{k, c[1]}), weld(faceVert{k, c[2]})}
			for e := range 3 {
				a, b := w[e], w[(e+1)%3]
				if a == b {
					continue
				}
				ed := edge{min(a, b), max(a, b)}
				if count[ed] == 0 {
					edges = append(edges, ed)
				}
				count[ed]++
			}
		}
	}
	parent := make([]int, len(pos))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	var border []int
	for _, e := range edges {
		if count[e] != 1 || !head[e.A] || !head[e.B] {
			continue
		}
		ra, rb := find(e.A), find(e.B)
		if ra != rb {
			parent[max(ra, rb)] = min(ra, rb)
		}
		border = append(border, e.A, e.B)
	}
	slices.Sort(border)
	border = slices.Compact(border)
	loops := map[int][]int{}
	var roots []int
	for _, v := range border {
		r := find(v)
		if loops[r] == nil {
			roots = append(roots, r)
		}
		loops[r] = append(loops[r], v)
	}
	best, bestW := -1, 0.0
	var bestY float64
	for _, r := range roots {
		vs := loops[r]
		lo, hi := pos[vs[0]], pos[vs[0]]
		var mean [3]float64
		for _, v := range vs {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], pos[v][a]), max(hi[a], pos[v][a])
			}
			mean = scenecore1.Add3(mean, pos[v])
		}
		mean = scenesculpt.Scale3(mean, 1/float64(len(vs)))
		w := hi[0] - lo[0]
		if len(vs) < 4 || mean[2] < h.Cz() || math.Abs(mean[0]-h.Cx()) > 0.1*h.width() || mean[1] >= eyeY || mean[1] <= h.chin {
			continue
		}
		if w < 0.08*h.width() || w > 0.8*h.width() || hi[1]-lo[1] > 0.5*w || hi[2]-lo[2] > 0.6*w {
			continue
		}
		if w > bestW {
			best, bestW, bestY = r, w, mean[1]
			corners = [2][3]float64{pos[vs[0]], pos[vs[0]]}
			for _, v := range vs {
				if pos[v][0] < corners[0][0] {
					corners[0] = pos[v]
				}
				if pos[v][0] > corners[1][0] {
					corners[1] = pos[v]
				}
			}
		}
	}
	return bestY, corners, best >= 0
}

// mouthCrease finds the deepest horizontal fold in the profile of the face's middle between the chin and below the nose: the closed lips' seam.
func mouthCrease(h *faceHead, eyeY float64) (float64, bool) {
	const bins = 48
	y0, y1 := h.chin+0.1*(eyeY-h.chin), h.chin+0.55*(eyeY-h.chin)
	if y1 <= y0 {
		return 0, false
	}
	// The profile spans the chin to the eyes, so the fold's sides are seen past the searched range.
	lo, hi := h.chin, eyeY
	step := (hi - lo) / bins
	prof := make([]float64, bins)
	for i := range prof {
		prof[i] = math.Inf(-1)
	}
	for _, k := range h.parts {
		for v, p := range h.m.World[k] {
			if h.share[k][v] < 0.5 || h.taken[faceVert{k, v}] || math.Abs(p[0]-h.Cx()) > 0.06*h.width() || p[2] < h.Cz() || p[1] < lo || p[1] >= hi {
				continue
			}
			i := min(bins-1, int((p[1]-lo)/step))
			prof[i] = max(prof[i], p[2])
		}
	}
	const reach = 5
	need := 0.01 * h.height()
	best, bestDepth := -1, 0.0
	for i := range prof {
		y := lo + (float64(i)+0.5)*step
		if math.IsInf(prof[i], -1) || y < y0 || y > y1 {
			continue
		}
		// The depth below the highest chord spanning the bin: a fold dips under it, a face's bulge never does.
		depth := math.Inf(-1)
		for a := max(0, i-reach); a < i; a++ {
			for c := i + 1; c <= min(bins-1, i+reach); c++ {
				if math.IsInf(prof[a], -1) || math.IsInf(prof[c], -1) {
					continue
				}
				chord := prof[a] + (prof[c]-prof[a])*float64(i-a)/float64(c-a)
				depth = max(depth, chord-prof[i])
			}
		}
		if depth >= need && depth > bestDepth {
			best, bestDepth = i, depth
		}
	}
	if best < 0 {
		return 0, false
	}
	return lo + (float64(best)+0.5)*step, true
}

// fitLids finds the skin hugging each eyeball in front, above and below it, and how much of each vertex's Head weight each lid takes; or reports why the lids cannot be told.
func fitLids(h *faceHead, eyes []faceEyeball) ([2][2]map[faceVert]float64, string) {
	var lids [2][2]map[faceVert]float64
	cosIn, cosOut := math.Cos(55*math.Pi/180), math.Cos(85*math.Pi/180)
	for s, e := range eyes {
		lids[s] = [2]map[faceVert]float64{{}, {}}
		up := scenelod.V3(e.rot.RotateVec3(math3d.Vec3{Y: 1}))
		var upper, lower int
		for _, k := range h.parts {
			for v, p := range h.m.World[k] {
				fv := faceVert{k, v}
				if h.taken[fv] || h.share[k][v] <= 0 {
					continue
				}
				d := scenecore3.Sub3(p, e.c)
				r := scenesculpt.Norm3(d)
				if r > 1.45*e.r || r < 1e-9 {
					continue
				}
				w := (1 - sceneproctex.Smoothstep(1.2*e.r, 1.45*e.r, r)) * sceneproctex.Smoothstep(cosOut, cosIn, scenecore3.Dot3(d, e.fwd)/r)
				if w <= 1e-4 {
					continue
				}
				dy := scenecore3.Dot3(d, up)
				top := sceneproctex.Smoothstep(-0.15*e.r, 0.15*e.r, dy)
				if top > 0 {
					lids[s][0][fv] = w * top
				}
				if top < 1 {
					lids[s][1][fv] = w * (1 - top)
				}
				if w >= 0.5 && dy > 0.2*e.r {
					upper++
				}
				if w >= 0.5 && dy < -0.2*e.r {
					lower++
				}
			}
		}
		if upper < 3 || lower < 3 {
			return lids, fmt.Sprintf("no lid skin hugs the %s eyeball above and below it (%d vertices above, %d below)", [2]string{"right", "left"}[s], upper, lower)
		}
	}
	return lids, ""
}

// lidVerts lists every vertex any lid takes weight from.
func lidVerts(lids [2][2]map[faceVert]float64) map[faceVert]bool {
	out := map[faceVert]bool{}
	for s := range 2 {
		for ul := range 2 {
			for fv := range lids[s][ul] {
				out[fv] = true
			}
		}
	}
	return out
}

func sortedFaceVerts(set map[faceVert]bool) []faceVert {
	out := make([]faceVert, 0, len(set))
	for fv := range set {
		out = append(out, fv)
	}
	slices.SortFunc(out, cmpFaceVert)
	return out
}

// shiftHeadWeight moves shares of a vertex's Head weight onto the joints of add, keeping at most four influences that sum to one. Shares summing past one are scaled to take all of it. It reports whether the vertex changed.
func shiftHeadWeight(h *faceHead, fv faceVert, add map[uint16]float64) bool {
	p := &h.m.Parts[fv.k].D.Parts[h.m.Parts[fv.k].Pi]
	hw := h.share[fv.k][fv.v]
	total := 0.0
	for _, w := range add {
		total += w
	}
	if hw <= 0 || total <= 0 {
		return false
	}
	scale := hw
	if total > 1 {
		scale = hw / total
	}
	es := scenecore6.UnpackInfluences(p.Skin.Joints[fv.v], p.Skin.Weights[fv.v])
	for i := range es {
		if int(es[i].Joint) == h.head {
			es[i].Weight -= scale * total
		}
	}
	joints := make([]uint16, 0, len(add))
	for j := range add {
		joints = append(joints, j)
	}
	slices.Sort(joints)
	for _, j := range joints {
		es = append(es, scenecore3.JointWeight{Joint: j, Weight: scale * add[j]})
	}
	p.Skin.Joints[fv.v], p.Skin.Weights[fv.v], _ = scenecore7.PackInfluences(es, 4, uint16(h.head))
	h.share[fv.k][fv.v] = max(0, hw-scale*total)
	return true
}

// addSkinJoint adds a joint named name under the skin's joint parent, at the rest world position at and turned by rot from the parent, bound as the parent is, so vertices weighted to it lie at rest where the parent's own do; it returns the joint's index in the skin.
func addSkinJoint(sk *scenemodel.Skin, parent int, name string, at math3d.Vec3, rot math3d.Quat) (int, error) {
	pn := sk.Joints[parent]
	toBind := pn.WorldMatrix()
	if parent < len(sk.InverseBind) {
		toBind = toBind.Mul(sk.InverseBind[parent])
	}
	inv, ok := pn.WorldMatrix().Inverse()
	if !ok {
		return 0, fmt.Errorf("the %s joint's transform is singular", pn.Name)
	}
	n := scene3d.NewNode(name)
	n.SetPosition(inv.TransformPoint(at))
	n.SetRotation(rot)
	if err := pn.AddChild(n); err != nil {
		return 0, err
	}
	jw, ok := n.WorldMatrix().Inverse()
	if !ok {
		return 0, fmt.Errorf("the %s joint's transform is singular", name)
	}
	for len(sk.InverseBind) < len(sk.Joints) {
		sk.InverseBind = append(sk.InverseBind, math3d.Mat4Identity())
	}
	sk.Joints = append(sk.Joints, n)
	sk.InverseBind = append(sk.InverseBind, jw.Mul(toBind))
	return len(sk.Joints) - 1, nil
}
