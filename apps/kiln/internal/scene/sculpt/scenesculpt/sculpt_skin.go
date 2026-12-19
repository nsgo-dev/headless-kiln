package scenesculpt

import (
	"math"
	"strings"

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
	for i, b := range doc.Bones {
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
		bones = append(bones, InternalSculptBone{Name: name, Parent: parent, Head: head, Tail: tail, AlongBone: alongBone})
	}
	return bones, byName, nil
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
