package sceneface

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// The brow, cheek and lip joints AddFaceBones adds, right first as the eye joints are: an inner and an outer brow over each eye, a cheek below and outside each eye, and the upper and lower lip, then the right and left mouth corners.
var (
	browJoints  = [2][2]string{{"RightInnerBrow", "RightOuterBrow"}, {"LeftInnerBrow", "LeftOuterBrow"}}
	cheekJoints = [2]string{"RightCheek", "LeftCheek"}
	lipJoints   = [4]string{"UpperLip", "LowerLip", "RightLipCorner", "LeftLipCorner"}
)

// FaceRegion is a brow, cheek or lip joint AddFaceBones added, taking the skin of the face's front around it.
type FaceRegion struct {
	Joint string         `json:"joint"`
	Pivot scenecore2.Vec `json:"pivot"`
	// From says what placed it: eyes (the loose eyeballs found in the head) or proportion (a head's usual proportions) for brows and cheeks, and for lips how the mouth line was found: seam, crease or given.
	From string `json:"from"`
	// Vertices are the vertices that now take some of their weight from the joint.
	Vertices int `json:"vertices"`
}

// faceRegionFit is one brow, cheek or lip joint to add: its kind and name, where it pivots, the ellipse of the face's front it takes weight from (centre cx, cy and radii rx, ry across and up), the side of the face it keeps to (-1 right, +1 left, 0 both) within edge of the centre line, the side of the mouth line it keeps to (-1 below, +1 above, 0 both) over a band, and what placed it.
type faceRegionFit struct {
	kind, joint    string
	pivot          [3]float64
	cx, cy, rx, ry float64
	side, edge     float64
	cut            int
	line, band     float64
	from           string
	// underJaw hangs the joint from Jaw, where the rig has one, so the lower lip opens with the jaw.
	underJaw bool
}

// weight is how much of the weight on Head and Jaw a vertex at rest position p gives the region's joint: 1 at the ellipse's centre, fading to 0 at its rim, only on the face's front and on the region's side of the centre line and the mouth line.
func (r *faceRegionFit) weight(h *faceHead, p [3]float64) float64 {
	dx, dy := (p[0]-r.cx)/r.rx, (p[1]-r.cy)/r.ry
	q := dx*dx + dy*dy
	if q >= 1 {
		return 0
	}
	w := (1 - q) * (1 - q)
	w *= sceneproctex.Smoothstep(h.Cz()+0.1*h.depth(), h.Cz()+0.3*h.depth(), p[2])
	if r.side != 0 {
		w *= sceneproctex.Smoothstep(0, r.edge, r.side*(p[0]-h.Cx()))
	}
	switch r.cut {
	case 1:
		w *= sceneproctex.Smoothstep(r.line, r.line+r.band, p[1])
	case -1:
		w *= 1 - sceneproctex.Smoothstep(r.line-r.band, r.line, p[1])
	}
	return w
}

// fitFaceRegions places the joints of kinds, brows, cheeks and lips, on h: the brows over the eyes, the cheeks below and outside them toward the mouth, from the eyeballs when given else a head's usual proportions about eyeY, and the lips about the mouth line, which they need.
func fitFaceRegions(h *faceHead, kinds []string, eyes []faceEyeball, eyeY float64, mouth *faceMouth) []faceRegionFit {
	H, W := h.height(), h.width()
	from := PlacedProportion
	ex := [2]float64{h.Cx() - 0.2*W, h.Cx() + 0.2*W}
	browY := eyeY + 0.11*H
	if len(eyes) == 2 {
		from = PlacedEyes
		ex = [2]float64{eyes[0].c[0], eyes[1].c[0]}
		eyeY = (eyes[0].c[1] + eyes[1].c[1]) / 2
		browY = eyeY + max(0.11*H, 2*max(eyes[0].r, eyes[1].r))
	}
	// d is how far each eye lies from the centre line.
	d := max((ex[1]-ex[0])/2, 0.05*W)
	front := func(x, y float64) [3]float64 { return [3]float64{x, y, surfaceFront(h, x, y, h.hi[2])} }
	var out []faceRegionFit
	for _, k := range kinds {
		switch k {
		case FaceBoneBrows:
			for s, side := range [2]float64{-1, 1} {
				for io, at := range [2]float64{0.55, 1.45} {
					x, y := h.Cx()+side*at*d, browY-0.01*H*float64(io)
					out = append(out, faceRegionFit{kind: k, joint: browJoints[s][io], pivot: front(x, y), cx: x, cy: y, rx: [2]float64{0.5, 0.6}[io] * d, ry: 0.06 * H, side: side, edge: 0.1 * d, from: from})
				}
			}
		case FaceBoneCheeks:
			y := eyeY - 0.14*H
			if mouth != nil {
				y = mouth.y + 0.55*(eyeY-mouth.y)
			}
			for s, side := range [2]float64{-1, 1} {
				x := h.Cx() + side*1.25*d
				out = append(out, faceRegionFit{kind: k, joint: cheekJoints[s], pivot: front(x, y), cx: x, cy: y, rx: 0.75 * d, ry: 0.1 * H, side: side, edge: 0.1 * d, from: from})
			}
		case FaceBoneLips:
			half, lip, band := mouth.half, 0.03*H, 0.01*H
			for ul, side := range [2]float64{1, -1} {
				y := mouth.y + side*lip
				out = append(out, faceRegionFit{kind: k, joint: lipJoints[ul], pivot: front(h.Cx(), y), cx: h.Cx(), cy: y, rx: 0.9 * half, ry: 1.5 * lip, cut: int(side), line: mouth.y, band: band, from: mouth.how, underJaw: side < 0})
			}
			for s, side := range [2]float64{-1, 1} {
				c := mouth.corners[s]
				out = append(out, faceRegionFit{kind: k, joint: lipJoints[2+s], pivot: c, cx: c[0], cy: c[1], rx: 0.45 * half, ry: 1.5 * lip, side: side, edge: 0.1 * half, from: mouth.how})
			}
		}
	}
	return out
}

// addFaceRegions adds the joints of fits under Head, the lower lip under Jaw where the rig has one, each turned as Head is, and moves to each its share of every nearby vertex's weight on Head and Jaw, reporting them in rep.
func addFaceRegions(h *faceHead, rep *FaceBonesReport, fits []faceRegionFit) error {
	headRot := h.sk.Joints[h.head].WorldTransform().Rot.Norm()
	jaw := slices.IndexFunc(h.sk.Joints, func(j *scene3d.Node) bool { return j != nil && j.Name == scenecore1.JawJoint })
	from := []int{h.head}
	if jaw >= 0 {
		from = append(from, jaw)
	}
	idx := make([]int, len(fits))
	for i, f := range fits {
		parent := h.head
		if f.underJaw && jaw >= 0 {
			parent = jaw
		}
		rot := h.sk.Joints[parent].WorldTransform().Rot.Norm().Inverse().Mul(headRot).Norm()
		ji, err := addSkinJoint(h.sk, parent, f.joint, scenecore1.V32(f.pivot), rot)
		if err != nil {
			return err
		}
		idx[i] = ji
	}
	counts := make([]int, len(fits))
	for _, k := range h.parts {
		for v, p := range h.m.World[k] {
			fv := faceVert{k, v}
			if h.taken[fv] {
				continue
			}
			add := map[uint16]float64{}
			var took []int
			for i := range fits {
				if w := fits[i].weight(h, p); w > 1e-4 {
					add[uint16(idx[i])] += w
					took = append(took, i)
				}
			}
			if len(add) > 0 && shiftFaceWeight(h, fv, from, add) {
				for _, i := range took {
					counts[i]++
				}
			}
		}
	}
	for i, f := range fits {
		r := FaceRegion{Joint: f.joint, Pivot: scenescatter.InternalVec(scenecore1.V32(f.pivot)), From: f.from, Vertices: counts[i]}
		switch f.kind {
		case FaceBoneBrows:
			rep.Brows = append(rep.Brows, r)
		case FaceBoneCheeks:
			rep.Cheeks = append(rep.Cheeks, r)
		case FaceBoneLips:
			rep.Lips = append(rep.Lips, r)
		}
	}
	return nil
}

// shiftFaceWeight moves shares of a vertex's weight on the joints of from onto the joints of add, as shiftHeadWeight does for Head alone, taking from each of them in proportion, and keeps h's Head shares current. It reports whether the vertex changed.
func shiftFaceWeight(h *faceHead, fv faceVert, from []int, add map[uint16]float64) bool {
	p := &h.m.Parts[fv.k].D.Parts[h.m.Parts[fv.k].Pi]
	es := scenecore6.UnpackInfluences(p.Skin.Joints[fv.v], p.Skin.Weights[fv.v])
	avail, total := 0.0, 0.0
	for _, e := range es {
		if slices.Contains(from, int(e.Joint)) {
			avail += e.Weight
		}
	}
	joints := make([]uint16, 0, len(add))
	for j := range add {
		joints = append(joints, j)
	}
	slices.Sort(joints)
	// Sum in joint order: map order would make the float total, and so the packed weights, vary between runs.
	for _, j := range joints {
		total += add[j]
	}
	if avail <= 0 || total <= 0 {
		return false
	}
	scale := avail
	if total > 1 {
		scale = avail / total
	}
	keep := 1 - scale*total/avail
	for i := range es {
		if slices.Contains(from, int(es[i].Joint)) {
			es[i].Weight *= keep
		}
	}
	for _, j := range joints {
		es = append(es, scenecore3.JointWeight{Joint: j, Weight: scale * add[j]})
	}
	p.Skin.Joints[fv.v], p.Skin.Weights[fv.v], _ = scenecore7.PackInfluences(es, 4, uint16(h.head))
	h.share[fv.k][fv.v] *= keep
	return true
}

// regionEyes are the eyeballs that place the brows and cheeks: those the eyes kind found, else the head's own when it has loose ones, which then stay with Head rather than going to a brow or cheek; nil when it has none.
func regionEyes(h *faceHead, eyes []faceEyeball) []faceEyeball {
	if len(eyes) == 2 {
		return eyes
	}
	found, _ := findEyeballs(h)
	for _, e := range found {
		for _, fv := range e.verts {
			h.taken[fv] = true
		}
	}
	return found
}
