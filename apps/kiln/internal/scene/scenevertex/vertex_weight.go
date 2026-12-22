package scenevertex

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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
	VwJoint vwChannelKind = iota + 1
	VwColor
	VwGroup
)

type VwChannel struct {
	Kind vwChannelKind `json:"-" yaml:"-" xml:"-"`
	Name string
	Comp int `json:"-" yaml:"-" xml:"-"`
}

func (c VwChannel) Set() bool { return c.Kind != 0 }

func ParseVWeightChannel(s string) (VwChannel, error) {
	kind, name, ok := strings.Cut(strings.TrimSpace(s), ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return VwChannel{}, fmt.Errorf("channel %q must be joint:<name>, color:r|g|b|a or group:<name>", s)
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "joint":
		return VwChannel{Kind: VwJoint, Name: name}, nil
	case "color":
		comp := strings.Index("rgba", strings.ToLower(name))
		if len(name) != 1 || comp < 0 {
			return VwChannel{}, fmt.Errorf("color channel %q must be r, g, b or a", name)
		}
		return VwChannel{Kind: VwColor, Name: strings.ToLower(name), Comp: comp}, nil
	case "group":
		return VwChannel{Kind: VwGroup, Name: name}, nil
	}
	return VwChannel{}, fmt.Errorf("channel %q must be joint:<name>, color:r|g|b|a or group:<name>", s)
}

type VwResolved struct {
	Op                VWeightOp `json:"-" yaml:"-" xml:"-"`
	Target, B, Mask   VwChannel `json:"-" yaml:"-" xml:"-"`
	DefA, DefB        float64
	Falloff           VWeightFalloff `json:"-" yaml:"-" xml:"-"`
	Curve             mediatexdelight.ToneCurve
	Invert, Normalize bool `json:"-" yaml:"-" xml:"-"`
	DoAdd, DoRem      bool
	AddThr, RemThr    float64 `json:"-" yaml:"-" xml:"-"`
	MixMode           VWeightMixMode
	MixSet            VWeightSet `json:"-" yaml:"-" xml:"-"`
	Node              string     `json:"-" yaml:"-" xml:"-"`
	Mode              VWeightProximityMode
	Nearest           [3]bool `json:"-" yaml:"-" xml:"-"` // vertex, edge, face
	MinD, MaxD        float64 `json:"-" yaml:"-" xml:"-"`
	MaskFactor        float64 `json:"-" yaml:"-" xml:"-"`
	Seed              int64
	MaxInfl           int `json:"-" yaml:"-" xml:"-"`
}

func vwUnit(name string, v float64) error {
	if math.IsNaN(v) || v < 0 || v > 1 {
		return fmt.Errorf("%s must be in [0, 1], got %v", name, v)
	}
	return nil
}

// ValidateVWeightSpec checks s without touching a scene.
func ValidateVWeightSpec(s VWeightSpec) error {
	_, err := s.Resolve()
	return err
}

// GroupNames returns the procedural vertex groups s reads, which the caller must define.
func (s VWeightSpec) GroupNames() []string {
	var out []string
	for _, raw := range []string{s.Group, s.GroupB, s.Mask} {
		if c, err := ParseVWeightChannel(raw); err == nil && c.Kind == VwGroup {
			out = append(out, c.Name)
		}
	}
	return out
}

func (s VWeightSpec) Resolve() (VwResolved, error) {
	r := VwResolved{
		Op:         VWeightOp(strings.ToLower(strings.TrimSpace(string(s.Op)))),
		DefA:       s.DefaultWeight,
		DefB:       s.DefaultWeightB,
		Falloff:    VWeightFalloff(strings.ToLower(strings.TrimSpace(string(s.Falloff)))),
		Invert:     s.Invert,
		Normalize:  s.Normalize,
		MixMode:    VWeightMixMode(strings.ToLower(strings.TrimSpace(string(s.MixMode)))),
		MixSet:     VWeightSet(strings.ToLower(strings.TrimSpace(string(s.MixSet)))),
		Node:       strings.TrimSpace(s.Target),
		Mode:       VWeightProximityMode(strings.ToLower(strings.TrimSpace(string(s.Mode)))),
		MinD:       s.MinDist,
		MaxD:       1,
		MaskFactor: 1,
		Seed:       s.Seed,
		MaxInfl:    s.MaxInfluences,
	}
	switch r.Op {
	case VWeightEdit, VWeightMix, VWeightProximity:
	default:
		return r, fmt.Errorf("op must be edit, mix or proximity, got %q", s.Op)
	}
	var err error
	if strings.TrimSpace(s.Group) == "" {
		return r, errors.New("group is required")
	}
	if r.Target, err = ParseVWeightChannel(s.Group); err != nil {
		return r, fmt.Errorf("group: %w", err)
	}
	if r.Target.Kind == VwGroup {
		return r, errors.New("group: a procedural group:<name> is read-only; modify a joint: or color: channel")
	}
	if strings.TrimSpace(s.GroupB) != "" {
		if r.B, err = ParseVWeightChannel(s.GroupB); err != nil {
			return r, fmt.Errorf("groupB: %w", err)
		}
	}
	if strings.TrimSpace(s.Mask) != "" {
		if r.Mask, err = ParseVWeightChannel(s.Mask); err != nil {
			return r, fmt.Errorf("mask: %w", err)
		}
	}
	if s.MaskFactor != nil {
		r.MaskFactor = *s.MaskFactor
	}
	if s.MaxDist != nil {
		r.MaxD = *s.MaxDist
	}
	for _, u := range []struct {
		name string
		v    float64
	}{{"defaultWeight", r.DefA}, {"defaultWeightB", r.DefB}, {"maskFactor", r.MaskFactor}} {
		if err := vwUnit(u.name, u.v); err != nil {
			return r, err
		}
	}
	if s.AddThreshold != nil {
		r.DoAdd, r.AddThr = true, *s.AddThreshold
		if err := vwUnit("addThreshold", r.AddThr); err != nil {
			return r, err
		}
	}
	if s.RemoveThreshold != nil {
		r.DoRem, r.RemThr = true, *s.RemoveThreshold
		if err := vwUnit("removeThreshold", r.RemThr); err != nil {
			return r, err
		}
	}
	if r.MaxInfl == 0 {
		r.MaxInfl = 4
	}
	if r.MaxInfl < 1 || r.MaxInfl > 4 {
		return r, fmt.Errorf("maxInfluences must be in [1, 4], got %d", s.MaxInfluences)
	}

	// Refuse settings the chosen modifier has no use for, so a mistyped op does not silently ignore them.
	only := func(set bool, name string, ops ...VWeightOp) error {
		if !set {
			return nil
		}
		for _, o := range ops {
			if o == r.Op {
				return nil
			}
		}
		return fmt.Errorf("%s does not apply to op %s", name, r.Op)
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

	if r.Falloff == "" {
		r.Falloff = VWeightLinear
	}
	switch r.Falloff {
	case VWeightLinear, VWeightSharp, VWeightSmooth, VWeightRoot, VWeightSphere, VWeightRandom, VWeightStep:
		if s.Curve != "" {
			return r, errors.New("curve needs falloff curve")
		}
	case VWeightCurve:
		if strings.TrimSpace(s.Curve) == "" {
			return r, errors.New("falloff curve needs curve control points such as 0:0,0.5:0.8,1:1")
		}
		if r.Curve, err = mediatexdelight.ParseToneCurve(s.Curve); err != nil {
			return r, fmt.Errorf("curve: %w", err)
		}
	default:
		return r, fmt.Errorf("falloff must be linear, sharp, smooth, root, sphere, random, step or curve, got %q", s.Falloff)
	}

	if r.Op == VWeightMix {
		if r.MixMode == "" {
			r.MixMode = VWeightMixSet
		}
		switch r.MixMode {
		case VWeightMixSet, VWeightMixAdd, VWeightMixSubtract, VWeightMixMultiply, VWeightMixDivide, VWeightMixDifference, VWeightMixAverage, VWeightMixMin, VWeightMixMax:
		default:
			return r, fmt.Errorf("mixMode must be set, add, subtract, multiply, divide, difference, average, min or max, got %q", s.MixMode)
		}
		if r.MixSet == "" {
			r.MixSet = VWeightSetAnd
		}
		switch r.MixSet {
		case VWeightSetAll, VWeightSetA, VWeightSetOr:
		case VWeightSetB, VWeightSetAnd:
			if !r.B.Set() {
				return r, fmt.Errorf("mixSet %s needs groupB", r.MixSet)
			}
		default:
			return r, fmt.Errorf("mixSet must be all, a, b, or or and, got %q", s.MixSet)
		}
	}

	if r.Op == VWeightProximity {
		if r.Node == "" {
			return r, errors.New("proximity needs target")
		}
		if r.Mode == "" {
			r.Mode = VWeightObject
		}
		switch r.Mode {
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
					r.Nearest[0] = true
				case "edge":
					r.Nearest[1] = true
				case "face":
					r.Nearest[2] = true
				default:
					return r, fmt.Errorf("nearest must list vertex, edge or face, got %q", tok)
				}
			}
		default:
			return r, fmt.Errorf("mode must be object or geometry, got %q", s.Mode)
		}
		if math.IsNaN(r.MinD) || math.IsInf(r.MinD, 0) || r.MinD < 0 || math.IsNaN(r.MaxD) || math.IsInf(r.MaxD, 0) || r.MaxD < 0 {
			return r, fmt.Errorf("minDist and maxDist must be finite and >= 0, got %v and %v", r.MinD, r.MaxD)
		}
	}
	return r, nil
}

// VwFalloff maps weight x in [0, 1] through falloff f, as the Vertex Weight Edit and Proximity modifiers' Falloff Type does, and flips the result with invert. Sharp is x², smooth the smoothstep 3x²-2x³, root √x, sphere the quarter circle √(1-(1-x)²), random x scaled by rnd, step 0 below one half and 1 from it, and curve the control points' tone curve; linear returns x.
func VwFalloff(f VWeightFalloff, curve mediatexdelight.ToneCurve, invert bool, x, rnd float64) float64 {
	x = min(max(x, 0), 1)
	y := x
	switch f {
	case VWeightSharp:
		y = x * x
	case VWeightSmooth:
		y = x * x * (3 - 2*x)
	case VWeightRoot:
		y = math.Sqrt(x)
	case VWeightSphere:
		u := 1 - x
		y = math.Sqrt(max(0, 1-u*u))
	case VWeightRandom:
		y = x * rnd
	case VWeightStep:
		y = 0
		if x >= 0.5 {
			y = 1
		}
	case VWeightCurve:
		y = curve.Eval(x)
	}
	if invert {
		y = 1 - y
	}
	return y
}

// vwMixFloor is the smallest divisor magnitude divide uses, so a weight divided by zero turns into a large finite number that the final clamp brings back to 1.
const vwMixFloor = 1e-32

// VwMix combines weight a with weight b by mode, as listed for the Vertex Weight Mix modifier's Mix Mode: set takes b, difference is |a-b| and average (a+b)/2. The result is not clamped; the caller clamps the stored weight to [0, 1].
func VwMix(mode VWeightMixMode, a, b float64) float64 {
	switch mode {
	case VWeightMixAdd:
		return a + b
	case VWeightMixSubtract:
		return a - b
	case VWeightMixMultiply:
		return a * b
	case VWeightMixDivide:
		if math.Abs(b) < vwMixFloor {
			b = math.Copysign(vwMixFloor, b)
		}
		return a / b
	case VWeightMixDifference:
		return math.Abs(a - b)
	case VWeightMixAverage:
		return 0.5 * (a + b)
	case VWeightMixMin:
		return min(a, b)
	case VWeightMixMax:
		return max(a, b)
	}
	return b
}

// vwSelected reports whether the mix set takes a vertex with the given memberships.
func VwSelected(set VWeightSet, inA, inB bool) bool {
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

// VwDistanceWeight maps distance d to a weight in [0, 1], linear from lo (weight 0) to hi (weight 1) and clamped outside, as the Vertex Weight Proximity modifier's Lowest and Highest do; hi below lo makes the weight fall with distance, and equal ends make a step that reaches 1 at hi.
func VwDistanceWeight(d, lo, hi float64) float64 {
	if hi == lo {
		if d >= hi {
			return 1
		}
		return 0
	}
	return min(max((d-lo)/(hi-lo), 0), 1)
}

// vwRandom is a uniform number in [0, 1) for the i-th vertex the modifier visits, a function of seed and i alone.
func VwRandom(seed int64, i int) float64 {
	return float64(scenesculpt.Splitmix64(scenesculpt.Splitmix64(uint64(seed))^uint64(i)*0xd1b54a32d192ed03)>>11) / (1 << 53)
}

// vwJointIndex maps each joint's node name to its first index in sk.
func VwJointIndex(sk *scenemodel.Skin) map[string]int {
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
func VwSkinWeight(ps *scenemodel.PartSkin, v, j int) float64 {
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

// vwFindNode returns the first node named name in the trees holding b's drawables, depth first in drawable order.
func VwFindNode(b *scenemodel.Built, name string) *scene3d.Node {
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
func VwUnder(n, anc *scene3d.Node) bool {
	for ; n != nil; n = n.Parent() {
		if n == anc {
			return true
		}
	}
	return false
}

// FindNode returns the first node named name in b: a scene object id, else a node of the trees holding b's drawables, depth first in drawable order, as kiln vweight proximity -target resolves it.
func FindNode(b *scenemodel.Built, name string) *scene3d.Node {
	if b == nil {
		return nil
	}
	return VwFindNode(b, name)
}
