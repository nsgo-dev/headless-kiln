package sceneface

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/faceart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// eyeGrowAcross and eyeGrowUp are how much wider and taller the face parts' eyes are than the concept's measured fissures.
const (
	EyeGrowAcross = 1.15
	EyeGrowUp     = 1.3
)

// facePartsSkin is the material of the head template's skin, the one face part with an outline.
const FacePartsSkin = scenecore1.FacePartsName + "Skin"

// facePartsSkinFront is the template's skin round the eyes and mouth, drawn without an outline.
const FacePartsSkinFront = scenecore1.FacePartsName + "SkinFront"

// FacePartsReport is what AddFaceParts did: where it placed the concept's face on the model, how well the concept's head and the model's lined up, and how the model's face was replaced.
type FacePartsReport struct {
	// Frame maps concept pixels to world X and Y: X = Frame[0]*px + Frame[1]*py + Frame[2], Y = Frame[3]*px + Frame[4]*py + Frame[5].
	Frame [6]float64 `json:"frame"`
	// IoU is how much of the concept's head silhouette, down to its chin, and the model's overlap once registered.
	IoU   float64 `json:"iou"`
	Chin  float64 `json:"chin"`
	Crown float64 `json:"crown"`
	// Hairline is the height above which the head template's skin is painted the hair's colour on the forehead.
	Hairline float64 `json:"hairline"`
	// EyeRight, EyeLeft and Mouth are the features' centres seen from the front, in metres.
	EyeRight [2]float64 `json:"eyeRight"`
	EyeLeft  [2]float64 `json:"eyeLeft"`
	Mouth    [2]float64 `json:"mouth"`
	// Removed is how many of the model's face triangles the template replaced, Conformed how many template vertices moved under the hair.
	Removed   int    `json:"removed"`
	Conformed int    `json:"conformed"`
	Triangles int    `json:"triangles"`
	Atlas     string `json:"atlas"`
}

// faceFit is the head template fitted to a model's head and registered to the concept's front view, before anything of the model changes.
type FaceFit struct {
	M                *FaceMesh `json:"-" yaml:"-" xml:"-"`
	R                *FaceRaster
	Cf               *faceart.Face `json:"-" yaml:"-" xml:"-"`
	Fr               faceart.Frame `json:"-" yaml:"-" xml:"-"`
	Kit              *faceart.Kit
	Rep              *FacePartsReport `json:"-" yaml:"-" xml:"-"`
	Chin, Hairline   float64          `json:"-" yaml:"-" xml:"-"`
	FaceIdx, HairIdx int
	// skin is the template's head skin, moved under the model's hair where it pokes through.
	Skin []faceart.V3 `json:"-" yaml:"-" xml:"-"`
}

// restFaceMesh is every visible part of b at rest in world space.
func RestFaceMesh(b *scenemodel.Built) *FaceMesh {
	m := &FaceMesh{Parts: scenecore5.VisibleDrawableParts(b)}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	m.World = make([][][3]float64, len(m.Parts))
	m.Normals = make([][][3]float64, len(m.Parts))
	for k, dp := range m.Parts {
		p := &dp.D.Parts[dp.Pi]
		mv := scenecore5.RestVertexMatrices(dp.D, p, jms)
		wp := make([][3]float64, len(p.Mesh.Positions))
		var wn [][3]float64
		if len(p.Mesh.Normals) == len(wp) {
			wn = make([][3]float64, len(wp))
		}
		for v, pos := range p.Mesh.Positions {
			mm := mv(v)
			q := mm.TransformPoint(pos)
			wp[v] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
			if wn != nil {
				n := mm.Mat3().MulVec3(p.Mesh.Normals[v])
				wn[v] = scenesculpt.Unit3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
			}
		}
		m.World[k], m.Normals[k] = wp, wn
	}
	return m
}

// frontParts are the parts most often nearest the front between the eyes, the face, and over the crown, the hair; -1 for none.
func FrontParts(r *FaceRaster, hf HeadFrame) (face, hair int) {
	count := func(y0, y1 float64) int {
		n := map[int32]int{}
		for y := y0; y < y1; y += r.Px {
			for x := hf.Cx - 3*r.Px; x <= hf.Cx+3*r.Px; x += r.Px {
				if at, ok := r.At(x, y); ok && r.Part[at] >= 0 {
					n[r.Part[at]]++
				}
			}
		}
		best, bn := -1, 0
		for p, c := range n {
			if c > bn || c == bn && int(p) < best {
				best, bn = int(p), c
			}
		}
		return best
	}
	hgt := hf.Top - hf.Neck
	face = count(hf.Neck+0.3*hgt, hf.Neck+0.55*hgt)
	hair = count(hf.Top-0.08*hgt, hf.Top)
	if hair == face {
		hair = -1
	}
	return face, hair
}

// measureHeadShape measures the head template's cross-sections off the model's face: its width where the face shows, its depth at the centre line beside the nose, and how flat it is from the depth across it, from the concept's chin up to where the hair covers the face, then a dome closing under the hair at the crown.
// faceStep is the step back in depth between neighbouring pixels that marks the face's edge over something behind it.
const faceStep = 0.012

func MeasureHeadShape(r, rf *FaceRaster, fr faceart.Frame, cf *faceart.Face, hf HeadFrame) (shape basebody.Shape, chin, crown, hairline float64, err error) {
	chin = fr.World(cf.Chin)[1]
	mouthY := fr.World(cf.Mouth.Center)[1]
	cx := hf.Cx
	depth := func(x, y float64) (float64, bool) {
		at, ok := rf.At(x, y)
		if !ok || math.IsInf(rf.Depth[at], -1) {
			return 0, false
		}
		return rf.Depth[at], true
	}
	var rows []basebody.Row
	const step = 0.003
	var faceTop float64
	for y := chin + step; y < hf.Top; y += step {
		// The face's extent across this row, from the centre out.
		// Below the mouth a step back in depth ends it too: there the neck, part of the same mesh, lies behind the jaw's edge.
		jaw := y < mouthY
		edge := func(dir float64) (float64, bool) {
			last, prev := cx, math.NaN()
			for x := cx; ; x += dir * r.Px {
				z, ok := depth(x, y)
				if !ok {
					return last, false
				}
				if jaw && !math.IsNaN(prev) && prev-z > faceStep {
					return last, true
				}
				last, prev = x, z
			}
		}
		lo, stepL := edge(-1)
		hi, _ := edge(1)
		hv := max(cx-lo, hi-cx)
		zl, okl := depth(cx-0.012, y)
		zr, okr := depth(cx+0.012, y)
		if hv < 0.015 || !okl || !okr {
			if len(rows) > 3 {
				break
			}
			continue
		}
		front := (zl+zr)/2 + 0.0012
		// Where the face's edge is the model's silhouette, the template keeps to it; under the hair it reaches a little past.
		pad := 0.006
		if at, ok := r.At(lo-2*r.Px, y); stepL || ok && math.IsInf(r.Depth[at], -1) {
			pad = 0.0005
		}
		hw := hv + pad
		back := front - 2.1*hw
		// The flatness: the exponent that puts the surface at the depth measured 0.6 of the way out.
		n := 2.4
		z6l, ok1 := depth(cx-0.6*hv, y)
		z6r, ok2 := depth(cx+0.6*hv, y)
		if ok1 && ok2 {
			zc, hd := (front+back)/2, (front-back)/2
			dz := min(max(((z6l+z6r)/2-zc)/hd, 0.05), 0.999)
			dx := 0.6 * hv / hw
			lo, hiN := 1.6, 6.0
			for range 40 {
				mid := (lo + hiN) / 2
				if math.Pow(dx, mid)+math.Pow(dz, mid) > 1 {
					lo = mid
				} else {
					hiN = mid
				}
			}
			n = (lo + hiN) / 2
		}
		rows = append(rows, basebody.Row{Y: y, HalfWidth: hw, Front: front, Back: back, N: n})
		faceTop = y
	}
	if len(rows) < 8 {
		return basebody.Shape{}, 0, 0, 0, fmt.Errorf("face parts: the model's face measures only %d rows", len(rows))
	}
	// Smooth the measures over a few rows; a mesh's facets show in them.
	sm := slices.Clone(rows)
	for i := range rows {
		var acc basebody.Row
		nn := 0.0
		for j := max(i-2, 0); j <= min(i+2, len(rows)-1); j++ {
			acc.HalfWidth += rows[j].HalfWidth
			acc.Front += rows[j].Front
			acc.Back += rows[j].Back
			acc.N += rows[j].N
			nn++
		}
		sm[i] = basebody.Row{Y: rows[i].Y, HalfWidth: acc.HalfWidth / nn, Front: acc.Front / nn, Back: acc.Back / nn, N: acc.N / nn}
	}
	rows = sm
	// The chin's tip.
	c0 := rows[0]
	tipZ := c0.Front
	if z, ok := depth(cx, chin+0.001); ok {
		tipZ = z
	}
	rows = append([]basebody.Row{{Y: chin, HalfWidth: 0.004, Front: tipZ, Back: tipZ - 0.03, N: 2}}, rows...)
	// The dome: from the last measured row, closing an ellipse to the crown under the hair.
	last := rows[len(rows)-1]
	crown = hf.Top - 0.012
	zc := (last.Front + last.Back) / 2
	for y := faceTop + 0.006; y < crown; y += 0.006 {
		t := (y - faceTop) / (crown - faceTop)
		s := math.Sqrt(max(1-t*t, 0))
		rows = append(rows, basebody.Row{Y: y, HalfWidth: last.HalfWidth * s, Front: zc + (last.Front-zc)*s, Back: zc - (zc-last.Back)*s, N: scenesculpt.Lerp(last.N, 2, t)})
	}
	rows = append(rows, basebody.Row{Y: crown, HalfWidth: 0.002, Front: zc + 0.002, Back: zc - 0.002, N: 2})
	// The hairline: the higher of the concept's and the highest the model's face shows on the centre line; a model's forehead may belong to its hair part.
	hairline = max(faceTop, fr.World(cf.Hairline)[1])
	for y := faceTop; y < hf.Top; y += r.Px {
		if _, ok := depth(cx, y); ok {
			hairline = max(hairline, y)
		}
	}
	return basebody.Shape{CX: cx, Rows: rows}, chin, crown, hairline, nil
}

// hairClear is how far under the hair the template's skin stays.
const hairClear = 0.0015

// conformUnderHair pulls every skin vertex that lies outside the hair's inner surface, looking out from origin, back under it, and returns how many moved.
func ConformUnderHair(skin []faceart.V3, origin faceart.V3, hair [][3]float64, dp scenecore3.DrawablePart) int {
	idx := dp.D.Parts[dp.Pi].Mesh.Indices
	type tri struct{ a, b, c [3]float64 }
	var tris []tri
	for t := 0; t+2 < len(idx); t += 3 {
		tris = append(tris, tri{hair[idx[t]], hair[idx[t+1]], hair[idx[t+2]]})
	}
	moved := 0
	for v, p := range skin {
		d := scenecore3.Sub3(p, origin)
		dist := scenesculpt.Norm3(d)
		if dist == 0 {
			continue
		}
		dir := scenesculpt.Scale3(d, 1/dist)
		best := math.Inf(1)
		for _, t := range tris {
			if h, ok := rayTriangle(origin, dir, t.a, t.b, t.c); ok && h < best {
				best = h
			}
		}
		if best < dist+hairClear {
			skin[v] = scenecore1.Add3(origin, scenesculpt.Scale3(dir, best-hairClear))
			moved++
		}
	}
	return moved
}

// rayTriangle is the distance along the ray from o in unit direction d to triangle abc, Möller and Trumbore's test.
func rayTriangle(o, d, a, b, c [3]float64) (float64, bool) {
	e1, e2 := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)
	pv := scenecore3.Cross3(d, e2)
	det := scenecore3.Dot3(e1, pv)
	if math.Abs(det) < 1e-14 {
		return 0, false
	}
	inv := 1 / det
	tv := scenecore3.Sub3(o, a)
	u := scenecore3.Dot3(tv, pv) * inv
	if u < 0 || u > 1 {
		return 0, false
	}
	qv := scenecore3.Cross3(tv, e1)
	w := scenecore3.Dot3(d, qv) * inv
	if w < 0 || u+w > 1 {
		return 0, false
	}
	t := scenecore3.Dot3(e2, qv) * inv
	return t, t > 1e-6
}

// faceReach is how far outside the template a face triangle may lie and still be one it replaces.
const faceReach = 0.015

// removeCoveredFace drops the triangles of the model's face part that the head template covers: inside it, or within faceReach of its surface above its chin. The neck under the jaw stays. It returns how many it dropped.
// eyeRegion is the world box, x0, y0, x1, y1, around the concept's eyes and brows, with a margin of a quarter of an eye's width.
func EyeRegion(cf *faceart.Face, fr faceart.Frame) [4]float64 {
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	grow := func(q faceart.Pt) {
		w := fr.World(q)
		box = [4]float64{min(box[0], w[0]), min(box[1], w[1]), max(box[2], w[0]), max(box[3], w[1])}
	}
	m := 0.0
	for _, e := range cf.Eyes {
		for _, q := range slices.Concat(e.Upper, e.Lower, []faceart.Pt{e.Wing}) {
			grow(q)
		}
		m = max(m, e.Width()*fr.Scale()/4)
	}
	for _, b := range cf.Brows {
		for _, q := range b.Line {
			grow(q)
		}
	}
	return [4]float64{box[0] - m, box[1] - m, box[2] + m, box[3] + m}
}

func RemoveCoveredFace(dp scenecore3.DrawablePart, world [][3]float64, head *basebody.Head, chin float64, boxes [][4]float64, whole bool) int {
	p := &dp.D.Parts[dp.Pi]
	o := head.Spec.Origin
	var keep []uint32
	removed := 0
	for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
		a, b, c := world[p.Mesh.Indices[t]], world[p.Mesh.Indices[t+1]], world[p.Mesh.Indices[t+2]]
		cen := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(a, b), c), 1.0/3)
		d := scenecore3.Sub3(cen, o)
		dist := scenesculpt.Norm3(d)
		if dist == 0 {
			keep = append(keep, p.Mesh.Indices[t], p.Mesh.Indices[t+1], p.Mesh.Indices[t+2])
			continue
		}
		s := head.Spec.Shape.Cast(o, scenesculpt.Scale3(d, 1/dist))
		surf := scenesculpt.Norm3(scenecore3.Sub3(s, o))
		near := dist < surf+faceReach
		gone := whole && (dist < surf || near && cen[1] > chin-0.004)
		// Over the eyes and mouth the template's lids and lips move over whatever the model has there, so none of it stays.
		for _, bx := range boxes {
			if cen[0] > bx[0] && cen[0] < bx[2] && cen[1] > bx[1] && cen[1] < bx[3] && cen[2] > o[2] && (whole || near) {
				gone = true
			}
		}
		if gone {
			removed++
			continue
		}
		keep = append(keep, p.Mesh.Indices[t], p.Mesh.Indices[t+1], p.Mesh.Indices[t+2])
	}
	p.Mesh.Indices = keep
	return removed
}

// underChinReach is how far out from the head template's surface, below the chin, the model's face is the jaw's underside.
const underChinReach = 0.06

// removeUnderChin drops the face's triangles below the chin and within underChinReach of the head template, and returns how many went: the generated jaw's underside and the top of its neck, which the template's chin leaves showing as slivers when a template body's neck stands there.
func RemoveUnderChin(dp scenecore3.DrawablePart, world [][3]float64, head *basebody.Head, chin float64) int {
	p := &dp.D.Parts[dp.Pi]
	o := head.Spec.Origin
	var keep []uint32
	removed := 0
	for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
		a, b, c := world[p.Mesh.Indices[t]], world[p.Mesh.Indices[t+1]], world[p.Mesh.Indices[t+2]]
		cen := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(a, b), c), 1.0/3)
		d := scenecore3.Sub3(cen, o)
		if dist := scenesculpt.Norm3(d); dist > 0 && cen[1] < chin {
			if s := head.Spec.Shape.Cast(o, scenesculpt.Scale3(d, 1/dist)); dist < scenesculpt.Norm3(scenecore3.Sub3(s, o))+underChinReach {
				removed++
				continue
			}
		}
		keep = append(keep, p.Mesh.Indices[t], p.Mesh.Indices[t+1], p.Mesh.Indices[t+2])
	}
	p.Mesh.Indices = keep
	return removed
}

// mouthRegion is the world box, x0, y0, x1, y1, around the concept's mouth, with room for it to open.
func MouthRegion(cf *faceart.Face, fr faceart.Frame) [4]float64 {
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, q := range cf.Mouth.Line {
		w := fr.World(q)
		box = [4]float64{min(box[0], w[0]), min(box[1], w[1]), max(box[2], w[0]), max(box[3], w[1])}
	}
	wd := box[2] - box[0]
	return [4]float64{box[0] - 0.35*wd, box[1] - 0.6*wd, box[2] + 0.35*wd, box[3] + 0.3*wd}
}

// removeStrayHair drops the hair's triangles in front of the eyes whose texels are not the hair's colour, hair: the generated model paints the concept's eyes onto strands that cross them, and the template's eyes move under that paint.
func RemoveStrayHair(dp scenecore3.DrawablePart, world [][3]float64, hair faceart.RGB, o faceart.V3, eyes [4]float64) int {
	p := &dp.D.Parts[dp.Pi]
	t := p.Material.BaseColorTexture
	uvs := sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.BaseColor)
	if t == nil || t.Image == nil || len(uvs) != len(world) {
		return 0
	}
	bd := t.Image.Bounds()
	var keep []uint32
	removed := 0
	for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
		ia, ib, ic := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
		cen := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(world[ia], world[ib]), world[ic]), 1.0/3)
		if cen[0] > eyes[0] && cen[0] < eyes[2] && cen[1] > eyes[1] && cen[1] < eyes[3] && cen[2] > o[2] {
			uv := uvs[ia].Add(uvs[ib]).Add(uvs[ic]).Scale(1.0 / 3)
			u, v := float64(uv.X)-math.Floor(float64(uv.X)), float64(uv.Y)-math.Floor(float64(uv.Y))
			cr, cg, cb, _ := t.Image.At(bd.Min.X+min(int(u*float64(bd.Dx())), bd.Dx()-1), bd.Min.Y+min(int(v*float64(bd.Dy())), bd.Dy()-1)).RGBA()
			c := [3]float64{float64(cr) / 65535, float64(cg) / 65535, float64(cb) / 65535}
			if !HairColoured(c, hair) {
				removed++
				continue
			}
		}
		keep = append(keep, ia, ib, ic)
	}
	p.Mesh.Indices = keep
	return removed
}

// HairColoured reports whether c, an sRGB colour, reads as the hair's colour hair: its chroma within strayChroma of the hair's, and not as dark as the lashes and lines drawn over it.
func HairColoured(c, hair [3]float64) bool {
	chroma := func(c [3]float64) [3]float64 {
		m := (c[0] + c[1] + c[2]) / 3
		return [3]float64{c[0] - m, c[1] - m, c[2] - m}
	}
	cc, hc := chroma(c), chroma(hair)
	d := max(math.Abs(cc[0]-hc[0]), math.Abs(cc[1]-hc[1]), math.Abs(cc[2]-hc[2]))
	return d <= strayChroma && 0.299*c[0]+0.587*c[1]+0.114*c[2] >= 0.25
}

// strayChroma is how far a hair texel's chroma may stray from the hair's before removeStrayHair takes it for painted face.
const strayChroma = 0.08

// facePart is one part of the FaceParts drawable: the kit parts it merges, each from offset on.
type facePart struct {
	Part   *scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	kit    []int
	offset []int
	// verts are the kit part's vertices the part holds, in order, nil for all of them.
	verts [][]int
}

// addFacePartsDrawable adds the kit to b as the FaceParts drawable, a part per layer, skinned to the head, jaw and eye joints it adds under the head joint, and returns its parts.
func AddFacePartsDrawable(b *scenemodel.Built, kit *faceart.Kit, skin []faceart.V3, face scenemodel.Material, r *FaceRaster, faceIdx, hairIdx int, hairline float64, boxes [][4]float64) ([]facePart, error) {
	var body *scenemodel.Drawable
	head := -1
	for _, dr := range b.Drawables {
		if dr == nil || dr.Node == nil || !scenecore4.NodeChainVisible(dr.Node) || dr.Skin == nil {
			continue
		}
		for ji, j := range dr.Skin.Joints {
			if j != nil && j.Name == "Head" {
				body, head = dr, ji
				break
			}
		}
		if head >= 0 {
			break
		}
	}
	if body == nil {
		return nil, errors.New("face parts: the model has no Head joint; rig it first")
	}
	sk := body.Skin
	headNode := sk.Joints[head]
	toBind := headNode.WorldMatrix()
	if head < len(sk.InverseBind) {
		toBind = toBind.Mul(sk.InverseBind[head])
	}
	inv, ok := toBind.Inverse()
	if !ok {
		return nil, errors.New("face parts: the head's rest transform is singular")
	}
	// The joints: found by name, or added under the head at the template's jaw pivot and eyeball centres.
	joint := func(name string, at faceart.V3) (int, error) {
		for ji, j := range sk.Joints {
			if j != nil && j.Name == name {
				return ji, nil
			}
		}
		return addSkinJoint(sk, head, name, scenecore1.V32(at), math3d.QuatIdentity())
	}
	var bones [4]int
	var err error
	bones[faceart.BoneHead] = head
	if bones[faceart.BoneJaw], err = joint(scenecore1.JawJoint, kit.Head.JawPivot); err != nil {
		return nil, err
	}
	if bones[faceart.BoneEyeRight], err = joint(scenecore1.RightEyeJoint, kit.Head.EyeCenter[0]); err != nil {
		return nil, err
	}
	if bones[faceart.BoneEyeLeft], err = joint(scenecore1.LeftEyeJoint, kit.Head.EyeCenter[1]); err != nil {
		return nil, err
	}
	parent := body.Node.Parent()
	if parent == nil {
		parent = body.Node
	}
	node := scene3d.NewNode(scenecore1.FacePartsName)
	if err := parent.AddChild(node); err != nil {
		return nil, err
	}
	var meshID, matID uint32
	for _, dr := range b.Drawables {
		if dr == nil {
			continue
		}
		for _, p := range dr.Parts {
			meshID, matID = max(meshID, p.MeshID), max(matID, p.MaterialID)
			for _, l := range p.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	// The textures: the atlas, and the skin painted the face's colour, read off the model's face between the eyes.
	atlas := &scenemodel.Texture{Name: scenecore1.FacePartsName + "_atlas", Image: kit.Atlas(), Sampler: render3d.SamplerLinearClamp()}
	skinColor := faceSkinColor(r, faceIdx, kit)
	hair := skinColor
	if hairIdx >= 0 {
		hair = PartColor(r, hairIdx)
	}
	// A template body takes the face's skin colour, so the neck meets the jaw without a seam.
	for _, dr := range b.Drawables {
		if !sceneassembly.IsTemplateBody(dr) {
			continue
		}
		for i := range dr.Parts {
			dr.Parts[i].Material.BaseColor = math3d.Vec4{X: float32(scenecore1.SrgbToLinear(skinColor[0])), Y: float32(scenecore1.SrgbToLinear(skinColor[1])), Z: float32(scenecore1.SrgbToLinear(skinColor[2])), W: 1}
		}
	}
	skinTex := &scenemodel.Texture{Name: scenecore1.FacePartsName + "_skin", Image: kit.SkinTexture(skinColor, hair, hairline, 1024), Sampler: render3d.SamplerLinearClamp()}
	look := scenefbx.ToonLook{}
	toon := face.Shading == scenemodel.MaterialToon
	faceShadow := false
	if toon {
		look = scenefbx.ToonLookOfMaterial(face)
		look.Part = "face"
		// The template's parts have neither vertex colours nor the face's UVs: they draw the face's outline at its own width rather than the width its mask widens to, and take a face shadow map of their own (templateFaceShadow) rather than the face's.
		if look.OutlineMask != nil && look.Outline != nil {
			look.Outline.Width /= scenefbx.ToonPresets[scenefbx.ToonFace].OutlineMask.Max
			look.OutlineMask = nil
		}
		faceShadow, look.FaceShadow = look.FaceShadow != nil, nil
	}
	// The skin round the eyes and mouth draws without an outline: its lids and lips fold as they move, and an outline would ink every fold.
	skinRest := kit.Parts[0].Pos
	inFront := func(t [3]int) bool {
		c := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(skinRest[t[0]], skinRest[t[1]]), skinRest[t[2]]), 1.0/3)
		for _, bx := range boxes {
			if c[0] > bx[0] && c[0] < bx[2] && c[1] > bx[1] && c[1] < bx[3] && c[2] > kit.Head.Spec.Origin[2] {
				return true
			}
		}
		return false
	}
	layers := []struct {
		name  string
		layer faceart.Layer
		tex   *scenemodel.Texture
		alpha render3d.AlphaMode
		front bool
	}{
		{FacePartsSkin, faceart.LayerSkin, skinTex, render3d.AlphaOpaque, false},
		{FacePartsSkinFront, faceart.LayerSkin, skinTex, render3d.AlphaOpaque, true},
		{scenecore1.FacePartsName + "Cavity", faceart.LayerCavity, atlas, render3d.AlphaOpaque, false},
		{scenecore1.FacePartsName + "White", faceart.LayerWhite, atlas, render3d.AlphaOpaque, false},
		{scenecore1.FacePartsName + "Iris", faceart.LayerIris, atlas, render3d.AlphaBlend, false},
		{scenecore1.FacePartsName + "Mouth", faceart.LayerMouth, atlas, render3d.AlphaBlend, false},
		{scenecore1.FacePartsName + "Lines", faceart.LayerLines, atlas, render3d.AlphaBlend, false},
	}
	dd := &scenemodel.Drawable{Node: node, Object: body.Object, Skin: sk}
	var out []facePart
	for _, l := range layers {
		fp := facePart{}
		var mesh render3d.Mesh
		ps := &scenemodel.PartSkin{}
		for ki, kp := range kit.Parts {
			if kp.Layer != l.layer {
				continue
			}
			base := len(mesh.Positions)
			pos := kp.Pos
			if ki == 0 {
				pos = skin
			}
			// The skin is split in two by its triangles; each half keeps the vertices its triangles use.
			tris := kp.Tris
			var verts []int
			if kp.Layer == faceart.LayerSkin {
				tris = nil
				for _, t := range kp.Tris {
					if inFront(t) == l.front {
						tris = append(tris, t)
					}
				}
				at := make([]int, len(pos))
				for i := range at {
					at[i] = -1
				}
				for i, t := range tris {
					for c, v := range t {
						if at[v] < 0 {
							at[v] = len(verts)
							verts = append(verts, v)
						}
						t[c] = at[v]
					}
					tris[i] = t
				}
			} else {
				for v := range pos {
					verts = append(verts, v)
				}
			}
			if len(tris) == 0 {
				continue
			}
			fp.kit = append(fp.kit, ki)
			fp.offset = append(fp.offset, base)
			fp.verts = append(fp.verts, verts)
			for _, v := range verts {
				q := pos[v]
				mesh.Positions = append(mesh.Positions, inv.TransformPoint(scenecore1.V32(q)))
				n, _ := scenecore3.NormalToWorld(inv, math3d.Vec3{X: float32(kp.Nrm[v][0]), Y: float32(kp.Nrm[v][1]), Z: float32(kp.Nrm[v][2])})
				mesh.Normals = append(mesh.Normals, n)
				mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(kp.UV[v][0]), Y: float32(kp.UV[v][1])})
				bw := kp.Weights[v]
				ps.Joints = append(ps.Joints, [4]uint16{uint16(bones[kp.Bones[v][0]]), uint16(bones[kp.Bones[v][1]])})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(bw[0]), Y: float32(bw[1])})
			}
			for _, t := range tris {
				mesh.Indices = append(mesh.Indices, uint32(base+t[0]), uint32(base+t[1]), uint32(base+t[2]))
			}
		}
		if len(mesh.Positions) == 0 {
			continue
		}
		meshID++
		matID++
		mat := scenemodel.Material{Name: l.name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: l.tex, Roughness: 1, AlphaMode: l.alpha, DoubleSided: l.name != FacePartsSkin}
		if toon {
			ll := look
			if l.name != FacePartsSkin {
				ll.Outline = nil
			}
			ll.Apply(&mat)
		}
		dd.Parts = append(dd.Parts, scenemodel.Part{Mesh: mesh, MeshID: meshID, MaterialID: matID, Skin: ps, Material: mat})
		out = append(out, fp)
	}
	for i := range out {
		out[i].Part = &dd.Parts[i]
	}
	b.Drawables = append(b.Drawables, dd)
	b.Meshes += len(dd.Parts)
	b.Materials += len(dd.Parts)
	if faceShadow {
		TemplateFaceShadow(b, dd, skin, kit.Frame.World(kit.Face.Chin)[1], hairline, look)
	}
	return out, nil
}

// templateFaceShadow shades the head template's skin, dd's parts on its skin texture, from a face shadow map of its own, as the model's face it replaces was. The skin's UVs are not symmetric about U = 0.5, as the map needs: the face's front island fills [0, 0.5]², mirrored about U = 0.25, and the head's other sides are tiles in the rest, one of them where the island's mirror falls. So the skin texture, which nothing else draws, moves whole into the left half of one twice as wide, as toonFaceShadow moves a face texture of its own. The thresholds come from the template's own head, measured as findToonHead measures a model's, facing +Z, the way the template is built, its front island laid out along Z, rather than the model's face's measured facing: a few degrees off, as a generated face is measured, puts the shadow's line further across the face for a light on one side than for one on the other.
func TemplateFaceShadow(b *scenemodel.Built, dd *scenemodel.Drawable, skin []faceart.V3, chin, hairline float64, look scenefbx.ToonLook) {
	h, ok := templateHeadShape(skin, chin, hairline, math3d.Vec3{Z: 1})
	if !ok {
		return
	}
	face := map[string]bool{FacePartsSkin: true, FacePartsSkinFront: true}
	got, ok := scenemesh.InternalToonFaceShadow(b, face, h, look.Toon.Threshold)
	if !ok {
		return
	}
	look.FaceShadow = &got
	for pi := range dd.Parts {
		if m := &dd.Parts[pi].Material; face[m.Name] {
			l := look
			if m.Name != FacePartsSkin {
				l.Outline = nil
			}
			l.Apply(m)
		}
	}
}

// templateHeadShape is the head ellipsoid of a template's skin at rest, facing forward, as findToonHead fits one to a model: round across the facing about the skull's vertical axis, half as wide as the skin between the chin and top, the face's top where the hair starts on the forehead, and as tall as the face or as wide, whichever is more.
func templateHeadShape(skin []faceart.V3, chin, top float64, forward math3d.Vec3) (scenefbx.ToonHeadShape, bool) {
	right := scenefbx.Normalize3(math3d.Vec3{Y: 1}.Cross(forward))
	r0, r1, f0, f1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, q := range skin {
		if q[1] < chin || q[1] > top {
			continue
		}
		p := scenecore1.V32(q)
		r, f := float64(p.Dot(right)), float64(p.Dot(forward))
		r0, r1, f0, f1 = min(r0, r), max(r1, r), min(f0, f), max(f1, f)
	}
	if r1 <= r0 || f1 <= f0 || top <= chin {
		return scenefbx.ToonHeadShape{}, false
	}
	rx := (r1 - r0) / 2
	ry := max((top-chin)/2, rx)
	c := right.Scale(float32((r0 + r1) / 2)).Add(forward.Scale(float32((f0 + f1) / 2)))
	c.Y = float32((top + chin) / 2)
	return scenefbx.ToonHeadShape{Center: c, Radii: math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rx)}, Facing: forward}, true
}

// partColor is the median colour of the raster's pixels part draws.
func PartColor(r *FaceRaster, part int) faceart.RGB {
	var cs [][3]float64
	for at, p := range r.Part {
		if int(p) == part {
			cs = append(cs, r.col[at])
		}
	}
	return MedianRGB(cs)
}

// MedianRGB is the median of each channel of cs, zero when cs is empty.
func MedianRGB(cs [][3]float64) faceart.RGB {
	var out faceart.RGB
	if len(cs) == 0 {
		return out
	}
	for c := range 3 {
		vals := make([]float64, len(cs))
		for i, v := range cs {
			vals[i] = v[c]
		}
		slices.Sort(vals)
		out[c] = vals[len(vals)/2]
	}
	return out
}

// faceSkinColor is the colour of the model's face where nothing is painted on it, between the nose and the mouth: the median of its texels there as the front raster r read them, or the concept's skin when that is not the model's face.
func faceSkinColor(r *FaceRaster, faceIdx int, kit *faceart.Kit) faceart.RGB {
	f, fr := kit.Face, kit.Frame
	nose, mouth := fr.World(f.Nose), fr.World(f.Mouth.Center)
	var cs [][3]float64
	for y := mouth[1] + 0.3*(nose[1]-mouth[1]); y < mouth[1]+0.7*(nose[1]-mouth[1]); y += r.Px {
		for x := nose[0] - 0.008; x <= nose[0]+0.008; x += r.Px {
			if at, ok := r.At(x, y); ok && int(r.Part[at]) == faceIdx {
				cs = append(cs, r.col[at])
			}
		}
	}
	if len(cs) < 10 {
		return f.Skin
	}
	return MedianRGB(cs)
}

// facePartsShapes are the shapes of sets on the kit: each a state of the kit's, its parts' moves from rest; the model's other parts stay.
func FacePartsShapes(kit *faceart.Kit, rest [][]faceart.V3, parts []facePart, sets []string) []ShapeDelta {
	still := func([3]float64) [3]float64 { return [3]float64{} }
	deltas := func(st faceart.State, side float64) map[*scenemodel.Part][][3]float64 {
		posed := kit.Posed(st)
		mx := kit.Frame.World(kit.Face.Mouth.Center)[0]
		hw := 0.5 * math.Abs(kit.Frame.World(kit.Face.Mouth.Line[len(kit.Face.Mouth.Line)-1])[0]-kit.Frame.World(kit.Face.Mouth.Line[0])[0])
		out := map[*scenemodel.Part][][3]float64{}
		for _, fp := range parts {
			n := len(fp.Part.Mesh.Positions)
			d := make([][3]float64, n)
			for i, ki := range fp.kit {
				for j, v := range fp.verts[i] {
					dv := scenecore3.Sub3(posed[ki][v], rest[ki][v])
					// A shape for one side of the mouth moves that side alone.
					if side != 0 {
						dv = scenesculpt.Scale3(dv, sceneproctex.Smoothstep(-0.35*hw, 0.35*hw, side*(rest[ki][v][0]-mx)))
					}
					d[fp.offset[i]+j] = dv
				}
			}
			out[fp.Part] = d
		}
		return out
	}
	shape := func(name string, st faceart.State, side float64) ShapeDelta {
		return ShapeDelta{Name: name, Delta: still, Exact: deltas(st, side)}
	}
	var out []ShapeDelta
	for _, set := range sets {
		switch set {
		case "vrm":
			exprs := vrmExpressions()
			for _, name := range VRMShapeNames {
				out = append(out, shape(name, kitState(exprs[name]), 0))
			}
			out = append(out, shape("neutral", faceart.State{Mouth: faceart.MouthShape{Width: 1}}, 0))
		case "arkit":
			for _, name := range scenecore1.ARKitShapeNames {
				st, side, ok := arkitDecal(name)
				if !ok {
					out = append(out, ShapeDelta{Name: name, Delta: still})
					continue
				}
				out = append(out, shape(name, kitState(st), side))
			}
		case "visemes":
			for _, name := range scenecore1.VisemeShapeNames {
				sum := map[*scenemodel.Part][][3]float64{}
				for _, c := range visemeMix[name] {
					st, side, ok := arkitDecal(c.Shape)
					if !ok {
						continue
					}
					for p, d := range deltas(kitState(st), side) {
						if sum[p] == nil {
							sum[p] = make([][3]float64, len(d))
						}
						for v := range d {
							sum[p][v] = scenecore1.Add3(sum[p][v], scenesculpt.Scale3(d[v], c.W))
						}
					}
				}
				out = append(out, ShapeDelta{Name: name, Delta: still, Exact: sum})
			}
		}
	}
	return out
}

// kitState is decal state st as the kit's: the same lids, mouth, look and brows, which the vrm, ARKit and viseme tables give.
func kitState(st decalState) faceart.State {
	var out faceart.State
	for k := range 2 {
		l := st.lids[k]
		out.Lids[k] = faceart.Lids{Close: l.close, Lower: l.lower, At: l.at, Arc: l.arc, Tilt: l.tilt}
	}
	if st.mouth != (mouthState{}) {
		m := st.mouth
		out.Mouth = faceart.MouthShape{Up: m.up, Down: m.down, Width: m.width, Lift: m.lift}
	}
	out.Look, out.Iris, out.Brows = st.look, st.iris, st.brows
	return out
}

// HasFaceParts reports whether b carries a FaceParts drawable.
func HasFaceParts(b *scenemodel.Built) bool {
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && strings.HasPrefix(d.Node.Name, scenecore1.FacePartsName) {
			return true
		}
	}
	return false
}

// isCodeFaceName reports whether name is a node of a face made in code, face decals or face parts, which every LOD level draws whole with all its shapes.
func isCodeFaceName(name string) bool {
	return isFaceDecalsName(name) || scenecore4.IsFacePartsName(name)
}

// isCodeFaceMaterial reports whether a material named name lies on such a face without an outline of its own: the face decals' and the face parts' but the skin's.
func isCodeFaceMaterial(name string) bool {
	return strings.HasPrefix(name, scenecore1.FaceDecalsName) || strings.HasPrefix(name, scenecore1.FacePartsName) && name != FacePartsSkin
}
