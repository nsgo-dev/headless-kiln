package sceneproject

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A character's parts, as ProjectParts splits a generated character mesh into: one material each, so a toon shader, a decimator or a rig can treat hair, skin and the face apart, and so a projection only paints hair where the model has hair.
const (
	PartCloth uint8 = iota
	partSkin
	PartFace
	PartEyes
	PartHair
	PartCount
)

// ProjectPartNames names the parts by label, as their materials are named.
var ProjectPartNames = [PartCount]string{"cloth", "skin", "face", "eyes", "hair"}

// Part groups a view's pixels are sorted into: hair, skin (with the face and eyes on it) and everything else. Group 0 is the whole subject.
const (
	GroupAll = iota
	GroupHair
	GroupSkin
	GroupCloth
	groupCount
)

func PartGroup(l uint8) int {
	switch l {
	case PartHair:
		return GroupHair
	case partSkin, PartFace, PartEyes:
		return GroupSkin
	}
	return GroupCloth
}

var groupNames = [groupCount]string{"all", "hair", "skin", "cloth"}

// partDist is how far apart two Oklab colours are for telling parts apart: lightness counts for little, since the lighting a generator bakes into a texture moves lightness far more than hue and chroma.
func partDist(a, b [3]float64) float64 {
	d := scenecore3.Sub3(a, b)
	return math.Sqrt(0.35*0.35*d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
}

// partClassifier tells hair-like and skin-like colours (Oklab) from the hair's and the skin's seed colours. Both are often pale, so a colour matches a seed by hue and chroma rather than by distance alone: within partHueTol of the seed's hue with a chroma from half to twice the seed's, or, for a seed with almost no chroma, almost none itself; and within partLightTol of its lightness. A colour matching both goes to the nearer seed.
type partClassifier struct {
	hair, skin [3]float64
}

const (
	partHueTol   = 35 * math.Pi / 180
	partLightTol = 0.3
	partGreyC    = 0.012
)

func NewPartClassifier(hair, skin [3]float64) partClassifier {
	return partClassifier{hair: hair, skin: skin}
}

// matches reports whether colour c could be seed's.
func (pc partClassifier) matches(c, seed [3]float64) bool {
	if math.Abs(c[0]-seed[0]) > partLightTol {
		return false
	}
	cc, sc := math.Hypot(c[1], c[2]), math.Hypot(seed[1], seed[2])
	if sc < partGreyC {
		return cc < 2*partGreyC
	}
	if cc < 0.5*sc || cc > 2*sc {
		return false
	}
	dh := math.Abs(math.Atan2(c[2], c[1]) - math.Atan2(seed[2], seed[1]))
	if dh > math.Pi {
		dh = 2*math.Pi - dh
	}
	return dh < partHueTol
}

func (pc partClassifier) HairLike(c [3]float64) bool {
	return pc.matches(c, pc.hair) && (!pc.matches(c, pc.skin) || partDist(c, pc.hair) < partDist(c, pc.skin))
}

// hairHue reports whether colour c has the hair's hue and saturation at any lightness: its chroma over lightness within half to twice the seed's, its hue within partHueTol, so the hair's shaded and lit tones both count; it is false for a grey seed, whose hue says nothing.
func (pc partClassifier) HairHue(c [3]float64) bool {
	sc := math.Hypot(pc.hair[1], pc.hair[2])
	if sc < partGreyC || c[0] <= 0.05 {
		return false
	}
	ratio := math.Hypot(c[1], c[2]) / c[0] / (sc / max(pc.hair[0], 0.05))
	if ratio < 0.5 || ratio > 2 {
		return false
	}
	dh := math.Abs(math.Atan2(c[2], c[1]) - math.Atan2(pc.hair[2], pc.hair[1]))
	if dh > math.Pi {
		dh = 2*math.Pi - dh
	}
	return dh < partHueTol && !pc.SkinLike(c)
}

func (pc partClassifier) SkinLike(c [3]float64) bool {
	return pc.matches(c, pc.skin) && (!pc.matches(c, pc.hair) || partDist(c, pc.skin) <= partDist(c, pc.hair))
}

// ProjectPartsReport is how ProjectBake split the model into parts.
type ProjectPartsReport struct {
	// Shares is each part's share of the surface area, by name.
	Shares map[string]float64 `json:"shares"`
	// Hair and Skin are the seed colours the parts were told apart by, as sRGB '#rrggbb'.
	Hair string `json:"hair"`
	Skin string `json:"skin"`
	// Face is where the head and face were found.
	Face *sceneface.FaceLandmarks `json:"face"`
}

// projectSegmentation is each triangle's part, by part and triangle, with what it was found from.
type ProjectSegmentation struct {
	Labels [][]uint8 `json:"-" yaml:"-" xml:"-"`
	Cls    partClassifier
	Face   *sceneface.Face
	Report ProjectPartsReport `json:"-" yaml:"-" xml:"-"`
}

// segmentProjectParts labels every triangle of parts hair, skin, face, eyes or cloth from its colour, read through src, and where it lies on the head findFace finds. Seed colours come from the surface the head's frame pins down: the skin from the cheeks between the mouth and the eyes, the hair from the crown and the back of the head; a partClassifier tells them apart by hue and chroma, so pale hair is not read as skin. Hair grows from the hair-like triangles of the crown over welded hair-like neighbours no lower than the shoulders, so a trim in the hair's colour elsewhere stays cloth. Geometry overrides colour on the middle of the face and the front of the neck, which are never hair on the skull. A connected run of hair-like triangles on the head the hair did not grow into is a lock, all hair, when a fifth of its area stands off the skull, beyond the radius the skin-like triangles give at its height and angle (skullRadius); otherwise it is colour a generator painted onto the jaw and neck, and becomes skin. Other triangles are skin when their colour is skin-like and cloth otherwise. Skin on the head is face, and on the face what is neither skin nor hair, in triangles lying wholly on one side of the face between the nose and the brows, is eyes, grown by two rings of such triangles to take the whole eye. Two passes then give a triangle the part two of its three welded neighbours share. Every loop runs in a fixed order, so the labels depend only on the inputs.
func SegmentProjectParts(ctx context.Context, b *scenemodel.Built, parts []ProjectPart, src []*ProjectBaseSource) (*ProjectSegmentation, error) {
	f, err := sceneface.FindFace(b)
	if err != nil {
		return nil, fmt.Errorf("project: -parts needs a character's head: %w", err)
	}
	type triInfo struct {
		lab     [3]float64
		u, v, w float64
		up, fwd float64 // the face normal's up and forward components
		area    float64
		// vlo and vhi bound the corners' face height, ulo and uhi their signed distance from the middle of the face.
		vlo, vhi, ulo, uhi float64
	}
	offs := make([]int, len(parts)+1)
	for i, pp := range parts {
		offs[i+1] = offs[i] + ProjectTriCount(&pp.P.Mesh)
	}
	nt := offs[len(parts)]
	info := make([]triInfo, nt)
	if err := scenesculpt.ParallelCtx(ctx, len(parts), func(pi int) {
		pp := parts[pi]
		s := src[pi]
		for t := range offs[pi+1] - offs[pi] {
			vi := CornerIdx(pp.P.Mesh.Indices, t)
			a, bb, c := pp.Pos[vi[0]], pp.Pos[vi[1]], pp.Pos[vi[2]]
			ctr := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(a, bb), c), 1.0/3)
			fn := scenecore3.Cross3(scenecore3.Sub3(bb, a), scenecore3.Sub3(c, a))
			ti := &info[offs[pi]+t]
			ti.area = scenesculpt.Norm3(fn) / 2
			n := scenesculpt.Unit3(fn)
			ti.up, ti.fwd = n[1], n[2]*f.Fwd
			ti.u, ti.v, ti.w = f.Coords(ctr)
			ti.vlo, ti.vhi, ti.ulo, ti.uhi = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
			for _, p := range [3][3]float64{a, bb, c} {
				cu, cv, _ := f.Coords(p)
				ti.vlo, ti.vhi, ti.ulo, ti.uhi = min(ti.vlo, cv), max(ti.vhi, cv), min(ti.ulo, cu), max(ti.uhi, cu)
			}
			var col [3]float64
			if s != nil {
				for _, bw := range [4][3]float64{{1.0 / 3, 1.0 / 3, 1.0 / 3}, {4.0 / 6, 1.0 / 6, 1.0 / 6}, {1.0 / 6, 4.0 / 6, 1.0 / 6}, {1.0 / 6, 1.0 / 6, 4.0 / 6}} {
					col = scenecore1.Add3(col, scenesculpt.Scale3(s.Colour(t, bw), 0.25))
				}
			}
			ti.lab = scenecore3.LinearToOklab(col)
		}
	}); err != nil {
		return nil, err
	}
	median := func(pick func(ti *triInfo) bool) ([3]float64, int) {
		var ch [3][]float64
		for i := range info {
			if pick(&info[i]) {
				for k := range 3 {
					ch[k] = append(ch[k], info[i].lab[k])
				}
			}
		}
		var m [3]float64
		for k := range 3 {
			if len(ch[k]) > 0 {
				slices.Sort(ch[k])
				m[k] = ch[k][len(ch[k])/2]
			}
		}
		return m, len(ch[0])
	}
	skinSeed, ns := median(func(ti *triInfo) bool {
		return math.Abs(ti.u) < 0.3 && ti.v > f.Mouth+0.02 && ti.v < f.Eyes-0.08 && ti.w > 0.3 && ti.fwd > 0.5
	})
	hairSeed, nh := median(func(ti *triInfo) bool { return hairSeedTri(ti.v, ti.w, ti.up) })
	if ns < 8 || nh < 8 {
		return nil, fmt.Errorf("project: -parts found too little of the face (%d triangles) or of the crown (%d) on the head to read the skin's and hair's colours", ns, nh)
	}
	if partDist(hairSeed, skinSeed) < 0.03 {
		return nil, errors.New("project: -parts cannot tell the hair from the skin: they have one colour")
	}
	cls := NewPartClassifier(hairSeed, skinSeed)
	// The middle of the face is skin whatever its colour; the front of the neck is never hair.
	faceCore := func(ti *triInfo) bool {
		return math.Abs(ti.u) < 0.45 && ti.v > 0.04 && ti.v < 0.6 && ti.w > 0.35
	}
	skinCore := func(ti *triInfo) bool {
		return faceCore(ti) || (math.Abs(ti.u) < 0.42 && ti.v > -0.45 && ti.v <= 0.04 && ti.w > -0.2)
	}
	const hairFloor = -0.8 // in face heights below the chin: about the shoulders
	hairOK := func(ti *triInfo) bool { return ti.v > hairFloor && !skinCore(ti) && cls.HairLike(ti.lab) }
	adj, err := weldedTriAdjacency(ctx, parts, offs)
	if err != nil {
		return nil, err
	}
	// Hair grows from the hair-like triangles of the crown over hair-like neighbours, so a trim of the hair's colour elsewhere stays cloth.
	lab := make([]uint8, nt)
	var queue []int32
	for i := range info {
		if hairSeedTri(info[i].v, info[i].w, info[i].up) && hairOK(&info[i]) {
			lab[i] = PartHair
			queue = append(queue, int32(i))
		}
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, j := range adj[i] {
			if j >= 0 && lab[j] != PartHair && hairOK(&info[j]) {
				lab[j] = PartHair
				queue = append(queue, j)
			}
		}
	}
	// Hair-like triangles of the head the hair did not grow into are either a lock the face box cut off or hanging free of the skull, or colour the generator let bleed onto the skin. A connected run of them that stands off the skull is a lock, all of it hair; one lying on the skull is bleed.
	headBox := func(ti *triInfo) bool {
		return ti.v > -0.45 && ti.v < 0.9 && math.Abs(ti.u) < 1 && ti.w > -0.2
	}
	skull := newSkullRadius(len(info), func(i int) (u, v, w float64, ok bool) {
		ti := &info[i]
		return ti.u, ti.v, ti.w, cls.SkinLike(ti.lab) && !cls.HairLike(ti.lab)
	})
	cand := make([]bool, nt)
	for i := range info {
		cand[i] = lab[i] != PartHair && headBox(&info[i]) && info[i].v > hairFloor && cls.HairLike(info[i].lab)
	}
	seen := make([]bool, nt)
	for i := range info {
		if !cand[i] || seen[i] {
			continue
		}
		comp := []int32{int32(i)}
		seen[i] = true
		for k := 0; k < len(comp); k++ {
			for _, j := range adj[comp[k]] {
				if j >= 0 && cand[j] && !seen[j] {
					seen[j] = true
					comp = append(comp, j)
				}
			}
		}
		var total, off float64
		for _, j := range comp {
			ti := &info[j]
			total += ti.area
			if skull.off(ti.u, ti.v, ti.w) {
				off += ti.area
			}
		}
		if total > 0 && off >= partLockShare*total {
			for _, j := range comp {
				lab[j] = PartHair
			}
		}
	}
	for i := range info {
		if lab[i] == PartHair {
			continue
		}
		// Hair colour on the head that is neither hair nor a lock is colour the generator let bleed onto the skin.
		ti := &info[i]
		bleed := cls.HairLike(ti.lab) && (skinCore(ti) || headBox(ti))
		if faceCore(ti) || cls.SkinLike(ti.lab) || bleed {
			lab[i] = partSkin
		} else {
			lab[i] = PartCloth
		}
	}
	smooth := func() {
		next := slices.Clone(lab)
		for i := range lab {
			var cnt [PartCount]int
			for _, j := range adj[i] {
				if j >= 0 {
					cnt[lab[j]]++
				}
			}
			for l := range PartCount {
				if cnt[l] >= 2 && uint8(l) != lab[i] {
					if uint8(l) == PartHair && (skinCore(&info[i]) || info[i].v <= hairFloor) {
						continue
					}
					next[i] = uint8(l)
				}
			}
		}
		lab = next
	}
	smooth()
	smooth()
	for i := range info {
		ti := &info[i]
		if lab[i] == partSkin && ti.v > -0.08 && ti.v < 0.95 && math.Abs(ti.u) < 1 && ti.w > -0.2 {
			lab[i] = PartFace
		}
	}
	// An eye triangle lies wholly on one side of the face between the nose and the brows, so a long triangle reaching into the hair, a clip or across the brow is not one.
	eyeBand := func(ti *triInfo) bool {
		side := (ti.ulo > 0.08 && ti.uhi < 0.65) || (ti.uhi < -0.08 && ti.ulo > -0.65)
		return side && ti.vlo > f.Nose+0.02 && ti.vhi < f.Brows && ti.w > 0.2
	}
	for i := range info {
		if lab[i] == PartFace && eyeBand(&info[i]) && !cls.SkinLike(info[i].lab) && !cls.HairLike(info[i].lab) && partDist(info[i].lab, cls.skin) > 0.06 {
			lab[i] = PartEyes
		}
	}
	for range 2 {
		var grow []int
		for i := range lab {
			if lab[i] != PartFace || !eyeBand(&info[i]) || cls.HairLike(info[i].lab) {
				continue
			}
			for _, j := range adj[i] {
				if j >= 0 && lab[j] == PartEyes {
					grow = append(grow, i)
					break
				}
			}
		}
		for _, i := range grow {
			lab[i] = PartEyes
		}
	}

	seg := &ProjectSegmentation{Cls: cls, Face: f, Labels: make([][]uint8, len(parts))}
	var area [PartCount]float64
	total := 0.0
	for pi := range parts {
		seg.Labels[pi] = lab[offs[pi]:offs[pi+1]]
		for t, l := range seg.Labels[pi] {
			a := info[offs[pi]+t].area
			area[l] += a
			total += a
		}
	}
	seg.Report = ProjectPartsReport{Shares: map[string]float64{}, Hair: labHex(hairSeed), Skin: labHex(skinSeed), Face: f.Landmarks()}
	for l := range PartCount {
		if total > 0 {
			seg.Report.Shares[ProjectPartNames[l]] = scenecore3.Round4Topo(area[l] / total)
		}
	}
	return seg, nil
}

// partLockShare is the share of a run of hair-like triangles' area that must stand off the skull for the run to be a lock of hair; partSkullGap is how far beyond the skin's radius, in the face frame's units, a triangle stands off it.
const (
	partLockShare = 0.2
	partSkullGap  = 0.1
)

// skullRadius is how far the skin lies from the head's axis in the face frame, by height and by angle from the front, read from the skin-like triangles: the third quartile of their radius sqrt(u² + w²) in each band of a tenth of the face's height and 20 degrees, folded left onto right, a band without skin taking its nearest band at the same height by angle.
type skullRadius struct {
	r [skullBandsV][skullBandsA]float64
}

const (
	skullV0     = -0.5
	skullBandsV = 15
	skullBandsA = 9
)

func skullBand(u, v, w float64) (int, int, bool) {
	bv := int(math.Floor((v - skullV0) * 10))
	if bv < 0 || bv >= skullBandsV {
		return 0, 0, false
	}
	ba := min(int(math.Atan2(math.Abs(u), w)*180/math.Pi/20), skullBandsA-1)
	return bv, ba, true
}

// newSkullRadius reads the skin's radius from triangles 0..n-1; at(i) is a triangle's face-frame centre and whether it is skin.
func newSkullRadius(n int, at func(i int) (u, v, w float64, skin bool)) *skullRadius {
	var rs [skullBandsV][skullBandsA][]float64
	for i := range n {
		u, v, w, skin := at(i)
		if !skin {
			continue
		}
		if bv, ba, ok := skullBand(u, v, w); ok {
			rs[bv][ba] = append(rs[bv][ba], math.Hypot(u, w))
		}
	}
	sk := &skullRadius{}
	for bv := range skullBandsV {
		for ba := range skullBandsA {
			sk.r[bv][ba] = math.NaN()
			if r := rs[bv][ba]; len(r) >= 3 {
				slices.Sort(r)
				sk.r[bv][ba] = r[3*len(r)/4]
			}
		}
		filled := sk.r[bv]
		for ba := range skullBandsA {
			if !math.IsNaN(sk.r[bv][ba]) {
				continue
			}
			for d := 1; d < skullBandsA; d++ {
				if a := ba - d; a >= 0 && !math.IsNaN(sk.r[bv][a]) {
					filled[ba] = sk.r[bv][a]
					break
				}
				if a := ba + d; a < skullBandsA && !math.IsNaN(sk.r[bv][a]) {
					filled[ba] = sk.r[bv][a]
					break
				}
			}
		}
		sk.r[bv] = filled
	}
	return sk
}

// off reports whether a point of the face frame stands more than partSkullGap off the skin; where no skin was read at its height it does not.
func (sk *skullRadius) off(u, v, w float64) bool {
	bv, ba, ok := skullBand(u, v, w)
	if !ok || math.IsNaN(sk.r[bv][ba]) {
		return false
	}
	return math.Hypot(u, w) > sk.r[bv][ba]+partSkullGap
}

// hairSeedTri reports whether a triangle at face height v and depth w whose normal's up component is up lies where only hair grows on a character: the crown, facing up, and the back of the head.
func hairSeedTri(v, w, up float64) bool {
	return (v > 0.88 && up > 0.2) || (w < -0.6 && v > 0.45 && v < 0.9)
}

// labHex is Oklab colour c as sRGB '#rrggbb'.
func labHex(c [3]float64) string {
	l := scenecore3.OklabToLinear(c)
	return fmt.Sprintf("#%02x%02x%02x", scenesculpt.LinearToSRGBByte(l[0]), scenesculpt.LinearToSRGBByte(l[1]), scenesculpt.LinearToSRGBByte(l[2]))
}

// weldedTriAdjacency is, for every triangle of parts numbered from offs, the triangles across its three edges (-1 for none), with vertices welded by position across parts, so a mesh split at UV seams is still one surface. An edge shared by more than two triangles links the first two.
func weldedTriAdjacency(ctx context.Context, parts []ProjectPart, offs []int) ([][3]int32, error) {
	nt := offs[len(parts)]
	var lo, hi [3]float64
	first := true
	for _, pp := range parts {
		for _, p := range pp.Pos {
			if first {
				lo, hi, first = p, p, false
			}
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
	}
	q := max(scenesculpt.Norm3(scenecore3.Sub3(hi, lo))*1e-6, 1e-9)
	ids := map[[3]int64]int32{}
	vid := make([][]int32, len(parts))
	for pi, pp := range parts {
		vid[pi] = make([]int32, len(pp.Pos))
		for v, p := range pp.Pos {
			k := [3]int64{int64(math.Round(p[0] / q)), int64(math.Round(p[1] / q)), int64(math.Round(p[2] / q))}
			id, ok := ids[k]
			if !ok {
				id = int32(len(ids))
				ids[k] = id
			}
			vid[pi][v] = id
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	adj := make([][3]int32, nt)
	type side struct {
		tri  int32
		edge uint8
	}
	edges := make(map[uint64]side, nt*3/2)
	for pi, pp := range parts {
		for t := range offs[pi+1] - offs[pi] {
			g := int32(offs[pi] + t)
			adj[g] = [3]int32{-1, -1, -1}
			vi := CornerIdx(pp.P.Mesh.Indices, t)
			for e := range 3 {
				a, b := vid[pi][vi[e]], vid[pi][vi[(e+1)%3]]
				if a == b {
					continue
				}
				if a > b {
					a, b = b, a
				}
				key := uint64(a)<<32 | uint64(uint32(b))
				if o, ok := edges[key]; ok {
					if o.tri >= 0 && adj[o.tri][o.edge] < 0 {
						adj[o.tri][o.edge] = g
						adj[g][e] = o.tri
					}
					continue
				}
				edges[key] = side{g, uint8(e)}
			}
		}
	}
	return adj, nil
}

// splitProjectParts splits every part of parts holding triangles of more than one label into one part per label, in label order, each with the triangles and vertices of its label and a copy of the material named after the label, and names the material of a part of one label after it. Parts of one label keep their mesh; new parts take new mesh and material IDs, shared by label across drawables. It refuses skinned and morphed parts, whose skins and morph targets it would have to split too: segment a model before rigging it.
func SplitProjectParts(b *scenemodel.Built, parts []ProjectPart, labels [][]uint8) error {
	byDrawable := map[*scenemodel.Drawable]map[*scenemodel.Part]int{}
	for i, pp := range parts {
		if pp.D.Skin != nil || pp.P.Skin != nil || len(pp.D.MorphTargetNames()) > 0 {
			return fmt.Errorf("project: -parts cannot split %s, which is skinned or has morph targets; split a model into parts before rigging it", pp.D.Object)
		}
		if byDrawable[pp.D] == nil {
			byDrawable[pp.D] = map[*scenemodel.Part]int{}
		}
		byDrawable[pp.D][pp.P] = i
	}
	// New IDs follow the largest in use, whether IDs count from 0 or 1.
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			nextMesh, nextMat = max(nextMesh, d.Parts[pi].MeshID+1), max(nextMat, d.Parts[pi].MaterialID+1)
		}
	}
	matIDs := map[uint8]uint32{}
	matID := func(l uint8) uint32 {
		id, ok := matIDs[l]
		if !ok {
			id = nextMat
			nextMat++
			b.Materials++
			matIDs[l] = id
		}
		return id
	}
	for _, d := range b.Drawables {
		own := byDrawable[d]
		if own == nil {
			continue
		}
		var out []scenemodel.Part
		for pi := range d.Parts {
			p := &d.Parts[pi]
			i, ok := own[p]
			if !ok {
				out = append(out, *p)
				continue
			}
			lab := labels[i]
			var present []uint8
			for l := range PartCount {
				if slices.Contains(lab, uint8(l)) {
					present = append(present, uint8(l))
				}
			}
			mesh := p.Mesh
			if len(mesh.Indices) == 0 {
				mesh.Indices = make([]uint32, len(mesh.Positions))
				for k := range mesh.Indices {
					mesh.Indices[k] = uint32(k)
				}
			}
			triMat := make([]int, len(lab))
			for t, l := range lab {
				triMat[t] = int(l)
			}
			for k, l := range present {
				np := *p
				np.Material.Name = ProjectPartNames[l]
				np.MaterialID = matID(l)
				if len(present) > 1 {
					np.Mesh, np.VertexColors = scenesculpt.SubMesh(mesh, p.VertexColors, triMat, int(l))
					if len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
						np.Mesh.LinearColors = np.VertexColors
					}
					np.LODs = nil
					if k > 0 {
						np.MeshID = nextMesh
						nextMesh++
						b.Meshes++
					}
				}
				out = append(out, np)
			}
		}
		d.Parts = out
	}
	return nil
}

// projectLabelRaster is the part label of the surface nearest view c at each pixel's centre, before registration, or partCount where no surface is; partLabel is each part's label.
func projectLabelRaster(parts []ProjectPart, partLabel []uint8, c *ProjectCam) []uint8 {
	w, h := c.w, c.h
	out := make([]uint8, w*h)
	for i := range out {
		out[i] = PartCount
	}
	depth := make([]float64, w*h)
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	for pi, pp := range parts {
		m := &pp.P.Mesh
		n := len(pp.Pos)
		xs, ys, zs := make([]float64, n), make([]float64, n), make([]float64, n)
		for v, p := range pp.Pos {
			d := scenecore3.Sub3(p, c.pos)
			xs[v] = float64(w)/2 + scenecore3.Dot3(d, c.right)/c.mpp
			ys[v] = float64(h)/2 - scenecore3.Dot3(d, c.up)/c.mpp
			zs[v] = scenecore3.Dot3(d, c.toCam)
		}
		for t := range ProjectTriCount(m) {
			vi := CornerIdx(m.Indices, t)
			var px, py [3]float64
			for k := range 3 {
				px[k], py[k] = xs[vi[k]], ys[vi[k]]
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
			if math.Abs(area) < 1e-12 {
				continue
			}
			x0, x1 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0), min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), w-1)
			y0, y1 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0), min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), h-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					bw, in := scenesculpt.AtlasBary(px, py, area, x, y)
					if !in {
						continue
					}
					z := bw[0]*zs[vi[0]] + bw[1]*zs[vi[1]] + bw[2]*zs[vi[2]]
					if o := y*w + x; z > depth[o] {
						depth[o], out[o] = z, partLabel[pi]
					}
				}
			}
		}
	}
	return out
}

// dilateLabelMask is the pixels within r pixels (a square) of a pixel of raster whose label pick accepts.
func dilateLabelMask(raster []uint8, w, h, r int, pick func(uint8) bool) []bool {
	row := make([]bool, w*h)
	scenesculpt.Parallel(h, func(y int) {
		for x := range w {
			for dx := max(-r, -x); dx <= r && x+dx < w; dx++ {
				if pick(raster[y*w+x+dx]) {
					row[y*w+x] = true
					break
				}
			}
		}
	})
	out := make([]bool, w*h)
	scenesculpt.Parallel(h, func(y int) {
		for x := range w {
			for dy := max(-r, -y); dy <= r && y+dy < h; dy++ {
				if row[(y+dy)*w+x] {
					out[y*w+x] = true
					break
				}
			}
		}
	})
	return out
}

// groupView sorts the subject pixels of view c into part groups and fits each group on its own. raster is the model's part labels in the view before registration. A pixel's colour, compared with the hair's and skin's seed colours read from this image where the registered model shows hair and face, says hair or skin; where the model shows the face (grown by 2% of the image's height) any pixel not hair-like is skin, so eyes, brows and a mouth paint the face; hair-like pixels count as hair only near the model's hair, so a skirt of the hair's colour stays cloth. Each group's pixels are then registered to the model's silhouette of that group, starting from the whole view's fit, within registerPart's bounds.
func groupView(c *ProjectCam, raster []uint8, rep *ProjectViewReport) {
	w, h := c.w, c.h
	r := max(2, int(math.Round(0.02*float64(h))))
	hairZone := dilateLabelMask(raster, w, h, r, func(l uint8) bool { return l == PartHair })
	faceZone := dilateLabelMask(raster, w, h, r, func(l uint8) bool { return l == PartFace || l == PartEyes })
	// model reads the model's label under image pixel (x, y) through the view's registration.
	model := func(x, y int, zone []bool) bool {
		mx, my := c.reg.Inverse(float64(x)+0.5, float64(y)+0.5)
		ix, iy := int(math.Floor(mx)), int(math.Floor(my))
		return ix >= 0 && iy >= 0 && ix < w && iy < h && zone[iy*w+ix]
	}
	modelLabel := func(x, y int) uint8 {
		mx, my := c.reg.Inverse(float64(x)+0.5, float64(y)+0.5)
		ix, iy := int(math.Floor(mx)), int(math.Floor(my))
		if ix < 0 || iy < 0 || ix >= w || iy >= h {
			return PartCount
		}
		return raster[iy*w+ix]
	}
	lab := make([][3]float64, w*h)
	var hairCh, skinCh [3][]float64
	for y := range h {
		for x := range w {
			o := y*w + x
			if !c.mask[o] {
				continue
			}
			lab[o] = scenecore3.LinearToOklab([3]float64{float64(c.lin[3*o]), float64(c.lin[3*o+1]), float64(c.lin[3*o+2])})
			switch modelLabel(x, y) {
			case PartHair:
				for k := range 3 {
					hairCh[k] = append(hairCh[k], lab[o][k])
				}
			case PartFace, partSkin:
				for k := range 3 {
					skinCh[k] = append(skinCh[k], lab[o][k])
				}
			}
		}
	}
	if len(hairCh[0]) < 16 || len(skinCh[0]) < 16 {
		// The view shows too little hair or face to read their colours: it paints by the whole subject.
		return
	}
	var hs, ss [3]float64
	for k := range 3 {
		slices.Sort(hairCh[k])
		slices.Sort(skinCh[k])
		hs[k], ss[k] = hairCh[k][len(hairCh[k])/2], skinCh[k][len(skinCh[k])/2]
	}
	if partDist(hs, ss) < 0.03 {
		return
	}
	cls := NewPartClassifier(hs, ss)
	group := make([]uint8, w*h)
	for y := range h {
		for x := range w {
			o := y*w + x
			if !c.mask[o] {
				continue
			}
			hairLike := cls.HairLike(lab[o])
			switch {
			case model(x, y, faceZone) && !hairLike:
				group[o] = GroupSkin
			case hairLike && model(x, y, hairZone):
				group[o] = GroupHair
			case cls.SkinLike(lab[o]):
				group[o] = GroupSkin
			default:
				group[o] = GroupCloth
			}
		}
	}
	// Two passes of a 3x3 majority filter clear speckle, such as a highlight on the hair read as cloth.
	for range 2 {
		next := slices.Clone(group)
		scenesculpt.Parallel(h, func(y int) {
			for x := range w {
				o := y*w + x
				if !c.mask[o] {
					continue
				}
				var cnt [groupCount]int
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						xx, yy := x+dx, y+dy
						if xx >= 0 && yy >= 0 && xx < w && yy < h && c.mask[yy*w+xx] {
							cnt[group[yy*w+xx]]++
						}
					}
				}
				for g := GroupHair; g < groupCount; g++ {
					if cnt[g] >= 5 {
						next[o] = uint8(g)
					}
				}
			}
		})
		group = next
	}
	c.grouped = true
	for g := GroupHair; g < groupCount; g++ {
		m := make([]bool, w*h)
		sil := make([]bool, w*h)
		for o := range m {
			m[o] = group[o] == uint8(g)
			sil[o] = raster[o] < PartCount && PartGroup(raster[o]) == g
		}
		c.masks[g] = m
		reg, before, after := registerRefine(sil, m, w, h, c.reg, projectPartMaxScale, projectPartMaxRotate*math.Pi/180, projectPartMaxShift*float64(max(w, h)))
		c.regs[g] = reg
		rep.Parts = append(rep.Parts, ProjectPartFit{Part: groupNames[g], IoUBefore: before, IoUAfter: after,
			Scale: scenecore3.Round4Topo(reg.s / c.reg.s), Rotation: scenecore3.Round4Topo((reg.theta - c.reg.theta) * 180 / math.Pi), Offset: [2]float64{scenecore3.Round4Topo(reg.tx - c.reg.tx), scenecore3.Round4Topo(reg.ty - c.reg.ty)}})
	}
}

// How far a part of a view may move from the whole view's fit: a scale factor, degrees, and a share of the image's longer side.
const (
	projectPartMaxScale  = 0.04
	projectPartMaxRotate = 2.0
	projectPartMaxShift  = 0.015
)

// ProjectPartFit is how one part group of a view was fitted on its own, relative to the whole view's fit.
type ProjectPartFit struct {
	Part      string     `json:"part"`
	IoUBefore float64    `json:"iouBefore"`
	IoUAfter  float64    `json:"iouAfter"`
	Scale     float64    `json:"scale"`
	Rotation  float64    `json:"rotation"`
	Offset    [2]float64 `json:"offset"`
}

// partsAtlasImage draws each surface texel's part in a colour of its own: cloth grey, skin tan, face pink, eyes blue, hair purple, no surface dark.
func PartsAtlasImage(size int, texelPart []uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	colors := [PartCount + 1][3]uint8{{150, 150, 160}, {214, 170, 120}, {240, 140, 160}, {60, 110, 230}, {150, 80, 200}, {40, 40, 46}}
	for o, l := range texelPart {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		c := colors[min(int(l), int(PartCount))]
		p[0], p[1], p[2], p[3] = c[0], c[1], c[2], 255
	}
	return img
}
