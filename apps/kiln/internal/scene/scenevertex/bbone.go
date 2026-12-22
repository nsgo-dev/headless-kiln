package scenevertex

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// B-Bone handle modes, after Blender's Bendy Bones handle types; every mode takes its handles from the bone's parent and its tail child.
const (
	// BBoneHandleAuto uses a neighbour only when it is connected (the parent's tail is this head, the child's head this tail), aiming the handle along the neighbour's far end.
	BBoneHandleAuto = "auto"
	// BBoneHandleAbsolute aims the handles at the neighbours' far ends whether or not they are connected.
	BBoneHandleAbsolute = "absolute"
	// BBoneHandleTangent aims each handle along the neighbour bone's own direction.
	BBoneHandleTangent = "tangent"
)

const (
	// DefaultBBoneSegments is the default number of B-Bone segments.
	DefaultBBoneSegments = 4
	// MaxBBoneSegments is Blender's segment limit.
	MaxBBoneSegments = 32
	// DefaultBBoneFPS is the default rate segment clips are sampled at between source keys.
	DefaultBBoneFPS = 30
)

// ErrBBoneInput marks a request the model cannot satisfy as asked: no joint matches a pattern, a pattern is malformed, or a bone is already split.
var ErrBBoneInput = errors.New("bbone")

// BBoneOptions configures SplitBBones.
type BBoneOptions struct {
	// Bones holds path.Match patterns for the skin joints to split.
	Bones []string
	// Segments is the B-Bone segment count; each bone gets Segments+1 joints, one at every segment boundary from head to tail.
	Segments int
	// Handle is auto, absolute or tangent.
	Handle string
	// EaseIn and EaseOut scale the head and tail handle lengths, 1 being Blender's default circle-like handle.
	EaseIn, EaseOut float64
	// RollIn and RollOut twist the head and tail in degrees, interpolated along the segments, added on top of the rest pose like a pose bone's Roll In and Roll Out.
	RollIn, RollOut float64
	// ScaleIn and ScaleOut scale the segment thickness (local X and Z) at the head and tail, added on top of the rest pose.
	ScaleIn, ScaleOut float64
	// FPS samples retargeted clips between source keys; 0 keeps the source key times only.
	FPS float64
}

// DefaultBBoneOptions returns Blender's B-Bone defaults with DefaultBBoneSegments segments.
func DefaultBBoneOptions() BBoneOptions {
	return BBoneOptions{
		Segments: DefaultBBoneSegments,
		Handle:   BBoneHandleAuto,
		EaseIn:   1,
		EaseOut:  1,
		ScaleIn:  1,
		ScaleOut: 1,
		FPS:      DefaultBBoneFPS,
	}
}

// BBoneBoneReport describes one split bone.
type BBoneBoneReport struct {
	Bone   string  `json:"bone"`
	Prev   string  `json:"prev,omitempty"`
	Next   string  `json:"next,omitempty"`
	Length float64 `json:"length"`
	// Joints are the new segment joints from head to tail.
	Joints []string `json:"joints"`
	// Vertices counts the vertices whose weight on the bone moved to its segment joints.
	Vertices int `json:"vertices"`
	// MaxWeightChange is the largest change of any one influence the four-influence cap forced on those vertices.
	MaxWeightChange float64  `json:"maxWeightChange"`
	Clips           []string `json:"clips,omitempty"`
}

// BBoneReport summarizes SplitBBones.
type BBoneReport struct {
	Segments           int               `json:"segments"`
	Handle             string            `json:"handle"`
	Bones              []BBoneBoneReport `json:"bones"`
	JointsAdded        int               `json:"jointsAdded"`
	TotalBones         int               `json:"totalBones"`
	VerticesReweighted int               `json:"verticesReweighted"`
	// VerticesCapped counts vertices that ended with more than four influences and lost their weakest.
	VerticesCapped  int     `json:"verticesCapped"`
	MaxWeightChange float64 `json:"maxWeightChange"`
	ClipsRetargeted int     `json:"clipsRetargeted"`
	KeysWritten     int     `json:"keysWritten"`
}

// NormalizeBBoneOptions trims the bone patterns and checks every option, wrapping ErrBBoneInput.
func NormalizeBBoneOptions(o *BBoneOptions) error {
	var pats []string
	for _, p := range o.Bones {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("%w: bone pattern %q: %v", ErrBBoneInput, p, err)
		}
		pats = append(pats, p)
	}
	if len(pats) == 0 {
		return fmt.Errorf("%w: -bones needs at least one bone name or pattern", ErrBBoneInput)
	}
	o.Bones = pats
	if o.Segments < 2 || o.Segments > MaxBBoneSegments {
		return fmt.Errorf("%w: -segments must be between 2 and %d, got %d", ErrBBoneInput, MaxBBoneSegments, o.Segments)
	}
	switch o.Handle {
	case "":
		o.Handle = BBoneHandleAuto
	case BBoneHandleAuto, BBoneHandleAbsolute, BBoneHandleTangent:
	default:
		return fmt.Errorf("%w: -handle must be auto, absolute or tangent, got %q", ErrBBoneInput, o.Handle)
	}
	for _, f := range []struct {
		name   string
		v      float64
		lo, hi float64
	}{
		{"-ease-in", o.EaseIn, -5, 5},
		{"-ease-out", o.EaseOut, -5, 5},
		{"-roll-in", o.RollIn, -3600, 3600},
		{"-roll-out", o.RollOut, -3600, 3600},
		{"-scale-in", o.ScaleIn, 1e-3, 100},
		{"-scale-out", o.ScaleOut, 1e-3, 100},
		{"-fps", o.FPS, 0, 1000},
	} {
		if math.IsNaN(f.v) || f.v < f.lo || f.v > f.hi {
			return fmt.Errorf("%w: %s must be in [%g, %g], got %g", ErrBBoneInput, f.name, f.lo, f.hi, f.v)
		}
	}
	return nil
}



// bboneRig holds one split bone's rest geometry in its node's local space.
type bboneRig struct {
	node, parent, child int
	// prevUsed and nextUsed report whether the parent and child shape the handles under the chosen mode.
	prevUsed, nextUsed bool
	tail               bv3
	length             float64
	frame              bq4 // bone frame (Y towards the tail) in node-local space
	parentTail         bv3
	parentFrame        bq4
	childTail          bv3
	childFrame         bq4
	names              []string
	joints             []int
	vertices           int
	maxChange          float64
	clips              []string
}

func newBBoneRig(ed *scenecore8.GlbEditor, b int, parents []int, locals []math3d.Transform, inSkin []bool, opts BBoneOptions) *bboneRig {
	r := &bboneRig{node: b, parent: -1, child: -1}
	r.tail, r.child = bboneTail(ed, b, locals, inSkin)
	r.length = r.tail.len()
	r.frame = bq4FromTo(bv3{0, 1, 0}, r.tail.norm())
	const connectEps = 1e-4
	if p := parents[b]; p >= 0 && inSkin[p] {
		r.parent = p
		r.parentTail, _ = bboneTail(ed, p, locals, inSkin)
		r.parentFrame = bq4FromTo(bv3{0, 1, 0}, r.parentTail.norm())
		connected := r.parentTail.Sub(bv3From(locals[b].Pos)).len() <= connectEps*max(1, r.parentTail.len())
		r.prevUsed = opts.Handle != BBoneHandleAuto || connected
	}
	if r.child >= 0 {
		r.childTail, _ = bboneTail(ed, r.child, locals, inSkin)
		r.childFrame = bq4FromTo(bv3{0, 1, 0}, r.childTail.norm())
		r.nextUsed = true
	}
	return r
}

// bboneTail returns node n's tail in its local space and the skin child it reaches: the skin child nearest the local +Y axis, the axis Blender's glTF exporter points bones along, or, for a leaf, a point on +Y as far as the node is from its parent.
func bboneTail(ed *scenecore8.GlbEditor, n int, locals []math3d.Transform, inSkin []bool) (bv3, int) {
	best, bestCos := -1, -2.0
	for _, c := range ed.NodeChildren(n) {
		if c < 0 || c >= len(locals) || !inSkin[c] {
			continue
		}
		p := bv3From(locals[c].Pos)
		l := p.len()
		if l < 1e-6 {
			continue
		}
		if cos := p[1] / l; cos > bestCos+1e-9 {
			best, bestCos = c, cos
		}
	}
	if best >= 0 {
		return bv3From(locals[best].Pos), best
	}
	l := bv3From(locals[n].Pos).len()
	if l < 1e-6 {
		l = 0.1
	}
	return bv3{0, l, 0}, -1
}











func bbBezier(c [4]bv3, t float64) bv3 {
	u := 1 - t
	return c[0].Scale(u * u * u).Add(c[1].Scale(3 * u * u * t)).Add(c[2].Scale(3 * u * t * t)).Add(c[3].Scale(t * t * t))
}

func bbBezierD1(c [4]bv3, t float64) bv3 {
	u := 1 - t
	return c[1].Sub(c[0]).Scale(3 * u * u).Add(c[2].Sub(c[1]).Scale(6 * u * t)).Add(c[3].Sub(c[2]).Scale(3 * t * t))
}

func bbBezierD2(c [4]bv3, t float64) bv3 {
	a := c[2].Sub(c[1].Scale(2)).Add(c[0])
	b := c[3].Sub(c[2].Scale(2)).Add(c[1])
	return a.Scale(6 * (1 - t)).Add(b.Scale(6 * t))
}

// bboneSampleTimes sorts and dedupes the source key times and adds a grid at fps between the first and last.
func bboneSampleTimes(times []float64, fps float64) []float64 {
	slices.Sort(times)
	lo, hi := times[0], times[len(times)-1]
	if fps > 0 && hi > lo {
		step := 1 / fps
		for t := lo + step; t < hi-step*1e-3; t += step {
			times = append(times, t)
		}
		slices.Sort(times)
	}
	out := times[:1]
	for _, t := range times[1:] {
		if t-out[len(out)-1] > 1e-6 {
			out = append(out, t)
		}
	}
	return out
}

// bboneSampleLocal returns node's local transform at time t with every channel of chans that targets it applied over its rest transform.
func bboneSampleLocal(rest math3d.Transform, node int, chans []*gltf.AnimationChannel, t float32) math3d.Transform {
	tr := rest
	for _, ch := range chans {
		if ch.TargetNode != node {
			continue
		}
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			tr.Pos = s.Translation
		case gltf.PathRotation:
			tr.Rot = s.Rotation
		case gltf.PathScale:
			tr.Scale = s.Scale
		}
	}
	return tr
}

// bboneSkinMeshes lists the meshes drawn with skin si, rejecting a mesh another skin also deforms, since its joint indices could mean either.
func bboneSkinMeshes(ed *scenecore8.GlbEditor, si int) ([]int, error) {
	skinOf := map[int]int{}
	var out []int
	for _, n := range ed.Nodes {
		skRaw, hasSkin := n["skin"]
		mRaw, hasMesh := n["mesh"]
		if !hasSkin || !hasMesh {
			continue
		}
		var sk, mi int
		if json.Unmarshal(skRaw, &sk) != nil || json.Unmarshal(mRaw, &mi) != nil || mi < 0 || mi >= len(ed.Meshes) {
			continue
		}
		if prev, seen := skinOf[mi]; seen && prev != sk && (prev == si || sk == si) {
			return nil, fmt.Errorf("bbone: mesh %d is deformed by skins %d and %d", mi, prev, sk)
		}
		skinOf[mi] = sk
		if sk == si && !slices.Contains(out, mi) {
			out = append(out, mi)
		}
	}
	slices.Sort(out)
	return out, nil
}

// --- double-precision helpers ---

type bv3 [3]float64

func bv3From(v math3d.Vec3) bv3 { return bv3{float64(v.X), float64(v.Y), float64(v.Z)} }

func (a bv3) Add(b bv3) bv3 { return bv3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a bv3) Sub(b bv3) bv3 { return bv3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a bv3) Scale(s float64) bv3 { return bv3{a[0] * s, a[1] * s, a[2] * s} }

func (a bv3) Dot(b bv3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a bv3) len() float64 { return math.Sqrt(a.Dot(a)) }

func (a bv3) mulEach(b bv3) bv3 { return bv3{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }

func (a bv3) toVec3() math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func (a bv3) cross(b bv3) bv3 {
	return bv3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a bv3) divEach(b bv3) bv3 {
	return bv3{a[0] / bbNonZero(b[0]), a[1] / bbNonZero(b[1]), a[2] / bbNonZero(b[2])}
}

func (a bv3) norm() bv3 { return a.Scale(1 / bbNonZero(a.len())) }

func bq4From(q math3d.Quat) bq4 {
	return bq4{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}.Normalize()
}

func (q bq4) Dot(b bq4) float64 { return q.x*b.x + q.y*b.y + q.z*b.z + q.w*b.w }

func (q bq4) neg() bq4 { return bq4{-q.x, -q.y, -q.z, -q.w} }

func (q bq4) Conj() bq4 { return bq4{-q.x, -q.y, -q.z, q.w} }

func (q bq4) toQuat() math3d.Quat {
	return math3d.Quat{X: float32(q.x), Y: float32(q.y), Z: float32(q.z), W: float32(q.w)}
}

func bq4AxisAngle(axis bv3, a float64) bq4 {
	s := math.Sin(a / 2)
	n := axis.norm()
	return bq4{n[0] * s, n[1] * s, n[2] * s, math.Cos(a / 2)}
}

type bq4 struct{ x, y, z, w float64 }

// bbNonZero keeps a divisor away from zero so a degenerate scale or length stays finite.
func bbNonZero(b float64) float64 {
	if math.Abs(b) < 1e-12 {
		return math.Copysign(1e-12, b)
	}
	return b
}

func (q bq4) Normalize() bq4 {
	l := math.Sqrt(q.Dot(q))
	if l < 1e-15 {
		return bq4{w: 1}
	}
	return bq4{q.x / l, q.y / l, q.z / l, q.w / l}
}

func (q bq4) Mul(b bq4) bq4 {
	return bq4{
		q.w*b.x + q.x*b.w + q.y*b.z - q.z*b.y,
		q.w*b.y - q.x*b.z + q.y*b.w + q.z*b.x,
		q.w*b.z + q.x*b.y - q.y*b.x + q.z*b.w,
		q.w*b.w - q.x*b.x - q.y*b.y - q.z*b.z,
	}
}

func (q bq4) Rotate(v bv3) bv3 {
	u := bv3{q.x, q.y, q.z}
	t := u.cross(v).Scale(2)
	return v.Add(t.Scale(q.w)).Add(u.cross(t))
}



// bbTRS is a node-local translation, rotation and scale in double precision.
type bbTRS struct {
	p bv3
	q bq4
	s bv3
}

func bbTRSIdentity() bbTRS { return bbTRS{q: bq4{w: 1}, s: bv3{1, 1, 1}} }

func bbTRSFrom(t math3d.Transform) bbTRS {
	return bbTRS{p: bv3From(t.Pos), q: bq4From(t.Rot), s: bv3From(t.Scale)}
}

func (t bbTRS) applyPoint(x bv3) bv3 { return t.p.Add(t.q.Rotate(t.s.mulEach(x))) }

func (t bbTRS) invPoint(x bv3) bv3 { return t.q.Conj().Rotate(x.Sub(t.p)).divEach(t.s) }

func (t bbTRS) transform() math3d.Transform {
	return math3d.Transform{Pos: t.p.toVec3(), Rot: t.q.toQuat(), Scale: t.s.toVec3()}
}
