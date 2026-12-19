package scenelod

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"go.yaml.in/yaml/v3"
)

// Skin modifier defaults and bounds.
const (
	DefaultSkinMeshResolution = 48
	DefaultSkinMeshBlend      = 0.55
	DefaultSkinMeshRadius     = 0.08
	DefaultSkinMeshColor      = "#b8b3ad"
	DefaultSkinMeshRoughness  = 0.55
	MaxSkinMeshSubdivide      = 3
)

// SkinRadius is a node's cross-section radius: either circular (a single scalar) or elliptical ([rx, ry]).
type SkinRadius struct {
	Rx  float64
	Ry  float64
	Set bool `json:"-" yaml:"-" xml:"-"`
}

// NewSkinRadius constructs a circular SkinRadius of radius r.
func NewSkinRadius(r float64) SkinRadius {
	return SkinRadius{Rx: r, Ry: r, Set: true}
}

// NewSkinRadiusElliptical constructs an elliptical SkinRadius with half-axes (rx, ry).
func NewSkinRadiusElliptical(rx, ry float64) SkinRadius {
	return SkinRadius{Rx: rx, Ry: ry, Set: true}
}

// UnmarshalYAML accepts either a single positive scalar (0.18) or a 2-element sequence ([0.18, 0.10]).
func (r *SkinRadius) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var v float64
		if err := value.Decode(&v); err != nil {
			return fmt.Errorf("radius must be a number or [rx, ry]: %w", err)
		}
		r.Rx, r.Ry, r.Set = v, v, true
		return nil
	case yaml.SequenceNode:
		var vals []float64
		if err := value.Decode(&vals); err != nil {
			return fmt.Errorf("radius sequence must contain numbers: %w", err)
		}
		switch len(vals) {
		case 1:
			r.Rx, r.Ry, r.Set = vals[0], vals[0], true
			return nil
		case 2:
			r.Rx, r.Ry, r.Set = vals[0], vals[1], true
			return nil
		default:
			return fmt.Errorf("radius sequence must have 1 or 2 numbers, got %d", len(vals))
		}
	default:
		return fmt.Errorf("radius must be a number or [rx, ry]")
	}
}

// Max returns the larger half-axis of the cross-section.
func (r SkinRadius) Max() float64 {
	if r.Ry > r.Rx {
		return r.Ry
	}
	return r.Rx
}

// Avg returns the average half-axis of the cross-section.
func (r SkinRadius) Avg() float64 {
	return 0.5 * (r.Rx + r.Ry)
}

// IsElliptical reports whether Rx and Ry differ meaningfully.
func (r SkinRadius) IsElliptical() bool {
	return math.Abs(r.Rx-r.Ry) > 1e-9
}

// SkinNode is one vertex of a Blender-style Skin Modifier graph.
type SkinNode struct {
	ID     string     `yaml:"id"`
	Pos    [3]float64 `yaml:"pos"`
	Radius SkinRadius `yaml:"radius"`
	Root   bool       `yaml:"root,omitempty"`
}

// SkinMeshSpec describes a branching 3D skeleton graph converted into a watertight organic mesh and optional matching armature.
type SkinMeshSpec struct {
	Name       string      `yaml:"name,omitempty"`
	Nodes      []SkinNode  `yaml:"nodes"`
	Edges      [][2]string `yaml:"edges"`
	Resolution int         `yaml:"resolution,omitempty"`
	Blend      *float64    `yaml:"blend,omitempty"`
	Smooth     int         `yaml:"smooth,omitempty"`
	Subdivide  int         `yaml:"subdivide,omitempty"`
	Color      string      `yaml:"color,omitempty"`
	Roughness  *float64    `yaml:"roughness,omitempty"`
	Metallic   *float64    `yaml:"metallic,omitempty"`
	Rig        bool        `yaml:"rig,omitempty"`
	Root       string      `yaml:"root,omitempty"`
}

// ParseSkinMeshSpec strictly decodes a *.skin.yaml document.
func ParseSkinMeshSpec(data []byte) (SkinMeshSpec, error) {
	var spec SkinMeshSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil {
		return SkinMeshSpec{}, fmt.Errorf("skin spec: %w", err)
	}
	return spec, nil
}

// ParseSkinEdgesFlag parses an inline edge-graph string such as
// "0,0,0:0.18 -> 0,1,0:0.12; 0,1,0:0.12 -> -0.6,1.7,0.1:0.05".
// Edges are separated by ';' or '|'; endpoints are separated by '->' or '--'.
// Each endpoint is "x,y,z" optionally followed by ":r" or ":rx,ry".
// Endpoints at the same position (within 1e-5) are welded into one shared graph node.
func ParseSkinEdgesFlag(s string, defaultRadius float64) ([]SkinNode, [][2]string, error) {
	if defaultRadius <= 0 || math.IsNaN(defaultRadius) || math.IsInf(defaultRadius, 0) {
		defaultRadius = DefaultSkinMeshRadius
	}
	raw := strings.TrimSpace(s)
	if raw == "" {
		return nil, nil, errors.New("edges specification is empty")
	}
	// Normalize '|' to ';' for splitting.
	raw = strings.ReplaceAll(raw, "|", ";")
	parts := strings.Split(raw, ";")

	var nodes []SkinNode
	var edges [][2]string
	const weldEps = 1e-5

	addOrWeld := func(pos [3]float64, rad SkinRadius) string {
		for i := range nodes {
			dx := nodes[i].Pos[0] - pos[0]
			dy := nodes[i].Pos[1] - pos[1]
			dz := nodes[i].Pos[2] - pos[2]
			if dx*dx+dy*dy+dz*dz <= weldEps*weldEps {
				if rad.Set && (!nodes[i].Radius.Set || rad.Max() > nodes[i].Radius.Max()) {
					nodes[i].Radius = rad
				}
				return nodes[i].ID
			}
		}
		if !rad.Set {
			rad = NewSkinRadius(defaultRadius)
		}
		id := fmt.Sprintf("n%d", len(nodes))
		nodes = append(nodes, SkinNode{ID: id, Pos: pos, Radius: rad})
		return id
	}

	for ei, item := range parts {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var lhs, rhs string
		var ok bool
		if lhs, rhs, ok = strings.Cut(item, "->"); !ok {
			lhs, rhs, ok = strings.Cut(item, "--")
		}
		if !ok {
			return nil, nil, fmt.Errorf("edge %d (%q): expected 'x,y,z[:r] -> x,y,z[:r]'", ei, item)
		}
		pA, rA, err := parseSkinEndpoint(lhs)
		if err != nil {
			return nil, nil, fmt.Errorf("edge %d start: %w", ei, err)
		}
		pB, rB, err := parseSkinEndpoint(rhs)
		if err != nil {
			return nil, nil, fmt.Errorf("edge %d end: %w", ei, err)
		}
		idA := addOrWeld(pA, rA)
		idB := addOrWeld(pB, rB)
		if idA == idB {
			return nil, nil, fmt.Errorf("edge %d: start and end points are identical", ei)
		}
		edges = append(edges, [2]string{idA, idB})
	}
	if len(edges) == 0 {
		return nil, nil, errors.New("no edges parsed from -edges")
	}
	return nodes, edges, nil
}

func parseSkinEndpoint(s string) ([3]float64, SkinRadius, error) {
	s = strings.TrimSpace(s)
	posPart, radPart, hasRad := strings.Cut(s, ":")
	coords := strings.Split(strings.TrimSpace(posPart), ",")
	if len(coords) != 3 {
		return [3]float64{}, SkinRadius{}, fmt.Errorf("expected x,y,z, got %q", posPart)
	}
	var pos [3]float64
	for i := range 3 {
		v, err := strconv.ParseFloat(strings.TrimSpace(coords[i]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, SkinRadius{}, fmt.Errorf("invalid coordinate %q", coords[i])
		}
		pos[i] = v
	}
	if !hasRad {
		return pos, SkinRadius{}, nil
	}
	rParts := strings.Split(strings.TrimSpace(radPart), ",")
	switch len(rParts) {
	case 1:
		v, err := strconv.ParseFloat(strings.TrimSpace(rParts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [3]float64{}, SkinRadius{}, fmt.Errorf("invalid radius %q", radPart)
		}
		return pos, NewSkinRadius(v), nil
	case 2:
		rx, err1 := strconv.ParseFloat(strings.TrimSpace(rParts[0]), 64)
		ry, err2 := strconv.ParseFloat(strings.TrimSpace(rParts[1]), 64)
		if err1 != nil || err2 != nil || math.IsNaN(rx) || math.IsInf(rx, 0) || math.IsNaN(ry) || math.IsInf(ry, 0) || rx <= 0 || ry <= 0 {
			return [3]float64{}, SkinRadius{}, fmt.Errorf("invalid elliptical radius %q", radPart)
		}
		return pos, NewSkinRadiusElliptical(rx, ry), nil
	default:
		return [3]float64{}, SkinRadius{}, fmt.Errorf("expected :r or :rx,ry, got %q", radPart)
	}
}

type CompiledSkinNode struct {
	Id  string     `json:"-" yaml:"-" xml:"-"`
	Pos [3]float64 `json:"-" yaml:"-" xml:"-"`
	Rad SkinRadius `json:"-" yaml:"-" xml:"-"`
}

type CompiledSkinEdge struct {
	U, V        int `json:"-" yaml:"-" xml:"-"`
	A, b        [3]float64
	T, uAx, vAx [3]float64
	Length      float64    `json:"-" yaml:"-" xml:"-"`
	Ra, Rb      SkinRadius `json:"-" yaml:"-" xml:"-"`
	K           float64    `json:"-" yaml:"-" xml:"-"`
	elliptical  bool
	bCone       float64
	aCone       float64
	enclosed    bool
}

func CompileSkinEdge(u, v int, nu, nv CompiledSkinNode, blend float64) CompiledSkinEdge {
	a, b := nu.Pos, nv.Pos
	d := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	length := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])

	var t, uAx, vAx [3]float64
	if length > 1e-12 {
		t = [3]float64{d[0] / length, d[1] / length, d[2] / length}
	} else {
		t = [3]float64{0, 1, 0}
	}

	// Build deterministic orthonormal frame (uAx, vAx, t) so elliptical [rx, ry]
	// aligns rx with X and ry with Z for vertical Y-axis edges.
	ref := [3]float64{0, 0, 1}
	if math.Abs(t[2]) > 0.99 {
		ref = [3]float64{0, 1, 0}
	}
	dotRT := ref[0]*t[0] + ref[1]*t[1] + ref[2]*t[2]
	vAx = [3]float64{ref[0] - dotRT*t[0], ref[1] - dotRT*t[1], ref[2] - dotRT*t[2]}
	vLen := math.Sqrt(vAx[0]*vAx[0] + vAx[1]*vAx[1] + vAx[2]*vAx[2])
	vAx = [3]float64{vAx[0] / vLen, vAx[1] / vLen, vAx[2] / vLen}
	uAx = [3]float64{
		t[1]*vAx[2] - t[2]*vAx[1],
		t[2]*vAx[0] - t[0]*vAx[2],
		t[0]*vAx[1] - t[1]*vAx[0],
	}

	elliptical := nu.Rad.IsElliptical() || nv.Rad.IsElliptical()
	var bCone, aCone float64
	enclosed := false
	if !elliptical && length > 1e-12 {
		bCone = (nu.Rad.Rx - nv.Rad.Rx) / length
		if math.Abs(bCone) >= 1.0-1e-9 {
			enclosed = true
		} else {
			aCone = math.Sqrt(1.0 - bCone*bCone)
		}
	}

	k := blend * 0.5 * (nu.Rad.Avg() + nv.Rad.Avg())
	return CompiledSkinEdge{
		U:          u,
		V:          v,
		A:          a,
		b:          b,
		T:          t,
		uAx:        uAx,
		vAx:        vAx,
		Length:     length,
		Ra:         nu.Rad,
		Rb:         nv.Rad,
		K:          k,
		elliptical: elliptical,
		bCone:      bCone,
		aCone:      aCone,
		enclosed:   enclosed,
	}
}

func EvalSkinEdgeSDF(p [3]float64, e *CompiledSkinEdge) float64 {
	if e.Length <= 1e-12 {
		r := SkinRadius{Rx: max(e.Ra.Rx, e.Rb.Rx), Ry: max(e.Ra.Ry, e.Rb.Ry), Set: true}
		n := CompiledSkinNode{Pos: e.A, Rad: r}
		return EvalSkinNodeSDF(p, &n)
	}

	pa := [3]float64{p[0] - e.A[0], p[1] - e.A[1], p[2] - e.A[2]}
	y := pa[0]*e.T[0] + pa[1]*e.T[1] + pa[2]*e.T[2]

	if !e.elliptical {
		r1, r2 := e.Ra.Rx, e.Rb.Rx
		if e.enclosed {
			da := math.Sqrt(pa[0]*pa[0]+pa[1]*pa[1]+pa[2]*pa[2]) - r1
			pb := [3]float64{p[0] - e.b[0], p[1] - e.b[1], p[2] - e.b[2]}
			db := math.Sqrt(pb[0]*pb[0]+pb[1]*pb[1]+pb[2]*pb[2]) - r2
			if da < db {
				return da
			}
			return db
		}
		if math.Abs(r1-r2) <= 1e-9 {
			s := scenesculpt.ClampF64(y, 0, e.Length)
			dx := pa[0] - s*e.T[0]
			dy := pa[1] - s*e.T[1]
			dz := pa[2] - s*e.T[2]
			return math.Sqrt(dx*dx+dy*dy+dz*dz) - r1
		}
		// Exact analytical tapered capsule (round cone) SDF.
		pa2 := pa[0]*pa[0] + pa[1]*pa[1] + pa[2]*pa[2]
		x2 := pa2 - y*y
		if x2 < 0 {
			x2 = 0
		}
		x := math.Sqrt(x2)
		k := -x*e.bCone + y*e.aCone
		if k < 0 {
			return math.Sqrt(pa2) - r1
		}
		if k > e.aCone*e.Length {
			yl := y - e.Length
			return math.Sqrt(x2+yl*yl) - r2
		}
		return x*e.aCone + y*e.bCone - r1
	}

	// Elliptical tapered capsule SDF.
	frac := scenesculpt.ClampF64(y/e.Length, 0, 1)
	s := frac * e.Length
	rx := e.Ra.Rx + (e.Rb.Rx-e.Ra.Rx)*frac
	ry := e.Ra.Ry + (e.Rb.Ry-e.Ra.Ry)*frac
	rw := 0.5 * (rx + ry)

	rel := [3]float64{pa[0] - s*e.T[0], pa[1] - s*e.T[1], pa[2] - s*e.T[2]}
	u := rel[0]*e.uAx[0] + rel[1]*e.uAx[1] + rel[2]*e.uAx[2]
	v := rel[0]*e.vAx[0] + rel[1]*e.vAx[1] + rel[2]*e.vAx[2]
	w := y - s
	return evalEllipsoidSDF(u, v, w, rx, ry, rw)
}

func EvalSkinNodeSDF(p [3]float64, n *CompiledSkinNode) float64 {
	dx, dy, dz := p[0]-n.Pos[0], p[1]-n.Pos[1], p[2]-n.Pos[2]
	if !n.Rad.IsElliptical() {
		return math.Sqrt(dx*dx+dy*dy+dz*dz) - n.Rad.Rx
	}
	return evalEllipsoidSDF(dx, dz, dy, n.Rad.Rx, n.Rad.Ry, n.Rad.Avg())
}

func evalEllipsoidSDF(x, y, z, rx, ry, rz float64) float64 {
	qx, qy, qz := x/rx, y/ry, z/rz
	k0 := math.Sqrt(qx*qx + qy*qy + qz*qz)
	if k0 < 1e-12 {
		return -min(rx, min(ry, rz))
	}
	px, py, pz := qx/rx, qy/ry, qz/rz
	k1 := math.Sqrt(px*px + py*py + pz*pz)
	return k0 * (k0 - 1.0) / k1
}

// skinSmin is the quadratic polynomial smooth minimum (IQ smin).
func SkinSmin(a, b, k float64) float64 {
	if k <= 1e-9 {
		if a < b {
			return a
		}
		return b
	}
	h := max(k-math.Abs(a-b), 0.0) / k
	return math.Min(a, b) - h*h*k*0.25
}

func SelectSkinRoot(spec SkinMeshSpec, nodes []CompiledSkinNode, nodeByID map[string]int) (int, error) {
	if r := strings.TrimSpace(spec.Root); r != "" {
		idx, ok := nodeByID[r]
		if !ok {
			return 0, fmt.Errorf("skin mesh: root node %q not found", r)
		}
		return idx, nil
	}
	for i, n := range spec.Nodes {
		if n.Root {
			return i, nil
		}
	}
	if idx, ok := nodeByID["root"]; ok {
		return idx, nil
	}
	return 0, nil
}
