package authorsolidify

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PivotOrigin selects which reference point of a mesh is moved to the world origin (0, 0, 0).
type PivotOrigin string

const (
	PivotOriginBottomCenter PivotOrigin = "bottom-center"
	PivotOriginCenter       PivotOrigin = "center"
	PivotOriginCentroid     PivotOrigin = "centroid"
	PivotOriginTopCenter    PivotOrigin = "top-center"
	PivotOriginFrontBottom  PivotOrigin = "front-bottom"
	PivotOriginBackBottom   PivotOrigin = "back-bottom"
	PivotOriginMinCorner    PivotOrigin = "min-corner"
	PivotOriginMaxCorner    PivotOrigin = "max-corner"
	PivotOriginKeep         PivotOrigin = "keep"
	PivotOriginCursor       PivotOrigin = "cursor"
)

// ParsePivotOrigin parses a -origin value into a canonical PivotOrigin.
// Empty string defaults to PivotOriginBottomCenter. Legacy aliases bounds-center and mass-center are accepted.
func ParsePivotOrigin(s string) (PivotOrigin, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(PivotOriginBottomCenter):
		return PivotOriginBottomCenter, nil
	case string(PivotOriginCenter), "bounds-center":
		return PivotOriginCenter, nil
	case string(PivotOriginCentroid), "mass-center":
		return PivotOriginCentroid, nil
	case string(PivotOriginTopCenter):
		return PivotOriginTopCenter, nil
	case string(PivotOriginFrontBottom):
		return PivotOriginFrontBottom, nil
	case string(PivotOriginBackBottom):
		return PivotOriginBackBottom, nil
	case string(PivotOriginMinCorner):
		return PivotOriginMinCorner, nil
	case string(PivotOriginMaxCorner):
		return PivotOriginMaxCorner, nil
	case string(PivotOriginKeep):
		return PivotOriginKeep, nil
	case string(PivotOriginCursor):
		return PivotOriginCursor, nil
	default:
		return "", fmt.Errorf("want bottom-center, center, centroid, top-center, front-bottom, back-bottom, min-corner, max-corner, keep or cursor, got %q", s)
	}
}

// PivotOriginY overrides the height of the -origin point: the bottom, middle or top of the bounds, or the current height.
type PivotOriginY string

const (
	PivotOriginYFromOrigin PivotOriginY = ""
	PivotOriginYBottom     PivotOriginY = "bottom"
	PivotOriginYCenter     PivotOriginY = "center"
	PivotOriginYTop        PivotOriginY = "top"
	PivotOriginYKeep       PivotOriginY = "keep"
)

// ParsePivotOriginY parses a -origin-y value; empty keeps the height -origin gives.
func ParsePivotOriginY(s string) (PivotOriginY, error) {
	switch v := PivotOriginY(strings.ToLower(strings.TrimSpace(s))); v {
	case PivotOriginYFromOrigin, PivotOriginYBottom, PivotOriginYCenter, PivotOriginYTop, PivotOriginYKeep:
		return v, nil
	default:
		return "", fmt.Errorf("want bottom, center, top or keep, got %q", s)
	}
}

// PivotAbout is the point that PivotOptions' scales and rotations keep in place under PivotOriginKeep.
type PivotAbout string

const (
	PivotAboutOrigin       PivotAbout = "origin"
	PivotAboutCenter       PivotAbout = "center"
	PivotAboutBottomCenter PivotAbout = "bottom-center"
)

// ParsePivotAbout parses an -about value; empty is the origin.
func ParsePivotAbout(s string) (PivotAbout, error) {
	switch v := PivotAbout(strings.ToLower(strings.TrimSpace(s))); v {
	case "":
		return PivotAboutOrigin, nil
	case PivotAboutOrigin, PivotAboutCenter, PivotAboutBottomCenter:
		return v, nil
	default:
		return "", fmt.Errorf("want origin, center or bottom-center, got %q", s)
	}
}

// PivotFitAxis selects the extent -fit-size matches.
type PivotFitAxis string

const (
	PivotFitAxisMax PivotFitAxis = "max"
	PivotFitAxisX   PivotFitAxis = "x"
	PivotFitAxisY   PivotFitAxis = "y"
	PivotFitAxisZ   PivotFitAxis = "z"
)

// ParsePivotFitAxis parses a -fit-axis value; empty is the longest axis.
func ParsePivotFitAxis(s string) (PivotFitAxis, error) {
	switch v := PivotFitAxis(strings.ToLower(strings.TrimSpace(s))); v {
	case "":
		return PivotFitAxisMax, nil
	case PivotFitAxisMax, PivotFitAxisX, PivotFitAxisY, PivotFitAxisZ:
		return v, nil
	default:
		return "", fmt.Errorf("want max, x, y or z, got %q", s)
	}
}

// PivotUnits selects a unit-conversion scale multiplier into glTF metres, one of authorcore.UnitPresets.
type PivotUnits string

// PivotUnitsNone keeps the model's units.
const PivotUnitsNone PivotUnits = "none"

// ParsePivotUnits parses a -units value into a canonical PivotUnits and its metre multiplier.
func ParsePivotUnits(s string) (PivotUnits, float64, error) {
	name, factor, err := authorcore.ParseUnitPreset(s)
	return PivotUnits(name), factor, err
}

// PivotOptions configures PivotBuilt and PivotMesh (Blender Set Origin + Apply Transforms + Game-Engine Axis/Scale Normalization).
type PivotOptions struct {
	// Origin selects which reference point is moved to world (0, 0, 0). Empty defaults to bottom-center.
	Origin PivotOrigin
	// Scale is an explicit uniform scale multiplier (> 0; 0 defaults to 1.0).
	Scale float64
	// FitHeight, when > 0, scales the mesh uniformly so its total Y height equals FitHeight metres.
	FitHeight float64
	// FitSize, when > 0, scales the mesh uniformly so its FitAxis extent equals FitSize metres; it cannot be combined with FitHeight.
	FitSize float64
	// FitAxis is the extent FitSize matches: max (the longest, default), x, y or z.
	FitAxis PivotFitAxis
	// FitBox, when set (three sizes > 0), scales the mesh uniformly to the largest size that fits inside a box of X, Y and Z metres; it cannot be combined with FitHeight or FitSize.
	FitBox [3]float64
	// Stretch, valid only with FitBox, scales each axis on its own so the mesh fills the box.
	Stretch bool
	// Units applies a standard unit conversion of authorcore.UnitPresets.
	Units PivotUnits
	// RotateYDeg rotates the mesh around the Y axis in degrees (e.g. 180 to flip -Z/+Z forward).
	RotateYDeg float64
	// AxisConvert turns or mirrors the model by one of authorcore.AxisConvertPresets before RotateYDeg, such as z-up-to-y-up for raw Z-up coordinates; empty is none.
	AxisConvert string
	// AxisScale scales each axis by its own factor after AxisConvert, before the rotations; a negative factor mirrors and all zero is 1,1,1.
	AxisScale [3]float64
	// RotateDeg turns the mesh about X, then Y, then Z in degrees after AxisScale, before RotateYDeg.
	RotateDeg [3]float64
	// About is the point the scales and rotations keep in place when Origin is PivotOriginKeep: origin (the default), or the center or bottom-center of the bounds before them.
	About PivotAbout
	// Offset is an optional explicit translation applied after -origin.
	Offset [3]float64
	// Cursor is the world-space point moved to (0, 0, 0) when Origin is PivotOriginCursor.
	Cursor [3]float64
	// OriginY, when set, replaces the height of the Origin point: bottom, center or top of the bounds, or keep for the current height.
	OriginY PivotOriginY
	// SnapGrid, when > 0, quantizes vertex coordinates to the nearest multiple of SnapGrid metres and recomputes normals.
	SnapGrid float64
}

// DefaultPivotOptions returns default game-engine pivot normalization options.
func DefaultPivotOptions() PivotOptions {
	return PivotOptions{
		Origin: PivotOriginBottomCenter,
		Scale:  1.0,
		Units:  PivotUnitsNone,
	}
}

func (o *PivotOptions) Normalize() (float64, error) {
	origin, err := ParsePivotOrigin(string(o.Origin))
	if err != nil {
		return 0, fmt.Errorf("pivot: invalid origin: %w", err)
	}
	o.Origin = origin

	units, unitScale, err := ParsePivotUnits(string(o.Units))
	if err != nil {
		return 0, fmt.Errorf("pivot: invalid units: %w", err)
	}
	o.Units = units

	axis, _, err := authorcore.ParseAxisConvert(o.AxisConvert)
	if err != nil {
		return 0, fmt.Errorf("pivot: invalid %w", err)
	}
	o.AxisConvert = axis

	if math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) || o.Scale < 0 {
		return 0, fmt.Errorf("pivot: scale must be > 0, got %v", o.Scale)
	}
	if o.Scale == 0 {
		o.Scale = 1.0
	}
	if math.IsNaN(o.FitHeight) || math.IsInf(o.FitHeight, 0) || o.FitHeight < 0 {
		return 0, fmt.Errorf("pivot: fit-height must be >= 0, got %v", o.FitHeight)
	}
	if math.IsNaN(o.FitSize) || math.IsInf(o.FitSize, 0) || o.FitSize < 0 {
		return 0, fmt.Errorf("pivot: fit-size must be >= 0, got %v", o.FitSize)
	}
	if o.FitSize > 0 && o.FitHeight > 0 {
		return 0, errors.New("pivot: fit-size and fit-height cannot be combined")
	}
	if o.FitBox != ([3]float64{}) {
		for i, c := range o.FitBox {
			if math.IsNaN(c) || math.IsInf(c, 0) || c <= 0 {
				return 0, fmt.Errorf("pivot: fit-box component %d must be finite and > 0, got %v", i+1, c)
			}
		}
		if o.FitSize > 0 || o.FitHeight > 0 {
			return 0, errors.New("pivot: fit-box cannot be combined with fit-size or fit-height")
		}
	} else if o.Stretch {
		return 0, errors.New("pivot: stretch requires fit-box")
	}
	fitAxis, err := ParsePivotFitAxis(string(o.FitAxis))
	if err != nil {
		return 0, fmt.Errorf("pivot: invalid fit-axis: %w", err)
	}
	o.FitAxis = fitAxis
	originY, err := ParsePivotOriginY(string(o.OriginY))
	if err != nil {
		return 0, fmt.Errorf("pivot: invalid origin-y: %w", err)
	}
	o.OriginY = originY
	if math.IsNaN(o.RotateYDeg) || math.IsInf(o.RotateYDeg, 0) {
		return 0, fmt.Errorf("pivot: rotate-y must be finite, got %v", o.RotateYDeg)
	}
	if o.AxisScale == ([3]float64{}) {
		o.AxisScale = [3]float64{1, 1, 1}
	}
	for i := range 3 {
		if c := o.AxisScale[i]; math.IsNaN(c) || math.IsInf(c, 0) || c == 0 {
			return 0, fmt.Errorf("pivot: scale component %d must be finite and not 0, got %v", i+1, c)
		}
		if c := o.RotateDeg[i]; math.IsNaN(c) || math.IsInf(c, 0) {
			return 0, fmt.Errorf("pivot: rotate component %d must be finite, got %v", i+1, c)
		}
	}
	about, err := ParsePivotAbout(string(o.About))
	if err != nil {
		return 0, fmt.Errorf("pivot: invalid about: %w", err)
	}
	if about != PivotAboutOrigin && origin != PivotOriginKeep {
		return 0, fmt.Errorf("pivot: about %s needs the origin kept, not moved to %s", about, origin)
	}
	o.About = about
	for i, c := range o.Offset {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return 0, fmt.Errorf("pivot: offset component %d must be finite, got %v", i+1, c)
		}
	}
	for i, c := range o.Cursor {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return 0, fmt.Errorf("pivot: cursor component %d must be finite, got %v", i+1, c)
		}
	}
	if math.IsNaN(o.SnapGrid) || math.IsInf(o.SnapGrid, 0) || o.SnapGrid < 0 {
		return 0, fmt.Errorf("pivot: snap-grid must be finite and >= 0, got %v", o.SnapGrid)
	}
	return unitScale, nil
}

// PivotBounds records an axis-aligned bounding box in metres.
type PivotBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// PivotReport summarizes the transform baking, orientation, scale normalization and origin shift performed by PivotBuilt or PivotMesh.
type PivotReport struct {
	Origin  string `json:"origin"`
	OriginY string `json:"originY,omitempty"`
	FitAxis string `json:"fitAxis,omitempty"`
	// ScaleApplied is the uniform scale, left out when Stretch scaled each axis on its own.
	ScaleApplied float64 `json:"scaleApplied,omitempty"`
	// ScaleFactor is the scale of each axis when Stretch scaled them on their own.
	ScaleFactor *[3]float64 `json:"scaleFactor,omitempty"`
	// AxisScale is the scale of each axis before the rotations, on top of ScaleApplied, when they differ or mirror.
	AxisScale       *[3]float64 `json:"axisScale,omitempty"`
	RotateDeg       *[3]float64 `json:"rotateDeg,omitempty"`
	RotateYDeg      float64     `json:"rotateYDeg"`
	AxisConvert     string      `json:"axisConvert,omitempty"`
	Shift           [3]float64  `json:"shift"`
	BoundsBefore    PivotBounds `json:"boundsBefore"`
	BoundsAfter     PivotBounds `json:"boundsAfter"`
	Vertices        int         `json:"vertices"`
	Triangles       int         `json:"triangles"`
	TransformsBaked bool        `json:"transformsBaked,omitempty"`
	FlippedParts    int         `json:"flippedParts,omitempty"`
	SnapGrid        float64     `json:"snapGrid,omitempty"`
	SnappedVertices int         `json:"snappedVertices,omitempty"`
	MaxSnapDelta    float64     `json:"maxSnapDelta,omitempty"`
}

// PivotMesh applies orientation, scale normalization and origin repositioning to a single render3d.Mesh.
func PivotMesh(m render3d.Mesh, opts PivotOptions) (render3d.Mesh, PivotReport, error) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	_ = root.AddChild(node)
	cloned := pivCloneMesh(m)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mesh",
			Parts: []scenemodel.Part{{
				Mesh:       cloned,
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	rep, err := PivotBuilt(b, opts)
	if err != nil {
		return render3d.Mesh{}, PivotReport{}, err
	}
	return b.Drawables[0].Parts[0].Mesh, rep, nil
}

// PivotBuilt bakes all node world transforms into mesh vertices, applies axis/facing orientation,
// scale normalization, origin repositioning and optional offset/grid-snapping in place.
func PivotBuilt(b *scenemodel.Built, opts PivotOptions) (PivotReport, error) {
	if b == nil {
		return PivotReport{}, errors.New("pivot: nil built scene")
	}
	unitScale, err := opts.Normalize()
	if err != nil {
		return PivotReport{}, err
	}

	rep := PivotReport{
		Origin:       string(opts.Origin),
		OriginY:      string(opts.OriginY),
		ScaleApplied: 1.0,
		RotateYDeg:   pivCleanZero(opts.RotateYDeg),
		AxisConvert:  pivAxisReport(opts.AxisConvert),
	}

	if bb, ok := pivMeasureBounds(b); ok {
		rep.BoundsBefore = bb
	}

	// Track parts that need glTF tangents regenerated after mutation.
	needTangents := make(map[*scenemodel.Part]bool)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil {
				needTangents[p] = true
			}
		}
	}

	// 1. Bake all node world transforms into vertices, normals and tangents, resetting node TRS to identity.
	flippedParts := pivBakeNodeTransforms(b)
	rep.TransformsBaked = true
	rep.FlippedParts = flippedParts

	// 2. Apply axis/facing orientation before scale/origin so fit-height and bounding pivots use the final orientation.
	turn := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} // what the model is turned and scaled by, for About
	if _, m, _ := authorcore.ParseAxisConvert(opts.AxisConvert); opts.AxisConvert != "none" {
		pivApplyAxisConvert(b, m)
		turn = m
	}
	if opts.AxisScale != [3]float64{1, 1, 1} {
		mirror, size := [3][3]float64{}, [3]float64{}
		for i, c := range opts.AxisScale {
			mirror[i][i], size[i] = math.Copysign(1, c), math.Abs(c)
			for j := range 3 {
				turn[i][j] *= c
			}
		}
		if mirror != [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} {
			pivApplyAxisConvert(b, mirror)
		}
		pivApplyScale(b, size)
		rep.AxisScale = &opts.AxisScale
	}
	if opts.RotateDeg != [3]float64{} {
		m := authorcore.EulerXYZ(opts.RotateDeg)
		pivApplyAxisConvert(b, m)
		turn = authorcore.Mul3x3(m, turn)
		rep.RotateDeg = &opts.RotateDeg
	}
	if opts.RotateYDeg != 0 {
		turn = authorcore.Mul3x3(authorcore.EulerXYZ([3]float64{0, opts.RotateYDeg, 0}), turn)
		pivApplyRotateY(b, opts.RotateYDeg)
	}

	// 3. Apply scale normalization (-fit-height, -fit-size, -fit-box, or -units * -scale), uniform unless -stretch.
	scaleApplied := unitScale * opts.Scale
	if opts.FitHeight > 0 {
		curBounds, hasBounds := pivMeasureBounds(b)
		if !hasBounds || curBounds.Size[1] <= 1e-12 {
			return PivotReport{}, errors.New("pivot: cannot fit-height on zero-height mesh")
		}
		scaleApplied = opts.FitHeight / curBounds.Size[1]
	}
	if opts.FitSize > 0 {
		curBounds, hasBounds := pivMeasureBounds(b)
		var extent float64
		if hasBounds {
			switch opts.FitAxis {
			case PivotFitAxisX:
				extent = curBounds.Size[0]
			case PivotFitAxisY:
				extent = curBounds.Size[1]
			case PivotFitAxisZ:
				extent = curBounds.Size[2]
			default:
				extent = max(curBounds.Size[0], curBounds.Size[1], curBounds.Size[2])
			}
		}
		if extent <= 1e-12 {
			return PivotReport{}, fmt.Errorf("pivot: cannot fit-size the %s extent of a mesh that is flat along it", opts.FitAxis)
		}
		scaleApplied = opts.FitSize / extent
		rep.FitAxis = string(opts.FitAxis)
	}
	scale := [3]float64{scaleApplied, scaleApplied, scaleApplied}
	if opts.FitBox != ([3]float64{}) {
		curBounds, _ := pivMeasureBounds(b)
		if scale, err = pivFitBox(curBounds.Size, opts.FitBox, opts.Stretch); err != nil {
			return PivotReport{}, err
		}
	}
	if opts.Stretch {
		rep.ScaleFactor = &scale
	} else {
		rep.ScaleApplied = scale[0]
	}
	if scale != ([3]float64{1, 1, 1}) {
		pivApplyScale(b, scale)
	}

	// 4. Compute origin shift from current bounds/centroid, then add explicit -offset.
	curBounds, hasBounds := pivMeasureBounds(b)
	var shift [3]float64
	if hasBounds {
		cx := 0.5 * (curBounds.Min[0] + curBounds.Max[0])
		cy := 0.5 * (curBounds.Min[1] + curBounds.Max[1])
		cz := 0.5 * (curBounds.Min[2] + curBounds.Max[2])
		switch opts.Origin {
		case PivotOriginBottomCenter:
			shift = [3]float64{-cx, -curBounds.Min[1], -cz}
		case PivotOriginCenter:
			shift = [3]float64{-cx, -cy, -cz}
		case PivotOriginCentroid:
			c := pivComputeCentroid(b, [3]float64{cx, cy, cz})
			shift = [3]float64{-c[0], -c[1], -c[2]}
		case PivotOriginTopCenter:
			shift = [3]float64{-cx, -curBounds.Max[1], -cz}
		case PivotOriginFrontBottom:
			shift = [3]float64{-cx, -curBounds.Min[1], -curBounds.Min[2]}
		case PivotOriginBackBottom:
			shift = [3]float64{-cx, -curBounds.Min[1], -curBounds.Max[2]}
		case PivotOriginMinCorner:
			shift = [3]float64{-curBounds.Min[0], -curBounds.Min[1], -curBounds.Min[2]}
		case PivotOriginMaxCorner:
			shift = [3]float64{-curBounds.Max[0], -curBounds.Max[1], -curBounds.Max[2]}
		case PivotOriginKeep:
			shift = [3]float64{0, 0, 0}
		case PivotOriginCursor:
			shift = [3]float64{-opts.Cursor[0], -opts.Cursor[1], -opts.Cursor[2]}
		}
		switch opts.OriginY {
		case PivotOriginYBottom:
			shift[1] = -curBounds.Min[1]
		case PivotOriginYCenter:
			shift[1] = -cy
		case PivotOriginYTop:
			shift[1] = -curBounds.Max[1]
		case PivotOriginYKeep:
			shift[1] = 0
		}
	} else if opts.Origin == PivotOriginCursor {
		shift = [3]float64{-opts.Cursor[0], -opts.Cursor[1], -opts.Cursor[2]}
	}

	if opts.About != PivotAboutOrigin {
		lo, hi := rep.BoundsBefore.Min, rep.BoundsBefore.Max
		at := [3]float64{0.5 * (lo[0] + hi[0]), 0.5 * (lo[1] + hi[1]), 0.5 * (lo[2] + hi[2])}
		if opts.About == PivotAboutBottomCenter {
			at[1] = lo[1]
		}
		for i := range 3 {
			if opts.OriginY == PivotOriginYFromOrigin || i != 1 {
				shift[i] += at[i] - scale[i]*(turn[i][0]*at[0]+turn[i][1]*at[1]+turn[i][2]*at[2])
			}
		}
	}

	shift[0] += opts.Offset[0]
	shift[1] += opts.Offset[1]
	shift[2] += opts.Offset[2]
	shift = pivCleanVec3(shift)
	rep.Shift = shift

	if shift != ([3]float64{}) {
		pivApplyShift(b, shift)
	}

	// 5. Optional modular grid snapping.
	if opts.SnapGrid > 0 {
		snapped, maxDelta := pivApplySnapGrid(b, opts.SnapGrid)
		rep.SnapGrid = opts.SnapGrid
		rep.SnappedVertices = snapped
		rep.MaxSnapDelta = math.Round(maxDelta*1e4) / 1e4
	}

	// 6. Clean unit normals and regenerate glTF tangents where needed.
	pivNormalizeNormalsAndTangents(b, needTangents)

	// 7. Measure final bounds and geometry counts.
	if bb, ok := pivMeasureBounds(b); ok {
		rep.BoundsAfter = bb
	}
	rep.Vertices, rep.Triangles = pivCountGeometry(b)
	return rep, nil
}

func pivCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func pivCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func pivCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{pivCleanZero(v[0]), pivCleanZero(v[1]), pivCleanZero(v[2])}
}

func pivNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func pivMat3Det(m math3d.Mat4) float64 {
	return float64(m[0])*(float64(m[5])*float64(m[10])-float64(m[9])*float64(m[6])) -
		float64(m[4])*(float64(m[1])*float64(m[10])-float64(m[9])*float64(m[2])) +
		float64(m[8])*(float64(m[1])*float64(m[6])-float64(m[5])*float64(m[2]))
}

func pivCloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if len(m.Positions) > 0 {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if len(m.Normals) > 0 {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if len(m.UVs) > 0 {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if len(m.UV2s) > 0 {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if len(m.Tangents) > 0 {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if len(m.Colors) > 0 {
		out.Colors = append(m.Colors[:0:0], m.Colors...)
	}
	if len(m.LinearColors) > 0 {
		out.LinearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if len(m.Indices) > 0 {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	out.Faces = append([]uint32(nil), m.Faces...)
	return out
}

func pivMeasureBounds(b *scenemodel.Built) (PivotBounds, bool) {
	var minB, maxB [3]float64
	has := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			pMin, pMax, ok := pivMeasureMeshBounds(p.Mesh.Positions, wm)
			if !ok {
				continue
			}
			if !has {
				minB, maxB = pMin, pMax
				has = true
			} else {
				for k := range 3 {
					if pMin[k] < minB[k] {
						minB[k] = pMin[k]
					}
					if pMax[k] > maxB[k] {
						maxB[k] = pMax[k]
					}
				}
			}
		}
	}
	if !has {
		return PivotBounds{}, false
	}
	minB = pivCleanVec3(minB)
	maxB = pivCleanVec3(maxB)
	size := pivCleanVec3([3]float64{
		maxB[0] - minB[0],
		maxB[1] - minB[1],
		maxB[2] - minB[2],
	})
	return PivotBounds{Min: minB, Max: maxB, Size: size}, true
}

func pivMeasureMeshBounds(positions []math3d.Vec3, wm math3d.Mat4) ([3]float64, [3]float64, bool) {
	if len(positions) == 0 {
		return [3]float64{}, [3]float64{}, false
	}
	ident := math3d.Mat4Identity()
	isIdent := wm == ident
	var minB, maxB [3]float64
	for i, pos := range positions {
		p := pos
		if !isIdent {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if i == 0 {
			minB = [3]float64{x, y, z}
			maxB = [3]float64{x, y, z}
		} else {
			if x < minB[0] {
				minB[0] = x
			}
			if y < minB[1] {
				minB[1] = y
			}
			if z < minB[2] {
				minB[2] = z
			}
			if x > maxB[0] {
				maxB[0] = x
			}
			if y > maxB[1] {
				maxB[1] = y
			}
			if z > maxB[2] {
				maxB[2] = z
			}
		}
	}
	return minB, maxB, true
}

func pivBakeNodeTransforms(b *scenemodel.Built) int {
	ident := math3d.Mat4Identity()
	flipped := 0

	// Snapshot world matrices before resetting any parent node chains.
	wms := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			wms[i] = ident
			continue
		}
		wms[i] = d.Node.WorldMatrix()
	}

	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		wm := wms[i]
		if wm == ident {
			continue
		}
		for pi := range d.Parts {
			if pivTransformPart(&d.Parts[pi], d, pi, wm) {
				flipped++
			}
		}
	}

	// Reset every visible drawable's node chain to identity.
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		pivResetNodeChain(d.Node)
	}
	return flipped
}

func pivResetNodeChain(n *scene3d.Node) {
	id := math3d.TransformIdentity()
	for cur := n; cur != nil; cur = cur.Parent() {
		cur.SetLocal(id)
	}
}

func pivTransformPart(p *scenemodel.Part, d *scenemodel.Drawable, pi int, wm math3d.Mat4) bool {
	flipped := pivTransformMesh(&p.Mesh, wm)
	for li := range p.LODs {
		pivTransformMesh(&p.LODs[li].Mesh, wm)
	}
	m3 := wm.Mat3()
	normalMat := m3
	if inv3, ok := m3.Inverse(); ok {
		normalMat = inv3.Transpose()
	}
	pivTransformMorphTargets(d, pi,
		func(v math3d.Vec3) math3d.Vec3 { return m3.MulVec3(v) },
		func(v math3d.Vec3) math3d.Vec3 { return normalMat.MulVec3(v) },
	)
	return flipped
}

func pivTransformMesh(m *render3d.Mesh, wm math3d.Mat4) bool {
	if len(m.Positions) == 0 {
		return false
	}
	m3 := wm.Mat3()
	normalMat := m3
	if inv3, ok := m3.Inverse(); ok {
		normalMat = inv3.Transpose()
	}
	flip := pivMat3Det(wm) < 0

	for i, pos := range m.Positions {
		p := wm.TransformPoint(pos)
		m.Positions[i] = math3d.Vec3{
			X: pivCleanZero32(p.X),
			Y: pivCleanZero32(p.Y),
			Z: pivCleanZero32(p.Z),
		}
	}
	for i, nrm := range m.Normals {
		wn := normalMat.MulVec3(nrm)
		m.Normals[i] = pivNormVec3(wn)
	}
	for i, tan := range m.Tangents {
		wt := m3.MulVec3(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z})
		wt = pivNormVec3(wt)
		w := tan.W
		if flip {
			w = -w
		}
		m.Tangents[i] = math3d.Vec4{X: wt.X, Y: wt.Y, Z: wt.Z, W: w}
	}
	if flip {
		pivFlipWinding(m)
	}
	return flip
}

func pivFlipWinding(m *render3d.Mesh) {
	if len(m.Indices) >= 3 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			m.Indices[t+1], m.Indices[t+2] = m.Indices[t+2], m.Indices[t+1]
		}
		return
	}
	// Unindexed triangle soup: swap vertex 1 and 2 of each triangle across all per-vertex slices.
	n := len(m.Positions)
	for t := 0; t+2 < n; t += 3 {
		i1, i2 := t+1, t+2
		m.Positions[i1], m.Positions[i2] = m.Positions[i2], m.Positions[i1]
		if i2 < len(m.Normals) {
			m.Normals[i1], m.Normals[i2] = m.Normals[i2], m.Normals[i1]
		}
		if i2 < len(m.UVs) {
			m.UVs[i1], m.UVs[i2] = m.UVs[i2], m.UVs[i1]
		}
		if i2 < len(m.UV2s) {
			m.UV2s[i1], m.UV2s[i2] = m.UV2s[i2], m.UV2s[i1]
		}
		if i2 < len(m.Tangents) {
			m.Tangents[i1], m.Tangents[i2] = m.Tangents[i2], m.Tangents[i1]
		}
		if i2 < len(m.Colors) {
			m.Colors[i1], m.Colors[i2] = m.Colors[i2], m.Colors[i1]
		}
		if i2 < len(m.LinearColors) {
			m.LinearColors[i1], m.LinearColors[i2] = m.LinearColors[i2], m.LinearColors[i1]
		}
	}
}

func pivNormVec3(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: pivCleanZero32(float32(x / l)),
		Y: pivCleanZero32(float32(y / l)),
		Z: pivCleanZero32(float32(z / l)),
	}
}

func pivTransformMorphTargets(d *scenemodel.Drawable, pi int, posFn, normFn func(math3d.Vec3) math3d.Vec3) {
	morphs := d.MorphTargets(pi)
	if len(morphs) == 0 {
		return
	}
	out := make([]scenemodel.MorphTarget, len(morphs))
	for mi, mt := range morphs {
		cp := mt
		if len(mt.Positions) > 0 {
			cp.Positions = make([]math3d.Vec3, len(mt.Positions))
			for i, v := range mt.Positions {
				cp.Positions[i] = posFn(v)
			}
		}
		if len(mt.Normals) > 0 {
			cp.Normals = make([]math3d.Vec3, len(mt.Normals))
			for i, v := range mt.Normals {
				cp.Normals[i] = normFn(v)
			}
		}
		out[mi] = cp
	}
	_ = d.SetMorphTargets(pi, out)
}

// pivAxisReport is the report's name for the axis conversion axis, empty when there is none.
func pivAxisReport(axis string) string {
	if axis == "none" {
		return ""
	}
	return axis
}

// pivApplyAxisConvert applies the row-major matrix m of an axis-convert preset to every visible part, flipping the winding of the ones it mirrors.
func pivApplyAxisConvert(b *scenemodel.Built, m [3][3]float64) {
	col := func(j int) math3d.Vec4 {
		return math3d.Vec4{X: float32(m[0][j]), Y: float32(m[1][j]), Z: float32(m[2][j])}
	}
	wm := math3d.Mat4FromCols(col(0), col(1), col(2), math3d.Vec4{W: 1})
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			pivTransformPart(&d.Parts[pi], d, pi, wm)
		}
	}
}

func pivRotateYVec3(v math3d.Vec3, cosA, sinA float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	nx := x*cosA + z*sinA
	nz := -x*sinA + z*cosA
	return math3d.Vec3{
		X: pivCleanZero32(float32(nx)),
		Y: pivCleanZero32(float32(y)),
		Z: pivCleanZero32(float32(nz)),
	}
}

func pivApplyRotateY(b *scenemodel.Built, deg float64) {
	rad := deg * math.Pi / 180.0
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)
	// Snap exact multiples of 90 degrees to avoid 1e-16 drift.
	if math.Abs(cosA) < 1e-15 {
		cosA = 0
	}
	if math.Abs(sinA) < 1e-15 {
		sinA = 0
	}
	rotFn := func(v math3d.Vec3) math3d.Vec3 { return pivRotateYVec3(v, cosA, sinA) }
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			pivApplyRotateYMesh(&p.Mesh, cosA, sinA)
			for li := range p.LODs {
				pivApplyRotateYMesh(&p.LODs[li].Mesh, cosA, sinA)
			}
			pivTransformMorphTargets(d, pi, rotFn, rotFn)
		}
	}
}

func pivApplyRotateYMesh(m *render3d.Mesh, cosA, sinA float64) {
	for i, pos := range m.Positions {
		m.Positions[i] = pivRotateYVec3(pos, cosA, sinA)
	}
	for i, nrm := range m.Normals {
		m.Normals[i] = pivNormVec3(pivRotateYVec3(nrm, cosA, sinA))
	}
	for i, tan := range m.Tangents {
		t := pivNormVec3(pivRotateYVec3(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}, cosA, sinA))
		m.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: tan.W}
	}
}

// pivFitBox returns the scale of each axis that fits a mesh of the given size inside box: one factor for all three, or with stretch one each so the mesh fills it.
func pivFitBox(size, box [3]float64, stretch bool) ([3]float64, error) {
	var each [3]float64
	uniform := math.Inf(1)
	for k := range 3 {
		if size[k] <= 1e-12 {
			if stretch {
				return each, fmt.Errorf("pivot: cannot stretch a mesh that is flat along %s to fill a box", [3]string{"x", "y", "z"}[k])
			}
			continue
		}
		each[k] = box[k] / size[k]
		uniform = min(uniform, each[k])
	}
	if stretch {
		return each, nil
	}
	if math.IsInf(uniform, 1) {
		return each, errors.New("pivot: cannot fit-box a mesh without extent")
	}
	return [3]float64{uniform, uniform, uniform}, nil
}

func pivApplyScale(b *scenemodel.Built, s [3]float64) {
	posFn := func(v math3d.Vec3) math3d.Vec3 {
		return math3d.Vec3{
			X: pivCleanZero32(float32(float64(v.X) * s[0])),
			Y: pivCleanZero32(float32(float64(v.Y) * s[1])),
			Z: pivCleanZero32(float32(float64(v.Z) * s[2])),
		}
	}
	// A uniform scale turns no normal; one that differs by axis turns them by its inverse, and tangents with the surface.
	uniform := s[0] == s[1] && s[1] == s[2]
	normFn := func(v math3d.Vec3) math3d.Vec3 { return v }
	if !uniform {
		normFn = func(v math3d.Vec3) math3d.Vec3 {
			return math3d.Vec3{
				X: pivCleanZero32(float32(float64(v.X) / s[0])),
				Y: pivCleanZero32(float32(float64(v.Y) / s[1])),
				Z: pivCleanZero32(float32(float64(v.Z) / s[2])),
			}
		}
	}
	scaleMesh := func(m *render3d.Mesh) {
		for i, pos := range m.Positions {
			m.Positions[i] = posFn(pos)
		}
		if uniform {
			return
		}
		for i, nrm := range m.Normals {
			m.Normals[i] = pivNormVec3(normFn(nrm))
		}
		for i, tan := range m.Tangents {
			t := pivNormVec3(posFn(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}))
			m.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: tan.W}
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			scaleMesh(&p.Mesh)
			for li := range p.LODs {
				scaleMesh(&p.LODs[li].Mesh)
			}
			pivTransformMorphTargets(d, pi, posFn, normFn)
		}
	}
}

func pivComputeCentroid(b *scenemodel.Built, fallback [3]float64) [3]float64 {
	var areaSum float64
	var areaMoment [3]float64
	var vertSum [3]float64
	var vertCount int

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			n := len(m.Positions)
			for _, p := range m.Positions {
				vertSum[0] += float64(p.X)
				vertSum[1] += float64(p.Y)
				vertSum[2] += float64(p.Z)
				vertCount++
			}
			tris := pivTriCount(*m)
			indexed := len(m.Indices) >= 3
			for t := range tris {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[t*3]), int(m.Indices[t*3+1]), int(m.Indices[t*3+2])
				} else {
					i0, i1, i2 = t*3, t*3+1, t*3+2
				}
				if i0 >= n || i1 >= n || i2 >= n {
					continue
				}
				a, bv, cv := m.Positions[i0], m.Positions[i1], m.Positions[i2]
				e1x, e1y, e1z := float64(bv.X-a.X), float64(bv.Y-a.Y), float64(bv.Z-a.Z)
				e2x, e2y, e2z := float64(cv.X-a.X), float64(cv.Y-a.Y), float64(cv.Z-a.Z)
				cx := e1y*e2z - e1z*e2y
				cy := e1z*e2x - e1x*e2z
				cz := e1x*e2y - e1y*e2x
				area := 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
				if area > 1e-12 {
					areaSum += area
					areaMoment[0] += area * (float64(a.X) + float64(bv.X) + float64(cv.X)) / 3.0
					areaMoment[1] += area * (float64(a.Y) + float64(bv.Y) + float64(cv.Y)) / 3.0
					areaMoment[2] += area * (float64(a.Z) + float64(bv.Z) + float64(cv.Z)) / 3.0
				}
			}
		}
	}

	if areaSum > 1e-12 {
		return [3]float64{
			areaMoment[0] / areaSum,
			areaMoment[1] / areaSum,
			areaMoment[2] / areaSum,
		}
	}
	if vertCount > 0 {
		inv := 1.0 / float64(vertCount)
		return [3]float64{vertSum[0] * inv, vertSum[1] * inv, vertSum[2] * inv}
	}
	return fallback
}

func pivApplyShift(b *scenemodel.Built, shift [3]float64) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			pivApplyShiftMesh(&p.Mesh, shift)
			for li := range p.LODs {
				pivApplyShiftMesh(&p.LODs[li].Mesh, shift)
			}
		}
	}
}

func pivApplyShiftMesh(m *render3d.Mesh, shift [3]float64) {
	for i, pos := range m.Positions {
		m.Positions[i] = math3d.Vec3{
			X: pivCleanZero32(float32(float64(pos.X) + shift[0])),
			Y: pivCleanZero32(float32(float64(pos.Y) + shift[1])),
			Z: pivCleanZero32(float32(float64(pos.Z) + shift[2])),
		}
	}
}

func pivSnapCoord(v float32, step float64) float32 {
	q := math.Round(float64(v)/step) * step
	if q == 0 {
		q = 0
	}
	return float32(q)
}

func pivApplySnapGrid(b *scenemodel.Built, step float64) (int, float64) {
	snapped := 0
	maxDelta := 0.0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			for vi, pos := range m.Positions {
				np := math3d.Vec3{
					X: pivSnapCoord(pos.X, step),
					Y: pivSnapCoord(pos.Y, step),
					Z: pivSnapCoord(pos.Z, step),
				}
				if np != pos {
					snapped++
					if dLen := float64(np.Sub(pos).Len()); dLen > maxDelta {
						maxDelta = dLen
					}
					m.Positions[vi] = np
				}
			}
			pivRecomputeNormals(m)
		}
	}
	return snapped, maxDelta
}

func pivRecomputeNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	prev := m.Normals
	out := make([]math3d.Vec3, n)
	fallback := func(v int) math3d.Vec3 {
		if v < len(prev) && prev[v].LenSq() > 1e-12 {
			return pivNormVec3(prev[v])
		}
		return math3d.Vec3{Y: 1}
	}

	if len(m.Indices) >= 3 {
		acc := make([][3]float64, n)
		for t := 0; t+2 < len(m.Indices); t += 3 {
			i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
			e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
			nx := e1y*e2z - e1z*e2y
			ny := e1z*e2x - e1x*e2z
			nz := e1x*e2y - e1y*e2x
			acc[i0][0] += nx
			acc[i0][1] += ny
			acc[i0][2] += nz
			acc[i1][0] += nx
			acc[i1][1] += ny
			acc[i1][2] += nz
			acc[i2][0] += nx
			acc[i2][1] += ny
			acc[i2][2] += nz
		}
		for v := range n {
			a := acc[v]
			l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
			if l > 1e-12 {
				out[v] = math3d.Vec3{
					X: pivCleanZero32(float32(a[0] / l)),
					Y: pivCleanZero32(float32(a[1] / l)),
					Z: pivCleanZero32(float32(a[2] / l)),
				}
			} else {
				out[v] = fallback(v)
			}
		}
		m.Normals = out
		return
	}

	for i := 0; i+2 < n; i += 3 {
		p0, p1, p2 := m.Positions[i], m.Positions[i+1], m.Positions[i+2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > 1e-12 {
			fn := math3d.Vec3{
				X: pivCleanZero32(float32(nx / l)),
				Y: pivCleanZero32(float32(ny / l)),
				Z: pivCleanZero32(float32(nz / l)),
			}
			out[i], out[i+1], out[i+2] = fn, fn, fn
		} else {
			out[i], out[i+1], out[i+2] = fallback(i), fallback(i+1), fallback(i+2)
		}
	}
	for i := (n / 3) * 3; i < n; i++ {
		out[i] = fallback(i)
	}
	m.Normals = out
}

func pivNormalizeNormalsAndTangents(b *scenemodel.Built, needTangents map[*scenemodel.Part]bool) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n == 0 {
				continue
			}
			for i, nrm := range m.Normals {
				m.Normals[i] = pivNormVec3(nrm)
			}
			if needTangents[p] && len(m.UVs) == n {
				hadNormals := len(m.Normals) == n
				if !hadNormals {
					pivRecomputeNormals(m)
				}
				if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
					// Clean tangents generated.
				}
				if !hadNormals {
					m.Normals = nil
				}
			}
		}
	}
}

func pivTriCount(m render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func pivCountGeometry(b *scenemodel.Built) (int, int) {
	verts, tris := 0, 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !pivNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			verts += len(m.Positions)
			tris += pivTriCount(m)
		}
	}
	return verts, tris
}
