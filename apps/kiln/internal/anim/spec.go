// Package anim reads kiln's animation sidecar (*.anim.yaml) and poses a built scene from it: spins, keyed channels and two-bone IK, as a pure function of time.
package anim

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
	"go.yaml.in/yaml/v3"
)

// Version is the sidecar format version this package reads.
const Version = 1

// Fixes for the decode errors Parse reports.
const (
	fixSpec     = "correct the field; see the animation sidecar format in the authoring guide"
	fixSingle   = "keep a single YAML document in the animation file and remove any --- separator"
	fixEmptyDoc = "write the animation: version: 1, fps, frames and at least one of spin, keys or ik"
)

// Spec is a parsed animation sidecar. All angles in it are degrees and all times seconds.
type Spec struct {
	Version int  `yaml:"version"`
	FPS     int  `yaml:"fps"`
	Frames  int  `yaml:"frames"`         // frame n (1..Frames) is posed at Time(n)
	Loop    bool `yaml:"loop,omitempty"` // the pose at Time(Frames+1) should equal Time(1)

	Spin []Spin    `yaml:"spin,omitempty"`
	Keys []Track   `yaml:"keys,omitempty"`
	IK   []TwoBone `yaml:"ik,omitempty"` // solved after spins and keys, in this order

	File string `yaml:"-"` // the file name Parse was given, for diagnostics
	Data []byte `yaml:"-"` // the bytes Parse read, for locating fields
}

// Spin turns a node about its local Axis at a constant rate: angle = PhaseDeg + DegPerSec*t degrees.
type Spin struct {
	Node      string  `yaml:"node"`
	Axis      Vec3    `yaml:"axis"`
	DegPerSec float64 `yaml:"degPerSec"`
	PhaseDeg  float64 `yaml:"phaseDeg,omitempty"`
	// Symmetry is the order of the node's rotational symmetry about Axis (6 for a six-spoke wheel): a loop seam is clean at any multiple of 360/Symmetry degrees. 0 means none.
	Symmetry int `yaml:"symmetry,omitempty"`
}

// DegreesAt returns the spin angle at time t in degrees, phaseDeg + degPerSec*t reduced with math.Mod into (-360, 360), all in float64 so a long clip does not lose precision.
func (s Spin) DegreesAt(t float64) float64 {
	return math.Mod(s.PhaseDeg+s.DegPerSec*t, 360)
}

// Track keys one property of a node over time with resource.Key values.
type Track struct {
	Node string `yaml:"node"`
	// Prop is one of pos.x|pos.y|pos.z (metres added to the rest position), rot.x|rot.y|rot.z (degrees added to the rest rotation, applied Rz·Ry·Rx) or scale.x|scale.y|scale.z (a factor on the rest scale).
	Prop string `yaml:"prop"`
	// Cycle, when positive, repeats the keys with this period: the curve is sampled at t mod Cycle.
	Cycle float64        `yaml:"cycle,omitempty"`
	Keys  []resource.Key `yaml:"keys"`
}

// Eval returns the track's value at time t: resource.Curve.Eval of its keys at t, or at t mod Cycle when Cycle is positive.
func (tr Track) Eval(t float64) float32 {
	if tr.Cycle > 0 {
		t = math.Mod(t, tr.Cycle)
		if t < 0 {
			t += tr.Cycle
		}
	}
	c := resource.Curve{Keys: tr.Keys}
	return c.Eval(float32(t))
}

// TwoBone is a two-bone IK chain: Upper is the hip, Lower the knee (a child of Upper) and End the ankle (a child of Lower). It turns Upper and Lower so End reaches Target, bending the knee towards Pole.
type TwoBone struct {
	Name   string `yaml:"name"`
	Upper  string `yaml:"upper"`
	Lower  string `yaml:"lower"`
	End    string `yaml:"end"`
	Target Target `yaml:"target"`
	// Pole is the world point the knee bends towards. It is required.
	Pole *Vec3 `yaml:"pole"`
}

// Target is where an IK chain reaches: the world position of the object Node, or the world point Point. Exactly one is set.
type Target struct {
	Node  string
	Point *Vec3
}

// UnmarshalYAML reads a target written as an object id or as [x, y, z].
func (t *Target) UnmarshalYAML(n *yaml.Node) error {
	switch {
	case n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str":
		*t = Target{Node: n.Value}
		return nil
	case n.Kind == yaml.SequenceNode:
		var p Vec3
		if err := p.UnmarshalYAML(n); err != nil {
			return err
		}
		*t = Target{Point: &p}
		return nil
	}
	return typeError(n, "an ik target, an object id or [x, y, z]")
}

// Vec3 is a point or direction written as [x, y, z].
type Vec3 [3]float32

// UnmarshalYAML reads exactly three numbers, reporting a wrong count with its line, which a plain [3]float32 does not.
func (v *Vec3) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.SequenceNode || len(n.Content) != 3 {
		return typeError(n, "[x, y, z], three numbers")
	}
	var out Vec3
	for i, c := range n.Content {
		if c.Kind != yaml.ScalarNode || c.Decode(&out[i]) != nil {
			return typeError(c, "a number")
		}
	}
	*v = out
	return nil
}

// typeError reports n as the wrong kind of value. It carries n's exact line and column, which Parse turns into the field; a yaml.TypeError would carry only the line.
func typeError(n *yaml.Node, want string) error {
	var got string
	switch n.Kind {
	case yaml.SequenceNode:
		got = fmt.Sprintf("a list of %d items", len(n.Content))
	case yaml.MappingNode:
		got = "a mapping"
	default:
		got = fmt.Sprintf("%s `%s`", n.ShortTag(), n.Value)
	}
	return &loaderr.Error{Line: n.Line, Column: n.Column, Problem: "cannot use " + got + " here", Expected: want, Fix: loaderr.FixType}
}

// Time returns the time frame n (1-based) is posed at, (n-1)/fps, computed from the integer so every frame's time is exact and independent of the others.
func (s *Spec) Time(frame int) float64 {
	return float64(frame-1) / float64(s.FPS)
}

// Duration returns the clip length in seconds, Frames/FPS: the time of the frame after the last, which a loop wraps to frame 1.
func (s *Spec) Duration() float64 {
	return float64(s.Frames) / float64(s.FPS)
}

// Parse decodes an animation sidecar strictly: an unknown field, a second YAML document, a value of the wrong type and a value out of range are errors. The error is a *loaderr.Error naming file with the line, column and field of the problem. Whether the nodes, properties and keys make sense against a scene is Compile's job.
func Parse(data []byte, file string) (*Spec, error) {
	s, err := parse(data)
	if err != nil {
		err = loaderr.Locate(err, file, data, fixSpec)
		if e, ok := loaderr.As(err); ok {
			place(e, data)
		}
		return nil, err
	}
	s.File, s.Data = file, data
	return s, nil
}

func parse(data []byte) (*Spec, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		e := loaderr.Errorf("", fixEmptyDoc, "anim: empty document")
		e.Line, e.Column = 1, 1
		return nil, e
	}
	var s Spec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("anim: %w", err)
	}
	var extra yaml.Node
	switch err := dec.Decode(&extra); {
	case err == nil:
		e := loaderr.Errorf("", fixSingle, "anim: the file holds a second YAML document")
		e.Line, e.Column = extra.Line, extra.Column
		if len(extra.Content) > 0 {
			e.Line, e.Column = extra.Content[0].Line, extra.Content[0].Column
		}
		return nil, e
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("anim: %w", err)
	}
	if err := wholeNumbers(data); err != nil {
		return nil, err
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// intKeys are the fields that hold whole numbers. yaml.v3 decodes 12.5 into an int as 12 without an error, so their tags are checked.
var intKeys = []string{"version", "fps", "frames", "symmetry"}

// wholeNumbers reports a field of intKeys that is not written as an integer.
func wholeNumbers(data []byte) error {
	var err error
	walkValues(data, func(path, key string, _, _ int, v *yaml.Node) bool {
		if slices.Contains(intKeys, key) && v.Kind == yaml.ScalarNode && v.ShortTag() != "!!int" {
			err = loaderr.Errorf(path, "write "+key+" as a whole number", "anim: %s must be a whole number, not %s", key, v.Value)
			return false
		}
		return true
	})
	return err
}

// place sharpens where e points. A value error from Target or Vec3 knows its exact line and column but not its field; an unknown-field error knows its line and key but loaderr names the last value on that line. place finds the field from the document itself (https://github.com/nsgo-dev/nsgo-game/issues/3099).
func place(e *loaderr.Error, data []byte) {
	unknown := ""
	if rest, ok := strings.CutPrefix(e.Problem, "unknown field "); ok {
		unknown, _ = strconv.Unquote(rest)
	}
	if e.Line == 0 || e.Field != "" && unknown == "" {
		return
	}
	walkValues(data, func(path, key string, kl, kc int, v *yaml.Node) bool {
		switch {
		case unknown != "" && kl == e.Line && key == unknown:
			e.Field, e.Column = path, kc
			return false
		case unknown == "" && v.Line == e.Line && v.Column == e.Column:
			e.Field = path
			return false
		}
		return true
	})
}

// walkValues calls fn, in document order, for every value in the YAML document data: its loaderr path, the mapping key it sits under ("" for a list item), the position of that key (of the item for a list item) and the value node. It stops when fn returns false.
func walkValues(data []byte, fn func(path, key string, line, col int, v *yaml.Node) bool) {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return
	}
	var walk func(n *yaml.Node, path string) bool
	walk = func(n *yaml.Node, path string) bool {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				p := loaderr.Join(path, k.Value)
				if !fn(p, k.Value, k.Line, k.Column, v) || !walk(v, p) {
					return false
				}
			}
		case yaml.SequenceNode:
			for i, v := range n.Content {
				p := loaderr.Join(path, i)
				if !fn(p, "", v.Line, v.Column, v) || !walk(v, p) {
					return false
				}
			}
		}
		return true
	}
	walk(doc.Content[0], "")
}

// validate checks the values that make sense without a scene.
func (s *Spec) validate() error {
	if s.Version != Version {
		return loaderr.Errorf("version", fmt.Sprintf("set version: %d", Version), "anim: unsupported version %d (want %d)", s.Version, Version)
	}
	if s.FPS <= 0 {
		return loaderr.Errorf("fps", "set fps to a positive integer such as 12 or 24", "anim: fps %d must be positive", s.FPS)
	}
	if s.Frames <= 0 {
		return loaderr.Errorf("frames", "set frames to the number of frames to render, 1 or more", "anim: frames %d must be positive", s.Frames)
	}
	for i, sp := range s.Spin {
		f := loaderr.Path("spin", i)
		switch {
		case sp.Node == "":
			return loaderr.Errorf(loaderr.Join(f, "node"), "name the object to spin", "anim: spin %d has no node", i)
		case !finite3(sp.Axis):
			return loaderr.Errorf(loaderr.Join(f, "axis"), "write the axis as three finite numbers, such as [0, 0, 1]", "anim: spin %d axis is not finite", i)
		case sp.Axis == (Vec3{}):
			return loaderr.Errorf(loaderr.Join(f, "axis"), "give the local axis to turn about, such as [0, 0, 1]", "anim: spin %d axis is zero", i)
		case !finite(sp.DegPerSec) || sp.DegPerSec == 0:
			return loaderr.Errorf(loaderr.Join(f, "degPerSec"), "set degPerSec to a non-zero rate in degrees per second; a fixed angle belongs in the scene or in keys", "anim: spin %d degPerSec must be finite and non-zero", i)
		case !finite(sp.PhaseDeg):
			return loaderr.Errorf(loaderr.Join(f, "phaseDeg"), "set phaseDeg to a finite angle in degrees", "anim: spin %d phaseDeg is not finite", i)
		case sp.Symmetry < 0:
			return loaderr.Errorf(loaderr.Join(f, "symmetry"), "set symmetry to the number of identical sectors (6 for six spokes), or omit it", "anim: spin %d symmetry %d is negative", i, sp.Symmetry)
		}
	}
	for i, tr := range s.Keys {
		f := loaderr.Path("keys", i)
		switch {
		case tr.Node == "":
			return loaderr.Errorf(loaderr.Join(f, "node"), "name the object to animate", "anim: keys %d has no node", i)
		case tr.Prop == "":
			return loaderr.Errorf(loaderr.Join(f, "prop"), "set prop to one of "+propList, "anim: keys %d has no prop", i)
		case !finite(tr.Cycle) || tr.Cycle < 0:
			return loaderr.Errorf(loaderr.Join(f, "cycle"), "set cycle to a positive period in seconds, or omit it", "anim: keys %d cycle must be finite and not negative", i)
		}
	}
	for i, ik := range s.IK {
		f := loaderr.Path("ik", i)
		for _, req := range []struct{ key, val string }{{"name", ik.Name}, {"upper", ik.Upper}, {"lower", ik.Lower}, {"end", ik.End}} {
			if req.val == "" {
				return loaderr.Errorf(loaderr.Join(f, req.key), "set "+req.key+"; an ik chain needs name, upper, lower, end, target and pole", "anim: ik %d has no %s", i, req.key)
			}
		}
		switch {
		case ik.Target.Node == "" && ik.Target.Point == nil:
			return loaderr.Errorf(loaderr.Join(f, "target"), "set target to an object id or a world point [x, y, z]", "anim: ik %q has no target", ik.Name)
		case ik.Target.Point != nil && !finite3(*ik.Target.Point):
			return loaderr.Errorf(loaderr.Join(f, "target"), "write the target point as three finite numbers", "anim: ik %q target is not finite", ik.Name)
		case ik.Pole == nil:
			return loaderr.Errorf(loaderr.Join(f, "pole"), "set pole to the world point [x, y, z] the knee bends towards", "anim: ik %q has no pole", ik.Name)
		case !finite3(*ik.Pole):
			return loaderr.Errorf(loaderr.Join(f, "pole"), "write the pole as three finite numbers", "anim: ik %q pole is not finite", ik.Name)
		}
		for j := range i {
			if s.IK[j].Name == ik.Name {
				return loaderr.Errorf(loaderr.Join(f, "name"), "give every ik chain its own name", "anim: ik name %q is used twice (also ik[%d])", ik.Name, j)
			}
		}
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func finite3(v Vec3) bool {
	return finite(float64(v[0])) && finite(float64(v[1])) && finite(float64(v[2]))
}
