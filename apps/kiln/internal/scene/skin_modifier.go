package scene

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
	set bool
}

// NewSkinRadius constructs a circular SkinRadius of radius r.
func NewSkinRadius(r float64) SkinRadius {
	return SkinRadius{Rx: r, Ry: r, set: true}
}

// NewSkinRadiusElliptical constructs an elliptical SkinRadius with half-axes (rx, ry).
func NewSkinRadiusElliptical(rx, ry float64) SkinRadius {
	return SkinRadius{Rx: rx, Ry: ry, set: true}
}

// UnmarshalYAML accepts either a single positive scalar (0.18) or a 2-element sequence ([0.18, 0.10]).
func (r *SkinRadius) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var v float64
		if err := value.Decode(&v); err != nil {
			return fmt.Errorf("radius must be a number or [rx, ry]: %w", err)
		}
		r.Rx, r.Ry, r.set = v, v, true
		return nil
	case yaml.SequenceNode:
		var vals []float64
		if err := value.Decode(&vals); err != nil {
			return fmt.Errorf("radius sequence must contain numbers: %w", err)
		}
		switch len(vals) {
		case 1:
			r.Rx, r.Ry, r.set = vals[0], vals[0], true
			return nil
		case 2:
			r.Rx, r.Ry, r.set = vals[0], vals[1], true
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

// SkinMeshStats reports the generated mesh and optional armature statistics.
type SkinMeshStats struct {
	Nodes      int              `json:"nodes"`
	Edges      int              `json:"edges"`
	Resolution int              `json:"resolution"`
	Blend      float64          `json:"blend"`
	Smooth     int              `json:"smooth"`
	Subdivide  int              `json:"subdivide"`
	Vertices   int              `json:"vertices"`
	Triangles  int              `json:"triangles"`
	Watertight bool             `json:"watertight"`
	Rigged     bool             `json:"rigged"`
	Root       string           `json:"root,omitempty"`
	Joints     int              `json:"joints,omitempty"`
	Bones      []SculptBoneInfo `json:"bones,omitempty"`
	Bounds     Box              `json:"bounds"`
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
				if rad.set && (!nodes[i].Radius.set || rad.Max() > nodes[i].Radius.Max()) {
					nodes[i].Radius = rad
				}
				return nodes[i].ID
			}
		}
		if !rad.set {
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

type compiledSkinNode struct {
	id  string
	pos [3]float64
	rad SkinRadius
}

type compiledSkinEdge struct {
	u, v        int
	a, b        [3]float64
	t, uAx, vAx [3]float64
	length      float64
	ra, rb      SkinRadius
	k           float64
	elliptical  bool
	bCone       float64
	aCone       float64
	enclosed    bool
}

// BuildSkinMesh converts a branching node/edge graph with per-node radii into a watertight,
// smooth-blended organic triangle mesh wrapped as a *Scene, with optional Taubin smoothing,
// Loop subdivision, and an auto-generated glTF armature + bound skin weights.
func BuildSkinMesh(spec SkinMeshSpec) (*Scene, SkinMeshStats, error) {
	if len(spec.Nodes) == 0 {
		return nil, SkinMeshStats{}, errors.New("skin mesh: at least one node is required")
	}

	res := spec.Resolution
	if res == 0 {
		res = DefaultSkinMeshResolution
	}
	if res < SculptMinResolution || res > SculptMaxResolution {
		return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: resolution must be between %d and %d, got %d", SculptMinResolution, SculptMaxResolution, res)
	}

	blend := DefaultSkinMeshBlend
	if spec.Blend != nil {
		blend = *spec.Blend
	}
	if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0 {
		return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: blend must be finite and >= 0, got %v", blend)
	}
	if spec.Smooth < 0 {
		return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: smooth must be >= 0, got %d", spec.Smooth)
	}
	if spec.Subdivide < 0 || spec.Subdivide > MaxSkinMeshSubdivide {
		return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: subdivide must be between 0 and %d, got %d", MaxSkinMeshSubdivide, spec.Subdivide)
	}

	colorHex := strings.TrimSpace(spec.Color)
	if colorHex == "" {
		colorHex = DefaultSkinMeshColor
	}
	baseColor, err := parseSculptColor("color", colorHex)
	if err != nil {
		return nil, SkinMeshStats{}, err
	}
	roughness, err := sculptUnit("roughness", spec.Roughness, DefaultSkinMeshRoughness)
	if err != nil {
		return nil, SkinMeshStats{}, err
	}
	metallic, err := sculptUnit("metallic", spec.Metallic, 0)
	if err != nil {
		return nil, SkinMeshStats{}, err
	}

	// Validate and compile nodes.
	nodes := make([]compiledSkinNode, len(spec.Nodes))
	nodeByID := make(map[string]int, len(spec.Nodes))
	for i, n := range spec.Nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: id is required", i)
		}
		if _, dup := nodeByID[id]; dup {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: duplicate node id %q", i, id)
		}
		if spec.Rig {
			if strings.ContainsAny(id, "/#") {
				return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: node id %q contains '/' or '#', reserved by glTF node paths", i, id)
			}
			if id == sculptRootName {
				return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d]: node id %q collides with scene root node name", i, id)
			}
		}
		for c := range 3 {
			if math.IsNaN(n.Pos[c]) || math.IsInf(n.Pos[c], 0) {
				return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d] (%q): pos must be finite", i, id)
			}
		}
		rad := n.Radius
		if !rad.set {
			if rad.Rx > 0 || rad.Ry > 0 {
				if rad.Ry == 0 {
					rad.Ry = rad.Rx
				}
				if rad.Rx == 0 {
					rad.Rx = rad.Ry
				}
				rad.set = true
			} else {
				rad = NewSkinRadius(DefaultSkinMeshRadius)
			}
		}
		if math.IsNaN(rad.Rx) || math.IsInf(rad.Rx, 0) || rad.Rx <= 0 ||
			math.IsNaN(rad.Ry) || math.IsInf(rad.Ry, 0) || rad.Ry <= 0 {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: nodes[%d] (%q): radius must be positive and finite, got [%v, %v]", i, id, rad.Rx, rad.Ry)
		}
		nodeByID[id] = i
		nodes[i] = compiledSkinNode{id: id, pos: n.Pos, rad: rad}
	}

	if spec.Rig && len(nodes) > render3d.MaxSkinJoints {
		return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: %d nodes exceeds maximum %d skin joints", len(nodes), render3d.MaxSkinJoints)
	}

	// Validate and compile edges.
	degree := make([]int, len(nodes))
	edges := make([]compiledSkinEdge, 0, len(spec.Edges))
	maxK := 0.0
	for i, e := range spec.Edges {
		uID, vID := strings.TrimSpace(e[0]), strings.TrimSpace(e[1])
		u, okU := nodeByID[uID]
		if !okU {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: edges[%d]: unknown node %q", i, e[0])
		}
		v, okV := nodeByID[vID]
		if !okV {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: edges[%d]: unknown node %q", i, e[1])
		}
		if u == v {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: edges[%d]: self-loop on node %q", i, uID)
		}
		degree[u]++
		degree[v]++
		ce := compileSkinEdge(u, v, nodes[u], nodes[v], blend)
		if ce.k > maxK {
			maxK = ce.k
		}
		edges = append(edges, ce)
	}

	var isolated []compiledSkinNode
	for i, n := range nodes {
		if degree[i] == 0 {
			isolated = append(isolated, n)
		}
	}

	// Compute padded bounding box covering every node radius plus smooth-union swelling.
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	maxRad := 0.0
	for _, n := range nodes {
		r := n.rad.Max()
		if r > maxRad {
			maxRad = r
		}
		for c := range 3 {
			if n.pos[c]-r < lo[c] {
				lo[c] = n.pos[c] - r
			}
			if n.pos[c]+r > hi[c] {
				hi[c] = n.pos[c] + r
			}
		}
	}
	// Polynomial smin swells the union by at most 0.25*k per fold; add generous padding.
	pad := maxK*0.6 + maxRad*0.15 + 1e-3
	for c := range 3 {
		lo[c] -= pad
		hi[c] += pad
	}

	sdf := func(x, y, z float64) float64 {
		p := [3]float64{x, y, z}
		d := math.Inf(1)
		for i := range edges {
			de := evalSkinEdgeSDF(p, &edges[i])
			if i == 0 {
				d = de
			} else {
				d = skinSmin(d, de, edges[i].k)
			}
		}
		for i := range isolated {
			dn := evalSkinNodeSDF(p, &isolated[i])
			if math.IsInf(d, 1) {
				d = dn
			} else {
				d = skinSmin(d, dn, blend*isolated[i].rad.Avg())
			}
		}
		return d
	}

	mesh, err := PolygonizeSDF(lo, hi, res, sdf)
	if err != nil {
		return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: polygonize: %w", err)
	}

	if spec.Smooth > 0 {
		mesh = taubinSmoothMesh(mesh, spec.Smooth, false)
	}
	if spec.Subdivide > 0 {
		sm, err := mesh.Subdivide(spec.Subdivide)
		if err != nil {
			return nil, SkinMeshStats{}, fmt.Errorf("skin mesh: subdivide: %w", err)
		}
		mesh = sm
	}

	boundary, nonManifold := countOpenEdges(mesh.Indices)
	watertight := boundary == 0 && nonManifold == 0

	meshName := strings.TrimSpace(spec.Name)
	if meshName == "" {
		meshName = "skinmesh"
	}
	// Ensure the mesh node name never collides with a joint node name when rigged.
	if spec.Rig {
		if _, collides := nodeByID[meshName]; collides || meshName == sculptRootName {
			meshName = meshName + "_mesh"
			for {
				if _, c2 := nodeByID[meshName]; !c2 && meshName != sculptRootName {
					break
				}
				meshName += "_mesh"
			}
		}
	}

	mat := scenemodel.Material{
		BaseColor: baseColor,
		Roughness: roughness,
		Metallic:  metallic,
	}
	sc := WrapSculptAsScene(meshName, []scenemodel.Part{{Mesh: mesh, Material: mat}})
	sc.Path = meshName + ".skin.yaml"

	bounds := mesh.Bounds()
	stats := SkinMeshStats{
		Nodes:      len(nodes),
		Edges:      len(edges),
		Resolution: res,
		Blend:      blend,
		Smooth:     spec.Smooth,
		Subdivide:  spec.Subdivide,
		Vertices:   len(mesh.Positions),
		Triangles:  len(mesh.Indices) / 3,
		Watertight: watertight,
		Bounds: Box{
			Min: Vec{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)},
			Max: Vec{float64(bounds.Max.X), float64(bounds.Max.Y), float64(bounds.Max.Z)},
		},
	}

	if spec.Rig {
		rootIdx, err := selectSkinRoot(spec, nodes, nodeByID)
		if err != nil {
			return nil, SkinMeshStats{}, err
		}
		bonesInfo, err := attachSkinMeshRig(sc, nodes, edges, rootIdx)
		if err != nil {
			return nil, SkinMeshStats{}, err
		}
		stats.Rigged = true
		stats.Root = nodes[rootIdx].id
		stats.Joints = len(bonesInfo)
		stats.Bones = bonesInfo
	}

	return sc, stats, nil
}

func compileSkinEdge(u, v int, nu, nv compiledSkinNode, blend float64) compiledSkinEdge {
	a, b := nu.pos, nv.pos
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

	elliptical := nu.rad.IsElliptical() || nv.rad.IsElliptical()
	var bCone, aCone float64
	enclosed := false
	if !elliptical && length > 1e-12 {
		bCone = (nu.rad.Rx - nv.rad.Rx) / length
		if math.Abs(bCone) >= 1.0-1e-9 {
			enclosed = true
		} else {
			aCone = math.Sqrt(1.0 - bCone*bCone)
		}
	}

	k := blend * 0.5 * (nu.rad.Avg() + nv.rad.Avg())
	return compiledSkinEdge{
		u:          u,
		v:          v,
		a:          a,
		b:          b,
		t:          t,
		uAx:        uAx,
		vAx:        vAx,
		length:     length,
		ra:         nu.rad,
		rb:         nv.rad,
		k:          k,
		elliptical: elliptical,
		bCone:      bCone,
		aCone:      aCone,
		enclosed:   enclosed,
	}
}

func evalSkinEdgeSDF(p [3]float64, e *compiledSkinEdge) float64 {
	if e.length <= 1e-12 {
		r := SkinRadius{Rx: max(e.ra.Rx, e.rb.Rx), Ry: max(e.ra.Ry, e.rb.Ry), set: true}
		n := compiledSkinNode{pos: e.a, rad: r}
		return evalSkinNodeSDF(p, &n)
	}

	pa := [3]float64{p[0] - e.a[0], p[1] - e.a[1], p[2] - e.a[2]}
	y := pa[0]*e.t[0] + pa[1]*e.t[1] + pa[2]*e.t[2]

	if !e.elliptical {
		r1, r2 := e.ra.Rx, e.rb.Rx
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
			s := clampF64(y, 0, e.length)
			dx := pa[0] - s*e.t[0]
			dy := pa[1] - s*e.t[1]
			dz := pa[2] - s*e.t[2]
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
		if k > e.aCone*e.length {
			yl := y - e.length
			return math.Sqrt(x2+yl*yl) - r2
		}
		return x*e.aCone + y*e.bCone - r1
	}

	// Elliptical tapered capsule SDF.
	frac := clampF64(y/e.length, 0, 1)
	s := frac * e.length
	rx := e.ra.Rx + (e.rb.Rx-e.ra.Rx)*frac
	ry := e.ra.Ry + (e.rb.Ry-e.ra.Ry)*frac
	rw := 0.5 * (rx + ry)

	rel := [3]float64{pa[0] - s*e.t[0], pa[1] - s*e.t[1], pa[2] - s*e.t[2]}
	u := rel[0]*e.uAx[0] + rel[1]*e.uAx[1] + rel[2]*e.uAx[2]
	v := rel[0]*e.vAx[0] + rel[1]*e.vAx[1] + rel[2]*e.vAx[2]
	w := y - s
	return evalEllipsoidSDF(u, v, w, rx, ry, rw)
}

func evalSkinNodeSDF(p [3]float64, n *compiledSkinNode) float64 {
	dx, dy, dz := p[0]-n.pos[0], p[1]-n.pos[1], p[2]-n.pos[2]
	if !n.rad.IsElliptical() {
		return math.Sqrt(dx*dx+dy*dy+dz*dz) - n.rad.Rx
	}
	return evalEllipsoidSDF(dx, dz, dy, n.rad.Rx, n.rad.Ry, n.rad.Avg())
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
func skinSmin(a, b, k float64) float64 {
	if k <= 1e-9 {
		if a < b {
			return a
		}
		return b
	}
	h := max(k-math.Abs(a-b), 0.0) / k
	return math.Min(a, b) - h*h*k*0.25
}

func selectSkinRoot(spec SkinMeshSpec, nodes []compiledSkinNode, nodeByID map[string]int) (int, error) {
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

// attachSkinMeshRig builds a BFS-ordered glTF armature rooted at rootIdx under sc's root node
// and binds per-vertex skin weights smoothly along every edge of the graph.
func attachSkinMeshRig(sc *Scene, nodes []compiledSkinNode, edges []compiledSkinEdge, rootIdx int) ([]SculptBoneInfo, error) {
	nNodes := len(nodes)
	adj := make([][]int, nNodes)
	for _, e := range edges {
		adj[e.u] = append(adj[e.u], e.v)
		adj[e.v] = append(adj[e.v], e.u)
	}

	// BFS spanning forest starting at rootIdx, then any remaining disconnected components in declaration order.
	visited := make([]bool, nNodes)
	bfsOrder := make([]int, 0, nNodes)
	nodeToJoint := make([]int, nNodes)
	for i := range nodeToJoint {
		nodeToJoint[i] = -1
	}
	jointParent := make([]int, nNodes)
	children := make([][]int, nNodes) // indexed by joint index

	runBFS := func(start int) {
		queue := []int{start}
		visited[start] = true
		jStart := len(bfsOrder)
		bfsOrder = append(bfsOrder, start)
		nodeToJoint[start] = jStart
		jointParent[jStart] = -1

		for len(queue) > 0 {
			u := queue[0]
			queue = queue[1:]
			ju := nodeToJoint[u]
			for _, v := range adj[u] {
				if visited[v] {
					continue
				}
				visited[v] = true
				jv := len(bfsOrder)
				bfsOrder = append(bfsOrder, v)
				nodeToJoint[v] = jv
				jointParent[jv] = ju
				children[ju] = append(children[ju], jv)
				queue = append(queue, v)
			}
		}
	}

	runBFS(rootIdx)
	for i := range nNodes {
		if !visited[i] {
			runBFS(i)
		}
	}

	b := sc.Built
	d := b.Drawables[0]
	sceneRoot := b.Layers[sculptRootName]

	joints := make([]*scene3d.Node, nNodes)
	world := make([]math3d.Vec3, nNodes)
	rest := make([]math3d.Quat, nNodes)

	for ji, ni := range bfsOrder {
		world[ji] = vec3f(nodes[ni].pos)
		var dir math3d.Vec3
		if len(children[ji]) > 0 {
			var sum math3d.Vec3
			for _, cj := range children[ji] {
				sum = sum.Add(vec3f(nodes[bfsOrder[cj]].pos))
			}
			avgChild := sum.Scale(1.0 / float32(len(children[ji])))
			dir = avgChild.Sub(world[ji])
		} else if p := jointParent[ji]; p >= 0 {
			dir = world[ji].Sub(world[p])
		}
		if dir.Len() > 1e-5 {
			rest[ji] = boneRestRotation(dir)
		} else {
			rest[ji] = math3d.QuatIdentity()
		}

		jn := scene3d.NewNode(nodes[ni].id)
		parentNode, localPos, localRot := sceneRoot, world[ji], rest[ji]
		if p := jointParent[ji]; p >= 0 {
			inv := rest[p].Conj()
			parentNode = joints[p]
			localPos = inv.RotateVec3(world[ji].Sub(world[p]))
			localRot = inv.Mul(rest[ji]).Norm()
		}
		jn.SetPosition(localPos)
		jn.SetRotation(localRot)
		if err := parentNode.AddChild(jn); err != nil {
			return nil, fmt.Errorf("skin mesh rig: add joint %q: %w", nodes[ni].id, err)
		}
		joints[ji] = jn
	}

	ibm := make([]math3d.Mat4, nNodes)
	for i, j := range joints {
		m, ok := j.WorldMatrix().Inverse()
		if !ok {
			return nil, fmt.Errorf("skin mesh rig: joint %q rest matrix is not invertible", j.Name)
		}
		ibm[i] = m
	}

	skin := &scenemodel.Skin{Name: d.Object, Joints: joints, InverseBind: ibm}
	d.Skin = skin
	b.Skins = append(b.Skins, skin)

	bonesInfo := make([]SculptBoneInfo, nNodes)
	for ji, ni := range bfsOrder {
		bonesInfo[ji].Name = nodes[ni].id
		if p := jointParent[ji]; p >= 0 {
			bonesInfo[ji].Parent = nodes[bfsOrder[p]].id
		}
	}

	// Precompute isolated node indices for weight fallback.
	var isolatedJoints []int
	for ni := range nodes {
		if len(adj[ni]) == 0 {
			isolatedJoints = append(isolatedJoints, nodeToJoint[ni])
		}
	}

	// Bind per-vertex skin weights smoothly along edges and nodes.
	jointW := make([]float64, nNodes)
	for pi := range d.Parts {
		part := &d.Parts[pi]
		nVerts := len(part.Mesh.Positions)
		ps := &scenemodel.PartSkin{
			Joints:  make([][4]uint16, nVerts),
			Weights: make([]math3d.Vec4, nVerts),
		}
		for vi, vp := range part.Mesh.Positions {
			p := [3]float64{float64(vp.X), float64(vp.Y), float64(vp.Z)}
			clear(jointW)

			for ei := range edges {
				e := &edges[ei]
				ju, jv := nodeToJoint[e.u], nodeToJoint[e.v]
				pa := [3]float64{p[0] - e.a[0], p[1] - e.a[1], p[2] - e.a[2]}
				var frac float64
				if e.length > 1e-12 {
					y := pa[0]*e.t[0] + pa[1]*e.t[1] + pa[2]*e.t[2]
					frac = clampF64(y/e.length, 0, 1)
				}
				s := frac * e.length
				dx := pa[0] - s*e.t[0]
				dy := pa[1] - s*e.t[1]
				dz := pa[2] - s*e.t[2]
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				r := e.ra.Avg() + (e.rb.Avg()-e.ra.Avg())*frac
				if r < 1e-4 {
					r = 1e-4
				}
				dn := dist / r
				h := 0.0
				if dn < 2.5 {
					u := dn / 2.5
					h = (1 - u) * (1 - u) * (1 + 2*u)
				}
				wEdge := (h + envelopeFloor) / (dn*dn + 1e-6)
				// Smoothstep blend along the edge from parent/start joint to child/end joint.
				blendT := frac * frac * (3.0 - 2.0*frac)
				jointW[ju] += wEdge * (1.0 - blendT)
				jointW[jv] += wEdge * blendT
			}

			for _, ji := range isolatedJoints {
				ni := bfsOrder[ji]
				dx := p[0] - nodes[ni].pos[0]
				dy := p[1] - nodes[ni].pos[1]
				dz := p[2] - nodes[ni].pos[2]
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				r := max(nodes[ni].rad.Avg(), 1e-4)
				dn := dist / r
				jointW[ji] += (1.0 + envelopeFloor) / (dn*dn + 1e-6)
			}

			var idx [4]uint16
			var top [4]float64
			for ji, w := range jointW {
				insertTop4(&idx, &top, uint16(ji), w)
			}
			if !(top[0] > 0) {
				ps.Joints[vi] = [4]uint16{0, 0, 0, 0}
				ps.Weights[vi] = math3d.Vec4{X: 1}
				bonesInfo[0].InfluencedVertices++
				continue
			}
			scale := 1.0 / top[0]
			nw := render3d.NormalizeSkinWeights(math3d.Vec4{
				X: float32(top[0] * scale),
				Y: float32(top[1] * scale),
				Z: float32(top[2] * scale),
				W: float32(top[3] * scale),
			})
			ps.Joints[vi] = idx
			ps.Weights[vi] = nw
			for k, wk := range [4]float32{nw.X, nw.Y, nw.Z, nw.W} {
				if wk > 0 {
					bonesInfo[idx[k]].InfluencedVertices++
				}
			}
		}
		part.Skin = ps
	}

	return bonesInfo, nil
}
