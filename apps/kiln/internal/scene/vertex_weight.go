package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexdelight"
)

// VWeightOp selects which of Blender's Vertex Weight Edit, Mix and Proximity modifiers ApplyVertexWeights runs.
type VWeightOp string

const (
	VWeightEdit      VWeightOp = "edit"
	VWeightMix       VWeightOp = "mix"
	VWeightProximity VWeightOp = "proximity"
)

// VWeightFalloff is the mapping Blender's edit and proximity modifiers apply to weights in [0, 1]; linear leaves them as they are.
type VWeightFalloff string

const (
	VWeightLinear VWeightFalloff = "linear"
	VWeightSharp  VWeightFalloff = "sharp"
	VWeightSmooth VWeightFalloff = "smooth"
	VWeightRoot   VWeightFalloff = "root"
	VWeightSphere VWeightFalloff = "sphere"
	VWeightRandom VWeightFalloff = "random"
	VWeightStep   VWeightFalloff = "step"
	VWeightCurve  VWeightFalloff = "curve"
)

// VWeightMixMode is how Blender's mix modifier combines weight A with weight B.
type VWeightMixMode string

const (
	VWeightMixSet        VWeightMixMode = "set"
	VWeightMixAdd        VWeightMixMode = "add"
	VWeightMixSubtract   VWeightMixMode = "subtract"
	VWeightMixMultiply   VWeightMixMode = "multiply"
	VWeightMixDivide     VWeightMixMode = "divide"
	VWeightMixDifference VWeightMixMode = "difference"
	VWeightMixAverage    VWeightMixMode = "average"
	VWeightMixMin        VWeightMixMode = "min"
	VWeightMixMax        VWeightMixMode = "max"
)

// VWeightSet is which vertices Blender's mix modifier affects, by their membership of groups A and B.
type VWeightSet string

const (
	VWeightSetAll VWeightSet = "all"
	VWeightSetA   VWeightSet = "a"
	VWeightSetB   VWeightSet = "b"
	VWeightSetOr  VWeightSet = "or"
	VWeightSetAnd VWeightSet = "and"
)

// VWeightProximityMode is what Blender's proximity modifier measures distance to: the target's origin or its geometry.
type VWeightProximityMode string

const (
	VWeightObject   VWeightProximityMode = "object"
	VWeightGeometry VWeightProximityMode = "geometry"
)

// VWeightSpec configures one vertex weight modifier. Group, GroupB and Mask name channels: joint:<name> is a skin's influence of the joint with that node name (glTF's stand-in for a vertex group), color:r|g|b|a a COLOR_0 channel, and group:<name> a read-only procedural vertex group of a modifier stack's vertexGroups. A vertex belongs to a joint group while the joint influences it, and always to a colour channel or procedural group; a part without COLOR_0 reads as white, as it renders.
type VWeightSpec struct {
	Op     VWeightOp `yaml:"op"`
	Group  string    `yaml:"group"`
	GroupB string    `yaml:"groupB,omitempty"`
	// DefaultWeight is the weight of a vertex outside Group, DefaultWeightB of one outside GroupB.
	DefaultWeight  float64        `yaml:"defaultWeight,omitempty"`
	DefaultWeightB float64        `yaml:"defaultWeightB,omitempty"`
	Falloff        VWeightFalloff `yaml:"falloff,omitempty"`
	// Curve holds the control points of the curve falloff as x:y pairs, as kiln texcurves takes them.
	Curve     string `yaml:"curve,omitempty"`
	Invert    bool   `yaml:"invert,omitempty"`
	Normalize bool   `yaml:"normalize,omitempty"`
	// AddThreshold, when set, adds vertices outside Group whose new weight reaches it; RemoveThreshold, when set, removes members whose new weight falls below it.
	AddThreshold    *float64       `yaml:"addThreshold,omitempty"`
	RemoveThreshold *float64       `yaml:"removeThreshold,omitempty"`
	MixMode         VWeightMixMode `yaml:"mixMode,omitempty"`
	MixSet          VWeightSet     `yaml:"mixSet,omitempty"`
	// Target is the name of the node the proximity modifier measures to; its own drawables are left alone.
	Target string               `yaml:"target,omitempty"`
	Mode   VWeightProximityMode `yaml:"mode,omitempty"`
	// Nearest lists the target geometry the geometry mode measures to, comma-separated from vertex, edge and face.
	Nearest string `yaml:"nearest,omitempty"`
	// MinDist is the distance that maps to weight 0 and MaxDist (default 1) the one that maps to 1, as Blender's Lowest and Highest; a MaxDist below MinDist makes weights fall with distance.
	MinDist    float64  `yaml:"minDist,omitempty"`
	MaxDist    *float64 `yaml:"maxDist,omitempty"`
	Mask       string   `yaml:"mask,omitempty"`
	MaskFactor *float64 `yaml:"maskFactor,omitempty"`
	Seed       int64    `yaml:"seed,omitempty"`
	// MaxInfluences caps the joints of each skin vertex the modifier rewrites (1-4, default 4).
	MaxInfluences int `yaml:"maxInfluences,omitempty"`
}

// VWeightReport summarizes one ApplyVertexWeights run. The weight statistics are over the members of Group afterwards, read back from the stored skin or colours.
type VWeightReport struct {
	Op                VWeightOp `json:"op"`
	Group             string    `json:"group"`
	Parts             int       `json:"parts"`
	Vertices          int       `json:"vertices"`
	Affected          int       `json:"affected"`
	Changed           int       `json:"changed"`
	Added             int       `json:"added,omitempty"`
	Removed           int       `json:"removed,omitempty"`
	Members           int       `json:"members"`
	MinWeight         float64   `json:"minWeight"`
	MaxWeight         float64   `json:"maxWeight"`
	MeanWeight        float64   `json:"meanWeight"`
	SkinVertices      int       `json:"skinVertices,omitempty"`
	Pruned            int       `json:"pruned,omitempty"`
	MaxInfluences     int       `json:"maxInfluences,omitempty"`
	MaxWeightSumError float64   `json:"maxWeightSumError,omitempty"`
}

type vwChannelKind int

const (
	vwJoint vwChannelKind = iota + 1
	vwColor
	vwGroup
)

type vwChannel struct {
	kind vwChannelKind
	name string
	comp int
}

func (c vwChannel) set() bool { return c.kind != 0 }

func parseVWeightChannel(s string) (vwChannel, error) {
	kind, name, ok := strings.Cut(strings.TrimSpace(s), ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return vwChannel{}, fmt.Errorf("channel %q must be joint:<name>, color:r|g|b|a or group:<name>", s)
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "joint":
		return vwChannel{kind: vwJoint, name: name}, nil
	case "color":
		comp := strings.Index("rgba", strings.ToLower(name))
		if len(name) != 1 || comp < 0 {
			return vwChannel{}, fmt.Errorf("color channel %q must be r, g, b or a", name)
		}
		return vwChannel{kind: vwColor, name: strings.ToLower(name), comp: comp}, nil
	case "group":
		return vwChannel{kind: vwGroup, name: name}, nil
	}
	return vwChannel{}, fmt.Errorf("channel %q must be joint:<name>, color:r|g|b|a or group:<name>", s)
}

type vwResolved struct {
	op                VWeightOp
	target, b, mask   vwChannel
	defA, defB        float64
	falloff           VWeightFalloff
	curve             mediatexdelight.ToneCurve
	invert, normalize bool
	doAdd, doRem      bool
	addThr, remThr    float64
	mixMode           VWeightMixMode
	mixSet            VWeightSet
	node              string
	mode              VWeightProximityMode
	nearest           [3]bool // vertex, edge, face
	minD, maxD        float64
	maskFactor        float64
	seed              int64
	maxInfl           int
}

func vwUnit(name string, v float64) error {
	if math.IsNaN(v) || v < 0 || v > 1 {
		return fmt.Errorf("%s must be in [0, 1], got %v", name, v)
	}
	return nil
}

// ValidateVWeightSpec checks s without touching a scene.
func ValidateVWeightSpec(s VWeightSpec) error {
	_, err := s.resolve()
	return err
}

// GroupNames returns the procedural vertex groups s reads, which the caller must define.
func (s VWeightSpec) GroupNames() []string {
	var out []string
	for _, raw := range []string{s.Group, s.GroupB, s.Mask} {
		if c, err := parseVWeightChannel(raw); err == nil && c.kind == vwGroup {
			out = append(out, c.name)
		}
	}
	return out
}

func (s VWeightSpec) resolve() (vwResolved, error) {
	r := vwResolved{
		op:         VWeightOp(strings.ToLower(strings.TrimSpace(string(s.Op)))),
		defA:       s.DefaultWeight,
		defB:       s.DefaultWeightB,
		falloff:    VWeightFalloff(strings.ToLower(strings.TrimSpace(string(s.Falloff)))),
		invert:     s.Invert,
		normalize:  s.Normalize,
		mixMode:    VWeightMixMode(strings.ToLower(strings.TrimSpace(string(s.MixMode)))),
		mixSet:     VWeightSet(strings.ToLower(strings.TrimSpace(string(s.MixSet)))),
		node:       strings.TrimSpace(s.Target),
		mode:       VWeightProximityMode(strings.ToLower(strings.TrimSpace(string(s.Mode)))),
		minD:       s.MinDist,
		maxD:       1,
		maskFactor: 1,
		seed:       s.Seed,
		maxInfl:    s.MaxInfluences,
	}
	switch r.op {
	case VWeightEdit, VWeightMix, VWeightProximity:
	default:
		return r, fmt.Errorf("op must be edit, mix or proximity, got %q", s.Op)
	}
	var err error
	if strings.TrimSpace(s.Group) == "" {
		return r, errors.New("group is required")
	}
	if r.target, err = parseVWeightChannel(s.Group); err != nil {
		return r, fmt.Errorf("group: %w", err)
	}
	if r.target.kind == vwGroup {
		return r, errors.New("group: a procedural group:<name> is read-only; modify a joint: or color: channel")
	}
	if strings.TrimSpace(s.GroupB) != "" {
		if r.b, err = parseVWeightChannel(s.GroupB); err != nil {
			return r, fmt.Errorf("groupB: %w", err)
		}
	}
	if strings.TrimSpace(s.Mask) != "" {
		if r.mask, err = parseVWeightChannel(s.Mask); err != nil {
			return r, fmt.Errorf("mask: %w", err)
		}
	}
	if s.MaskFactor != nil {
		r.maskFactor = *s.MaskFactor
	}
	if s.MaxDist != nil {
		r.maxD = *s.MaxDist
	}
	for _, u := range []struct {
		name string
		v    float64
	}{{"defaultWeight", r.defA}, {"defaultWeightB", r.defB}, {"maskFactor", r.maskFactor}} {
		if err := vwUnit(u.name, u.v); err != nil {
			return r, err
		}
	}
	if s.AddThreshold != nil {
		r.doAdd, r.addThr = true, *s.AddThreshold
		if err := vwUnit("addThreshold", r.addThr); err != nil {
			return r, err
		}
	}
	if s.RemoveThreshold != nil {
		r.doRem, r.remThr = true, *s.RemoveThreshold
		if err := vwUnit("removeThreshold", r.remThr); err != nil {
			return r, err
		}
	}
	if r.maxInfl == 0 {
		r.maxInfl = 4
	}
	if r.maxInfl < 1 || r.maxInfl > 4 {
		return r, fmt.Errorf("maxInfluences must be in [1, 4], got %d", s.MaxInfluences)
	}

	// Refuse settings the chosen modifier has no use for, so a mistyped op does not silently ignore them.
	only := func(set bool, name string, ops ...VWeightOp) error {
		if !set {
			return nil
		}
		for _, o := range ops {
			if o == r.op {
				return nil
			}
		}
		return fmt.Errorf("%s does not apply to op %s", name, r.op)
	}
	for _, c := range []error{
		only(s.Falloff != "" || s.Invert, "falloff and invert", VWeightEdit, VWeightProximity),
		only(s.Curve != "", "curve", VWeightEdit, VWeightProximity),
		only(s.AddThreshold != nil || s.RemoveThreshold != nil, "addThreshold and removeThreshold", VWeightEdit),
		only(s.DefaultWeight != 0, "defaultWeight", VWeightEdit, VWeightMix),
		only(s.GroupB != "" || s.DefaultWeightB != 0 || s.MixMode != "" || s.MixSet != "", "groupB, defaultWeightB, mixMode and mixSet", VWeightMix),
		only(s.Target != "" || s.Mode != "" || s.Nearest != "" || s.MinDist != 0 || s.MaxDist != nil, "target, mode, nearest, minDist and maxDist", VWeightProximity),
	} {
		if c != nil {
			return r, c
		}
	}

	if r.falloff == "" {
		r.falloff = VWeightLinear
	}
	switch r.falloff {
	case VWeightLinear, VWeightSharp, VWeightSmooth, VWeightRoot, VWeightSphere, VWeightRandom, VWeightStep:
		if s.Curve != "" {
			return r, errors.New("curve needs falloff curve")
		}
	case VWeightCurve:
		if strings.TrimSpace(s.Curve) == "" {
			return r, errors.New("falloff curve needs curve control points such as 0:0,0.5:0.8,1:1")
		}
		if r.curve, err = mediatexdelight.ParseToneCurve(s.Curve); err != nil {
			return r, fmt.Errorf("curve: %w", err)
		}
	default:
		return r, fmt.Errorf("falloff must be linear, sharp, smooth, root, sphere, random, step or curve, got %q", s.Falloff)
	}

	if r.op == VWeightMix {
		if r.mixMode == "" {
			r.mixMode = VWeightMixSet
		}
		switch r.mixMode {
		case VWeightMixSet, VWeightMixAdd, VWeightMixSubtract, VWeightMixMultiply, VWeightMixDivide, VWeightMixDifference, VWeightMixAverage, VWeightMixMin, VWeightMixMax:
		default:
			return r, fmt.Errorf("mixMode must be set, add, subtract, multiply, divide, difference, average, min or max, got %q", s.MixMode)
		}
		if r.mixSet == "" {
			r.mixSet = VWeightSetAnd
		}
		switch r.mixSet {
		case VWeightSetAll, VWeightSetA, VWeightSetOr:
		case VWeightSetB, VWeightSetAnd:
			if !r.b.set() {
				return r, fmt.Errorf("mixSet %s needs groupB", r.mixSet)
			}
		default:
			return r, fmt.Errorf("mixSet must be all, a, b, or or and, got %q", s.MixSet)
		}
	}

	if r.op == VWeightProximity {
		if r.node == "" {
			return r, errors.New("proximity needs target")
		}
		if r.mode == "" {
			r.mode = VWeightObject
		}
		switch r.mode {
		case VWeightObject:
			if s.Nearest != "" {
				return r, errors.New("nearest needs mode geometry")
			}
		case VWeightGeometry:
			nearest := s.Nearest
			if strings.TrimSpace(nearest) == "" {
				nearest = "vertex"
			}
			for _, tok := range strings.Split(nearest, ",") {
				switch strings.ToLower(strings.TrimSpace(tok)) {
				case "vertex":
					r.nearest[0] = true
				case "edge":
					r.nearest[1] = true
				case "face":
					r.nearest[2] = true
				default:
					return r, fmt.Errorf("nearest must list vertex, edge or face, got %q", tok)
				}
			}
		default:
			return r, fmt.Errorf("mode must be object or geometry, got %q", s.Mode)
		}
		if math.IsNaN(r.minD) || math.IsInf(r.minD, 0) || r.minD < 0 || math.IsNaN(r.maxD) || math.IsInf(r.maxD, 0) || r.maxD < 0 {
			return r, fmt.Errorf("minDist and maxDist must be finite and >= 0, got %v and %v", r.minD, r.maxD)
		}
	}
	return r, nil
}

// vwFalloff maps x in [0, 1] as Blender's weightvg_do_map does, then inverts it when asked; rnd is the vertex's uniform random number in [0, 1) for the random falloff.
func vwFalloff(f VWeightFalloff, curve mediatexdelight.ToneCurve, invert bool, x, rnd float64) float64 {
	switch f {
	case VWeightCurve:
		x = curve.Eval(x)
	case VWeightSharp:
		x = x * x
	case VWeightSmooth:
		x = 3*x*x - 2*x*x*x
	case VWeightRoot:
		x = math.Sqrt(max(x, 0))
	case VWeightSphere:
		x = math.Sqrt(max(2*x-x*x, 0))
	case VWeightRandom:
		x = rnd * x
	case VWeightStep:
		if x >= 0.5 {
			x = 1
		} else {
			x = 0
		}
	}
	if invert {
		return 1 - x
	}
	return x
}

// vwMixFloor keeps divide away from zero, as Blender's MOD_WVG_ZEROFLOOR does.
const vwMixFloor = 1e-32

// vwMix combines a and b as Blender's mix_weight does.
func vwMix(mode VWeightMixMode, a, b float64) float64 {
	switch mode {
	case VWeightMixAdd:
		return a + b
	case VWeightMixSubtract:
		return a - b
	case VWeightMixMultiply:
		return a * b
	case VWeightMixDivide:
		if b < 0 && b > -vwMixFloor {
			b = -vwMixFloor
		} else if b >= 0 && b < vwMixFloor {
			b = vwMixFloor
		}
		return a / b
	case VWeightMixDifference:
		return math.Abs(a - b)
	case VWeightMixAverage:
		return (a + b) / 2
	case VWeightMixMin:
		return min(a, b)
	case VWeightMixMax:
		return max(a, b)
	}
	return b
}

// vwSelected reports whether the mix set takes a vertex with the given memberships.
func vwSelected(set VWeightSet, inA, inB bool) bool {
	switch set {
	case VWeightSetAll:
		return true
	case VWeightSetA:
		return inA
	case VWeightSetB:
		return inB
	case VWeightSetOr:
		return inA || inB
	}
	return inA && inB
}

// vwDistanceWeight maps distance d to a weight as Blender's proximity do_map does: minD to 0, maxD to 1, linear between, a step at maxD when they are equal.
func vwDistanceWeight(d, minD, maxD float64) float64 {
	switch {
	case maxD == minD:
		if d >= maxD {
			return 1
		}
		return 0
	case maxD > minD:
		if d >= maxD {
			return 1
		}
		if d <= minD {
			return 0
		}
	default:
		if d <= maxD {
			return 1
		}
		if d >= minD {
			return 0
		}
	}
	return (d - minD) / (maxD - minD)
}

// vwRandom is a uniform number in [0, 1) for the i-th vertex the modifier visits, a function of seed and i alone.
func vwRandom(seed int64, i int) float64 {
	return float64(splitmix64(splitmix64(uint64(seed))^uint64(i)*0xd1b54a32d192ed03)>>11) / (1 << 53)
}

type vwPart struct {
	d     *scenemodel.Drawable
	pi    int
	wpos  []math3d.Vec3
	joint map[string]int // the part's skin joint index by node name, nil when unskinned
}

// vwJointIndex maps each joint's node name to its first index in sk.
func vwJointIndex(sk *scenemodel.Skin) map[string]int {
	out := make(map[string]int, len(sk.Joints))
	for i, j := range sk.Joints {
		if j == nil {
			continue
		}
		if _, ok := out[j.Name]; !ok {
			out[j.Name] = i
		}
	}
	return out
}

// vwSkinWeight returns the summed weight of joint j in v's influences.
func vwSkinWeight(ps *scenemodel.PartSkin, v, j int) float64 {
	w := ps.Weights[v]
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	var sum float64
	for k := range 4 {
		if int(ps.Joints[v][k]) == j && ws[k] > 0 {
			sum += float64(ws[k])
		}
	}
	return sum
}

// read returns c's value and membership for every vertex of part vp.
func (vp *vwPart) read(c vwChannel, groups map[string]MaskSpec, bounds math3d.AABB) ([]float64, []bool, error) {
	p := &vp.d.Parts[vp.pi]
	n := len(p.Mesh.Positions)
	vals := make([]float64, n)
	mem := make([]bool, n)
	switch c.kind {
	case vwJoint:
		j, ok := vp.joint[c.name]
		if !ok {
			return vals, mem, nil
		}
		for v := range n {
			vals[v] = vwSkinWeight(p.Skin, v, j)
			mem[v] = vals[v] > 0
		}
	case vwColor:
		cols, ok := readPartLinearColors(p, &p.Mesh)
		for v := range n {
			mem[v] = true
			vals[v] = 1
			if !ok {
				continue
			}
			col := cols[v]
			vals[v] = float64([4]float32{col.X, col.Y, col.Z, col.W}[c.comp])
		}
	case vwGroup:
		ms, ok := groups[c.name]
		if !ok {
			return nil, nil, fmt.Errorf("unknown vertex group %q", c.name)
		}
		w, err := EvaluateVertexMask(render3d.Mesh{Positions: vp.wpos, Indices: p.Mesh.Indices}, bounds, ms)
		if err != nil {
			return nil, nil, fmt.Errorf("vertex group %s: %w", c.name, err)
		}
		copy(vals, w)
		for v := range mem {
			mem[v] = true
		}
	}
	return vals, mem, nil
}

// ApplyVertexWeights runs one of Blender's vertex weight modifiers on the visible parts of b, as kiln vweight does. groups holds the procedural vertex groups group: channels read. A rewritten skin vertex keeps the new weight of the modified joint, scales its other influences to fill the rest, and is packed to at most MaxInfluences joints summing to 1; a vertex left with no weight keeps its old influences.
func ApplyVertexWeights(b *scenemodel.Built, spec VWeightSpec, groups map[string]MaskSpec) (VWeightReport, error) {
	mm := &meshMutator{next: 1}
	if b != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				mm.next = max(mm.next, d.Parts[pi].MeshID+1)
			}
		}
	}
	return applyVertexWeights(b, spec, groups, mm)
}

func applyVertexWeights(b *scenemodel.Built, spec VWeightSpec, groups map[string]MaskSpec, mm *meshMutator) (VWeightReport, error) {
	rep := VWeightReport{Op: VWeightOp(strings.ToLower(strings.TrimSpace(string(spec.Op)))), Group: strings.TrimSpace(spec.Group)}
	if b == nil {
		return rep, errors.New("scene is not built")
	}
	r, err := spec.resolve()
	if err != nil {
		return rep, err
	}
	for _, name := range spec.GroupNames() {
		if _, ok := groups[name]; !ok {
			return rep, fmt.Errorf("unknown vertex group %q", name)
		}
	}
	bounds, _ := RestWorldBounds(b)

	// The proximity target and its geometry, whose own drawables the modifier leaves alone.
	var targetNode *scene3d.Node
	targetDraws := map[*scenemodel.Drawable]bool{}
	if r.op == VWeightProximity {
		if targetNode = vwFindNode(b, r.node); targetNode == nil {
			return rep, fmt.Errorf("no node named %q", r.node)
		}
		for _, d := range b.Drawables {
			if d != nil && d.Node != nil && vwUnder(d.Node, targetNode) {
				targetDraws[d] = true
			}
		}
	}

	// Rest world positions of every visible part, taken before any skin weight changes.
	wpos := map[*scenemodel.Part][]math3d.Vec3{}
	forEachRestWorldVertex(b, func(d *scenemodel.Drawable, part, vertex int, wp math3d.Vec3, _ math3d.Mat4) {
		p := &d.Parts[part]
		if wpos[p] == nil {
			wpos[p] = make([]math3d.Vec3, len(p.Mesh.Positions))
		}
		wpos[p][vertex] = wp
	})

	var dist *vwDistance
	if r.op == VWeightProximity {
		dist = newVWDistance(b, r, targetNode, targetDraws, wpos)
	}

	joints := map[*scenemodel.Skin]map[string]int{}
	var parts []*vwPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || targetDraws[d] {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			vp := &vwPart{d: d, pi: pi, wpos: wpos[p]}
			if partSkinned(d, p) && skinLengthsMatch(p) {
				if joints[d.Skin] == nil {
					joints[d.Skin] = vwJointIndex(d.Skin)
				}
				vp.joint = joints[d.Skin]
			}
			if r.target.kind == vwJoint {
				if _, ok := vp.joint[r.target.name]; !ok {
					continue
				}
			}
			parts = append(parts, vp)
		}
	}
	if len(parts) == 0 {
		if r.target.kind == vwJoint {
			return rep, fmt.Errorf("no visible skinned part has a joint named %q", r.target.name)
		}
		return rep, errors.New("no visible part has vertices")
	}

	// Compute the original and new weight and the selection of every vertex, as Blender's modifiers do before writing back.
	type partWeights struct {
		org, cur, neu []float64
		member, sel   []bool
	}
	pw := make([]partWeights, len(parts))
	idx := 0
	for i, vp := range parts {
		a, inA, err := vp.read(r.target, groups, bounds)
		if err != nil {
			return rep, err
		}
		n := len(a)
		w := partWeights{org: make([]float64, n), cur: a, neu: make([]float64, n), member: inA, sel: make([]bool, n)}
		var bv []float64
		var inB []bool
		if r.op == VWeightMix && r.b.set() {
			if bv, inB, err = vp.read(r.b, groups, bounds); err != nil {
				return rep, err
			}
		}
		var mv []float64
		var inM []bool
		if r.mask.set() {
			if mv, inM, err = vp.read(r.mask, groups, bounds); err != nil {
				return rep, err
			}
		}
		var d []float64
		if r.op == VWeightProximity {
			d = dist.of(vp)
		}
		for v := range n {
			switch r.op {
			case VWeightEdit:
				w.org[v] = r.defA
				if inA[v] {
					w.org[v] = a[v]
				}
				w.sel[v] = true
				w.neu[v] = vwFalloff(r.falloff, r.curve, r.invert, w.org[v], vwRandom(r.seed, idx))
			case VWeightMix:
				wa, wb := r.defA, r.defB
				if inA[v] {
					wa = a[v]
				}
				hasB := false
				if inB != nil && inB[v] {
					wb, hasB = bv[v], true
				}
				w.org[v] = wa
				w.sel[v] = vwSelected(r.mixSet, inA[v], hasB)
				w.neu[v] = vwMix(r.mixMode, wa, wb)
			case VWeightProximity:
				w.org[v] = a[v]
				w.sel[v] = inA[v]
				w.neu[v] = vwFalloff(r.falloff, r.curve, r.invert, vwDistanceWeight(d[v], r.minD, r.maxD), vwRandom(r.seed, idx))
			}
			idx++
			f := r.maskFactor
			if inM != nil {
				if !inM[v] {
					f = 0
				} else {
					f *= mv[v]
				}
			}
			w.neu[v] = w.org[v]*(1-f) + w.neu[v]*f
		}
		pw[i] = w
		rep.Parts++
		rep.Vertices += n
	}

	if r.normalize {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, w := range pw {
			for v, s := range w.sel {
				if s {
					lo, hi = min(lo, w.neu[v]), max(hi, w.neu[v])
				}
			}
		}
		scale := 1.0
		if hi-lo > 1.1920929e-07 {
			scale = 1 / (hi - lo)
		} else {
			lo = 0
		}
		for _, w := range pw {
			for v, s := range w.sel {
				if s {
					w.neu[v] = (w.neu[v] - lo) * scale
				}
			}
		}
	}

	// Write back: members take the new weight or leave when it falls below the remove threshold; others join when it reaches the add threshold (mix always adds what it selects).
	doAdd, addThr := r.doAdd, r.addThr
	if r.op == VWeightMix {
		doAdd, addThr = true, math.Inf(-1)
	}
	for i, vp := range parts {
		w := pw[i]
		n := len(w.cur)
		final := make([]float64, n)
		keep := make([]bool, n)
		dirty := make([]bool, n)
		for v := range n {
			if !w.sel[v] {
				final[v], keep[v] = w.cur[v], w.member[v]
				continue
			}
			rep.Affected++
			nw := clamp01(w.neu[v])
			switch {
			case w.member[v] && r.doRem && nw < r.remThr:
				keep[v], dirty[v] = false, true
				rep.Removed++
			case w.member[v]:
				final[v], keep[v] = nw, true
				dirty[v] = nw != w.cur[v]
			case doAdd && nw >= addThr && nw > 0:
				final[v], keep[v], dirty[v] = nw, true, true
				rep.Added++
			default:
				final[v] = w.cur[v]
			}
		}
		changed, err := vp.write(r, final, keep, dirty, mm, &rep)
		if err != nil {
			return rep, err
		}
		rep.Changed += changed
	}

	// Statistics over the members afterwards, read back from what was stored.
	rep.MinWeight, rep.MaxWeight = math.Inf(1), math.Inf(-1)
	var sum float64
	for _, vp := range parts {
		vals, mem, err := vp.read(r.target, groups, bounds)
		if err != nil {
			return rep, err
		}
		for v, m := range mem {
			if !m {
				continue
			}
			rep.Members++
			sum += vals[v]
			rep.MinWeight, rep.MaxWeight = min(rep.MinWeight, vals[v]), max(rep.MaxWeight, vals[v])
		}
	}
	if rep.Members == 0 {
		rep.MinWeight, rep.MaxWeight = 0, 0
	} else {
		rep.MeanWeight = sum / float64(rep.Members)
	}
	return rep, nil
}

// write stores the final weights of part vp's dirty vertices in its skin or COLOR_0 and returns how many vertices changed.
func (vp *vwPart) write(r vwResolved, final []float64, keep, dirty []bool, mm *meshMutator, rep *VWeightReport) (int, error) {
	p := &vp.d.Parts[vp.pi]
	n := len(final)
	changed := 0
	switch r.target.kind {
	case vwColor:
		cols, had := readPartLinearColors(p, &p.Mesh)
		dst := make([]math3d.Vec4, n)
		if had {
			copy(dst, cols)
		} else {
			for v := range dst {
				dst[v] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			}
		}
		for v := range n {
			if !dirty[v] {
				continue
			}
			val := float32(0)
			if keep[v] {
				val = float32(final[v])
			}
			c := [4]float32{dst[v].X, dst[v].Y, dst[v].Z, dst[v].W}
			if c[r.target.comp] != val {
				changed++
			}
			c[r.target.comp] = val
			dst[v] = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
		}
		if changed == 0 {
			return 0, nil
		}
		m := p.Mesh
		if len(m.LinearColors) == n {
			m.LinearColors = append([]math3d.Vec4(nil), dst...)
		}
		if len(m.Colors) == n {
			m.Colors = append(m.Colors[:0:0], m.Colors...)
			for v, c := range dst {
				m.Colors[v] = packLinearColor(c)
			}
		}
		return changed, mm.set(vp.d, vp.pi, m, dst, p.Skin, "vweight")

	case vwJoint:
		j := uint16(vp.joint[r.target.name])
		old := p.Skin
		sk := &scenemodel.PartSkin{Joints: append([][4]uint16(nil), old.Joints...), Weights: append([]math3d.Vec4(nil), old.Weights...)}
		for v := range n {
			if !dirty[v] {
				continue
			}
			// Keep the new weight of joint j and scale the other influences to fill the rest, so the vertex still sums to 1.
			var others []jointWeight
			var rest float64
			for _, e := range unpackInfluences(old.Joints[v], old.Weights[v]) {
				if e.joint != j {
					others = append(others, e)
					rest += e.weight
				}
			}
			nw := 0.0
			if keep[v] {
				nw = final[v]
			}
			switch {
			case nw <= 0 && rest <= 0:
				// Nothing would be left to bind the vertex: keep its old influences.
				continue
			case rest <= 0 || nw >= 1:
				others, nw = nil, 1
			default:
				for k := range others {
					others[k].weight *= (1 - nw) / rest
				}
			}
			if nw > 0 {
				others = append(others, jointWeight{joint: j, weight: nw})
			}
			if len(others) > r.maxInfl {
				rep.Pruned++
			}
			var infl int
			sk.Joints[v], sk.Weights[v], infl = packInfluences(others, r.maxInfl, fallbackJointFor(old.Joints[v], len(vp.d.Skin.Joints)))
			if sk.Joints[v] != old.Joints[v] || sk.Weights[v] != old.Weights[v] {
				changed++
			}
			rep.SkinVertices++
			rep.MaxInfluences = max(rep.MaxInfluences, infl)
			sw := sk.Weights[v]
			rep.MaxWeightSumError = max(rep.MaxWeightSumError, math.Abs(float64(sw.X)+float64(sw.Y)+float64(sw.Z)+float64(sw.W)-1))
		}
		if changed == 0 {
			return 0, nil
		}
		return changed, mm.set(vp.d, vp.pi, p.Mesh, p.VertexColors, sk, "vweight")
	}
	return 0, nil
}

// vwFindNode returns the first node named name in the trees holding b's drawables, depth first in drawable order.
func vwFindNode(b *scenemodel.Built, name string) *scene3d.Node {
	if n := b.Objects[name]; n != nil {
		return n
	}
	seen := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		root := d.Node
		for root.Parent() != nil {
			root = root.Parent()
		}
		if seen[root] {
			continue
		}
		seen[root] = true
		if n := findNodeByName(root, name); n != nil {
			return n
		}
	}
	return nil
}

// vwUnder reports whether n is anc or one of its descendants.
func vwUnder(n, anc *scene3d.Node) bool {
	for ; n != nil; n = n.Parent() {
		if n == anc {
			return true
		}
	}
	return false
}

// vwDistance measures the proximity modifier's distance from a vertex to the target: its origin, or the nearest of its vertices, edges and faces at rest. A target without geometry falls back to its origin, as Blender's does.
type vwDistance struct {
	origin math3d.Vec3
	geom   bool
	near   [3]bool
	verts  [][3]float64
	edges  [][2][3]float64
	faces  *surfaceBVH
}

func newVWDistance(b *scenemodel.Built, r vwResolved, target *scene3d.Node, draws map[*scenemodel.Drawable]bool, wpos map[*scenemodel.Part][]math3d.Vec3) *vwDistance {
	dd := &vwDistance{origin: target.WorldMatrix().TransformPoint(math3d.Vec3{}), near: r.nearest}
	if r.mode != VWeightGeometry {
		return dd
	}
	var tris [][3][3]float64
	for _, d := range b.Drawables {
		if !draws[d] || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			wp := wpos[p]
			if len(wp) == 0 {
				continue
			}
			at := func(i int) [3]float64 { return [3]float64{float64(wp[i].X), float64(wp[i].Y), float64(wp[i].Z)} }
			if r.nearest[0] {
				for i := range wp {
					dd.verts = append(dd.verts, at(i))
				}
			}
			type edge struct{ a, b int }
			seenEdge := map[edge]bool{}
			forEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				if r.nearest[2] {
					tris = append(tris, [3][3]float64{at(i0), at(i1), at(i2)})
				}
				if !r.nearest[1] {
					return
				}
				for _, e := range [3]edge{{i0, i1}, {i1, i2}, {i2, i0}} {
					if e.a > e.b {
						e.a, e.b = e.b, e.a
					}
					if !seenEdge[e] {
						seenEdge[e] = true
						dd.edges = append(dd.edges, [2][3]float64{at(e.a), at(e.b)})
					}
				}
			})
		}
	}
	if len(tris) > 0 {
		dd.faces = newSurfaceBVH(tris)
	}
	dd.geom = len(dd.verts) > 0 || len(dd.edges) > 0 || dd.faces != nil
	return dd
}

func (dd *vwDistance) of(vp *vwPart) []float64 {
	out := make([]float64, len(vp.wpos))
	for v, wp := range vp.wpos {
		p := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
		if !dd.geom {
			o := [3]float64{float64(dd.origin.X), float64(dd.origin.Y), float64(dd.origin.Z)}
			d := sub3(p, o)
			out[v] = math.Sqrt(dot3(d, d))
			continue
		}
		best := math.Inf(1)
		for _, q := range dd.verts {
			d := sub3(p, q)
			best = min(best, dot3(d, d))
		}
		best = math.Sqrt(best)
		for _, e := range dd.edges {
			best = min(best, pointSegmentDist(p, e[0], e[1]))
		}
		if dd.faces != nil {
			if _, d := dd.faces.closest(p, nil); d < best {
				best = d
			}
		}
		out[v] = best
	}
	return out
}

// VertexChannelWeights reads a joint:<name> or color:r|g|b|a channel, as kiln vweight names them, for every visible part of b with vertices: a joint's summed skin weight (0 on vertices and parts it does not influence) or a linear COLOR_0 component (1 on parts without vertex colors). Commands that scale their effect per vertex, such as kiln normaledit -vgroup, read their weights through it.
func VertexChannelWeights(b *scenemodel.Built, channel string) (map[*scenemodel.Part][]float64, error) {
	if b == nil {
		return nil, errors.New("scene is not built")
	}
	c, err := parseVWeightChannel(channel)
	if err != nil {
		return nil, err
	}
	if c.kind == vwGroup {
		return nil, fmt.Errorf("channel %q must be joint:<name> or color:r|g|b|a", channel)
	}
	out := map[*scenemodel.Part][]float64{}
	joints := map[*scenemodel.Skin]map[string]int{}
	found := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			vp := &vwPart{d: d, pi: pi}
			if partSkinned(d, p) && skinLengthsMatch(p) {
				if joints[d.Skin] == nil {
					joints[d.Skin] = vwJointIndex(d.Skin)
				}
				vp.joint = joints[d.Skin]
			}
			if _, ok := vp.joint[c.name]; ok || c.kind != vwJoint {
				found = true
			}
			vals, _, err := vp.read(c, nil, math3d.AABB{})
			if err != nil {
				return nil, err
			}
			out[p] = vals
		}
	}
	if !found && c.kind == vwJoint {
		return nil, fmt.Errorf("no visible skinned part has a joint named %q", c.name)
	}
	return out, nil
}

// FindNode returns the first node named name in b: a scene object id, else a node of the trees holding b's drawables, depth first in drawable order, as kiln vweight proximity -target resolves it.
func FindNode(b *scenemodel.Built, name string) *scene3d.Node {
	if b == nil {
		return nil
	}
	return vwFindNode(b, name)
}
