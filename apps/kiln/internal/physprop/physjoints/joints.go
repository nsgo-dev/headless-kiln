// Package physjoints is the joints file of kiln physprop -joints and its -joint flag: the joint types, the strict decoder and the checks, apart from physprop so kiln spec can describe the file without importing the analysis.
package physjoints

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Joint types.
const (
	Hinge  = "hinge"
	Slider = "slider"
	Fixed  = "fixed"
)

// JointTypes lists the joint types in the order they are documented.
var JointTypes = []string{Hinge, Slider, Fixed}

// Motor drives a hinge (Velocity in degrees per second, MaxForce in N·m) or a slider (metres per second, newtons) toward a speed. Damping is the drive's gain, force per unit of speed error in SI units per radian or metre; zero takes MaxForce, so the drive saturates at 1 rad/s or 1 m/s off its target.
type Motor struct {
	Velocity float64 `yaml:"velocity" json:"velocity"`
	MaxForce float64 `yaml:"maxForce" json:"maxForce"`
	Damping  float64 `yaml:"damping,omitempty" json:"damping,omitempty"`
}

// Spring pulls a hinge toward Target degrees (Stiffness in N·m/rad, Damping in N·m·s/rad) or a slider toward Target metres (N/m, N·s/m).
type Spring struct {
	Stiffness float64 `yaml:"stiffness" json:"stiffness"`
	Damping   float64 `yaml:"damping,omitempty" json:"damping,omitempty"`
	Target    float64 `yaml:"target,omitempty" json:"target,omitempty"`
}

// Break is the reaction a joint breaks past: Force in newtons and Torque in N·m, zero for no limit.
type Break struct {
	Force  float64 `yaml:"force,omitempty" json:"force,omitempty"`
	Torque float64 `yaml:"torque,omitempty" json:"torque,omitempty"`
}

// Vec is an axis or point that may be "auto".
type Vec struct {
	Auto bool
	V    *[3]float64
}

// UnmarshalYAML reads auto or a three-number list.
func (v *Vec) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode && n.Value == "auto" {
		v.Auto = true
		return nil
	}
	var xyz [3]float64
	if err := n.Decode(&xyz); err != nil {
		return fmt.Errorf("want auto or [x, y, z]: %w", err)
	}
	v.V = &xyz
	return nil
}

// JointSpec is one joint rule: every node whose name matches the Node glob joins To (a node name; empty joins the world) with a joint of Type. Points and axes are in model space at rest; a hinge's Limits are degrees and a slider's metres.
type JointSpec struct {
	Name   string      `yaml:"name,omitempty"`
	Type   string      `yaml:"type"`
	Node   string      `yaml:"node"`
	To     string      `yaml:"to,omitempty"`
	Axis   Vec         `yaml:"axis,omitempty"`
	Pivot  *[3]float64 `yaml:"pivot,omitempty"`
	Limits *[2]float64 `yaml:"limits,omitempty"`
	Motor  *Motor      `yaml:"motor,omitempty"`
	Spring *Spring     `yaml:"spring,omitempty"`
	Break  *Break      `yaml:"break,omitempty"`
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func (s JointSpec) validate() error {
	if !slices.Contains(JointTypes, s.Type) {
		return fmt.Errorf("type must be one of %s, got %q", strings.Join(JointTypes, ", "), s.Type)
	}
	if strings.TrimSpace(s.Node) == "" {
		return errors.New("node is required")
	}
	if _, err := path.Match(s.Node, ""); err != nil {
		return fmt.Errorf("node %q: %w", s.Node, err)
	}
	if s.Type == Fixed && (s.Axis.Auto || s.Axis.V != nil || s.Limits != nil || s.Motor != nil || s.Spring != nil) {
		return errors.New("a fixed joint takes no axis, limits, motor or spring")
	}
	if s.Axis.Auto && s.Type != Hinge {
		return errors.New("axis=auto finds a hinge's edge; give a slider its axis")
	}
	if a := s.Axis.V; a != nil && (!finite(a[0], a[1], a[2]) || a[0]*a[0]+a[1]*a[1]+a[2]*a[2] < 1e-12) {
		return fmt.Errorf("axis %v must be a finite, non-zero direction", *a)
	}
	if p := s.Pivot; p != nil && !finite(p[0], p[1], p[2]) {
		return fmt.Errorf("pivot %v must be finite", *p)
	}
	if l := s.Limits; l != nil && (!finite(l[0], l[1]) || l[0] > l[1]) {
		return fmt.Errorf("limits %v must be finite min,max with min <= max", *l)
	}
	if s.Motor != nil && s.Spring != nil {
		return errors.New("a joint takes a motor or a spring, not both")
	}
	if m := s.Motor; m != nil && (!finite(m.Velocity, m.MaxForce, m.Damping) || m.MaxForce <= 0 || m.Damping < 0) {
		return errors.New("motor needs a finite velocity, maxForce > 0 and damping >= 0")
	}
	if sp := s.Spring; sp != nil && (!finite(sp.Stiffness, sp.Damping, sp.Target) || sp.Stiffness <= 0 || sp.Damping < 0) {
		return errors.New("spring needs stiffness > 0, damping >= 0 and a finite target")
	}
	if b := s.Break; b != nil && (!finite(b.Force, b.Torque) || b.Force < 0 || b.Torque < 0 || b.Force == 0 && b.Torque == 0) {
		return errors.New("break needs a finite force and torque >= 0, at least one > 0")
	}
	return nil
}

// ParseJointFlag parses one -joint value, type:node[,key=value...] as -field takes its keys, such as 'hinge:Door,axis=auto,limits=0,110,to=Frame': the type, the node glob, then keys name, to, axis (auto or x,y,z), pivot (x,y,z), limits (min,max), motor (velocity,maxForce[,damping]), spring (stiffness,damping[,target]) and break (force[,torque]), a list running on until the next key.
func ParseJointFlag(s string) (JointSpec, error) {
	kind, rest, _ := strings.Cut(strings.TrimSpace(s), ":")
	toks := strings.Split(rest, ",")
	node := strings.TrimSpace(toks[0])
	if strings.TrimSpace(kind) == "" || node == "" || strings.Contains(node, "=") {
		return JointSpec{}, fmt.Errorf("%q: want <type>:<node glob>[,key=value...]", s)
	}
	spec := JointSpec{Type: strings.ToLower(strings.TrimSpace(kind)), Node: node}
	var keys []string
	vals := map[string]string{}
	for _, tok := range toks[1:] {
		tok = strings.TrimSpace(tok)
		if k, v, ok := strings.Cut(tok, "="); ok {
			k = strings.TrimSpace(k)
			if _, dup := vals[k]; dup {
				return spec, fmt.Errorf("%q: key %q is given twice", s, k)
			}
			keys = append(keys, k)
			vals[k] = strings.TrimSpace(v)
			continue
		}
		if len(keys) == 0 {
			return spec, fmt.Errorf("%q: want key=value, got %q", s, tok)
		}
		vals[keys[len(keys)-1]] += "," + tok
	}
	nums := func(key, v string, lo, hi int) ([]float64, error) {
		parts := strings.Split(v, ",")
		if len(parts) < lo || len(parts) > hi {
			return nil, fmt.Errorf("%s=%s: want %d to %d numbers separated by commas", key, v, lo, hi)
		}
		out := make([]float64, len(parts))
		for i, p := range parts {
			x, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil {
				return nil, fmt.Errorf("%s=%s: %w", key, v, err)
			}
			out[i] = x
		}
		return out, nil
	}
	for _, key := range keys {
		v := vals[key]
		if v == "" {
			return spec, fmt.Errorf("%q: %s has no value", s, key)
		}
		switch key {
		case "name":
			spec.Name = v
		case "to":
			spec.To = v
		case "axis":
			if v == "auto" {
				spec.Axis.Auto = true
				continue
			}
			n, err := nums(key, v, 3, 3)
			if err != nil {
				return spec, err
			}
			spec.Axis.V = &[3]float64{n[0], n[1], n[2]}
		case "pivot":
			n, err := nums(key, v, 3, 3)
			if err != nil {
				return spec, err
			}
			spec.Pivot = &[3]float64{n[0], n[1], n[2]}
		case "limits":
			n, err := nums(key, v, 2, 2)
			if err != nil {
				return spec, err
			}
			spec.Limits = &[2]float64{n[0], n[1]}
		case "motor":
			n, err := nums(key, v, 2, 3)
			if err != nil {
				return spec, err
			}
			spec.Motor = &Motor{Velocity: n[0], MaxForce: n[1]}
			if len(n) == 3 {
				spec.Motor.Damping = n[2]
			}
		case "spring":
			n, err := nums(key, v, 2, 3)
			if err != nil {
				return spec, err
			}
			spec.Spring = &Spring{Stiffness: n[0], Damping: n[1]}
			if len(n) == 3 {
				spec.Spring.Target = n[2]
			}
		case "break":
			n, err := nums(key, v, 1, 2)
			if err != nil {
				return spec, err
			}
			spec.Break = &Break{Force: n[0]}
			if len(n) == 2 {
				spec.Break.Torque = n[1]
			}
		default:
			return spec, fmt.Errorf("unknown key %q (want name, to, axis, pivot, limits, motor, spring or break)", key)
		}
	}
	if err := spec.validate(); err != nil {
		return spec, fmt.Errorf("%q: %w", s, err)
	}
	return spec, nil
}

// File is the joints file: a joints list of JointSpec mappings.
type File struct {
	Joints []JointSpec `yaml:"joints"`
}

// ParseJointsFile parses a YAML or JSON document with a joints list of JointSpec mappings, keys as -joint takes them.
func ParseJointsFile(data []byte) ([]JointSpec, error) {
	var doc File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if len(doc.Joints) == 0 {
		return nil, errors.New("no joints")
	}
	for i, s := range doc.Joints {
		if err := s.validate(); err != nil {
			return nil, fmt.Errorf("joints[%d]: %w", i, err)
		}
	}
	return doc.Joints, nil
}
