package scene

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// Supported spline interpolation modes for BuildCurveMesh.
const (
	CurveSplineCatmullRom = "catmull-rom"
	CurveSplineBezier     = "bezier"
	CurveSplinePolyline   = "polyline"
	CurveSplineNURBS      = "nurbs"
)

// Supported cross-section bevel profiles for BuildCurveMesh.
const (
	CurveProfileCircle = "circle"
	CurveProfileRect   = "rect"
	CurveProfileRibbon = "ribbon"
	CurveProfileCustom = "custom"
)

// Curve mesh defaults.
const (
	DefaultCurveRadius          = 0.05
	DefaultCurveWidth           = 0.2
	DefaultCurveHeight          = 0.1
	DefaultCurveSegments        = 16
	DefaultCurveProfileSegments = 12
	DefaultCurveRoughness       = 0.6
	DefaultCurveColor           = "#b8b8b8"
	DefaultCurveNURBSOrder      = 4
	MaxCurveNURBSOrder          = 6
)

// CurveControlPoint is one control point along a 3D curve with optional per-point radius multiplier, roll tilt in degrees, cubic Bezier handles and NURBS weight.
type CurveControlPoint struct {
	Pos       [3]float64  `yaml:"pos" json:"pos"`
	Radius    *float64    `yaml:"radius,omitempty" json:"radius,omitempty"`
	Weight    *float64    `yaml:"weight,omitempty" json:"weight,omitempty"`
	TiltDeg   float64     `yaml:"tilt,omitempty" json:"tilt,omitempty"`
	HandleIn  *[3]float64 `yaml:"handleIn,omitempty" json:"handleIn,omitempty"`
	HandleOut *[3]float64 `yaml:"handleOut,omitempty" json:"handleOut,omitempty"`
}

// UnmarshalYAML accepts either a mapping ({pos: [x,y,z], ...}) or a bare [x,y,z] sequence.
func (p *CurveControlPoint) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var pos [3]float64
		if err := value.Decode(&pos); err != nil {
			return err
		}
		p.Pos = pos
		return nil
	}
	type rawPoint CurveControlPoint
	var raw rawPoint
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	if err := enc.Encode(value); err != nil {
		return err
	}
	_ = enc.Close()
	dec := yaml.NewDecoder(&buf)
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	*p = CurveControlPoint(raw)
	return nil
}

// CurveMeshSpec configures a Blender-style Curve-to-Mesh sweep.
type CurveMeshSpec struct {
	Name            string              `yaml:"name,omitempty" json:"name,omitempty"`
	Spline          string              `yaml:"spline,omitempty" json:"spline,omitempty"`
	Profile         string              `yaml:"profile,omitempty" json:"profile,omitempty"`
	Radius          float64             `yaml:"radius,omitempty" json:"radius,omitempty"`
	Width           float64             `yaml:"width,omitempty" json:"width,omitempty"`
	Height          float64             `yaml:"height,omitempty" json:"height,omitempty"`
	Segments        int                 `yaml:"segments,omitempty" json:"segments,omitempty"`
	ProfileSegments int                 `yaml:"profileSegments,omitempty" json:"profileSegments,omitempty"`
	Order           int                 `yaml:"order,omitempty" json:"order,omitempty"`
	Endpoint        bool                `yaml:"endpoint,omitempty" json:"endpoint,omitempty"`
	Taper           *float64            `yaml:"taper,omitempty" json:"taper,omitempty"`
	TaperCurve      [][2]float64        `yaml:"taperCurve,omitempty" json:"taperCurve,omitempty"`
	TwistDeg        float64             `yaml:"twist,omitempty" json:"twist,omitempty"`
	Sag             float64             `yaml:"sag,omitempty" json:"sag,omitempty"`
	Closed          bool                `yaml:"closed,omitempty" json:"closed,omitempty"`
	Caps            *bool               `yaml:"caps,omitempty" json:"caps,omitempty"`
	DoubleSided     *bool               `yaml:"doubleSided,omitempty" json:"doubleSided,omitempty"`
	UVScale         *float64            `yaml:"uvScale,omitempty" json:"uvScale,omitempty"`
	VertexColorT    bool                `yaml:"vertexColorT,omitempty" json:"vertexColorT,omitempty"`
	Color           string              `yaml:"color,omitempty" json:"color,omitempty"`
	Roughness       *float64            `yaml:"roughness,omitempty" json:"roughness,omitempty"`
	Metallic        *float64            `yaml:"metallic,omitempty" json:"metallic,omitempty"`
	ProfileClosed   *bool               `yaml:"profileClosed,omitempty" json:"profileClosed,omitempty"`
	ProfilePoints   [][2]float64        `yaml:"profilePoints,omitempty" json:"profilePoints,omitempty"`
	Points          []CurveControlPoint `yaml:"points" json:"points"`
}

// CurveMeshStats summarizes the generated curve mesh.
type CurveMeshStats struct {
	Spline          string  `json:"spline"`
	Order           int     `json:"order,omitempty"`
	Profile         string  `json:"profile"`
	ControlPoints   int     `json:"controlPoints"`
	SamplePoints    int     `json:"samplePoints"`
	ArcLength       float64 `json:"arcLength"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	Closed          bool    `json:"closed"`
	Caps            bool    `json:"caps"`
	HasTangents     bool    `json:"hasTangents"`
	HasVertexColors bool    `json:"hasVertexColors"`
}

// ParseCurveSpec strictly decodes a *.curve.yaml document into a CurveMeshSpec.
func ParseCurveSpec(data []byte) (CurveMeshSpec, error) {
	var spec CurveMeshSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil {
		return CurveMeshSpec{}, fmt.Errorf("scene: parse curve yaml: %w", err)
	}
	return spec, nil
}

// ParseCurvePointsFlag parses semicolon-separated "x,y,z" control points such as "0,0,0;1,0.5,0;2,0,0".
func ParseCurvePointsFlag(s string) ([]CurveControlPoint, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return nil, errors.New("empty points list")
	}
	parts := strings.Split(raw, ";")
	pts := make([]CurveControlPoint, 0, len(parts))
	for i, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		coords := strings.Split(tok, ",")
		if len(coords) != 3 {
			return nil, fmt.Errorf("point %d (%q): expected x,y,z", i, tok)
		}
		var v [3]float64
		for c := range 3 {
			val, err := strconv.ParseFloat(strings.TrimSpace(coords[c]), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, fmt.Errorf("point %d (%q): invalid coordinate %q", i, tok, coords[c])
			}
			v[c] = val
		}
		pts = append(pts, CurveControlPoint{Pos: v})
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 control points, got %d", len(pts))
	}
	return pts, nil
}

type curveSample struct {
	pos     [3]float64
	radius  float64
	tiltDeg float64
	arcLen  float64
}

type curveFrame struct {
	tangent [3]float64
	right   [3]float64
	up      [3]float64
}

type profileRingVert struct {
	pos         [2]float64
	normal      [2]float64
	u           float64
	connectNext bool
}

type builtProfile struct {
	ring    []profileRingVert
	capPoly [][2]float64
	closed  bool
}

// BuildCurveMesh evaluates a 3D spline with optional catenary sag, constructs rotation-minimizing
// parallel transport (Bishop) frames with twist/tilt and radius taper, sweeps the bevel profile,
// generates seamless arc-length UVs, glTF tangents, and optional vertex colors, and returns a built Scene.
func BuildCurveMesh(spec CurveMeshSpec) (*Scene, CurveMeshStats, error) {
	norm, err := normalizeCurveSpec(spec)
	if err != nil {
		return nil, CurveMeshStats{}, err
	}

	samples, err := sampleCurveSpline(norm)
	if err != nil {
		return nil, CurveMeshStats{}, err
	}

	totalLen := samples[len(samples)-1].arcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, CurveMeshStats{}, errors.New("scene: curve has zero arc length")
	}

	frames := computeBishopFrames(samples, norm.Closed, norm.TwistDeg, totalLen)
	prof, err := buildCurveProfile(norm)
	if err != nil {
		return nil, CurveMeshStats{}, err
	}

	useCaps := *norm.Caps && prof.closed && !norm.Closed
	uvScale := *norm.UVScale
	scaleAt := curveScaleFunc(norm)

	nSamples := len(samples)
	nRing := len(prof.ring)

	estVerts := nSamples * nRing
	estTris := (nSamples - 1) * nRing * 2
	if useCaps && len(prof.capPoly) >= 3 {
		estVerts += 2 * (len(prof.capPoly) + 1)
		estTris += 2 * len(prof.capPoly)
	}

	positions := make([]math3d.Vec3, 0, estVerts)
	normals := make([]math3d.Vec3, 0, estVerts)
	uvs := make([]math3d.Vec2, 0, estVerts)
	indices := make([]uint32, 0, estTris*3)
	var vcolors []math3d.Vec4
	if norm.VertexColorT {
		vcolors = make([]math3d.Vec4, 0, estVerts)
	}

	ringScale := make([]float64, nSamples)
	for i, smp := range samples {
		t := smp.arcLen / totalLen
		scale := smp.radius * scaleAt(t)
		ringScale[i] = scale
		fr := frames[i]
		vCoord := float32(smp.arcLen * uvScale)

		for _, rv := range prof.ring {
			px := smp.pos[0] + (fr.right[0]*rv.pos[0]+fr.up[0]*rv.pos[1])*scale
			py := smp.pos[1] + (fr.right[1]*rv.pos[0]+fr.up[1]*rv.pos[1])*scale
			pz := smp.pos[2] + (fr.right[2]*rv.pos[0]+fr.up[2]*rv.pos[1])*scale

			nx := fr.right[0]*rv.normal[0] + fr.up[0]*rv.normal[1]
			ny := fr.right[1]*rv.normal[0] + fr.up[1]*rv.normal[1]
			nz := fr.right[2]*rv.normal[0] + fr.up[2]*rv.normal[1]
			n3 := cVecNormalize([3]float64{nx, ny, nz})

			positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			normals = append(normals, math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(rv.u), Y: vCoord})
			if norm.VertexColorT {
				vcolors = append(vcolors, math3d.Vec4{X: float32(t), Y: float32(rv.u), Z: 0, W: 1})
			}
		}
	}

	// Stitch quads between consecutive rings.
	// With right-handed frame (R, U, T) where R x U = T and CCW 2D profile,
	// outward normal is (v01 - v00) x (v10 - v00), giving CCW triangles (v00, v01, v11) and (v00, v11, v10).
	for i := 0; i < nSamples-1; i++ {
		base0 := uint32(i * nRing)
		base1 := uint32((i + 1) * nRing)
		for j := 0; j < nRing-1; j++ {
			if !prof.ring[j].connectNext {
				continue
			}
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	// Optional start and end caps for closed profiles on open curves.
	capsAdded := false
	if useCaps && len(prof.capPoly) >= 3 {
		if addCurveCap(&positions, &normals, &uvs, &indices, &vcolors, norm.VertexColorT,
			samples[0].pos, frames[0], ringScale[0], prof.capPoly, 0.0, true) {
			capsAdded = true
		}
		last := nSamples - 1
		if addCurveCap(&positions, &normals, &uvs, &indices, &vcolors, norm.VertexColorT,
			samples[last].pos, frames[last], ringScale[last], prof.capPoly, 1.0, false) {
			capsAdded = true
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if norm.VertexColorT {
		mesh.LinearColors = vcolors
	}
	if err := regeneratePartTangents(&mesh); err != nil {
		return nil, CurveMeshStats{}, fmt.Errorf("scene: curve tangents: %w", err)
	}

	baseColor, err := parseCurveColor(norm.Color)
	if err != nil {
		return nil, CurveMeshStats{}, err
	}
	mat := scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   float32(*norm.Roughness),
		Metallic:    float32(*norm.Metallic),
		DoubleSided: *norm.DoubleSided,
	}

	nodeName := norm.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CurveMeshStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	sc := &Scene{
		Path:          nodeName + ".curve.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: nodeName + "_mat"},
	}
	stats := CurveMeshStats{
		Spline:          norm.Spline,
		Order:           norm.Order,
		Profile:         norm.Profile,
		ControlPoints:   len(norm.Points),
		SamplePoints:    nSamples,
		ArcLength:       round6(totalLen),
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Closed:          norm.Closed,
		Caps:            capsAdded,
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: norm.VertexColorT,
	}
	return sc, stats, nil
}

func normalizeCurveSpec(spec CurveMeshSpec) (CurveMeshSpec, error) {
	if spec.Name == "" {
		spec.Name = "curve"
	}
	if spec.Spline == "" {
		spec.Spline = CurveSplineCatmullRom
	}
	spec.Spline = strings.ToLower(strings.TrimSpace(spec.Spline))
	switch spec.Spline {
	case CurveSplineCatmullRom, CurveSplineBezier, CurveSplinePolyline, CurveSplineNURBS:
	default:
		return spec, fmt.Errorf("scene: unsupported curve spline %q (want catmull-rom, bezier, polyline or nurbs)", spec.Spline)
	}

	if spec.Profile == "" {
		spec.Profile = CurveProfileCircle
	}
	spec.Profile = strings.ToLower(strings.TrimSpace(spec.Profile))
	switch spec.Profile {
	case CurveProfileCircle, CurveProfileRect, CurveProfileRibbon, CurveProfileCustom:
	default:
		return spec, fmt.Errorf("scene: unsupported curve profile %q (want circle, rect, ribbon or custom)", spec.Profile)
	}

	if len(spec.Points) < 2 {
		return spec, fmt.Errorf("scene: curve needs at least 2 control points, got %d", len(spec.Points))
	}
	if spec.Closed && len(spec.Points) < 3 {
		return spec, fmt.Errorf("scene: closed curve needs at least 3 control points, got %d", len(spec.Points))
	}
	for i, pt := range spec.Points {
		for c := range 3 {
			if math.IsNaN(pt.Pos[c]) || math.IsInf(pt.Pos[c], 0) {
				return spec, fmt.Errorf("scene: control point %d has non-finite coordinate", i)
			}
		}
		if pt.Radius != nil && (math.IsNaN(*pt.Radius) || math.IsInf(*pt.Radius, 0) || *pt.Radius < 0) {
			return spec, fmt.Errorf("scene: control point %d radius must be finite and >= 0, got %v", i, *pt.Radius)
		}
		if math.IsNaN(pt.TiltDeg) || math.IsInf(pt.TiltDeg, 0) {
			return spec, fmt.Errorf("scene: control point %d tilt must be finite, got %v", i, pt.TiltDeg)
		}
		if pt.Weight != nil {
			if spec.Spline != CurveSplineNURBS {
				return spec, fmt.Errorf("scene: control point %d weight needs spline nurbs", i)
			}
			if math.IsNaN(*pt.Weight) || math.IsInf(*pt.Weight, 0) || *pt.Weight <= 0 {
				return spec, fmt.Errorf("scene: control point %d weight must be finite and > 0, got %v", i, *pt.Weight)
			}
		}
	}
	if spec.Spline == CurveSplineNURBS {
		if spec.Order == 0 {
			spec.Order = DefaultCurveNURBSOrder
		}
		if spec.Order < 2 || spec.Order > MaxCurveNURBSOrder {
			return spec, fmt.Errorf("scene: nurbs order must be in [2, %d], got %d", MaxCurveNURBSOrder, spec.Order)
		}
		// Like Blender, an order above the point count drops to the point count.
		spec.Order = min(spec.Order, len(spec.Points))
		if spec.Endpoint && spec.Closed {
			return spec, errors.New("scene: nurbs endpoint applies to open curves, not closed ones")
		}
		// Sag droops each span between control points, which a NURBS curve does not pass through.
		if spec.Sag != 0 {
			return spec, errors.New("scene: sag needs a curve through its control points, not nurbs")
		}
	} else {
		if spec.Order != 0 {
			return spec, fmt.Errorf("scene: order needs spline nurbs, got %s", spec.Spline)
		}
		if spec.Endpoint {
			return spec, fmt.Errorf("scene: endpoint needs spline nurbs, got %s", spec.Spline)
		}
	}

	if spec.Radius == 0 {
		spec.Radius = DefaultCurveRadius
	}
	if math.IsNaN(spec.Radius) || math.IsInf(spec.Radius, 0) || spec.Radius <= 0 {
		return spec, fmt.Errorf("scene: curve radius must be positive, got %v", spec.Radius)
	}
	if spec.Width == 0 {
		spec.Width = DefaultCurveWidth
	}
	if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width <= 0 {
		return spec, fmt.Errorf("scene: curve width must be positive, got %v", spec.Width)
	}
	if spec.Height == 0 {
		spec.Height = DefaultCurveHeight
	}
	if math.IsNaN(spec.Height) || math.IsInf(spec.Height, 0) || spec.Height <= 0 {
		return spec, fmt.Errorf("scene: curve height must be positive, got %v", spec.Height)
	}

	if spec.Segments == 0 {
		if spec.Spline == CurveSplinePolyline && spec.Sag == 0 {
			spec.Segments = 1
		} else {
			spec.Segments = DefaultCurveSegments
		}
	}
	if spec.Segments < 1 {
		return spec, fmt.Errorf("scene: curve segments must be >= 1, got %d", spec.Segments)
	}

	if spec.ProfileSegments == 0 {
		spec.ProfileSegments = DefaultCurveProfileSegments
	}
	if spec.Profile == CurveProfileCircle && spec.ProfileSegments < 3 {
		return spec, fmt.Errorf("scene: circle profile-segments must be >= 3, got %d", spec.ProfileSegments)
	}

	if spec.Taper == nil {
		v := 1.0
		spec.Taper = &v
	}
	if math.IsNaN(*spec.Taper) || math.IsInf(*spec.Taper, 0) || *spec.Taper < 0 {
		return spec, fmt.Errorf("scene: curve taper must be finite and >= 0, got %v", *spec.Taper)
	}
	if err := validateTaperCurve(spec.TaperCurve); err != nil {
		return spec, err
	}
	if math.IsNaN(spec.TwistDeg) || math.IsInf(spec.TwistDeg, 0) {
		return spec, fmt.Errorf("scene: curve twist must be finite, got %v", spec.TwistDeg)
	}
	if math.IsNaN(spec.Sag) || math.IsInf(spec.Sag, 0) {
		return spec, fmt.Errorf("scene: curve sag must be finite, got %v", spec.Sag)
	}

	if spec.UVScale == nil {
		v := 1.0
		spec.UVScale = &v
	}
	if math.IsNaN(*spec.UVScale) || math.IsInf(*spec.UVScale, 0) || *spec.UVScale <= 0 {
		return spec, fmt.Errorf("scene: curve uv-scale must be positive, got %v", *spec.UVScale)
	}

	if spec.Caps == nil {
		v := spec.Profile != CurveProfileRibbon
		spec.Caps = &v
	}
	if spec.DoubleSided == nil {
		v := spec.Profile == CurveProfileRibbon
		spec.DoubleSided = &v
	}
	if spec.Color == "" {
		spec.Color = DefaultCurveColor
	}
	if spec.Roughness == nil {
		v := DefaultCurveRoughness
		spec.Roughness = &v
	}
	if math.IsNaN(*spec.Roughness) || math.IsInf(*spec.Roughness, 0) || *spec.Roughness < 0 || *spec.Roughness > 1 {
		return spec, fmt.Errorf("scene: curve roughness must be in [0, 1], got %v", *spec.Roughness)
	}
	if spec.Metallic == nil {
		v := 0.0
		spec.Metallic = &v
	}
	if math.IsNaN(*spec.Metallic) || math.IsInf(*spec.Metallic, 0) || *spec.Metallic < 0 || *spec.Metallic > 1 {
		return spec, fmt.Errorf("scene: curve metallic must be in [0, 1], got %v", *spec.Metallic)
	}

	if spec.Profile == CurveProfileCustom {
		if len(spec.ProfilePoints) < 2 {
			return spec, fmt.Errorf("scene: custom profile requires at least 2 profilePoints, got %d", len(spec.ProfilePoints))
		}
		for i, pp := range spec.ProfilePoints {
			if math.IsNaN(pp[0]) || math.IsInf(pp[0], 0) || math.IsNaN(pp[1]) || math.IsInf(pp[1], 0) {
				return spec, fmt.Errorf("scene: custom profilePoints[%d] must be finite", i)
			}
		}
		if spec.ProfileClosed == nil {
			v := len(spec.ProfilePoints) >= 3
			spec.ProfileClosed = &v
		}
		if *spec.ProfileClosed && len(spec.ProfilePoints) < 3 {
			return spec, errors.New("scene: closed custom profile requires at least 3 profilePoints")
		}
	}
	return spec, nil
}

// CurveSample is one point of an evaluated curve: its position, the control points' radius factor and tilt interpolated, the curve's twist up to it added to the tilt, and its arc length from the start.
type CurveSample struct {
	Pos     [3]float64
	Radius  float64
	TiltDeg float64
	ArcLen  float64
}

// SampleCurve evaluates spec's spline, sag included, into the samples kiln curve sweeps its profile along, so other tools follow the same curve.
func SampleCurve(spec CurveMeshSpec) ([]CurveSample, error) {
	norm, err := normalizeCurveSpec(spec)
	if err != nil {
		return nil, err
	}
	samples, err := sampleCurveSpline(norm)
	if err != nil {
		return nil, err
	}
	total := samples[len(samples)-1].arcLen
	out := make([]CurveSample, len(samples))
	for i, s := range samples {
		tilt := s.tiltDeg
		if total > 0 {
			tilt += norm.TwistDeg * s.arcLen / total
		}
		out[i] = CurveSample{Pos: s.pos, Radius: s.radius, TiltDeg: tilt, ArcLen: s.arcLen}
	}
	return out, nil
}

func pointRadius(p CurveControlPoint) float64 {
	if p.Radius == nil {
		return 1.0
	}
	return *p.Radius
}

func sampleCurveSpline(spec CurveMeshSpec) ([]curveSample, error) {
	if spec.Spline == CurveSplineNURBS {
		samples := sampleNURBSCurve(spec)
		for i := 1; i < len(samples); i++ {
			samples[i].arcLen = samples[i-1].arcLen + cVecDist(samples[i].pos, samples[i-1].pos)
		}
		return samples, nil
	}
	pts := spec.Points
	n := len(pts)
	spans := n - 1
	if spec.Closed {
		spans = n
	}
	segs := spec.Segments
	totalSamples := spans*segs + 1
	samples := make([]curveSample, 0, totalSamples)

	for s := 0; s < spans; s++ {
		i1 := s
		i2 := (s + 1) % n
		p1 := pts[i1]
		p2 := pts[i2]
		spanChord := cVecDist(p1.Pos, p2.Pos)

		// Resolve spline control neighborhood for span s.
		var c0, c3 [3]float64
		var b1, b2 [3]float64
		switch spec.Spline {
		case CurveSplineCatmullRom:
			if spec.Closed {
				c0 = pts[(i1+n-1)%n].Pos
				c3 = pts[(i2+1)%n].Pos
			} else {
				if i1 == 0 {
					c0 = [3]float64{2*p1.Pos[0] - p2.Pos[0], 2*p1.Pos[1] - p2.Pos[1], 2*p1.Pos[2] - p2.Pos[2]}
				} else {
					c0 = pts[i1-1].Pos
				}
				if i2 == n-1 {
					c3 = [3]float64{2*p2.Pos[0] - p1.Pos[0], 2*p2.Pos[1] - p1.Pos[1], 2*p2.Pos[2] - p1.Pos[2]}
				} else {
					c3 = pts[i2+1].Pos
				}
			}
		case CurveSplineBezier:
			b1 = bezierHandleOut(pts, i1, spec.Closed)
			b2 = bezierHandleIn(pts, i2, spec.Closed)
		}

		r1, r2 := pointRadius(p1), pointRadius(p2)
		tilt1, tilt2 := p1.TiltDeg, p2.TiltDeg

		kEnd := segs
		if s == spans-1 {
			kEnd = segs + 1
		}
		for k := 0; k < kEnd; k++ {
			u := float64(k) / float64(segs)
			var pos [3]float64
			switch spec.Spline {
			case CurveSplinePolyline:
				pos = cVecLerp(p1.Pos, p2.Pos, u)
			case CurveSplineCatmullRom:
				pos = evalCentripetalCatmullRom(c0, p1.Pos, p2.Pos, c3, u)
			case CurveSplineBezier:
				pos = evalCubicBezier(p1.Pos, b1, b2, p2.Pos, u)
			}
			if spec.Sag != 0 {
				pos[1] -= catenaryDroop(u, spec.Sag, spanChord)
			}
			samples = append(samples, curveSample{
				pos:     pos,
				radius:  r1 + (r2-r1)*u,
				tiltDeg: tilt1 + (tilt2-tilt1)*u,
			})
		}
	}

	// Compute cumulative arc length.
	for i := 1; i < len(samples); i++ {
		samples[i].arcLen = samples[i-1].arcLen + cVecDist(samples[i].pos, samples[i-1].pos)
	}
	return samples, nil
}

func bezierHandleOut(pts []CurveControlPoint, i int, closed bool) [3]float64 {
	if pts[i].HandleOut != nil {
		return *pts[i].HandleOut
	}
	n := len(pts)
	cur := pts[i].Pos
	next := pts[(i+1)%n].Pos
	if !closed && i == 0 {
		return cVecLerp(cur, next, 1.0/3.0)
	}
	prev := pts[(i+n-1)%n].Pos
	return [3]float64{
		cur[0] + (next[0]-prev[0])/6.0,
		cur[1] + (next[1]-prev[1])/6.0,
		cur[2] + (next[2]-prev[2])/6.0,
	}
}

func bezierHandleIn(pts []CurveControlPoint, i int, closed bool) [3]float64 {
	if pts[i].HandleIn != nil {
		return *pts[i].HandleIn
	}
	n := len(pts)
	cur := pts[i].Pos
	prev := pts[(i+n-1)%n].Pos
	if !closed && i == n-1 {
		return cVecLerp(cur, prev, 1.0/3.0)
	}
	next := pts[(i+1)%n].Pos
	return [3]float64{
		cur[0] - (next[0]-prev[0])/6.0,
		cur[1] - (next[1]-prev[1])/6.0,
		cur[2] - (next[2]-prev[2])/6.0,
	}
}

func evalCubicBezier(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	om := 1.0 - u
	b0 := om * om * om
	b1 := 3 * om * om * u
	b2 := 3 * om * u * u
	b3 := u * u * u
	return [3]float64{
		b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
		b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
		b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
	}
}

func evalCentripetalCatmullRom(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	const minDT = 1e-6
	t0 := 0.0
	t1 := t0 + max(math.Sqrt(cVecDist(p0, p1)), minDT)
	t2 := t1 + max(math.Sqrt(cVecDist(p1, p2)), minDT)
	t3 := t2 + max(math.Sqrt(cVecDist(p2, p3)), minDT)

	t := t1 + u*(t2-t1)
	a1 := cVecLerp(p0, p1, (t-t0)/(t1-t0))
	a2 := cVecLerp(p1, p2, (t-t1)/(t2-t1))
	a3 := cVecLerp(p2, p3, (t-t2)/(t3-t2))
	b1 := cVecLerp(a1, a2, (t-t0)/(t2-t0))
	b2 := cVecLerp(a2, a3, (t-t1)/(t3-t1))
	return cVecLerp(b1, b2, (t-t1)/(t2-t1))
}

// catenaryDroop returns the downward Y droop in metres at span fraction u in [0, 1],
// peaking at exactly sag at u=0.5 and 0 at the endpoints u=0 and u=1.
func catenaryDroop(u, sag, spanLen float64) float64 {
	if sag == 0 || u <= 0 || u >= 1 {
		return 0
	}
	a := 2.0 * math.Asinh(2.0*math.Abs(sag)/max(spanLen, 1e-4))
	if a < 0.5 {
		a = 0.5
	} else if a > 6.0 {
		a = 6.0
	}
	denom := math.Cosh(a) - 1.0
	return sag * (math.Cosh(a) - math.Cosh(a*(2*u-1))) / denom
}

// computeBishopFrames builds rotation-minimizing parallel transport frames along samples,
// distributes holonomy closure twist on closed loops, and applies global twist and per-point tilt.
func computeBishopFrames(samples []curveSample, closed bool, twistDeg, totalLen float64) []curveFrame {
	n := len(samples)
	frames := make([]curveFrame, n)

	// 1. Unit tangents along the curve.
	tangents := make([][3]float64, n)
	if closed && n > 2 {
		m := n - 1 // samples[m] == samples[0]
		for i := range m {
			prev := samples[(i+m-1)%m].pos
			next := samples[(i+1)%m].pos
			d := sVecSub(next, prev)
			if sVecLen(d) < 1e-12 {
				d = sVecSub(next, samples[i].pos)
			}
			tangents[i] = cVecNormalize(d)
		}
		tangents[m] = tangents[0]
	} else {
		for i := range n {
			var d [3]float64
			switch {
			case i == 0:
				d = sVecSub(samples[1].pos, samples[0].pos)
			case i == n-1:
				d = sVecSub(samples[n-1].pos, samples[n-2].pos)
			default:
				d = sVecSub(samples[i+1].pos, samples[i-1].pos)
				if sVecLen(d) < 1e-12 {
					d = sVecSub(samples[i+1].pos, samples[i].pos)
				}
			}
			if sVecLen(d) < 1e-12 && i > 0 {
				tangents[i] = tangents[i-1]
			} else {
				tangents[i] = cVecNormalize(d)
			}
		}
	}

	// 2. Initial right-handed frame (R, U, T) with U aligned toward world +Y when possible.
	t0 := tangents[0]
	refUp := [3]float64{0, 1, 0}
	if math.Abs(cVecDot(t0, refUp)) > 0.99 {
		refUp = [3]float64{1, 0, 0}
	}
	r0 := cVecNormalize(sVecCross(refUp, t0))
	u0 := cVecNormalize(sVecCross(t0, r0))
	frames[0] = curveFrame{tangent: t0, right: r0, up: u0}

	// 3. Parallel transport step by minimal rotation from T[i-1] to T[i].
	for i := 1; i < n; i++ {
		prev := frames[i-1]
		ti := tangents[i]
		ri := parallelTransportVec(prev.right, prev.tangent, ti)
		// Gram-Schmidt re-orthogonalization against ti.
		dotRT := cVecDot(ri, ti)
		ri = cVecNormalize([3]float64{
			ri[0] - dotRT*ti[0],
			ri[1] - dotRT*ti[1],
			ri[2] - dotRT*ti[2],
		})
		ui := cVecNormalize(sVecCross(ti, ri))
		frames[i] = curveFrame{tangent: ti, right: ri, up: ui}
	}

	// 4. Distribute holonomy closure twist for closed loops so frame[n-1] matches frame[0].
	var closureRad float64
	if closed && n > 2 {
		endF := frames[n-1]
		startF := frames[0]
		closureRad = -math.Atan2(cVecDot(endF.right, startF.up), cVecDot(endF.right, startF.right))
	}

	// 5. Apply closure correction, global twist, and per-point tilt around tangent.
	const degToRad = math.Pi / 180.0
	for i := range n {
		t := samples[i].arcLen / totalLen
		angle := closureRad*t + (twistDeg*t+samples[i].tiltDeg)*degToRad
		if math.Abs(angle) > 1e-12 {
			c, s := math.Cos(angle), math.Sin(angle)
			r := frames[i].right
			u := frames[i].up
			frames[i].right = [3]float64{
				c*r[0] + s*u[0],
				c*r[1] + s*u[1],
				c*r[2] + s*u[2],
			}
			frames[i].up = [3]float64{
				-s*r[0] + c*u[0],
				-s*r[1] + c*u[1],
				-s*r[2] + c*u[2],
			}
		}
	}
	return frames
}

func parallelTransportVec(v, tPrev, tCurr [3]float64) [3]float64 {
	axis := sVecCross(tPrev, tCurr)
	sinA := sVecLen(axis)
	if sinA < 1e-10 {
		return v
	}
	cosA := max(-1.0, min(1.0, cVecDot(tPrev, tCurr)))
	k := [3]float64{axis[0] / sinA, axis[1] / sinA, axis[2] / sinA}
	// Rodrigues' rotation formula: v*cosA + (k x v)*sinA + k*(k.v)*(1 - cosA)
	kxv := sVecCross(k, v)
	kdv := cVecDot(k, v) * (1.0 - cosA)
	return [3]float64{
		v[0]*cosA + kxv[0]*sinA + k[0]*kdv,
		v[1]*cosA + kxv[1]*sinA + k[1]*kdv,
		v[2]*cosA + kxv[2]*sinA + k[2]*kdv,
	}
}

func buildCurveProfile(spec CurveMeshSpec) (builtProfile, error) {
	switch spec.Profile {
	case CurveProfileCircle:
		n := spec.ProfileSegments
		r := spec.Radius
		ring := make([]profileRingVert, n+1)
		capPoly := make([][2]float64, n)
		for j := 0; j <= n; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(n)
			c, s := math.Cos(theta), math.Sin(theta)
			pos := [2]float64{r * c, r * s}
			ring[j] = profileRingVert{
				pos:         pos,
				normal:      [2]float64{c, s},
				u:           float64(j) / float64(n),
				connectNext: j < n,
			}
			if j < n {
				capPoly[j] = pos
			}
		}
		return builtProfile{ring: ring, capPoly: capPoly, closed: true}, nil

	case CurveProfileRect:
		hw := spec.Width * 0.5
		hh := spec.Height * 0.5
		perim := 2.0 * (spec.Width + spec.Height)
		u1 := spec.Width / perim
		u2 := (spec.Width + spec.Height) / perim
		u3 := (2*spec.Width + spec.Height) / perim

		// Four sharp-edged faces ordered CCW in (R, U) plane.
		ring := []profileRingVert{
			// Bottom edge (-U)
			{pos: [2]float64{-hw, -hh}, normal: [2]float64{0, -1}, u: 0, connectNext: true},
			{pos: [2]float64{hw, -hh}, normal: [2]float64{0, -1}, u: u1, connectNext: false},
			// Right edge (+R)
			{pos: [2]float64{hw, -hh}, normal: [2]float64{1, 0}, u: u1, connectNext: true},
			{pos: [2]float64{hw, hh}, normal: [2]float64{1, 0}, u: u2, connectNext: false},
			// Top edge (+U)
			{pos: [2]float64{hw, hh}, normal: [2]float64{0, 1}, u: u2, connectNext: true},
			{pos: [2]float64{-hw, hh}, normal: [2]float64{0, 1}, u: u3, connectNext: false},
			// Left edge (-R)
			{pos: [2]float64{-hw, hh}, normal: [2]float64{-1, 0}, u: u3, connectNext: true},
			{pos: [2]float64{-hw, -hh}, normal: [2]float64{-1, 0}, u: 1, connectNext: false},
		}
		capPoly := [][2]float64{
			{-hw, -hh},
			{hw, -hh},
			{hw, hh},
			{-hw, hh},
		}
		return builtProfile{ring: ring, capPoly: capPoly, closed: true}, nil

	case CurveProfileRibbon:
		hw := spec.Width * 0.5
		// Ordering (+hw, 0) -> (-hw, 0) gives dP = -R, so outward normal dP x T = +U (upward).
		ring := []profileRingVert{
			{pos: [2]float64{hw, 0}, normal: [2]float64{0, 1}, u: 0, connectNext: true},
			{pos: [2]float64{-hw, 0}, normal: [2]float64{0, 1}, u: 1, connectNext: false},
		}
		return builtProfile{ring: ring, closed: false}, nil

	case CurveProfileCustom:
		return buildCustomProfile(spec.ProfilePoints, *spec.ProfileClosed)

	default:
		return builtProfile{}, fmt.Errorf("scene: unsupported curve profile %q", spec.Profile)
	}
}

func buildCustomProfile(pts [][2]float64, closed bool) (builtProfile, error) {
	poly := make([][2]float64, len(pts))
	copy(poly, pts)

	if closed {
		// Ensure CCW winding in (R, U) plane so outward normals point away from the interior.
		if signedArea2D(poly) < 0 {
			for i, j := 0, len(poly)-1; i < j; i, j = i+1, j-1 {
				poly[i], poly[j] = poly[j], poly[i]
			}
		}
	}

	n := len(poly)
	edgeCount := n - 1
	if closed {
		edgeCount = n
	}

	edgeNormals := make([][2]float64, edgeCount)
	edgeLens := make([]float64, edgeCount)
	var perim float64
	for i := range edgeCount {
		a := poly[i]
		b := poly[(i+1)%n]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		edgeLens[i] = l
		perim += l
		if l > 1e-12 {
			// Outward normal for CCW edge (dx, dy) is (dy, -dx)/l.
			edgeNormals[i] = [2]float64{dy / l, -dx / l}
		} else {
			edgeNormals[i] = [2]float64{0, 1}
		}
	}
	if perim <= 1e-12 {
		return builtProfile{}, errors.New("scene: custom profile has zero perimeter")
	}

	// Emit per-edge pairs so sharp corners stay crisp and U follows perimeter arc length.
	ring := make([]profileRingVert, 0, edgeCount*2)
	var acc float64
	for i := range edgeCount {
		a := poly[i]
		b := poly[(i+1)%n]
		u0 := acc / perim
		acc += edgeLens[i]
		u1 := acc / perim
		nrm := edgeNormals[i]
		ring = append(ring,
			profileRingVert{pos: a, normal: nrm, u: u0, connectNext: true},
			profileRingVert{pos: b, normal: nrm, u: u1, connectNext: false},
		)
	}

	var capPoly [][2]float64
	if closed {
		capPoly = poly
	}
	return builtProfile{ring: ring, capPoly: capPoly, closed: closed}, nil
}

func signedArea2D(poly [][2]float64) float64 {
	var area float64
	n := len(poly)
	for i := range n {
		a := poly[i]
		b := poly[(i+1)%n]
		area += a[0]*b[1] - b[0]*a[1]
	}
	return 0.5 * area
}

func addCurveCap(
	positions, normals *[]math3d.Vec3,
	uvs *[]math3d.Vec2,
	indices *[]uint32,
	vcolors *[]math3d.Vec4,
	hasVColors bool,
	center3 [3]float64,
	fr curveFrame,
	scale float64,
	poly [][2]float64,
	tNorm float64,
	isStart bool,
) bool {
	if scale <= 1e-7 || len(poly) < 3 {
		return false
	}

	var cx, cy float64
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range poly {
		cx += p[0]
		cy += p[1]
		minX, maxX = min(minX, p[0]), max(maxX, p[0])
		minY, maxY = min(minY, p[1]), max(maxY, p[1])
	}
	cx /= float64(len(poly))
	cy /= float64(len(poly))
	spanX := max(maxX-minX, 1e-9)
	spanY := max(maxY-minY, 1e-9)

	capN := fr.tangent
	if isStart {
		capN = [3]float64{-capN[0], -capN[1], -capN[2]}
	}
	capN32 := math3d.Vec3{X: float32(capN[0]), Y: float32(capN[1]), Z: float32(capN[2])}

	emit := func(px2, py2 float64) uint32 {
		idx := uint32(len(*positions))
		wx := center3[0] + (fr.right[0]*px2+fr.up[0]*py2)*scale
		wy := center3[1] + (fr.right[1]*px2+fr.up[1]*py2)*scale
		wz := center3[2] + (fr.right[2]*px2+fr.up[2]*py2)*scale
		u := (px2 - minX) / spanX
		v := (py2 - minY) / spanY
		*positions = append(*positions, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
		*normals = append(*normals, capN32)
		*uvs = append(*uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		if hasVColors {
			*vcolors = append(*vcolors, math3d.Vec4{X: float32(tNorm), Y: 0.5, Z: 0, W: 1})
		}
		return idx
	}

	centerIdx := emit(cx, cy)
	rimStart := uint32(len(*positions))
	for _, p := range poly {
		emit(p[0], p[1])
	}
	n := uint32(len(poly))
	for k := range n {
		kNext := (k + 1) % n
		if isStart {
			*indices = append(*indices, centerIdx, rimStart+kNext, rimStart+k)
		} else {
			*indices = append(*indices, centerIdx, rimStart+k, rimStart+kNext)
		}
	}
	return true
}

func parseCurveColor(s string) (math3d.Vec4, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(raw, 16, 32)
	if len(raw) != 6 || err != nil {
		return math3d.Vec4{}, fmt.Errorf("scene: curve color must be an sRGB '#rrggbb', got %q", s)
	}
	return math3d.Vec4{
		X: srgbByteToLinear(uint8(v >> 16)),
		Y: srgbByteToLinear(uint8(v >> 8)),
		Z: srgbByteToLinear(uint8(v)),
		W: 1,
	}, nil
}

func cVecDist(a, b [3]float64) float64 {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func cVecLerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func cVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cVecNormalize(v [3]float64) [3]float64 {
	l := sVecLen(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
