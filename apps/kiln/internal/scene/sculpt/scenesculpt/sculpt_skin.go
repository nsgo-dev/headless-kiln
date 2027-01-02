package scenesculpt

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// sculptRootName is the name of the root node WrapSculptAsScene puts the mesh and the bones under, which a bone may not take, since a glTF node path names a node by its unique name.
const SculptRootName = "main"

// compileSculptBones validates doc.Bones and returns them compiled, with a name-to-index map. Each bone needs a unique name without '/' or '#' that is neither the sculpt's mesh node nor its root node, a parent declared before it, and a head distinct from its tail; there are at most render3d.MaxSkinJoints bones. A bone with a frame has its head and tail read in that frame.
func CompileSculptBones(doc *SculptDoc, frames *SculptFrames) ([]InternalSculptBone, map[string]int, error) {
	if len(doc.Bones) == 0 {
		return nil, nil, nil
	}
	if len(doc.Bones) > render3d.MaxSkinJoints {
		return nil, nil, SculptFieldErr("bones", "has %d bones; a skin holds at most %d joints", len(doc.Bones), render3d.MaxSkinJoints)
	}
	meshName := doc.Name
	if meshName == "" {
		meshName = "sculpt"
	}
	bones := make([]InternalSculptBone, 0, len(doc.Bones))
	byName := make(map[string]int, len(doc.Bones))
	listed, err := boneChains(doc, frames)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range listed {
		i, b := c.src, c.SculptBone
		field := func(key string) string { return loaderr.Path("bones", i, key) }
		name := strings.TrimSpace(b.Name)
		switch {
		case name == "":
			return nil, nil, SculptFieldErr(field("name"), "every bone needs a name")
		case strings.ContainsAny(name, "/#"):
			return nil, nil, SculptFieldErr(field("name"), "bone name %q contains '/' or '#', which a cutscene's node path reserves", name)
		case name == meshName || name == SculptRootName:
			return nil, nil, SculptFieldErr(field("name"), "bone name %q is also the name of the sculpt's %s node, so a cutscene could not name the bone; rename the bone", name, map[bool]string{true: "mesh", false: "root"}[name == meshName])
		}
		if _, dup := byName[name]; dup {
			return nil, nil, SculptFieldErr(field("name"), "bone %q is declared twice", name)
		}
		if err := CheckFinite(field("head"), b.Head[:]...); err != nil {
			return nil, nil, err
		}
		if err := CheckFinite(field("tail"), b.Tail[:]...); err != nil {
			return nil, nil, err
		}
		if b.Head == b.Tail {
			return nil, nil, SculptFieldErr(field("tail"), "bone %q has its tail at its head; give it a direction and length", name)
		}
		parent := -1
		if pn := strings.TrimSpace(b.Parent); pn != "" {
			pi, ok := byName[pn]
			if !ok {
				return nil, nil, SculptFieldErr(field("parent"), "parent %q is not a bone declared before %q (list parents before their children)", pn, name)
			}
			parent = pi
		}
		alongBone := false
		switch strings.ToLower(strings.TrimSpace(b.Orient)) {
		case "", "world":
		case "bone":
			alongBone = true
		default:
			return nil, nil, SculptFieldErr(field("orient"), "unknown orient %q (want world or bone)", b.Orient)
		}
		head, tail := b.Head, b.Tail
		xf, err := frames.Xform(field("frame"), b.Frame)
		if err != nil {
			return nil, nil, err
		}
		if xf != nil {
			head, tail = xf.Point(head), xf.Point(tail)
		}
		byName[name] = len(bones)
		bones = append(bones, InternalSculptBone{Name: name, Parent: parent, Head: head, Tail: tail, AlongBone: alongBone, Src: i, Other: -1, along: c.along, at: c.at})
	}
	if err := mirrorBones(doc, &bones, byName); err != nil {
		return nil, nil, err
	}
	return bones, byName, nil
}

// listedBone is one bone a file's bones list makes: src is the index of its entry, and along and at are its tube and place on it when the entry is a chain.
type listedBone struct {
	SculptBone
	src   int
	along string
	at    float64
}

// boneChains is doc.Bones with every chain along a tube written out as its bones, in place of its entry, in sculpt space.
func boneChains(doc *SculptDoc, frames *SculptFrames) ([]listedBone, error) {
	out := make([]listedBone, 0, len(doc.Bones))
	var x *expandContext
	for i, b := range doc.Bones {
		tube := strings.TrimSpace(b.Along)
		field := func(key string) string { return loaderr.Path("bones", i, key) }
		switch {
		case tube == "" && b.Count != 0:
			return nil, SculptFieldErrFix(field("count"), "name the tube the bones run along: along: tail", "count is the number of bones along a tube, and the bone has no along")
		case tube == "":
			out = append(out, listedBone{SculptBone: b, src: i})
			continue
		case b.Head != [3]float64{} || b.Tail != [3]float64{} || b.Frame != "":
			return nil, SculptFieldErrFix(field("along"), "drop head, tail and frame", "bones along a tube lie where the tube does")
		case b.Count < 1 || b.Count > render3d.MaxSkinJoints:
			return nil, SculptFieldErrFix(field("count"), "give count, the number of bones along the tube: 3 to 6 for a tail or a tentacle", "must be between 1 and %d, got %d", render3d.MaxSkinJoints, b.Count)
		}
		if x == nil {
			var err error
			if x, err = chainContext(doc, frames); err != nil {
				return nil, err
			}
		}
		curve, err := x.tubeCurve(field("along"), tube)
		if err != nil {
			return nil, err
		}
		for _, c := range out {
			if c.along == tube {
				return nil, SculptFieldErrFix(field("along"), "give one of them a larger count, and drop the other", "bones[%d] already run along tube %q", c.src, tube)
			}
		}
		if len(out)+b.Count > render3d.MaxSkinJoints {
			return nil, SculptFieldErr("bones", "has more bones, with those along tubes, than the %d joints a skin holds", render3d.MaxSkinJoints)
		}
		stem, side := strings.TrimSpace(b.Name), ""
		if n := len(stem); n > 2 && strings.ContainsRune("._-", rune(stem[n-2])) && strings.ContainsRune("LRlr", rune(stem[n-1])) {
			stem, side = stem[:n-2], stem[n-2:]
		}
		parent := b.Parent
		for j := range b.Count {
			c := listedBone{SculptBone: b, src: i, along: tube, at: (float64(j) + .5) / float64(b.Count)}
			if stem != "" {
				c.Name = fmt.Sprintf("%s%d%s", stem, j+1, side)
			}
			c.Parent, parent = parent, c.Name
			c.Head, _ = curve.FrameAt(float64(j) / float64(b.Count))
			c.Tail, _ = curve.FrameAt(float64(j+1) / float64(b.Count))
			out = append(out, c)
		}
	}
	return out, nil
}

// chainContext is what the centre lines of doc's tubes are read with before its groups are compiled.
func chainContext(doc *SculptDoc, frames *SculptFrames) (*expandContext, error) {
	return newExpandContext(doc, func(i int, p *SculptPrimitive) (*RepeatXform, error) {
		if strings.TrimSpace(p.Frame) != "" {
			return frames.Xform(loaderr.Path("primitives", i, "frame"), p.Frame)
		}
		for g := range doc.Groups {
			if name := strings.TrimSpace(p.Group); name != "" && strings.TrimSpace(doc.Groups[g].Name) == name {
				return frames.Xform(loaderr.Path("groups", g, "frame"), doc.Groups[g].Frame)
			}
		}
		return nil, nil
	}, frames.Xform)
}

// mirrorBones appends the reflections of the bones that set mirror, after all the others so a bone keeps its index.
func mirrorBones(doc *SculptDoc, bones *[]InternalSculptBone, byName map[string]int) error {
	n := len(*bones)
	axis := strings.ToLower(strings.TrimSpace(doc.Mirror))
	for i := range n {
		b := (*bones)[i]
		if !doc.Bones[b.Src].Mirror {
			continue
		}
		field := loaderr.Path("bones", b.Src, "mirror")
		if axis == "" {
			return SculptFieldErrFix(field, "set the document's mirror, such as mirror: x", "bone %q has no plane to be mirrored across", b.Name)
		}
		name, ok := scenecore3.MirrorBoneName(b.Name)
		if !ok {
			return SculptFieldErrFix(field, fmt.Sprintf("name the bone for its side, such as %s.L", b.Name), "bone %q has no side in its name, so its reflection has no name", b.Name)
		}
		if _, dup := byName[name]; dup {
			return SculptFieldErrFix(field, "drop mirror, or drop the bone "+name, "bone %q, the reflection of %q, is declared too", name, b.Name)
		}
		if len(*bones) == render3d.MaxSkinJoints {
			return SculptFieldErr("bones", "has more bones, with the mirrored ones, than the %d joints a skin holds", render3d.MaxSkinJoints)
		}
		a := AxisIdx(axis)
		m := InternalSculptBone{Name: name, Parent: b.Parent, Head: b.Head, Tail: b.Tail, AlongBone: b.AlongBone, Src: b.Src, Other: i}
		m.Head[a], m.Tail[a] = -m.Head[a], -m.Tail[a]
		if b.Parent >= 0 && (*bones)[b.Parent].Other >= 0 {
			m.Parent = (*bones)[b.Parent].Other
		}
		byName[name] = len(*bones)
		(*bones)[i].Other = len(*bones)
		*bones = append(*bones, m)
	}
	return nil
}

// MirroredBone is the bone the reflection across axis of a surface bound to bone b follows, for a tube whose key at field binds b: its reflection or its namesake on the other side, or b itself for a bone in the mirror plane.
func MirroredBone(field, axis string, bones []InternalSculptBone, byName map[string]int, b int) (int, error) {
	bn := &bones[b]
	if bn.Other >= 0 {
		return bn.Other, nil
	}
	name, sided := scenecore3.MirrorBoneName(bn.Name)
	if m, ok := byName[name]; sided && ok {
		return m, nil
	}
	a := AxisIdx(axis)
	if !sided && math.Max(math.Abs(bn.Head[a]), math.Abs(bn.Tail[a])) <= 0.1*Dist3(bn.Head, bn.Tail) {
		return b, nil
	}
	if sided {
		return 0, SculptFieldErrFix(field, fmt.Sprintf("set mirror: true on bone %s, declare %s, or name the reflection's bones in mirrorBones", bn.Name, name), "the mirrored tube's reflection follows bone %q, which the sculpt does not declare", name)
	}
	return 0, SculptFieldErrFix(field, "name the reflection's bones in mirrorBones, or give the bones side names such as "+bn.Name+".L and mirror: true", "bone %q lies on one side and its name has no side to swap, so the mirrored tube's reflection has no bone to follow", bn.Name)
}

// SculptBoneInfo reports one bone of a skinned sculpt.
type SculptBoneInfo struct {
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	// InfluencedVertices counts the vertices the bone weights above zero, over every part.
	InfluencedVertices int `json:"influencedVertices"`
}

// SculptSkin reports how SkinSculpt bound a sculpt to its bones.
type SculptSkin struct {
	Bones []SculptBoneInfo
	// MaxInfluences is the most bones with a weight above zero on any one vertex, at most 4.
	MaxInfluences int
}

// boneRestRotation is the rest rotation of a joint with orient: bone pointing along dir: its +Y runs along the bone and its +Z faces the sculpt's +Z (its front) as nearly as the bone allows, or +Y for a bone within about 8 degrees of the Z axis, so a positive rotX swings a limb toward the front rather than twisting it about its length, whichever way it points.
func BoneRestRotation(dir math3d.Vec3) math3d.Quat {
	y := dir.Norm()
	ref := math3d.Vec3{Z: 1}
	if math.Abs(float64(y.Z)) > 0.99 {
		ref = math3d.Vec3{Y: 1}
	}
	z := ref.Sub(y.Scale(ref.Dot(y))).Norm()
	x := y.Cross(z)
	var m math3d.Mat3
	m[0], m[1], m[2] = x.X, x.Y, x.Z
	m[3], m[4], m[5] = y.X, y.Y, y.Z
	m[6], m[7], m[8] = z.X, z.Y, z.Z
	return math3d.QuatFromMat3(m).Norm()
}

func Vec3f(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// sculptWeightScratch holds the buffers boneWeights reuses across vertices.
type SculptWeightScratch struct {
	Prim     []float64 `json:"-" yaml:"-" xml:"-"`
	Mirrored []bool
	Bone     []float64 `json:"-" yaml:"-" xml:"-"`
	Env      []float64
	Dists    []float64
}

// envelopeFloor is the Hermite term every bone keeps in envelopeWeights beyond its radius, so a vertex outside every radius still falls back to inverse-square weighting, and one inside a single radius blends into it continuously rather than stepping. The smaller it is, the more local the weights inside a radius but the steeper their change near its edge; 0.03 keeps a bone out of range under 1.5% of the weight halfway into another bone's radius when it is at least twice as far away, and keeps the change across the edge of the only bone in range to about 2% per 1.25 cm.
const EnvelopeFloor = 0.03

// insertTop4 keeps the four largest weights above zero in descending order; an equal weight does not displace an earlier one, so ties keep the lower index when indices arrive in ascending order.
func InsertTop4(idx *[4]uint16, w *[4]float64, joint uint16, weight float64) {
	if !(weight > w[3]) {
		return
	}
	pos := 3
	for pos > 0 && weight > w[pos-1] {
		idx[pos] = idx[pos-1]
		w[pos] = w[pos-1]
		pos--
	}
	idx[pos] = joint
	w[pos] = weight
}

// pointSegmentDist is the distance from p to the segment from a to b.
func PointSegmentDist(p, a, b [3]float64) float64 {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ap := [3]float64{p[0] - a[0], p[1] - a[1], p[2] - a[2]}
	l2 := ab[0]*ab[0] + ab[1]*ab[1] + ab[2]*ab[2]
	t := 0.0
	if l2 > 1e-24 {
		t = ClampF64((ap[0]*ab[0]+ap[1]*ab[1]+ap[2]*ab[2])/l2, 0, 1)
	}
	dx, dy, dz := ap[0]-t*ab[0], ap[1]-t*ab[1], ap[2]-t*ab[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}
