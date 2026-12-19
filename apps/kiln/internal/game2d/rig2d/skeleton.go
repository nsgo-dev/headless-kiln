package rig2d

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Skeleton is a skeleton file: the bones in canvas pixels from the top left, y down, optionally which bones may move each part, and the roles of bones the procedural clips should not infer from names and the hierarchy.
type Skeleton struct {
	Bones []SkeletonBone          `yaml:"bones"`
	Parts map[string]SkeletonPart `yaml:"parts,omitempty"`
	Roles map[string]string       `yaml:"roles,omitempty"`
}

// SkeletonBone is one bone: its name, its parent's (empty for the one root) and its head and tail.
type SkeletonBone struct {
	Name   string     `yaml:"name"`
	Parent string     `yaml:"parent,omitempty"`
	Head   [2]float64 `yaml:"head,flow"`
	Tail   [2]float64 `yaml:"tail,flow"`
}

// SkeletonPart limits a part: Bones are the only bones that may move it (all when empty), and Bone is its slot's bone (by default the bone carrying most of its weight).
type SkeletonPart struct {
	Bones []string `yaml:"bones,flow,omitempty"`
	Bone  string   `yaml:"bone,omitempty"`
}

// ParseSkeleton parses a skeleton file strictly, rejecting unknown keys; resolve checks it when Build runs.
func ParseSkeleton(data []byte) (*Skeleton, error) {
	var s Skeleton
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("parse skeleton: %w", err)
	}
	if _, err := s.resolve(); err != nil {
		return nil, err
	}
	return &s, nil
}

// resolve checks the bones and orders them parents first, keeping file order otherwise.
func (s *Skeleton) resolve() ([]Bone, error) {
	if s == nil || len(s.Bones) == 0 {
		return nil, errors.New("skeleton has no bones")
	}
	byName := map[string]int{}
	var errs []error
	finite := func(v [2]float64) bool {
		return !math.IsNaN(v[0]+v[1]) && !math.IsInf(v[0]+v[1], 0) && math.Abs(v[0]) <= maxCoord && math.Abs(v[1]) <= maxCoord
	}
	roots := 0
	for i, b := range s.Bones {
		switch {
		case b.Name == "":
			errs = append(errs, fmt.Errorf("bone %d has no name", i+1))
		case byName[b.Name] > 0:
			errs = append(errs, fmt.Errorf("two bones are named %q", b.Name))
		}
		byName[b.Name] = i + 1
		if !finite(b.Head) || !finite(b.Tail) {
			errs = append(errs, fmt.Errorf("bone %q: head and tail must be finite pixels within %d", b.Name, maxCoord))
		} else if math.Hypot(b.Tail[0]-b.Head[0], b.Tail[1]-b.Head[1]) < 0.5 {
			errs = append(errs, fmt.Errorf("bone %q: head and tail must be at least half a pixel apart", b.Name))
		}
		if b.Parent == "" {
			roots++
		}
	}
	if roots != 1 {
		errs = append(errs, fmt.Errorf("skeleton needs exactly one root bone (no parent), got %d", roots))
	}
	for _, b := range s.Bones {
		if b.Parent != "" && byName[b.Parent] == 0 {
			errs = append(errs, fmt.Errorf("bone %q: no parent bone named %q", b.Name, b.Parent))
		}
		if b.Parent == b.Name && b.Name != "" {
			errs = append(errs, fmt.Errorf("bone %q is its own parent", b.Name))
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	// Parents first: repeatedly take, in file order, the bones whose parent is placed.
	placed := map[string]int{}
	var out []Bone
	for len(out) < len(s.Bones) {
		progress := false
		for _, b := range s.Bones {
			if _, ok := placed[b.Name]; ok {
				continue
			}
			parent := -1
			if b.Parent != "" {
				p, ok := placed[b.Parent]
				if !ok {
					continue
				}
				parent = p
			}
			placed[b.Name] = len(out)
			out = append(out, Bone{Name: b.Name, ParentName: b.Parent, Head: Vec(b.Head), Tail: Vec(b.Tail), Parent: parent})
			progress = true
		}
		if !progress {
			return nil, errors.New("skeleton bones form a cycle")
		}
	}
	for name, p := range s.Parts {
		for _, bn := range p.Bones {
			if _, ok := placed[bn]; !ok {
				return nil, fmt.Errorf("skeleton parts %q: no bone named %q", name, bn)
			}
		}
		if _, ok := placed[p.Bone]; p.Bone != "" && !ok {
			return nil, fmt.Errorf("skeleton parts %q: no bone named %q", name, p.Bone)
		}
	}
	for _, bn := range slices.Sorted(maps.Keys(s.Roles)) {
		if _, ok := placed[bn]; !ok {
			return nil, fmt.Errorf("skeleton roles: no bone named %q", bn)
		}
		if role := s.Roles[bn]; !ValidRole(role) {
			return nil, fmt.Errorf("skeleton roles %q: unknown role %q, want one of %s", bn, role, strings.Join(BoneRoles, ", "))
		}
	}
	return out, nil
}

// partBones returns which of bones may move the named part, as a mask, and its slot bone, -1 when the skeleton leaves it to the weights.
func (s *Skeleton) partBones(name string, bones []Bone) ([]bool, int) {
	allowed := make([]bool, len(bones))
	p, ok := s.Parts[name]
	slot := -1
	for i, b := range bones {
		allowed[i] = !ok || len(p.Bones) == 0 || slices.Contains(p.Bones, b.Name)
		if ok && b.Name == p.Bone {
			slot = i
		}
	}
	return allowed, slot
}

// Marshal writes the skeleton file ParseSkeleton reads.
func (s *Skeleton) Marshal() ([]byte, error) { return yaml.Marshal(s) }
