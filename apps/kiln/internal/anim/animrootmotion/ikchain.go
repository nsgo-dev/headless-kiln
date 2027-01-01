package animrootmotion

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// Defaults of an IK constraint, Blender's for Iterations; Tolerance is the world distance at which the solve of a frame stops.
const (
	IKDefaultIterations = 500
	IKDefaultTolerance  = 1e-5
	ikMaxChain          = 255
	ikMaxStiffness      = 0.99
)

// IKConstraint is one Blender Inverse Kinematics bone constraint with the Standard solver, baked into a clip by ApplyIKChains.
type IKConstraint struct {
	// Name labels the constraint in reports; empty uses Tip.
	Name string `yaml:"name"`
	// Tip is the node that owns the constraint, Blender's owner bone.
	Tip string `yaml:"tip"`
	// Chain is Blender's chain length, counted from the first bone of the chain; 0 runs up to the root joint, or the scene root when Tip is not a skin joint.
	Chain int `yaml:"chain"`
	// UseTail makes the tip's tail the end effector and the tip the first bone of the chain (Blender's default); false uses the tip's head, so the chain starts at its parent. A glTF node has no tail: it is the child lying most along the node's +Y axis, or for a node without a child the point scenecore2.LeafTail gives. Nil is true, but false for a childless tip whose parent does not point its +Y at it, as on a rig whose joints keep the world's axes: nothing in such a file says where the tip's bone ends, so its joint reaches the target.
	UseTail *bool `yaml:"useTail"`
	// Target is what the end effector reaches for.
	Target IKTarget `yaml:"target"`
	// Pole is an optional point the chain bends towards, turned by PoleAngle degrees about the axis from the chain's root to its end.
	Pole      *IKTarget `yaml:"pole"`
	PoleAngle float64   `yaml:"poleAngle"`
	// Iterations bounds the solver steps per frame (default 500); Tolerance stops them once the end is this near the target (default 1e-5).
	Iterations int     `yaml:"iterations"`
	Tolerance  float64 `yaml:"tolerance"`
	// Weight is the position weight (0.01..1, default 1) and RotationWeight, when above 0, makes the last bone of the chain match the target node's world orientation with that weight.
	Weight         *float64 `yaml:"weight"`
	RotationWeight float64  `yaml:"rotationWeight"`
	// Stretch is the ik_stretch (0..1) of every chain bone that Bones does not set; a stretching bone moves the next node of the chain along its offset.
	Stretch float64 `yaml:"stretch"`
	// Influence blends the solved pose over the clip's (default 1), constant or keyed over time.
	Influence IKInfluence `yaml:"influence"`
	// Bones holds per-bone IK settings keyed by node name; "*" applies to every chain bone without its own entry.
	Bones map[string]IKBone `yaml:"bones"`
}

// IKTarget is a node, a fixed world point or a world path keyed in seconds and interpolated linearly.
type IKTarget struct {
	Node  string
	Point *[3]float64
	Path  []IKPathKey
}

// IKPathKey is one point of an IKTarget path.
type IKPathKey struct {
	Time  float64    `yaml:"time"`
	Point [3]float64 `yaml:"point"`
}

// IKInfluence is a constant influence, or keys interpolated linearly and held past the ends.
type IKInfluence struct {
	Value *float64
	Keys  []IKInfluenceKey
}

// IKInfluenceKey is one key of an animated influence.
type IKInfluenceKey struct {
	Time  float64 `yaml:"time"`
	Value float64 `yaml:"value"`
}

// IKBone is a pose bone's IK settings: per-axis stiffness (0..0.99), locked axes, rotation limits in degrees on the XYZ Euler angles of the rotation from the rest pose, and ik_stretch.
type IKBone struct {
	Stiffness IKAxes   `yaml:"stiffness"`
	Lock      []string `yaml:"lock"`
	Limit     IKLimits `yaml:"limit"`
	Stretch   *float64 `yaml:"stretch"`
}

// IKAxes holds one value per local axis.
type IKAxes struct {
	X float64 `yaml:"x"`
	Y float64 `yaml:"y"`
	Z float64 `yaml:"z"`
}

// IKLimits holds [min, max] degrees per local axis; a nil axis is free.
type IKLimits struct {
	X *[2]float64 `yaml:"x"`
	Y *[2]float64 `yaml:"y"`
	Z *[2]float64 `yaml:"z"`
}

func (l IKLimits) axis(a int) *[2]float64 { return [3]*[2]float64{l.X, l.Y, l.Z}[a] }

func (l *IKLimits) setAxis(a int, v [2]float64) {
	switch a {
	case 0:
		l.X = &v
	case 1:
		l.Y = &v
	default:
		l.Z = &v
	}
}

func (s IKAxes) axis(a int) float64 { return [3]float64{s.X, s.Y, s.Z}[a] }

func (s *IKAxes) setAxis(a int, v float64) {
	switch a {
	case 0:
		s.X = v
	case 1:
		s.Y = v
	default:
		s.Z = v
	}
}

// UnmarshalYAML reads a node name, a [x, y, z] point, or a mapping with one of node, point and path.
func (t *IKTarget) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		t.Node = n.Value
		return nil
	case yaml.SequenceNode:
		var p [3]float64
		if err := n.Decode(&p); err != nil {
			return err
		}
		t.Point = &p
		return nil
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i].Value, n.Content[i+1]
			switch k {
			case "node":
				t.Node = v.Value
			case "point":
				var p [3]float64
				if err := v.Decode(&p); err != nil {
					return err
				}
				t.Point = &p
			case "path":
				if v.Kind != yaml.SequenceNode {
					return fmt.Errorf("line %d: path must be a list of {time, point}", v.Line)
				}
				for _, kn := range v.Content {
					var key IKPathKey
					if err := ikDecodeStrict(kn, &key, "time", "point"); err != nil {
						return err
					}
					t.Path = append(t.Path, key)
				}
			default:
				return fmt.Errorf("line %d: unknown target field %q (want node, point or path)", n.Content[i].Line, k)
			}
		}
		return nil
	}
	return fmt.Errorf("line %d: a target is a node name, [x, y, z] or {node|point|path}", n.Line)
}

// UnmarshalYAML reads a number or a list of {time, value} keys.
func (f *IKInfluence) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		var v float64
		if err := n.Decode(&v); err != nil {
			return err
		}
		f.Value = &v
		return nil
	case yaml.SequenceNode:
		for _, kn := range n.Content {
			var key IKInfluenceKey
			if err := ikDecodeStrict(kn, &key, "time", "value"); err != nil {
				return err
			}
			f.Keys = append(f.Keys, key)
		}
		return nil
	}
	return fmt.Errorf("line %d: influence is a number or a list of {time, value}", n.Line)
}

// ikDecodeStrict decodes a mapping node into dst after checking its keys, since a custom unmarshaler's Decode does not reject unknown fields.
func ikDecodeStrict(n *yaml.Node, dst any, keys ...string) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: want a mapping with %s", n.Line, strings.Join(keys, ", "))
	}
	for i := 0; i < len(n.Content); i += 2 {
		if !slices.Contains(keys, n.Content[i].Value) {
			return fmt.Errorf("line %d: unknown field %q (want %s)", n.Content[i].Line, n.Content[i].Value, strings.Join(keys, ", "))
		}
	}
	return n.Decode(dst)
}

func ikFinite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func (t *IKTarget) InternalNormalize(field string) error {
	forms := 0
	if t.Node != "" {
		forms++
	}
	if t.Point != nil {
		forms++
		if !ikFinite(t.Point[:]...) {
			return fmt.Errorf("%s point must be finite", field)
		}
	}
	if len(t.Path) > 0 {
		forms++
		for i, k := range t.Path {
			if !ikFinite(k.Time) || !ikFinite(k.Point[:]...) {
				return fmt.Errorf("%s path key %d must be finite", field, i)
			}
			if i > 0 && k.Time < t.Path[i-1].Time {
				return fmt.Errorf("%s path times must not decrease (%g after %g)", field, k.Time, t.Path[i-1].Time)
			}
		}
	}
	if forms != 1 {
		return fmt.Errorf("%s needs exactly one of a node, a point or a path", field)
	}
	return nil
}

func (f *IKInfluence) InternalNormalize() error {
	if f.Value != nil && len(f.Keys) > 0 {
		return errors.New("influence is either a number or keys")
	}
	if f.Value != nil && (!ikFinite(*f.Value) || *f.Value < 0 || *f.Value > 1) {
		return fmt.Errorf("influence must be in [0, 1], got %g", *f.Value)
	}
	for i, k := range f.Keys {
		if !ikFinite(k.Time, k.Value) || k.Value < 0 || k.Value > 1 {
			return fmt.Errorf("influence key %d must have a finite time and a value in [0, 1]", i)
		}
		if i > 0 && k.Time < f.Keys[i-1].Time {
			return fmt.Errorf("influence key times must not decrease (%g after %g)", k.Time, f.Keys[i-1].Time)
		}
	}
	return nil
}

// at returns the influence at time t.
func (f IKInfluence) At(t float64) float64 {
	if len(f.Keys) == 0 {
		if f.Value == nil {
			return 1
		}
		return *f.Value
	}
	k := f.Keys
	if t <= k[0].Time {
		return k[0].Value
	}
	for i := 1; i < len(k); i++ {
		if t <= k[i].Time {
			span := k[i].Time - k[i-1].Time
			if span <= 0 {
				return k[i].Value
			}
			u := (t - k[i-1].Time) / span
			return k[i-1].Value + (k[i].Value-k[i-1].Value)*u
		}
	}
	return k[len(k)-1].Value
}

func (b *IKBone) InternalNormalize(name string) error {
	for a := range 3 {
		s := b.Stiffness.axis(a)
		if !ikFinite(s) || s < 0 || s > ikMaxStiffness {
			return fmt.Errorf("bones.%s: stiffness %c must be in [0, %g], got %g", name, 'x'+a, ikMaxStiffness, s)
		}
		if l := b.Limit.axis(a); l != nil {
			if !ikFinite(l[0], l[1]) || l[0] < -180 || l[1] > 180 || l[0] > l[1] {
				return fmt.Errorf("bones.%s: limit %c must be min <= max within [-180, 180] degrees, got %v", name, 'x'+a, *l)
			}
		}
	}
	for _, ax := range b.Lock {
		if ax != "x" && ax != "y" && ax != "z" {
			return fmt.Errorf("bones.%s: lock axis %q must be x, y or z", name, ax)
		}
	}
	if b.Stretch != nil && (!ikFinite(*b.Stretch) || *b.Stretch < 0 || *b.Stretch > 1) {
		return fmt.Errorf("bones.%s: stretch must be in [0, 1], got %g", name, *b.Stretch)
	}
	return nil
}

func (c *IKConstraint) InternalNormalize() error {
	if strings.TrimSpace(c.Tip) == "" {
		return errors.New("tip is required")
	}
	if c.Chain < 0 || c.Chain > ikMaxChain {
		return fmt.Errorf("chain must be 0..%d, got %d", ikMaxChain, c.Chain)
	}
	if err := c.Target.InternalNormalize("target"); err != nil {
		return err
	}
	if c.Pole != nil {
		if err := c.Pole.InternalNormalize("pole"); err != nil {
			return err
		}
	}
	if !ikFinite(c.PoleAngle) {
		return errors.New("poleAngle must be finite")
	}
	if c.Iterations == 0 {
		c.Iterations = IKDefaultIterations
	}
	if c.Iterations < 1 || c.Iterations > 100000 {
		return fmt.Errorf("iterations must be 1..100000, got %d", c.Iterations)
	}
	if c.Tolerance == 0 {
		c.Tolerance = IKDefaultTolerance
	}
	if !ikFinite(c.Tolerance) || c.Tolerance <= 0 {
		return fmt.Errorf("tolerance must be positive, got %g", c.Tolerance)
	}
	if c.Weight != nil && (!ikFinite(*c.Weight) || *c.Weight < 0.01 || *c.Weight > 1) {
		return fmt.Errorf("weight must be in [0.01, 1], got %g", *c.Weight)
	}
	if !ikFinite(c.RotationWeight) || c.RotationWeight < 0 || c.RotationWeight > 1 {
		return fmt.Errorf("rotationWeight must be in [0, 1], got %g", c.RotationWeight)
	}
	if c.RotationWeight > 0 && c.Target.Node == "" {
		return errors.New("rotationWeight needs a target node, whose orientation the chain matches")
	}
	if !ikFinite(c.Stretch) || c.Stretch < 0 || c.Stretch > 1 {
		return fmt.Errorf("stretch must be in [0, 1], got %g", c.Stretch)
	}
	if err := c.Influence.InternalNormalize(); err != nil {
		return err
	}
	names := make([]string, 0, len(c.Bones))
	for name := range c.Bones {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		b := c.Bones[name]
		if err := b.InternalNormalize(name); err != nil {
			return err
		}
	}
	if c.Name == "" {
		c.Name = c.Tip
	}
	return nil
}

// IKChainFile is the mapping form of an IK constraints file; the file may also be its iks list alone.
type IKChainFile struct {
	IKs []IKConstraint `yaml:"iks"`
}

// ParseIKChainYAML decodes and checks a YAML or JSON file of IK constraints: a list, or a mapping with an iks list.
func ParseIKChainYAML(data []byte) ([]IKConstraint, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, errors.New("the file is empty")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var out []IKConstraint
	switch root.Content[0].Kind {
	case yaml.SequenceNode:
		if err := dec.Decode(&out); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
	case yaml.MappingNode:
		var file IKChainFile
		if err := dec.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		out = file.IKs
	default:
		return nil, errors.New("expected a list of IK constraints or a mapping with an iks list")
	}
	if len(out) == 0 {
		return nil, errors.New("no IK constraints defined")
	}
	for i := range out {
		if err := out[i].InternalNormalize(); err != nil {
			return nil, fmt.Errorf("iks[%d]: %w", i, err)
		}
	}
	return out, nil
}

// ParseIKChainRule parses and checks a one-line constraint, "key=value; ..." with the keys tip, chain, target, pole, pole-angle, iterations, tolerance, weight, rotation-weight, use-tail, stretch, influence, name and the repeatable per-bone limit, stiffness and lock.
// A target or pole is a node name, x,y,z or a path t:x,y,z|t:x,y,z; influence is a number or t:v,t:v keys; limit is "<bone> x:min,max [y:min,max] [z:min,max]", stiffness "<bone> x:s [y:s] [z:s]", lock "<bone> x[,y][,z]" and stretch "<value>" or "<bone> <value>", where bone * means every chain bone.
func ParseIKChainRule(rule string) (IKConstraint, error) {
	var c IKConstraint
	bone := func(name string) IKBone {
		if c.Bones == nil {
			c.Bones = map[string]IKBone{}
		}
		return c.Bones[name]
	}
	for seg := range strings.SplitSeq(rule, ";") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		k, v, ok := strings.Cut(seg, "=")
		if !ok {
			return c, fmt.Errorf("%q: want key=value", seg)
		}
		k = strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(k)))
		v = strings.TrimSpace(v)
		num := func() (float64, error) {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || !ikFinite(f) {
				return 0, fmt.Errorf("%s: %q is not a number", k, v)
			}
			return f, nil
		}
		var err error
		switch k {
		case "name":
			c.Name = v
		case "tip":
			c.Tip = v
		case "chain":
			if c.Chain, err = strconv.Atoi(v); err != nil {
				return c, fmt.Errorf("chain: %q is not an integer", v)
			}
		case "iterations":
			if c.Iterations, err = strconv.Atoi(v); err != nil {
				return c, fmt.Errorf("iterations: %q is not an integer", v)
			}
		case "target":
			if c.Target, err = parseIKTargetRule(v); err != nil {
				return c, fmt.Errorf("target: %w", err)
			}
		case "pole":
			p, err := parseIKTargetRule(v)
			if err != nil {
				return c, fmt.Errorf("pole: %w", err)
			}
			c.Pole = &p
		case "poleangle":
			if c.PoleAngle, err = num(); err != nil {
				return c, err
			}
		case "tolerance":
			if c.Tolerance, err = num(); err != nil {
				return c, err
			}
		case "weight":
			w, err := num()
			if err != nil {
				return c, err
			}
			c.Weight = &w
		case "rotationweight":
			if c.RotationWeight, err = num(); err != nil {
				return c, err
			}
		case "usetail":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return c, fmt.Errorf("use-tail: %q is not true or false", v)
			}
			c.UseTail = &b
		case "influence":
			if c.Influence, err = parseIKInfluenceRule(v); err != nil {
				return c, err
			}
		case "stretch":
			name, val, two := strings.Cut(v, " ")
			if !two {
				if c.Stretch, err = num(); err != nil {
					return c, err
				}
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
			if err != nil || !ikFinite(f) {
				return c, fmt.Errorf("stretch: %q is not a number", val)
			}
			b := bone(name)
			b.Stretch = &f
			c.Bones[name] = b
		case "limit", "stiffness", "lock":
			fields := strings.Fields(v)
			if len(fields) < 2 {
				return c, fmt.Errorf("%s: want \"<bone> <axis values>\", got %q", k, v)
			}
			name := fields[0]
			b := bone(name)
			for _, f := range fields[1:] {
				if k == "lock" {
					for ax := range strings.SplitSeq(f, ",") {
						b.Lock = append(b.Lock, strings.ToLower(strings.TrimSpace(ax)))
					}
					continue
				}
				ax, vals, ok := strings.Cut(f, ":")
				a := strings.Index("xyz", strings.ToLower(ax))
				if !ok || len(ax) != 1 || a < 0 {
					return c, fmt.Errorf("%s: %q must be <x|y|z>:<value>", k, f)
				}
				parts := strings.Split(vals, ",")
				var fs []float64
				for _, p := range parts {
					x, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
					if err != nil || !ikFinite(x) {
						return c, fmt.Errorf("%s: %q is not a number", k, p)
					}
					fs = append(fs, x)
				}
				if k == "limit" {
					if len(fs) != 2 {
						return c, fmt.Errorf("limit: %q must be %s:min,max", f, ax)
					}
					b.Limit.setAxis(a, [2]float64{fs[0], fs[1]})
				} else {
					if len(fs) != 1 {
						return c, fmt.Errorf("stiffness: %q must be %s:value", f, ax)
					}
					b.Stiffness.setAxis(a, fs[0])
				}
			}
			c.Bones[name] = b
		default:
			return c, fmt.Errorf("unknown key %q (want tip, chain, target, pole, pole-angle, iterations, tolerance, weight, rotation-weight, use-tail, stretch, influence, limit, stiffness, lock or name)", k)
		}
	}
	if err := c.InternalNormalize(); err != nil {
		return c, err
	}
	return c, nil
}

func parseIKVec3(s string) ([3]float64, bool) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, false
	}
	var v [3]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return v, false
		}
		v[i] = f
	}
	return v, true
}

// parseIKTargetRule reads x,y,z as a point, t:x,y,z|t:x,y,z as a path and anything else as a node name.
func parseIKTargetRule(s string) (IKTarget, error) {
	if s == "" {
		return IKTarget{}, errors.New("empty")
	}
	if p, ok := parseIKVec3(s); ok {
		return IKTarget{Point: &p}, nil
	}
	var path []IKPathKey
	for seg := range strings.SplitSeq(s, "|") {
		ts, ps, ok := strings.Cut(strings.TrimSpace(seg), ":")
		t, err := strconv.ParseFloat(strings.TrimSpace(ts), 64)
		p, pok := parseIKVec3(ps)
		if !ok || err != nil || !pok {
			return IKTarget{Node: s}, nil
		}
		path = append(path, IKPathKey{Time: t, Point: p})
	}
	return IKTarget{Path: path}, nil
}

func parseIKInfluenceRule(s string) (IKInfluence, error) {
	if !strings.Contains(s, ":") {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return IKInfluence{}, fmt.Errorf("influence: %q is not a number or t:v keys", s)
		}
		return IKInfluence{Value: &v}, nil
	}
	pts, err := animbvh.ParseEnvelope(s)
	if err != nil {
		return IKInfluence{}, fmt.Errorf("influence: %w", err)
	}
	var f IKInfluence
	for _, p := range pts {
		f.Keys = append(f.Keys, IKInfluenceKey{Time: p.Time, Value: p.Weight})
	}
	return f, nil
}

// IKChainOptions configures ApplyIKChains.
type IKChainOptions struct {
	// Clip names the clip to write into, by name or 0-based index (the only clip when empty, which fails on a model of several); NewClip instead creates a clip of Frames samples at FPS from the rest pose.
	Clip    string
	NewClip string
	Frames  int
	// FPS adds samples at this rate to the clip's key times; 0 samples at key times only.
	FPS         int
	Constraints []IKConstraint
	// forceDLS makes two-bone chains use the iterative solver, so tests can compare it with the analytic one.
	ForceDLS bool `json:"-" yaml:"-" xml:"-"`
}

// IKConstraintReport is what one constraint did over the clip.
type IKConstraintReport struct {
	Name     string   `json:"name"`
	Tip      string   `json:"tip"`
	Bones    []string `json:"bones"`
	Effector string   `json:"effector"`
	Solver   string   `json:"solver"`
	// FramesSolved counts samples with influence above 0; MaxResidual is the largest distance from the solved end to the target over them, at MaxResidualTime.
	FramesSolved    int     `json:"framesSolved"`
	MaxResidual     float64 `json:"maxResidual"`
	MaxResidualTime float64 `json:"maxResidualTime"`
	MeanIterations  float64 `json:"meanIterations"`
	// LimitHits counts samples times bone axes that end on a rotation limit, LimitedBones the bones they belong to.
	LimitHits    int      `json:"limitHits"`
	LimitedBones []string `json:"limitedBones,omitempty"`
	MaxStretch   float64  `json:"maxStretch,omitempty"`
}

// IKChainReport summarizes ApplyIKChains.
type IKChainReport struct {
	Clip        string               `json:"clip"`
	Created     bool                 `json:"created,omitempty"`
	Duration    float64              `json:"duration"`
	Frames      int                  `json:"frames"`
	Constraints []IKConstraintReport `json:"constraints"`
	Channels    []string             `json:"channels"`
}

// ikcResolved is a constraint bound to a document.
type ikcResolved struct {
	src      IKConstraint
	bones    []int // root first
	effNode  int   // node at the end effector, or -1 for a virtual tail
	effTail  [3]float64
	useTail  bool
	target   int
	pole     int
	settings []IKBone
	rest     []animcore.Quat64 // each bone's rest rotation, which limits are measured from
	stretch  []float64
	limited  []bool
	twoBone  bool
	rep      IKConstraintReport
	iters    int
	hitBones []bool
}

func ikcResolveTarget(doc *gltf.Document, t *IKTarget, field string) (int, error) {
	if t == nil || t.Node == "" {
		return -1, nil
	}
	i, err := DrvResolveNode(doc, t.Node)
	if err != nil {
		return -1, fmt.Errorf("%s: %w", field, err)
	}
	return i, nil
}

// ikcTail returns the tail of node n in its own frame: the child most along +Y, or for a node without one scenecore2.LeafTail's point.
func ikcTail(doc *gltf.Document, n int, joint []bool) ([3]float64, int) {
	best, bestCos := -1, -2.0
	for _, c := range doc.Nodes[n].Children {
		if c < 0 || c >= len(doc.Nodes) || (joint[n] && !joint[c]) {
			continue
		}
		t := doc.Nodes[c].Translation
		p := [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
		l := math.Sqrt(p[0]*p[0] + p[1]*p[1] + p[2]*p[2])
		if l < 1e-6 {
			continue
		}
		if cos := p[1] / l; cos > bestCos+1e-9 {
			best, bestCos = c, cos
		}
	}
	if best >= 0 {
		t := doc.Nodes[best].Translation
		return [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}, best
	}
	p := scenecore2.LeafTail(ikcRest(doc, n), doc.Nodes[n].Parent < 0)
	return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, -1
}

func ikcRest(doc *gltf.Document, n int) math3d.Transform {
	nd := &doc.Nodes[n]
	return math3d.Transform{Pos: nd.Translation, Rot: nd.Rotation, Scale: nd.Scale}
}

func ikcResolve(doc *gltf.Document, c IKConstraint, joint []bool, forceDLS bool) (ikcResolved, error) {
	r := ikcResolved{src: c, useTail: c.UseTail == nil || *c.UseTail, effNode: -1}
	tip, err := DrvResolveNode(doc, c.Tip)
	if err != nil {
		return r, fmt.Errorf("tip: %w", err)
	}
	if c.UseTail == nil && doc.Nodes[tip].Parent >= 0 && !scenecore2.PointsAlongY(ikcRest(doc, tip)) {
		_, child := ikcTail(doc, tip, joint)
		r.useTail = child >= 0
	}
	first := tip
	if !r.useTail {
		first = doc.Nodes[tip].Parent
		if first < 0 {
			return r, fmt.Errorf("tip %q has no parent, so with use-tail off there is no bone to turn", c.Tip)
		}
		r.effNode = tip
	} else {
		r.effTail, r.effNode = ikcTail(doc, tip, joint)
	}
	for n := first; n >= 0; n = doc.Nodes[n].Parent {
		if joint[first] && !joint[n] {
			break
		}
		r.bones = append(r.bones, n)
		if len(r.bones) == c.Chain || len(r.bones) == ikMaxChain {
			break
		}
	}
	slices.Reverse(r.bones)
	for _, b := range r.bones {
		if doc.Nodes[b].MatrixNotTRS {
			return r, fmt.Errorf("chain node %q has a matrix that is not a translation, rotation and scale", animcore.AprpNodeDisplayName(doc, b))
		}
	}
	isBelowRoot := func(n int) bool {
		for ; n >= 0; n = doc.Nodes[n].Parent {
			if n == r.bones[0] {
				return true
			}
		}
		return false
	}
	if r.target, err = ikcResolveTarget(doc, &c.Target, "target"); err != nil {
		return r, err
	}
	if r.pole, err = ikcResolveTarget(doc, c.Pole, "pole"); err != nil {
		return r, err
	}
	for _, n := range []int{r.target, r.pole} {
		if n >= 0 && isBelowRoot(n) {
			return r, fmt.Errorf("%q is at or below the chain's root %q, so it would move with the chain", animcore.AprpNodeDisplayName(doc, n), animcore.AprpNodeDisplayName(doc, r.bones[0]))
		}
	}
	names := make([]string, len(r.bones))
	for i, b := range r.bones {
		names[i] = animcore.AprpNodeDisplayName(doc, b)
	}
	for name := range c.Bones {
		if name == "*" {
			continue
		}
		if !slices.ContainsFunc(r.bones, func(b int) bool { return doc.Nodes[b].Name == name }) {
			return r, fmt.Errorf("bones: %q is not in the chain %v", name, names)
		}
	}
	r.settings = make([]IKBone, len(r.bones))
	r.stretch = make([]float64, len(r.bones))
	r.limited = make([]bool, len(r.bones))
	r.hitBones = make([]bool, len(r.bones))
	r.rest = make([]animcore.Quat64, len(r.bones))
	plain := c.RotationWeight == 0
	for i, b := range r.bones {
		s, ok := c.Bones[doc.Nodes[b].Name]
		if !ok {
			s = c.Bones["*"]
		}
		r.settings[i] = s
		q := doc.Nodes[b].Rotation
		r.rest[i] = animcore.Quat64{X: float64(q.X), Y: float64(q.Y), Z: float64(q.Z), W: float64(q.W)}.Norm()
		r.stretch[i] = c.Stretch
		if s.Stretch != nil {
			r.stretch[i] = *s.Stretch
		}
		// A segment stretches by moving the node at its end; a virtual tail has none.
		if i == len(r.bones)-1 && r.effNode < 0 {
			r.stretch[i] = 0
		}
		r.limited[i] = len(s.Lock) > 0 || s.Limit.X != nil || s.Limit.Y != nil || s.Limit.Z != nil
		if r.limited[i] || r.stretch[i] > 0 || s.Stiffness != (IKAxes{}) {
			plain = false
		}
	}
	r.twoBone = len(r.bones) == 2 && plain && !forceDLS
	r.rep = IKConstraintReport{Name: c.Name, Tip: animcore.AprpNodeDisplayName(doc, tip), Bones: names, Effector: "head", Solver: "dls"}
	if r.useTail {
		r.rep.Effector = "tail"
	}
	if r.twoBone {
		r.rep.Solver = "two-bone"
	}
	return r, nil
}

// ApplyIKChainsFile reads the .glb at in, bakes o.Constraints into its clip and writes the result to out atomically.
func ApplyIKChainsFile(in, out string, o IKChainOptions) (IKChainReport, error) {
	glb, err := os.ReadFile(in)
	if err != nil {
		return IKChainReport{}, err
	}
	res, rep, err := ApplyIKChains(glb, o)
	if err != nil {
		return rep, err
	}
	return rep, ManmWriteFileAtomic(out, res)
}

// ApplyIKChains samples a clip of glb at its key times plus o.FPS, solves o.Constraints in order on each sample, each seeing the pose the ones before it left, blends each solution over the clip's pose by its influence, and rewrites the chain bones' rotation channels, and the translation channels of the nodes stretching segments move; other channels, clips and data are kept.
func ApplyIKChains(glb []byte, o IKChainOptions) ([]byte, IKChainReport, error) {
	var rep IKChainReport
	if len(o.Constraints) == 0 {
		return nil, rep, errors.New("no IK constraints")
	}
	if o.FPS < 0 || o.FPS > animcore.MaxFPS {
		return nil, rep, fmt.Errorf("fps must be 0..%d, got %d", animcore.MaxFPS, o.FPS)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("load glb: %w", err)
	}
	ai := -1
	var src gltf.Animation
	switch {
	case o.NewClip != "":
		if o.Clip != "" {
			return nil, rep, errors.New("choose either a clip to write into or a new clip")
		}
		if animcore.FindAnimationIndex(doc, o.NewClip) >= 0 {
			return nil, rep, fmt.Errorf("the model already has a clip %q; write into it with clip instead", o.NewClip)
		}
		if o.Frames < 1 || o.FPS < 1 {
			return nil, rep, errors.New("a new clip needs frames >= 1 and fps >= 1")
		}
		src.Name = o.NewClip
		rep.Created = true
	case len(doc.Animations) == 0:
		return nil, rep, errors.New("the model has no animation clip; create one with a new clip name and a frame count")
	default:
		if ai, err = animcore.OneClip(doc, o.Clip); err != nil {
			return nil, rep, err
		}
		src = doc.Animations[ai]
	}
	rep.Clip = src.Name

	joint := make([]bool, len(doc.Nodes))
	for _, s := range doc.Skins {
		for _, j := range s.Joints {
			if j >= 0 && j < len(joint) {
				joint[j] = true
			}
		}
	}
	cons := make([]ikcResolved, len(o.Constraints))
	for i, c := range o.Constraints {
		if err := c.InternalNormalize(); err != nil {
			return nil, rep, fmt.Errorf("iks[%d]: %w", i, err)
		}
		if cons[i], err = ikcResolve(doc, c, joint, o.ForceDLS); err != nil {
			return nil, rep, fmt.Errorf("iks[%d] (%s): %w", i, c.Name, err)
		}
	}

	var times []float64
	var dur float64
	if rep.Created {
		for k := range o.Frames {
			times = append(times, float64(k)/float64(o.FPS))
		}
		dur = times[len(times)-1]
	} else {
		dur = animcore.AsliceAnimDuration(src)
		for _, ch := range src.Channels {
			for _, t := range ch.Times {
				times = append(times, float64(t))
			}
		}
		if o.FPS > 0 {
			times = append(times, animcore.FrameTimes(dur, o.FPS)...)
		}
		slices.Sort(times)
		times = slices.CompactFunc(times, func(a, b float64) bool { return math.Abs(a-b) < 1e-6 })
		if len(times) == 0 {
			times = []float64{0}
		}
	}

	type key struct {
		node int
		path gltf.TargetPath
	}
	var driven []key
	addKey := func(k key) {
		if !slices.Contains(driven, k) {
			driven = append(driven, k)
		}
	}
	for i := range cons {
		c := &cons[i]
		if !ikcEverActive(c.src.Influence, times) {
			continue
		}
		for j, b := range c.bones {
			addKey(key{b, gltf.PathRotation})
			if c.stretch[j] > 0 {
				addKey(key{c.nextNode(j), gltf.PathTranslation})
			}
		}
	}
	values := make([][]float32, len(driven))

	pose := NewDrvPose(doc)
	for _, t := range times {
		pose.Reset()
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			pose.Set(ch.TargetNode, ch.Path, animcore.SampleOrigChannelFlat(ch, float32(t)))
		}
		for i := range cons {
			c := &cons[i]
			w := c.src.Influence.At(t)
			if w <= 0 {
				continue
			}
			c.solveFrame(pose, t, w)
		}
		for i, k := range driven {
			values[i] = append(values[i], pose.Get(k.node, k.path)...)
		}
	}

	clip := animcore.AsliceClip{Name: src.Name}
	written := make([]bool, len(driven))
	newChannel := func(i int) animcore.AsliceChannel {
		ch := animcore.AsliceChannel{Node: driven[i].node, Path: string(driven[i].path), Interpolation: "LINEAR", Values: values[i], Stride: len(values[i]) / len(times)}
		for _, t := range times {
			ch.Times = append(ch.Times, float32(t))
		}
		if driven[i].path == gltf.PathRotation {
			animcore.NormalizeAndUnwrapQuats(ch.Values)
		}
		written[i] = true
		return ch
	}
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		if i := slices.Index(driven, key{ch.TargetNode, ch.Path}); i >= 0 {
			if !written[i] {
				clip.Channels = append(clip.Channels, newChannel(i))
			}
			continue
		}
		clip.Channels = append(clip.Channels, animcore.AsliceChannel{
			Node: ch.TargetNode, Path: string(ch.Path), Interpolation: string(ch.Interpolation),
			Times: slices.Clone(ch.Times), Values: slices.Clone(ch.Values), Stride: ch.Stride,
		})
	}
	for i := range driven {
		if !written[i] {
			clip.Channels = append(clip.Channels, newChannel(i))
		}
	}

	entries := make([]animcore.AsliceAnimEntry, len(doc.Animations))
	for i := range doc.Animations {
		entries[i] = animcore.AsliceAnimEntry{KeepIndex: i, ExtrasFrom: -1}
	}
	if ai >= 0 {
		entries[ai] = animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &clip}
	} else {
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &clip})
	}
	out, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("repack glb: %w", err)
	}

	rep.Duration, rep.Frames = animcore.R6(dur), len(times)
	for i := range cons {
		c := &cons[i]
		if c.rep.FramesSolved > 0 {
			c.rep.MeanIterations = animcore.R6(float64(c.iters) / float64(c.rep.FramesSolved))
		}
		c.rep.MaxResidual, c.rep.MaxResidualTime, c.rep.MaxStretch = animcore.R6(c.rep.MaxResidual), animcore.R6(c.rep.MaxResidualTime), animcore.R6(c.rep.MaxStretch)
		for j, hit := range c.hitBones {
			if hit {
				c.rep.LimitedBones = append(c.rep.LimitedBones, c.rep.Bones[j])
			}
		}
		rep.Constraints = append(rep.Constraints, c.rep)
	}
	for _, k := range driven {
		rep.Channels = append(rep.Channels, animcore.AprpNodeDisplayName(doc, k.node)+"/"+string(k.path))
	}
	return out, rep, nil
}

func ikcEverActive(f IKInfluence, times []float64) bool {
	if len(f.Keys) == 0 {
		return f.At(0) > 0
	}
	for _, t := range times {
		if f.At(t) > 0 {
			return true
		}
	}
	return false
}

// nextNode is the node at the far end of bone j's segment: the next chain bone, or the effector node.
func (c *ikcResolved) nextNode(j int) int {
	if j+1 < len(c.bones) {
		return c.bones[j+1]
	}
	return c.effNode
}

// ikPathAt interpolates a path at t, holding its ends.
func ikPathAt(path []IKPathKey, t float64) [3]float64 {
	if t <= path[0].Time {
		return path[0].Point
	}
	for i := 1; i < len(path); i++ {
		if t <= path[i].Time {
			a, b := path[i-1], path[i]
			span := b.Time - a.Time
			if span <= 0 {
				return b.Point
			}
			u := (t - a.Time) / span
			return [3]float64{a.Point[0] + (b.Point[0]-a.Point[0])*u, a.Point[1] + (b.Point[1]-a.Point[1])*u, a.Point[2] + (b.Point[2]-a.Point[2])*u}
		}
	}
	return path[len(path)-1].Point
}

func ikcPoint(pose *DrvPose, t *IKTarget, node int, at float64) [3]float64 {
	switch {
	case node >= 0:
		m := pose.WorldMatrix(node)
		return [3]float64{m[12], m[13], m[14]}
	case t.Point != nil:
		return *t.Point
	}
	return ikPathAt(t.Path, at)
}

type V3 = [3]float64

func V3sub(a, b V3) V3 { return V3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func V3add(a, b V3) V3 { return V3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func V3scale(a V3, s float64) V3 { return V3{a[0] * s, a[1] * s, a[2] * s} }

func V3dot(a, b V3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func V3len(a V3) float64 { return math.Sqrt(V3dot(a, a)) }

func v3cross(a, b V3) V3 {
	return V3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// m3of returns the row-major linear part of a column-major affine matrix.
func m3of(m [16]float64) [3][3]float64 {
	var r [3][3]float64
	for col := range 3 {
		for row := range 3 {
			r[row][col] = m[col*4+row]
		}
	}
	return r
}

func m3mul(a, b [3][3]float64) [3][3]float64 {
	var c [3][3]float64
	for i := range 3 {
		for j := range 3 {
			c[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return c
}

func m3vec(a [3][3]float64, v V3) V3 {
	return V3{V3dot(a[0], v), V3dot(a[1], v), V3dot(a[2], v)}
}

func m3inv(a [3][3]float64) ([3][3]float64, bool) {
	c0 := v3cross(V3{a[0][1], a[1][1], a[2][1]}, V3{a[0][2], a[1][2], a[2][2]})
	det := a[0][0]*c0[0] + a[1][0]*c0[1] + a[2][0]*c0[2]
	if math.Abs(det) < 1e-300 {
		return [3][3]float64{}, false
	}
	var inv [3][3]float64
	for i := range 3 {
		for j := range 3 {
			// Cofactor of a[j][i].
			r0, r1 := [2]int{(j + 1) % 3, (j + 2) % 3}, [2]int{(i + 1) % 3, (i + 2) % 3}
			inv[i][j] = (a[r0[0]][r1[0]]*a[r0[1]][r1[1]] - a[r0[0]][r1[1]]*a[r0[1]][r1[0]]) / det
		}
	}
	return inv, true
}

func XformPoint(m [16]float64, p V3) V3 {
	return V3{m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12], m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13], m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14]}
}

func quatAxisAngle64(axis V3, angle float64) animcore.Quat64 {
	s, c := math.Sincos(angle / 2)
	return animcore.Quat64{X: axis[0] * s, Y: axis[1] * s, Z: axis[2] * s, W: c}
}

// quatLog64 returns the rotation vector of q.
func QuatLog64(q animcore.Quat64) V3 {
	if q.W < 0 {
		q = q.Neg()
	}
	s := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z)
	if s < 1e-15 {
		return V3{2 * q.X, 2 * q.Y, 2 * q.Z}
	}
	k := 2 * math.Atan2(s, q.W) / s
	return V3{q.X * k, q.Y * k, q.Z * k}
}

// ikcChain is the working state of one solve: the chain's local transforms under its fixed parent world matrix, and the stretch factor of each segment.
type ikcChain struct {
	parentW [16]float64
	t, s    []V3
	r       []animcore.Quat64
	next    []V3 // each bone's segment offset in its own frame before stretch
	sigma   []float64
	w       [][16]float64
	p       []V3
	pe      V3
	length  float64
}

func (k *ikcChain) fk() {
	m := k.parentW
	n := len(k.r)
	for j := range n {
		tj := k.t[j]
		if j > 0 {
			tj = V3scale(k.next[j-1], k.sigma[j-1])
		}
		m = matMul64(m, trsMatrix(tj, k.r[j], k.s[j]))
		k.w[j] = m
		k.p[j] = V3{m[12], m[13], m[14]}
	}
	k.pe = XformPoint(k.w[n-1], V3scale(k.next[n-1], k.sigma[n-1]))
}

func (k *ikcChain) parentOf(j int) [16]float64 {
	if j == 0 {
		return k.parentW
	}
	return k.w[j-1]
}

// rotFrame is the parent's linear part times bone j's rotation: the frame its local rotation axes turn in.
func (k *ikcChain) rotFrame(j int) [3][3]float64 {
	return m3mul(m3of(k.parentOf(j)), QuatRot(k.r[j]))
}

// applyWorldDelta turns bone j by the world rotation q, measured in its parent's rotation.
func (k *ikcChain) applyWorldDelta(j int, q animcore.Quat64) {
	_, pr, _ := MatDecompose(k.parentOf(j))
	k.r[j] = QuatMul64(QuatConj64(pr), QuatMul64(q, QuatMul64(pr, k.r[j]))).Norm()
}

// solveFrame solves c on pose at time t and blends the result over the pose by influence w.
func (c *ikcResolved) solveFrame(pose *DrvPose, t, w float64) {
	n := len(c.bones)
	k := &ikcChain{t: make([]V3, n), s: make([]V3, n), r: make([]animcore.Quat64, n), next: make([]V3, n), sigma: make([]float64, n), w: make([][16]float64, n), p: make([]V3, n)}
	if par := pose.doc.Nodes[c.bones[0]].Parent; par >= 0 {
		k.parentW = pose.WorldMatrix(par)
	} else {
		k.parentW = trsMatrix(V3{}, animcore.Quat64{W: 1}, V3{1, 1, 1})
	}
	for j, b := range c.bones {
		k.t[j], k.s[j], k.r[j], k.sigma[j] = pose.T[b], pose.S[b], pose.R[b], 1
		if j+1 < n {
			k.next[j] = pose.T[c.bones[j+1]]
		}
	}
	if c.useTail {
		k.next[n-1] = c.effTail
		if c.effNode >= 0 {
			k.next[n-1] = pose.T[c.effNode]
		}
	} else {
		k.next[n-1] = pose.T[c.effNode]
	}
	k.fk()
	for j := range n {
		end := k.pe
		if j+1 < n {
			end = k.p[j+1]
		}
		k.length += V3len(V3sub(end, k.p[j]))
	}
	if k.length < 1e-9 {
		return
	}
	fkR := slices.Clone(k.r)
	target := ikcPoint(pose, &c.src.Target, c.target, t)
	var pole *V3
	if c.src.Pole != nil {
		p := ikcPoint(pose, c.src.Pole, c.pole, t)
		pole = &p
	}
	var targetRot *animcore.Quat64
	if c.src.RotationWeight > 0 {
		_, q, _ := MatDecompose(pose.WorldMatrix(c.target))
		targetRot = &q
	}

	var iters int
	if c.twoBone {
		c.solveTwoBone(k, target, pole)
		iters = 1
	} else {
		iters = c.solveDLS(k, target, pole, targetRot)
	}
	k.fk()
	res := V3len(V3sub(target, k.pe))
	c.rep.FramesSolved++
	c.iters += iters
	if res > c.rep.MaxResidual {
		c.rep.MaxResidual, c.rep.MaxResidualTime = res, t
	}
	for j := range n {
		if c.limited[j] {
			hits := c.limitHits(j, k.r[j])
			c.rep.LimitHits += hits
			c.hitBones[j] = c.hitBones[j] || hits > 0
		}
		if c.stretch[j] > 0 {
			c.rep.MaxStretch = max(c.rep.MaxStretch, k.sigma[j])
		}
	}

	for j, b := range c.bones {
		q := k.r[j]
		if w < 1 {
			q = animcore.QuatSlerp64(fkR[j], q, w).Norm()
		}
		pose.R[b] = q
		if c.stretch[j] > 0 {
			nn := c.nextNode(j)
			sigma := 1 + (k.sigma[j]-1)*w
			pose.T[nn] = V3scale(k.next[j], sigma)
		}
	}
	clear(pose.worldOK)
}

// solveTwoBone is kiln's analytic two-bone solve, as two_bone_ik constraints use: anim3d.SolveTwoBoneIK, bending towards the pole or, without one, in the chain's current bend plane.
func (c *ikcResolved) solveTwoBone(k *ikcChain, target V3, pole *V3) {
	u, m, f := k.p[0], k.p[1], k.pe
	var pp V3
	if pole != nil {
		pp = *pole
	} else {
		uf, um := V3sub(f, u), V3sub(m, u)
		var bend V3
		if l := V3len(uf); l > 1e-6 {
			d := V3scale(uf, 1/l)
			bend = V3sub(um, V3scale(d, V3dot(um, d)))
		}
		if l := V3len(bend); l > 1e-5 {
			pp = V3add(m, V3scale(bend, 1/l))
		} else {
			pp = V3add(m, V3{0, 0, 1})
		}
	}
	if c.src.PoleAngle != 0 {
		axis := V3sub(target, u)
		if l := V3len(axis); l > 1e-6 {
			q := quatAxisAngle64(V3scale(axis, 1/l), c.src.PoleAngle*math.Pi/180)
			pp = V3add(u, RotateV3(q, V3sub(pp, u)))
		}
	}
	f32 := func(v V3) math3d.Vec3 { return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])} }
	q64 := func(q math3d.Quat) animcore.Quat64 {
		return animcore.Quat64{X: float64(q.X), Y: float64(q.Y), Z: float64(q.Z), W: float64(q.W)}.Norm()
	}
	_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(f32(u), f32(m), f32(f), f32(target), f32(pp))
	k.applyWorldDelta(0, q64(rootRot))
	k.fk()
	k.applyWorldDelta(1, q64(midRot))
}

func RotateV3(q animcore.Quat64, v V3) V3 {
	return m3vec(QuatRot(q), v)
}

// solveDLS runs damped least squares on the chain's rotation and stretch degrees of freedom, weighted by 1 - stiffness and by ik_stretch, projecting onto the pole and the rotation limits after every step. It returns the steps taken.
func (c *ikcResolved) solveDLS(k *ikcChain, target V3, pole *V3, targetRot *animcore.Quat64) int {
	n := len(c.bones)
	type dof struct {
		bone, axis int // axis 3 is stretch
		w          float64
	}
	var dofs []dof
	locked := make([][3]bool, n)
	for j := range n {
		s := c.settings[j]
		for _, ax := range s.Lock {
			locked[j][ax[0]-'x'] = true
		}
		for a := range 3 {
			if !locked[j][a] {
				dofs = append(dofs, dof{j, a, 1 - s.Stiffness.axis(a)})
			}
		}
		if c.stretch[j] > 0 {
			dofs = append(dofs, dof{j, 3, c.stretch[j]})
		}
	}
	// Locked axes hold the angles the solve starts from.
	start := make([][3]float64, n)
	for j := range n {
		start[j] = QuatToEuler(QuatMul64(QuatConj64(c.rest[j]), k.r[j]).Norm(), "xyz")
	}
	posW := 1.0
	if c.src.Weight != nil {
		posW = *c.src.Weight
	}
	rows := 3
	if targetRot != nil {
		rows = 6
	}
	// Levenberg-Marquardt damping: a step is kept only when it lowers the error, which keeps steps large away from singular poses and safe near them.
	lambda := 0.05
	const maxStep = 0.2
	jac := make([][]float64, rows)
	for r := range jac {
		jac[r] = make([]float64, len(dofs))
	}
	delta := make([]float64, len(dofs))
	saveR, saveS := make([]animcore.Quat64, n), make([]float64, n)
	measure := func() (float64, V3, V3) {
		k.fk()
		ePos := V3sub(target, k.pe)
		var eRot V3
		if targetRot != nil {
			_, tipRot, _ := MatDecompose(k.w[n-1])
			eRot = QuatLog64(QuatMul64(*targetRot, QuatConj64(tipRot)))
		}
		p, r := posW*V3len(ePos)/k.length, c.src.RotationWeight*V3len(eRot)
		return p*p + r*r, ePos, eRot
	}
	cost, ePos, eRot := measure()
	nudged := false
	var it int
	for it = 0; it < c.src.Iterations; it++ {
		if V3len(ePos) <= c.src.Tolerance && (targetRot == nil || V3len(eRot) <= 1e-6) {
			break
		}
		e := make([]float64, rows)
		for a := range 3 {
			e[a] = posW * ePos[a] / k.length
			if targetRot != nil {
				e[3+a] = c.src.RotationWeight * eRot[a]
			}
		}
		for ci, d := range dofs {
			var col, rot V3
			if d.axis == 3 {
				col = V3sub(c.segmentEnd(k, d.bone), k.p[d.bone])
				col = V3scale(col, 1/k.sigma[d.bone])
			} else {
				L := k.rotFrame(d.bone)
				Linv, ok := m3inv(L)
				if !ok {
					continue
				}
				y := m3vec(Linv, V3sub(k.pe, k.p[d.bone]))
				var ea V3
				ea[d.axis] = 1
				col = m3vec(L, v3cross(ea, y))
				rot = m3vec(L, ea)
				if l := V3len(rot); l > 0 {
					rot = V3scale(rot, 1/l)
				}
			}
			for a := range 3 {
				jac[a][ci] = posW * col[a] / k.length
				if targetRot != nil {
					jac[3+a][ci] = c.src.RotationWeight * rot[a]
				}
			}
		}
		// (J W J^T + lambda^2 I) y = e, delta = W J^T y.
		A := make([][]float64, rows)
		for r := range rows {
			A[r] = make([]float64, rows)
			for s := range rows {
				var v float64
				for ci, d := range dofs {
					v += d.w * jac[r][ci] * jac[s][ci]
				}
				A[r][s] = v
			}
			A[r][r] += lambda * lambda
		}
		y := ikcSolveLinear(A, e)
		var biggest float64
		for ci, d := range dofs {
			var v float64
			for r := range rows {
				v += jac[r][ci] * y[r]
			}
			delta[ci] = d.w * v
			biggest = max(biggest, math.Abs(delta[ci]))
		}
		if biggest > maxStep {
			for ci := range delta {
				delta[ci] *= maxStep / biggest
			}
		}
		if biggest < 1e-12 {
			// A straight chain with its target inside its reach has no gradient to bend along; nudge it once about the bones' local X, the axis Blender rigs bend on.
			if nudged || V3len(V3sub(target, k.p[0])) >= k.length-c.src.Tolerance {
				break
			}
			nudged = true
			for j := 1; j < n; j++ {
				if !locked[j][0] {
					k.r[j] = QuatMul64(k.r[j], AxisQuat(0, 0.05)).Norm()
				}
			}
			cost, ePos, eRot = measure()
			continue
		}
		copy(saveR, k.r)
		copy(saveS, k.sigma)
		omega := make([][3]float64, n)
		for ci, d := range dofs {
			if d.axis == 3 {
				k.sigma[d.bone] = min(1e3, max(1e-3, k.sigma[d.bone]+delta[ci]))
			} else {
				omega[d.bone][d.axis] = delta[ci]
			}
		}
		for j := range n {
			o := omega[j]
			if o != ([3]float64{}) {
				k.r[j] = QuatMul64(k.r[j], animcore.AfcvExpMap(o[0], o[1], o[2])).Norm()
			}
		}
		if pole != nil {
			k.fk()
			c.applyPole(k, *pole)
		}
		for j := range n {
			if c.limited[j] {
				k.r[j] = c.clampLimits(j, k.r[j], start[j], locked[j])
			}
		}
		next, nPos, nRot := measure()
		if next <= cost {
			cost, ePos, eRot = next, nPos, nRot
			lambda = max(lambda/2, 1e-4)
			continue
		}
		copy(k.r, saveR)
		copy(k.sigma, saveS)
		k.fk()
		if lambda *= 4; lambda > 1e4 {
			break
		}
	}
	return it
}

// segmentEnd is the world point at the end of bone j's segment.
func (c *ikcResolved) segmentEnd(k *ikcChain, j int) V3 {
	if j+1 < len(k.p) {
		return k.p[j+1]
	}
	return k.pe
}

// applyPole turns the chain about the line from its root to its end so its bend points towards the pole's projection, turned by the pole angle; the end does not move.
func (c *ikcResolved) applyPole(k *ikcChain, pole V3) {
	n := len(k.p)
	if n < 2 {
		return
	}
	axis := V3sub(k.pe, k.p[0])
	l := V3len(axis)
	if l < 1e-9 {
		return
	}
	u := V3scale(axis, 1/l)
	perp := func(v V3) V3 { return V3sub(v, V3scale(u, V3dot(v, u))) }
	var bend V3
	for i := 1; i < n; i++ {
		bend = V3add(bend, perp(V3sub(k.p[i], k.p[0])))
	}
	want := perp(V3sub(pole, k.p[0]))
	if c.src.PoleAngle != 0 {
		want = RotateV3(quatAxisAngle64(u, c.src.PoleAngle*math.Pi/180), want)
	}
	if V3len(bend) < 1e-9*k.length || V3len(want) < 1e-12 {
		return
	}
	angle := math.Atan2(V3dot(u, v3cross(bend, want)), V3dot(bend, want))
	if math.Abs(angle) < 1e-12 {
		return
	}
	k.applyWorldDelta(0, quatAxisAngle64(u, angle))
}

// clampLimits clamps the XYZ Euler angles of bone j's rotation from rest to its limits and holds locked axes at their starting angles.
func (c *ikcResolved) clampLimits(j int, r animcore.Quat64, start [3]float64, locked [3]bool) animcore.Quat64 {
	e := QuatToEuler(QuatMul64(QuatConj64(c.rest[j]), r).Norm(), "xyz")
	changed := false
	for a := range 3 {
		lo, hi := math.Inf(-1), math.Inf(1)
		if l := c.settings[j].Limit.axis(a); l != nil {
			lo, hi = l[0]*math.Pi/180, l[1]*math.Pi/180
		}
		if locked[a] {
			lo, hi = start[a], start[a]
		}
		if v := min(hi, max(lo, e[a])); v != e[a] {
			e[a], changed = v, true
		}
	}
	if !changed {
		return r
	}
	return QuatMul64(c.rest[j], EulerToQuat(e, "xyz")).Norm()
}

// limitHits counts the limited axes of bone j that sit on a bound.
func (c *ikcResolved) limitHits(j int, r animcore.Quat64) int {
	e := QuatToEuler(QuatMul64(QuatConj64(c.rest[j]), r).Norm(), "xyz")
	hits := 0
	for a := range 3 {
		if l := c.settings[j].Limit.axis(a); l != nil {
			lo, hi := l[0]*math.Pi/180, l[1]*math.Pi/180
			if math.Abs(e[a]-lo) < 1e-6 || math.Abs(e[a]-hi) < 1e-6 {
				hits++
			}
		}
	}
	return hits
}

// ikcSolveLinear solves the small dense system a x = b by Gaussian elimination with partial pivoting; a is positive definite here.
func ikcSolveLinear(a [][]float64, b []float64) []float64 {
	n := len(b)
	m := make([][]float64, n)
	for i := range n {
		m[i] = append(slices.Clone(a[i]), b[i])
	}
	for col := range n {
		piv := col
		for r := col + 1; r < n; r++ {
			if math.Abs(m[r][col]) > math.Abs(m[piv][col]) {
				piv = r
			}
		}
		m[col], m[piv] = m[piv], m[col]
		if math.Abs(m[col][col]) < 1e-300 {
			continue
		}
		for r := col + 1; r < n; r++ {
			f := m[r][col] / m[col][col]
			for c := col; c <= n; c++ {
				m[r][c] -= f * m[col][c]
			}
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		v := m[i][n]
		for c := i + 1; c < n; c++ {
			v -= m[i][c] * x[c]
		}
		if math.Abs(m[i][i]) > 1e-300 {
			x[i] = v / m[i][i]
		}
	}
	return x
}
