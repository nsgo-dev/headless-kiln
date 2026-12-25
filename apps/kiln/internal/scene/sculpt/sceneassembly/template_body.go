package sceneassembly

import (
	"fmt"
	"image"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rigChainJoint matches the secondary chains' joints and the skirt's helpers, which the body leaves to the springs.
var rigChainJoint = regexp.MustCompile(`^(Hair|Skirt)\d+_(\d+|root)$`)

// TemplateBodyOptions steer AddTemplateBody.
type TemplateBodyOptions struct {
	// Template names the basebody template to build (basebody.TemplateAnimeFemale when empty, or basebody.TemplateAnimeChibi).
	Template string
	// Landmarks are the rig's landmarks by package autorig's names, in the rig's frame: the skeleton the body is built on.
	Landmarks map[string][3]float64
	// Front and Back are the concept's front and back views; with them the body's visible skin is fitted to the concept's, without them it keeps the template's proportions.
	Front, Back image.Image
	// Fit, when not nil, searches the fit's parameters; it is given the cost of a set of them and their starting values, and returns the best. AddTemplateBody measures the concept itself; the search only refines it.
	Fit func(cost func([]float64) float64, start, lo, hi, step []float64) []float64
	// Outfit names the garment library's pieces (package garment) to build over the body in place of the model's clothing; PieceGenerated among them keeps the model's clothing no piece stands in for. Empty keeps the model's clothing as shells, as before.
	Outfit []string
	// OutfitFit, when OutfitFitMesh, fits the outfit's pieces to the generated model's clothing: they take its volume, hems, folds and sizes, while keeping their own clean meshes and colours. Empty fits them to the body and the concept alone.
	OutfitFit string
	// ClothFrom, when ClothFromMesh, rebuilds the model's own clothing as clean cel clothing in place of the outfit's pieces; it keeps the clothing's design, layers and weights.
	ClothFrom string
	// SkirtChains fills missing secondary chains from the fitted skirt when requested by the rig command.
	SkirtChains bool
	// CompactSkirt uses the four diagonal sectors for fitted garments.
	CompactSkirt bool
	// CompactFingers adds only the root of each finger chain.
	CompactFingers bool
	// KeepSurface keeps the model's own textured skin and clothing: the fitted body lends them its skeleton and weights and adds no surface of its own. It takes neither Outfit nor ClothFrom.
	KeepSurface bool
	// TemplateHands, with KeepSurface, replaces the model's bare hands, from the wrist on, with the template body's, whose fingers stand apart and bend on their own bones: welded to the model's wrist and painted from the model's texture where its hand lay.
	TemplateHands bool
}

// mvPart is one part of the rigged model AddTemplateBody works on: its triangles' world positions, its toon part's name and its vertices' joints.
type MvPart struct {
	D     *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi    int
	Kind  string       `json:"-" yaml:"-" xml:"-"` // cloth, skin, face or hair
	World [][3]float64 `json:"-" yaml:"-" xml:"-"`
}

// toonPartKind is the toon part a material's name says, the name less a "-n" suffix.
func ToonPartKind(name string) string {
	for _, k := range scenefbx.ToonPartNames {
		if name == k {
			return k
		}
		if len(name) > len(k)+1 && name[:len(k)+1] == k+"-" {
			return k
		}
	}
	return ""
}

// mergeCompactInfluences coalesces each influence's joints that the compact skin maps to one, before the body and its clothing sample it.
func MergeCompactInfluences(infl []basebody.Influence, jointOf []uint16) {
	for i, in := range infl {
		var merged basebody.Influence
		n := 0
		for k, w := range in.Weights {
			if w == 0 {
				continue
			}
			joint := in.Joints[k]
			at := 0
			for at < n && jointOf[merged.Joints[at]] != jointOf[joint] {
				at++
			}
			if at == n {
				merged.Joints[at] = joint
				n++
			}
			merged.Weights[at] += w
		}
		infl[i] = merged
	}
}

// reweighSkin gives the model's skin, the parts kiln mesh -toon calls skin, the body's weights where it lies within reweighNear of the body, blending to its own by reweighFar; unlike clothing it takes every joint of the body there, fingers and toes included. It returns how many vertices it changed.
func ReweighSkin(parts []MvPart, skin *scenemodel.Skin, surf *BodySurface) int {
	n := 0
	for _, mp := range parts {
		if mp.Kind != "skin" {
			continue
		}
		ps := mp.D.Parts[mp.Pi].Skin
		if ps == nil {
			continue
		}
		for v, p := range mp.World {
			if chained(skin, ps.Joints[v], ps.Weights[v]) {
				continue
			}
			d, bw := surf.At(p)
			if len(bw) == 0 || d >= reweighFar {
				continue
			}
			f := 1 - sceneproctex.Smoothstep(reweighNear, reweighFar, d)
			w := map[uint16]float64{}
			own := [4]float32{ps.Weights[v].X, ps.Weights[v].Y, ps.Weights[v].Z, ps.Weights[v].W}
			for k := range 4 {
				if own[k] > 0 {
					w[ps.Joints[v][k]] += float64(own[k]) * (1 - f)
				}
			}
			sum := 0.0
			for _, x := range bw {
				sum += x
			}
			if sum < 1e-6 {
				continue
			}
			for j, x := range bw {
				w[j] += x / sum * f
			}
			ps.Joints[v], ps.Weights[v] = Top4Joints(w)
			n++
		}
	}
	return n
}

// coverSurface is what hides the body in world space: extra, the parts kiln mesh -toon calls cloth, and the skin parts' triangles the body does not replace, replaced marking them by part and triangle.
func CoverSurface(parts []MvPart, replaced [][]bool, extra [][3][3]float64) *scenecore7.SurfaceBVH {
	tris := slices.Clone(extra)
	for pi, mp := range parts {
		if mp.Kind != "cloth" && mp.Kind != "skin" {
			continue
		}
		t := 0
		ForTris(mp, func(a, b, c int) {
			if replaced[pi] == nil || !replaced[pi][t] {
				tris = append(tris, [3][3]float64{mp.World[a], mp.World[b], mp.World[c]})
			}
			t++
		})
	}
	if len(tris) == 0 {
		return nil
	}
	return scenecore8.NewSurfaceBVH(tris)
}

// forTris calls fn with each triangle's vertices of the part.
func ForTris(mp MvPart, fn func(a, b, c int)) {
	m := &mp.D.Parts[mp.Pi].Mesh
	n := len(m.Positions)
	if len(m.Indices) == 0 {
		for t := 0; t+2 < n; t += 3 {
			fn(t, t+1, t+2)
		}
		return
	}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, bb, c := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
		if a < n && bb < n && c < n {
			fn(a, bb, c)
		}
	}
}

// bodyClearance is how far inside the clothing the body keeps where the clothing covers it.
const bodyClearance = 0.004

// keepInside pulls every ring point the clothing covers back inside it: a point whose ray out from its ring's centre meets the clothing before the point and bodyClearance past it moves in to bodyClearance short of it, so a sleeve, a cuff or a boot is never pierced at rest.
func KeepInside(tubes []basebody.Tube, cover *scenecore7.SurfaceBVH) {
	if cover == nil {
		return
	}
	for ti := range tubes {
		t := &tubes[ti]
		for si := range t.Stations {
			s := &t.Stations[si]
			// The smallest share of the ring's size any of its points may keep, so the ring stays round rather than dented by one fold.
			shrink := 1.0
			for k := range t.Ring {
				th := 2 * math.Pi * float64(k) / float64(t.Ring)
				p := s.Point(th)
				d := scenecore3.Sub3(p, s.C)
				r := scenecore4.Vec3Len(d)
				if r < 1e-9 {
					continue
				}
				dir := scenesculpt.Scale3(d, 1/r)
				if hit, ok := firstHit(cover, s.C, dir, r+bodyClearance); ok {
					shrink = min(shrink, max(hit-bodyClearance, 0.3*r)/r)
				}
			}
			s.A *= shrink
			s.B *= shrink
		}
	}
}

// firstHit is the distance along the ray from o in unit direction d to the nearest triangle of b within max, false when there is none.
func firstHit(b *scenecore7.SurfaceBVH, o, d [3]float64, maxT float64) (float64, bool) {
	best := math.Inf(1)
	b.Walk(o, d, 0, maxT, func(ti int32) bool {
		if t, ok := scenecore6.RayTri(o, d, &b.Tris[ti]); ok && t >= 0 && t < best {
			best = t
		}
		return true
	})
	return best, best <= maxT
}

// bodySurface is the body's triangles with their joints and weights, for the clothing's and the model's skin's queries.
type BodySurface struct {
	bvh   *scenecore7.SurfaceBVH
	tris  [][3]int
	joint [][4]uint16
	w     [][4]float64
	// hidden marks the triangles of the quads the clothing covers.
	hidden []bool
}

func NewBodySurface(body *basebody.Body, infl []basebody.Influence, jointOf []uint16, covered []bool) *BodySurface {
	s := &BodySurface{tris: body.Triangles()}
	// Triangles splits each quad in two, in order.
	if covered != nil {
		for i := range s.tris {
			s.hidden = append(s.hidden, covered[i/2])
		}
	}
	var tris [][3][3]float64
	for _, t := range s.tris {
		tris = append(tris, [3][3]float64{body.Pos[t[0]], body.Pos[t[1]], body.Pos[t[2]]})
	}
	s.bvh = scenecore8.NewSurfaceBVH(tris)
	if covered == nil {
		s.hidden = make([]bool, len(s.tris))
	}
	for _, in := range infl {
		var j [4]uint16
		for k := range 4 {
			j[k] = jointOf[in.Joints[k]]
		}
		s.joint, s.w = append(s.joint, j), append(s.w, in.Weights)
	}
	return s
}

// at is the body's nearest point to p, its distance and the joint weights there, blended across its triangle.
func (s *BodySurface) At(p [3]float64) (float64, map[uint16]float64) {
	d, w, _ := s.Near(p)
	return d, w
}

// near is at, and whether the nearest point is on a quad the clothing covers.
func (s *BodySurface) Near(p [3]float64) (float64, map[uint16]float64, bool) {
	ti, _ := s.bvh.Closest(p, nil)
	if ti < 0 {
		return math.Inf(1), nil, false
	}
	t := s.tris[ti]
	tr := s.bvh.Tris[ti]
	q, u, v := scenecore4.ClosestPointOnTri(p, tr[0], tr[1], tr[2])
	bw := [3]float64{1 - u - v, u, v}
	w := map[uint16]float64{}
	for c := range 3 {
		if s.w == nil {
			break
		}
		for k := range 4 {
			if x := s.w[t[c]][k] * bw[c]; x > 0 {
				w[s.joint[t[c]][k]] += x
			}
		}
	}
	return scenecore4.Vec3Len(scenecore3.Sub3(p, q)), w, s.hidden[ti]
}

// Clothing within reweighNear of the body takes the body's weights, and beyond reweighFar keeps its own, blending between, so a sleeve, cuff or boot moves with the limb it covers.
const (
	reweighNear = 0.03
	reweighFar  = 0.07
)

// reweighClothing blends the weights of the clothing near the body toward the body's, leaving the hair's and skirt's chains to their springs. Of the body's joints a vertex takes only its own and those the body added, the first of them at index had: a sleeve then moves with the upper chest and a cuff with the fingers, while a skirt's waist the rig gave the hips alone does not start following a thigh. It leaves the vertices skip reports, when given. It returns how many vertices it changed.
func ReweighClothing(parts []MvPart, skin *scenemodel.Skin, surf *BodySurface, had int, skip func([3]float64) bool) int {
	n := 0
	for _, mp := range parts {
		if mp.Kind != "cloth" {
			continue
		}
		ps := mp.D.Parts[mp.Pi].Skin
		if ps == nil {
			continue
		}
		for v, p := range mp.World {
			if chained(skin, ps.Joints[v], ps.Weights[v]) || skip != nil && skip(p) {
				continue
			}
			d, bw := surf.At(p)
			if bw == nil || d >= reweighFar {
				continue
			}
			f := 1 - sceneproctex.Smoothstep(reweighNear, reweighFar, d)
			w := map[uint16]float64{}
			own := [4]float32{ps.Weights[v].X, ps.Weights[v].Y, ps.Weights[v].Z, ps.Weights[v].W}
			for k := range 4 {
				if own[k] > 0 {
					w[ps.Joints[v][k]] += float64(own[k]) * (1 - f)
				}
			}
			mine := map[uint16]float64{}
			sum := 0.0
			for j, x := range bw {
				if _, ok := w[j]; ok || int(j) >= had {
					mine[j] = x
					sum += x
				}
			}
			if sum < 1e-6 {
				continue
			}
			for j, x := range mine {
				w[j] += x / sum * f
			}
			ps.Joints[v], ps.Weights[v] = Top4Joints(w)
			n++
		}
	}
	// The model's own weights and the body's mix bones the body's added joints, such as UpperChest, set apart: a chest vertex shared by the spine and a shoulder then drags across three bones. The lighter of two influences too far apart moves up the hierarchy toward the other.
	near := nearInfluences(skin)
	for _, mp := range parts {
		if ps := mp.D.Parts[mp.Pi].Skin; (mp.Kind == "cloth" || mp.Kind == "skin") && ps != nil {
			for v := range ps.Joints {
				ps.Joints[v], ps.Weights[v] = near(ps.Joints[v], ps.Weights[v])
			}
		}
	}
	return n
}

// nearInfluences returns a function that moves, of any two influences of a vertex bleedHops or more bones apart, other than neighbouring chains' links, the lighter onto its parent until none are, so no vertex is shared by bones far apart in the hierarchy.
func nearInfluences(skin *scenemodel.Skin) func([4]uint16, math3d.Vec4) ([4]uint16, math3d.Vec4) {
	index := map[*scene3d.Node]int{}
	for i, j := range skin.Joints {
		if j != nil {
			if _, dup := index[j]; !dup {
				index[j] = i
			}
		}
	}
	joints := make([]scenecore5.SkinJoint, len(skin.Joints))
	for i, j := range skin.Joints {
		joints[i] = scenecore5.SkinJoint{Index: i, Parent: -1}
		if j == nil {
			continue
		}
		p := j.WorldTransform().Pos
		joints[i].Name, joints[i].RestPos = j.Name, scenecore2.Vec{float64(p.X), float64(p.Y), float64(p.Z)}
		for q := j.Parent(); q != nil; q = q.Parent() {
			if pi, ok := index[q]; ok {
				joints[i].Parent = pi
				break
			}
		}
	}
	far := func(a, b int) bool {
		return a != b && scenelod.JointHops(joints, a, b) >= scenelod.BleedHops && !scenelod.SideBySide(joints, a, b)
	}
	return func(js [4]uint16, w math3d.Vec4) ([4]uint16, math3d.Vec4) {
		ws := [4]float32{w.X, w.Y, w.Z, w.W}
		out := map[int]float64{}
		for k := range 4 {
			if ws[k] > 0 && int(js[k]) < len(joints) {
				out[int(js[k])] += float64(ws[k])
			}
		}
		moved := false
		// The lighter of any two influences too far apart moves to its parent, until none are, each step bringing them nearer.
		for range len(joints) {
			fa, fb := -1, -1
			for a := range out {
				for b := range out {
					if a < b && far(a, b) && (fa < 0 || out[a]+out[b] > out[fa]+out[fb]) {
						fa, fb = a, b
					}
				}
			}
			if fa < 0 {
				break
			}
			light := fa
			if out[fb] < out[fa] || (out[fb] == out[fa] && fb > fa) {
				light = fb
			}
			p := joints[light].Parent
			if p < 0 {
				p = fa + fb - light
			}
			out[p] += out[light]
			delete(out, light)
			moved = true
		}
		if !moved {
			return js, w
		}
		m := map[uint16]float64{}
		for j, x := range out {
			m[uint16(j)] = x
		}
		return Top4Joints(m)
	}
}

// chained reports whether a vertex is weighted to any chain joint.
func chained(skin *scenemodel.Skin, j [4]uint16, w math3d.Vec4) bool {
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	for k := range 4 {
		if ws[k] > 0 && int(j[k]) < len(skin.Joints) && skin.Joints[j[k]] != nil && rigChainJoint.MatchString(skin.Joints[j[k]].Name) {
			return true
		}
	}
	return false
}

// top4Joints keeps the four heaviest joints of w, ties broken by index, scaled to sum to 1.
func Top4Joints(w map[uint16]float64) ([4]uint16, math3d.Vec4) {
	type jw struct {
		j uint16
		w float64
	}
	var all []jw
	for j, x := range w {
		if x > 1e-6 {
			all = append(all, jw{j, x})
		}
	}
	sort.Slice(all, func(a, b int) bool {
		if all[a].w != all[b].w {
			return all[a].w > all[b].w
		}
		return all[a].j < all[b].j
	})
	all = all[:min(4, len(all))]
	sum := 0.0
	for _, x := range all {
		sum += x.w
	}
	var js [4]uint16
	var ws [4]float32
	for k, x := range all {
		js[k], ws[k] = x.j, float32(x.w/sum)
	}
	return js, math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
}

// replacedNear is how close to the body a skin vertex of the model must lie to count toward its patch being replaced.
const replacedNear = 0.03

// Skin the replaced patches leave within neckSpill of the body's neck goes: slivers between the neck, the collar and the hair. The face's downward triangles and the hair's skin-coloured ones below the head joint within jawSpill of the neck go too: the generated jaw's underside, which a built face's chin leaves showing as slivers, and skin spilt onto the hair beside the neck.
const (
	neckSpill = 0.04
	jawSpill  = 0.06
	// warmSpill is how much redder than blue a hair texel must be to be skin the texture spilt onto the hair.
	warmSpill = 0.12
)

// underJaw marks the face part's downward-facing triangles, or the hair part's warm ones, below head and within jawSpill of the body's neck, nearest giving a point's distance to the body and the tube it is nearest; nil when there are none.
func underJaw(mp MvPart, nearest func([3]float64) (float64, string), head float64) []bool {
	var out []bool
	found := false
	ForTris(mp, func(a, b, c int) {
		p := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(mp.World[a], mp.World[b]), mp.World[c]), 1.0/3)
		hit := false
		// Of the face, the underside alone, a triangle facing down; of the hair, what the texture coloured warm as skin.
		n := scenecore3.Cross3(scenecore3.Sub3(mp.World[b], mp.World[a]), scenecore3.Sub3(mp.World[c], mp.World[a]))
		l := scenecore4.Vec3Len(n)
		pick := l > 0 && n[1]/l < -0.3
		if mp.Kind == "hair" {
			col, ok := TexelAt(mp, a, b, c)
			pick = ok && col[0]-col[2] > warmSpill
		}
		if p[1] < head && pick {
			d, tn := nearest(p)
			hit = tn == basebody.TubeNeck && d < jawSpill
		}
		found = found || hit
		out = append(out, hit)
	})
	if !found {
		return nil
	}
	return out
}

// sleeveReach is how far from an arm's bones the clothing counts as its sleeve, and sleeveBin the steps along the arm its extent is read in.
const (
	sleeveReach = 0.05
	sleeveBin   = 0.01
)

// sleeveEnd is how far down one arm, from the shoulder along its bones, its sleeve reaches unbroken.
type sleeveEnd struct {
	bones [3][3]float64
	end   float64
}

// along is p's distance down the arm's bones to its nearest point on them, and its distance from that point.
func (e sleeveEnd) along(p [3]float64) (float64, float64) {
	best, at, s := math.Inf(1), 0.0, 0.0
	for k := range 2 {
		a, b := e.bones[k], e.bones[k+1]
		ab := scenecore3.Sub3(b, a)
		l := scenecore4.Vec3Len(ab)
		if l < 1e-9 {
			continue
		}
		t := math.Max(0, math.Min(l, scenecore3.Dot3(scenecore3.Sub3(p, a), ab)/l))
		if d := scenecore4.Vec3Len(scenecore3.Sub3(p, scenecore1.Add3(a, scenesculpt.Scale3(ab, t/l)))); d < best {
			best, at = d, s+t
		}
		s += l
	}
	return at, best
}

// covers reports whether a triangle lies within the sleeve: all its corners above its end and within sleeveReach of the arm's bones. Skin the generated texture painted on a sleeve's cuff stays there, as clothing, rather than leaving the cuff torn along the colours' edge.
func (e sleeveEnd) covers(ps ...[3]float64) bool {
	if e.end <= 0 {
		return false
	}
	for _, p := range ps {
		if s, d := e.along(p); s >= e.end || d > sleeveReach {
			return false
		}
	}
	return true
}

// sleeveEnds reads each arm's sleeve off the clothing: the run of sleeveBin steps down the arm from the shoulder in which some clothing lies within sleeveReach of its bones, so a bracelet further down is not taken for it.
func SleeveEnds(parts []MvPart, sk *basebody.Skeleton) [2]sleeveEnd {
	var out [2]sleeveEnd
	for k, side := range []string{"Left", "Right"} {
		e := sleeveEnd{bones: [3][3]float64{sk.Pos(side + "UpperArm"), sk.Pos(side + "LowerArm"), sk.Pos(side + "Hand")}}
		bins := map[int]bool{}
		for _, mp := range parts {
			if mp.Kind != "cloth" {
				continue
			}
			for _, p := range mp.World {
				if s, d := e.along(p); d <= sleeveReach && s > 0 {
					bins[int(s/sleeveBin)] = true
				}
			}
		}
		n := 0
		for bins[n] {
			n++
		}
		e.end = float64(n) * sleeveBin
		out[k] = e
	}
	return out
}

// replacedSkin marks, by part and triangle, the model's skin the body stands in for: each connected patch of skin triangles, welded by position, most of whose vertices lie within replacedNear of the body and, when the concept's views are given, on the skin either view shows. A patch goes whole, so a generated limb wider than the body's leaves nothing outside it; what stays is skin colour the generated texture spilt onto the hair, a boot or a brooch.
//
// A small piece of the clothing the body's fingers are nearest to all over, within fingerStray, goes too: it is a generated hand's tip the texture coloured as cloth, which would stick out past the body's fingers. tube names the tube of each of the body's surface triangles. kept marks, likewise, the triangles of replaced patches that stay as clothing.
func ReplacedSkin(parts []MvPart, surf *BodySurface, tube []string, sleeves [2]sleeveEnd, head float64, views []*scenegarmentfit.ConceptView) (out, kept [][]bool) {
	out, kept = make([][]bool, len(parts)), make([][]bool, len(parts))
	// nearest is the distance from p to the body and the tube it is nearest.
	nearest := func(p [3]float64) (float64, string) {
		ti, _ := surf.bvh.Closest(p, nil)
		if ti < 0 {
			return math.Inf(1), ""
		}
		t := surf.bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
		return scenecore4.Vec3Len(scenecore3.Sub3(p, q)), tube[ti]
	}
	for pi, mp := range parts {
		if mp.Kind == "cloth" {
			out[pi] = strayFingerTips(mp, surf, func(ti int) bool { return isFingerTube(tube[ti]) })
			continue
		}
		if mp.Kind == "face" || mp.Kind == "hair" {
			out[pi] = underJaw(mp, nearest, head)
			continue
		}
		if mp.Kind != "skin" {
			continue
		}
		weld := WeldPoints(mp.World)
		uf := NewIntUnionFind(len(mp.World))
		ForTris(mp, func(a, b, c int) {
			uf.Join(weld[a], weld[b])
			uf.Join(weld[a], weld[c])
		})
		total, near, shown := map[int]int{}, map[int]int{}, map[int]int{}
		for v, p := range mp.World {
			r := uf.Find(weld[v])
			total[r]++
			if d, _ := surf.At(p); d < replacedNear {
				near[r]++
			}
			for _, cv := range views {
				u, y, _ := cv.Fr.Pixel(p, 1)
				x, yy := int(u), int(y)
				if x >= 0 && yy >= 0 && x < cv.W && yy < cv.H && cv.Skin.Bits[yy*cv.W+x] {
					shown[r]++
					break
				}
			}
		}
		ForTris(mp, func(a, b, c int) {
			r := uf.Find(weld[a])
			hit := 2*near[r] > total[r] && (views == nil || 2*shown[r] > total[r])
			keep := false
			c3 := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(mp.World[a], mp.World[b]), mp.World[c]), 1.0/3)
			d, tn := nearest(c3)
			switch {
			case hit && (sleeves[0].covers(mp.World[a], mp.World[b], mp.World[c]) || sleeves[1].covers(mp.World[a], mp.World[b], mp.World[c])):
				hit, keep = false, true
			case !hit && tn == basebody.TubeNeck && d < neckSpill:
				hit = true
			}
			out[pi] = append(out[pi], hit)
			kept[pi] = append(kept[pi], keep)
		})
	}
	return out, kept
}

// fingerStray is how far past the body's fingers a piece of clothing may reach and still be a generated hand's tip; fingerStrayVerts is the most vertices such a piece has.
const (
	fingerStray      = 0.08
	fingerStrayVerts = 400
)

// strayFingerTips marks the cloth part's triangles in welded pieces of at most fingerStrayVerts vertices whose every vertex lies within fingerStray of the body and nearest one of its fingers, finger marking the body's surface triangles that are, or nil when none is.
func strayFingerTips(mp MvPart, surf *BodySurface, finger func(int) bool) []bool {
	weld := WeldPoints(mp.World)
	uf := NewIntUnionFind(len(mp.World))
	ForTris(mp, func(a, b, c int) {
		uf.Join(weld[a], weld[b])
		uf.Join(weld[a], weld[c])
	})
	total, off := map[int]int{}, map[int]bool{}
	for v, p := range mp.World {
		r := uf.Find(weld[v])
		total[r]++
		if off[r] {
			continue
		}
		ti, _ := surf.bvh.Closest(p, nil)
		if ti < 0 || !finger(int(ti)) {
			off[r] = true
			continue
		}
		tr := surf.bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(p, tr[0], tr[1], tr[2])
		off[r] = scenecore4.Vec3Len(scenecore3.Sub3(p, q)) > fingerStray
	}
	var out []bool
	found := false
	ForTris(mp, func(a, b, c int) {
		r := uf.Find(weld[a])
		hit := !off[r] && total[r] <= fingerStrayVerts
		found = found || hit
		out = append(out, hit)
	})
	if !found {
		return nil
	}
	return out
}

// triangleTubes names the tube of each of the body's surface triangles, in Triangles' order.
func TriangleTubes(body *basebody.Body, tubes []basebody.Tube) []string {
	var out []string
	for _, ti := range body.QuadTube {
		out = append(out, tubes[ti].Name, tubes[ti].Name)
	}
	return out
}

// isFingerTube reports whether a tube is a finger's or thumb's.
func isFingerTube(n string) bool {
	return !strings.HasPrefix(n, "arm") && !strings.HasPrefix(n, "leg") && !strings.HasPrefix(n, "foot") && n != basebody.TubeTorso && n != basebody.TubeNeck
}

// recolourKept gives the skin triangles kept marks, by part and triangle, the colour of the clothing nearest them: each of their vertices takes the texture coordinate of the nearest point of the clothing, whose texture the toon parts share.
func RecolourKept(parts []MvPart, kept [][]bool) {
	type ref struct{ pi, a, b, c int }
	var tris [][3][3]float64
	var refs []ref
	for pi, mp := range parts {
		if mp.Kind != "cloth" || len(mp.D.Parts[mp.Pi].Mesh.UVs) != len(mp.World) {
			continue
		}
		ForTris(mp, func(a, b, c int) {
			tris = append(tris, [3][3]float64{mp.World[a], mp.World[b], mp.World[c]})
			refs = append(refs, ref{pi, a, b, c})
		})
	}
	if len(tris) == 0 {
		return
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	for pi, mp := range parts {
		m := &mp.D.Parts[mp.Pi].Mesh
		if kept[pi] == nil || len(m.UVs) != len(mp.World) {
			continue
		}
		t := 0
		ForTris(mp, func(a, b, c int) {
			if kept[pi][t] {
				for _, v := range [3]int{a, b, c} {
					ti, _ := bvh.Closest(mp.World[v], nil)
					if ti < 0 {
						continue
					}
					tr, r := bvh.Tris[ti], refs[ti]
					_, u, w := scenecore4.ClosestPointOnTri(mp.World[v], tr[0], tr[1], tr[2])
					uv := parts[r.pi].D.Parts[parts[r.pi].Pi].Mesh.UVs
					m.UVs[v] = math3d.Vec2{X: uv[r.a].X*float32(1-u-w) + uv[r.b].X*float32(u) + uv[r.c].X*float32(w), Y: uv[r.a].Y*float32(1-u-w) + uv[r.b].Y*float32(u) + uv[r.c].Y*float32(w)}
				}
			}
			t++
		})
	}
}

// removeSkin drops the triangles replaced marks, by part and triangle, and returns how many went.
func RemoveSkin(parts []MvPart, replaced [][]bool) int {
	n := 0
	for pi, mp := range parts {
		if replaced[pi] == nil {
			continue
		}
		m := &mp.D.Parts[mp.Pi].Mesh
		var keep []uint32
		t := 0
		ForTris(mp, func(a, b, c int) {
			if replaced[pi][t] {
				n++
			} else {
				keep = append(keep, uint32(a), uint32(b), uint32(c))
			}
			t++
		})
		m.Indices = keep
		if len(keep) == 0 {
			// Gone whole: dropEmptyParts drops it once nothing indexes the drawable's parts.
			m.Positions = nil
		}
		mp.D.Parts[mp.Pi].LODs = nil
	}
	return n
}

// dropEmptyParts drops the parts removeSkin left without triangles.
func DropEmptyParts(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		n := len(d.Parts)
		d.Parts = slices.DeleteFunc(d.Parts, func(p scenemodel.Part) bool { return len(p.Mesh.Positions) == 0 })
		b.Meshes -= n - len(d.Parts)
	}
}

// weldPoints maps each point to the first point at its place, to a tenth of a millimetre.
func WeldPoints(ps [][3]float64) []int {
	out := make([]int, len(ps))
	seen := map[[3]int64]int{}
	for i, p := range ps {
		k := [3]int64{int64(math.Round(p[0] * 1e4)), int64(math.Round(p[1] * 1e4)), int64(math.Round(p[2] * 1e4))}
		if j, ok := seen[k]; ok {
			out[i] = j
			continue
		}
		seen[k] = i
		out[i] = i
	}
	return out
}

// intUnionFind is a disjoint-set forest over 0..n-1.
type intUnionFind struct{ parent []int }

func NewIntUnionFind(n int) *intUnionFind {
	u := &intUnionFind{parent: make([]int, n)}
	for i := range u.parent {
		u.parent[i] = i
	}
	return u
}

func (u *intUnionFind) Find(i int) int {
	for u.parent[i] != i {
		u.parent[i] = u.parent[u.parent[i]]
		i = u.parent[i]
	}
	return i
}

func (u *intUnionFind) Join(a, b int) {
	ra, rb := u.Find(a), u.Find(b)
	if ra != rb {
		if ra < rb {
			u.parent[rb] = ra
		} else {
			u.parent[ra] = rb
		}
	}
}

// coveredReach is how far out from the body the clothing that covers it may lie.
const coveredReach = 0.12

// coveredQuads marks the body's quads the opaque clothing hides: every corner's ray out along its normal meets the clothing within coveredReach. A quad next to one that shows stays, so the opening of a sleeve or a boot never shows a gap as the limb turns in it.
func CoveredQuads(body *basebody.Body, cover *scenecore7.SurfaceBVH) []bool {
	out := make([]bool, len(body.Quads))
	if cover == nil {
		return out
	}
	hidden := make([]bool, len(body.Pos))
	for v, p := range body.Pos {
		n := body.Nrm[v]
		o := scenecore1.Add3(p, scenesculpt.Scale3(n, 1e-4))
		_, hidden[v] = firstHit(cover, o, n, coveredReach)
	}
	for qi, q := range body.Quads {
		out[qi] = hidden[q[0]] && hidden[q[1]] && hidden[q[2]] && hidden[q[3]]
	}
	// Keep a ring of covered quads round every one that shows.
	shows := map[int]bool{}
	for qi, q := range body.Quads {
		if !out[qi] {
			for _, v := range q {
				shows[body.Weld(v)] = true
			}
		}
	}
	for qi, q := range body.Quads {
		if !out[qi] {
			continue
		}
		for _, v := range q {
			if shows[body.Weld(v)] {
				out[qi] = false
				break
			}
		}
	}
	return out
}

// hideShodFeet hides, besides covered, the quads of the body's feet no vertex of which either concept view shows as skin: a shod foot's toes that reach past the shoe's front.
func HideShodFeet(body *basebody.Body, tubes []basebody.Tube, views []*scenegarmentfit.ConceptView, covered []bool) {
	if len(views) == 0 {
		return
	}
	bare := func(p [3]float64) bool {
		for _, cv := range views {
			u, y, _ := cv.Fr.Pixel(p, 1)
			x, yy := int(u), int(y)
			if x >= 0 && yy >= 0 && x < cv.W && yy < cv.H && cv.Skin.Bits[yy*cv.W+x] {
				return true
			}
		}
		return false
	}
	for qi, q := range body.Quads {
		if covered[qi] || !strings.HasPrefix(tubes[body.QuadTube[qi]].Name, "foot") {
			continue
		}
		covered[qi] = !bare(body.Pos[q[0]]) && !bare(body.Pos[q[1]]) && !bare(body.Pos[q[2]]) && !bare(body.Pos[q[3]])
	}
}

// skinColour is the model's skin colour, sRGB in 0..1: the median of its skin parts' texels at their triangles' centres, or a pale skin tone when it has none to read.
func SkinColour(parts []MvPart) [3]float64 {
	var cs [][3]float64
	for _, mp := range parts {
		if mp.Kind != "skin" {
			continue
		}
		p := &mp.D.Parts[mp.Pi]
		tex := p.Material.BaseColorTexture
		if tex == nil || tex.Image == nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
			continue
		}
		ForTris(mp, func(a, b, c int) {
			if col, ok := TexelAt(mp, a, b, c); ok {
				cs = append(cs, col)
			}
		})
	}
	if len(cs) < 8 {
		return [3]float64{0.98, 0.86, 0.8}
	}
	var out [3]float64
	for k := range 3 {
		ch := make([]float64, len(cs))
		for i, c := range cs {
			ch[i] = c[k]
		}
		slices.Sort(ch)
		out[k] = ch[len(ch)/2]
	}
	return out
}

// texelAt is the part's base colour texel, sRGB in 0..1, at the centre of the triangle a, b, c, false when it has no texture to read.
func TexelAt(mp MvPart, a, b, c int) ([3]float64, bool) {
	p := &mp.D.Parts[mp.Pi]
	tex := p.Material.BaseColorTexture
	if tex == nil || tex.Image == nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
		return [3]float64{}, false
	}
	bnd := tex.Image.Bounds()
	uvs, t := sceneuvsets.Raw(&p.Mesh, &p.Material, sceneuvsets.BaseColor)
	u := (uvs[a].X + uvs[b].X + uvs[c].X) / 3
	v := (uvs[a].Y + uvs[b].Y + uvs[c].Y) / 3
	if !t.IsIdentity() {
		at := t.Apply(math3d.Vec2{X: u, Y: v})
		u, v = at.X, at.Y
	}
	x := bnd.Min.X + int(math.Floor(float64(u-float32(math.Floor(float64(u))))*float64(bnd.Dx())))
	y := bnd.Min.Y + int(math.Floor(float64(v-float32(math.Floor(float64(v))))*float64(bnd.Dy())))
	r, g, bb, _ := tex.Image.At(x, y).RGBA()
	return [3]float64{float64(r) / 65535, float64(g) / 65535, float64(bb) / 65535}, true
}

func HexRGB(c [3]float64) string {
	b := func(x float64) int { return int(math.Round(min(max(x, 0), 1) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", b(c[0]), b(c[1]), b(c[2]))
}

// HasTemplateBody reports whether b carries the template body.
func HasTemplateBody(b *scenemodel.Built) bool {
	return slices.ContainsFunc(b.Drawables, IsTemplateBody)
}

// isTemplateBody reports whether d is the template body: the drawable AddTemplateBody names, of one untextured part.
func IsTemplateBody(d *scenemodel.Drawable) bool {
	return d != nil && d.Node != nil && d.Node.Name == scenecore3.BodyName && len(d.Parts) == 1 && d.Parts[0].Material.BaseColorTexture == nil
}

// SkinJointRests is every joint of b's first skin as a bone at rest: from its place to its first child joint's, or on past its own along its parent's bone when it has none.
func SkinJointRests(b *scenemodel.Built) []sceneautorig.AutoRigBone {
	if b == nil || len(b.Skins) == 0 {
		return nil
	}
	sk := b.Skins[0]
	in := map[*scene3d.Node]bool{}
	for _, j := range sk.Joints {
		in[j] = true
	}
	var out []sceneautorig.AutoRigBone
	for _, j := range sk.Joints {
		if j == nil {
			continue
		}
		head := j.WorldMatrix().TransformPoint(math3d.Vec3{})
		tail := head
		found := false
		for _, c := range j.Children() {
			if in[c] {
				tail, found = c.WorldMatrix().TransformPoint(math3d.Vec3{}), true
				break
			}
		}
		bn := sceneautorig.AutoRigBone{Name: j.Name, Head: scenescatter.InternalVec(head)}
		if p := j.Parent(); p != nil && in[p] {
			bn.Parent = p.Name
			if !found {
				ph := p.WorldMatrix().TransformPoint(math3d.Vec3{})
				d := head.Sub(ph)
				if l := d.Len(); l > 1e-6 {
					tail = head.Add(d.Scale(0.6))
				}
			}
		}
		bn.Tail = scenescatter.InternalVec(tail)
		out = append(out, bn)
	}
	return out
}
