package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultCastFactor is the default interpolation blend toward the target cast shape.
	DefaultCastFactor = 0.5
	// DefaultCastHardAngleDeg is the default crease angle in degrees when recalculating normals.
	DefaultCastHardAngleDeg = 60.0

	mcastMoveEps = 1e-9
	mcastZeroEps = 1e-12
)

// CastShape selects the geometric target shape for the Cast modifier.
type CastShape string

const (
	CastSphere   CastShape = "sphere"
	CastCylinder CastShape = "cylinder"
	CastCuboid   CastShape = "cuboid"
)

// ParseCastShape validates a cast target shape name.
func ParseCastShape(s string) (CastShape, error) {
	switch CastShape(strings.ToLower(strings.TrimSpace(s))) {
	case "", CastSphere:
		return CastSphere, nil
	case CastCylinder:
		return CastCylinder, nil
	case CastCuboid:
		return CastCuboid, nil
	default:
		return "", fmt.Errorf("unknown cast shape %q (want sphere, cylinder or cuboid)", s)
	}
}

// CastAxis identifies the cylinder axis when casting to a cylinder.
type CastAxis string

const (
	CastAxisX CastAxis = "x"
	CastAxisY CastAxis = "y"
	CastAxisZ CastAxis = "z"
)

// ParseCastAxis validates a cylinder axis name.
func ParseCastAxis(s string) (CastAxis, error) {
	switch CastAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", CastAxisY:
		return CastAxisY, nil
	case CastAxisX:
		return CastAxisX, nil
	case CastAxisZ:
		return CastAxisZ, nil
	default:
		return "", fmt.Errorf("unknown cast axis %q (want x, y or z)", s)
	}
}

// ParseCastAxes validates a non-empty subset of "xyz" and returns the per-axis mask and canonical string.
func ParseCastAxes(s string) ([3]bool, string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return [3]bool{true, true, true}, "xyz", nil
	}
	var mask [3]bool
	for _, r := range trimmed {
		switch r {
		case 'x':
			mask[0] = true
		case 'y':
			mask[1] = true
		case 'z':
			mask[2] = true
		default:
			return [3]bool{}, "", fmt.Errorf("invalid cast axes %q (want a non-empty subset of xyz)", s)
		}
	}
	var b strings.Builder
	if mask[0] {
		b.WriteByte('x')
	}
	if mask[1] {
		b.WriteByte('y')
	}
	if mask[2] {
		b.WriteByte('z')
	}
	return mask, b.String(), nil
}

// ParseCastCenter parses the -center value: "" or "bounds" for the mesh bounding-box centre, "centroid" for the mean of the distinct vertex positions, "origin" for the world origin, or an "x,y,z" point. set reports a fixed point (origin or x,y,z) in center.
func ParseCastCenter(s string) (center [3]float64, set, centroid bool, err error) {
	trimmed := strings.TrimSpace(s)
	switch strings.ToLower(trimmed) {
	case "", "bounds":
		return [3]float64{}, false, false, nil
	case "centroid":
		return [3]float64{}, false, true, nil
	case "origin":
		return [3]float64{}, true, false, nil
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) != 3 {
		return [3]float64{}, false, false, fmt.Errorf("center must be bounds, centroid, origin or \"x,y,z\", got %q", s)
	}
	for i := range 3 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, false, false, fmt.Errorf("invalid center coordinate %q in %q", parts[i], s)
		}
		center[i] = v
	}
	return center, true, false, nil
}

// CastOptions configures CastMesh and CastBuilt.
type CastOptions struct {
	Shape       CastShape
	Factor      float64
	FactorSet   bool
	Radius      float64
	LimitRadius float64
	Axis        CastAxis
	Axes        string
	Center      [3]float64
	CenterSet   bool
	// Centroid centres the cast on the mean of the distinct vertex positions instead of the bounding-box centre when CenterSet is false.
	Centroid      bool
	RecalcNormals bool
	HardAngleDeg  float64
	HardAngleSet  bool
	// Span restricts the cast to the vertices within a normalized span of the bounding box along one axis; the zero value casts every vertex.
	Span authorcore.AxisSpan
}

// DefaultCastOptions returns the default Cast modifier options.
func DefaultCastOptions() CastOptions {
	return CastOptions{
		Shape:         CastSphere,
		Factor:        DefaultCastFactor,
		FactorSet:     true,
		Radius:        0,
		LimitRadius:   0,
		Axis:          CastAxisY,
		Axes:          "xyz",
		RecalcNormals: true,
		HardAngleDeg:  DefaultCastHardAngleDeg,
		HardAngleSet:  true,
	}
}

func (o *CastOptions) Normalize() ([3]bool, error) {
	shape, err := ParseCastShape(string(o.Shape))
	if err != nil {
		return [3]bool{}, fmt.Errorf("cast: %w", err)
	}
	o.Shape = shape

	axis, err := ParseCastAxis(string(o.Axis))
	if err != nil {
		return [3]bool{}, fmt.Errorf("cast: %w", err)
	}
	o.Axis = axis

	if !o.FactorSet && o.Factor == 0 {
		o.Factor = DefaultCastFactor
	}
	if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) {
		return [3]bool{}, fmt.Errorf("cast: invalid factor %v", o.Factor)
	}

	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
		return [3]bool{}, fmt.Errorf("cast: radius must be >= 0, got %v", o.Radius)
	}

	if math.IsNaN(o.LimitRadius) || math.IsInf(o.LimitRadius, 0) || o.LimitRadius < 0 {
		return [3]bool{}, fmt.Errorf("cast: limit-radius must be >= 0, got %v", o.LimitRadius)
	}

	if o.CenterSet {
		for k := range 3 {
			if math.IsNaN(o.Center[k]) || math.IsInf(o.Center[k], 0) {
				return [3]bool{}, fmt.Errorf("cast: invalid center %v", o.Center)
			}
		}
	}

	if !o.HardAngleSet && o.HardAngleDeg == 0 {
		o.HardAngleDeg = DefaultCastHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return [3]bool{}, fmt.Errorf("cast: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}

	mask, canon, err := ParseCastAxes(o.Axes)
	if err != nil {
		return [3]bool{}, fmt.Errorf("cast: %w", err)
	}
	o.Axes = canon
	return mask, nil
}

// CastBounds records the axis-aligned bounding box of the deformed geometry in metres.
type CastBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// CastReport summarizes Cast modifier settings, displacement statistics, and resulting bounds.
type CastReport struct {
	Shape            CastShape  `json:"shape"`
	Factor           float64    `json:"factor"`
	TargetRadius     float64    `json:"targetRadius"`
	VerticesTotal    int        `json:"verticesTotal"`
	VerticesMoved    int        `json:"verticesMoved"`
	MeanDisplacement float64    `json:"meanDisplacement"`
	MaxDisplacement  float64    `json:"maxDisplacement"`
	Bounds           CastBounds `json:"bounds"`
}

type mcastPartWork struct {
	part *scenemodel.Part
	// lod is the level of detail of part this work deforms, or nil for part's own mesh; a LOD follows the cast fitted to the primary meshes and stays out of the report.
	lod      *scenemodel.PartLOD
	sm       authormeshchair.SeamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	origPos  [][3]float64
}

// CastMesh applies the Cast modifier to a single mesh and returns the deformed mesh and report.
func CastMesh(m render3d.Mesh, opts CastOptions) (render3d.Mesh, CastReport, error) {
	axisMask, err := opts.Normalize()
	if err != nil {
		return render3d.Mesh{}, CastReport{}, err
	}
	if len(m.Positions) == 0 {
		return m, CastReport{
			Shape:        opts.Shape,
			Factor:       opts.Factor,
			TargetRadius: opts.Radius,
		}, nil
	}
	part := scenemodel.Part{Mesh: m}
	ident := math3d.Mat4Identity()
	work := []mcastPartWork{{
		part:     &part,
		sm:       NewSeamMesh(m, nil, nil),
		worldMat: ident,
		invWorld: ident,
		hasWorld: false,
	}}
	rep := mcastRunWork(work, opts, axisMask)
	return part.Mesh, rep, nil
}

// CastBuilt applies the Cast modifier to all visible drawable parts of b in place.
func CastBuilt(b *scenemodel.Built, opts CastOptions) (CastReport, error) {
	if b == nil {
		return CastReport{}, errors.New("cast: nil built scene")
	}
	axisMask, err := opts.Normalize()
	if err != nil {
		return CastReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []mcastPartWork
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		hasWorld := wm != ident
		invWM := ident
		if hasWorld {
			if inv, ok := wm.Inverse(); ok {
				invWM = inv
			} else {
				wm = ident
				hasWorld = false
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			work = append(work, mcastPartWork{
				part:     p,
				sm:       NewSeamMesh(p.Mesh, p.VertexColors, p.Skin),
				worldMat: wm,
				invWorld: invWM,
				hasWorld: hasWorld,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				work = append(work, mcastPartWork{
					part:     p,
					lod:      lod,
					sm:       NewSeamMesh(lod.Mesh, lod.VertexColors, nil),
					worldMat: wm,
					invWorld: invWM,
					hasWorld: hasWorld,
				})
			}
		}
	}

	if len(work) == 0 {
		return CastReport{
			Shape:        opts.Shape,
			Factor:       opts.Factor,
			TargetRadius: opts.Radius,
		}, nil
	}

	return mcastRunWork(work, opts, axisMask), nil
}

func mcastRunWork(work []mcastPartWork, opts CastOptions, axisMask [3]bool) CastReport {
	beforeMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	beforeMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0

	for wi := range work {
		w := &work[wi]
		n := len(w.sm.Positions)
		w.origPos = make([][3]float64, n)
		for i, p := range w.sm.Positions {
			wp := p
			if w.hasWorld {
				wp = w.worldMat.TransformPoint(p)
			}
			v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			w.origPos[i] = v
			if w.lod != nil {
				continue
			}
			for k := range 3 {
				if v[k] < beforeMin[k] {
					beforeMin[k] = v[k]
				}
				if v[k] > beforeMax[k] {
					beforeMax[k] = v[k]
				}
			}
		}
		if w.lod == nil {
			totalVerts += n
		}
	}

	center := opts.Center
	switch {
	case opts.CenterSet || totalVerts == 0:
	case opts.Centroid:
		center = mcastCentroid(work)
	default:
		center = [3]float64{
			0.5 * (beforeMin[0] + beforeMax[0]),
			0.5 * (beforeMin[1] + beforeMax[1]),
			0.5 * (beforeMin[2] + beforeMax[2]),
		}
	}

	targetRadius := opts.Radius
	if targetRadius <= 0 && totalVerts > 0 {
		targetRadius = mcastAutoRadius(work, center, opts.Shape, opts.Axis)
	}

	afterMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	afterMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var (
		vertsTotal int
		vertsMoved int
		sumDisp    float64
		maxDisp    float64
	)

	for wi := range work {
		w := &work[wi]
		for i, op := range w.origPos {
			np := op
			if opts.Span.Contains(op, beforeMin, beforeMax) {
				np = mcastDeformVertex(op, center, targetRadius, opts, axisMask)
			}

			if w.lod == nil {
				dx, dy, dz := np[0]-op[0], np[1]-op[1], np[2]-op[2]
				d := math.Sqrt(dx*dx + dy*dy + dz*dz)
				if d > mcastMoveEps {
					vertsMoved++
				}
				if d > maxDisp {
					maxDisp = d
				}
				sumDisp += d
				vertsTotal++

				for k := range 3 {
					if np[k] < afterMin[k] {
						afterMin[k] = np[k]
					}
					if np[k] > afterMax[k] {
						afterMax[k] = np[k]
					}
				}
			}

			lp := math3d.Vec3{X: float32(np[0]), Y: float32(np[1]), Z: float32(np[2])}
			if w.hasWorld {
				lp = w.invWorld.TransformPoint(lp)
			}
			w.sm.Positions[i] = lp
		}

		if opts.RecalcNormals && len(w.sm.Tris) > 0 {
			ComputeWeightedNormals(&w.sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, 1.0)
			if len(w.sm.Uvs) == len(w.sm.Positions) && len(w.sm.Normals) == len(w.sm.Positions) {
				tmp, _, _ := w.sm.ToMesh()
				if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(w.sm.Positions) {
					w.sm.Tangents = tmp.Tangents
				}
			}
		}

		if w.lod != nil {
			w.lod.Mesh, w.lod.VertexColors, _ = w.sm.ToMesh()
			continue
		}
		w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.ToMesh()
	}

	meanDisp := 0.0
	if vertsTotal > 0 {
		meanDisp = sumDisp / float64(vertsTotal)
	}

	var bounds CastBounds
	if vertsTotal > 0 && !math.IsInf(afterMin[0], 1) {
		bounds = CastBounds{
			Min: afterMin,
			Max: afterMax,
			Size: [3]float64{
				afterMax[0] - afterMin[0],
				afterMax[1] - afterMin[1],
				afterMax[2] - afterMin[2],
			},
		}
	}

	return CastReport{
		Shape:            opts.Shape,
		Factor:           opts.Factor,
		TargetRadius:     targetRadius,
		VerticesTotal:    vertsTotal,
		VerticesMoved:    vertsMoved,
		MeanDisplacement: meanDisp,
		MaxDisplacement:  maxDisp,
		Bounds:           bounds,
	}
}

func mcastCylinderAxes(axis CastAxis) (primary, u, v int) {
	switch axis {
	case CastAxisX:
		return 0, 1, 2
	case CastAxisZ:
		return 2, 0, 1
	default: // CastAxisY
		return 1, 0, 2
	}
}

func mcastAutoRadius(work []mcastPartWork, center [3]float64, shape CastShape, axis CastAxis) float64 {
	_, u, v := mcastCylinderAxes(axis)
	var sum float64
	var count int
	for wi := range work {
		if work[wi].lod != nil {
			continue
		}
		for _, p := range work[wi].origPos {
			dx := p[0] - center[0]
			dy := p[1] - center[1]
			dz := p[2] - center[2]
			switch shape {
			case CastCylinder:
				du := p[u] - center[u]
				dv := p[v] - center[v]
				sum += math.Sqrt(du*du + dv*dv)
			case CastCuboid:
				sum += math.Max(math.Abs(dx), math.Max(math.Abs(dy), math.Abs(dz)))
			default: // CastSphere
				sum += math.Sqrt(dx*dx + dy*dy + dz*dz)
			}
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

// mcastCentroid returns the mean of the distinct world positions of the primary meshes, welding positions within 1e-5 m so UV seams and hard edges count once.
func mcastCentroid(work []mcastPartWork) [3]float64 {
	seen := map[[3]int64]bool{}
	var sum [3]float64
	for wi := range work {
		if work[wi].lod != nil {
			continue
		}
		for _, p := range work[wi].origPos {
			key := [3]int64{int64(math.Round(p[0] * 1e5)), int64(math.Round(p[1] * 1e5)), int64(math.Round(p[2] * 1e5))}
			if seen[key] {
				continue
			}
			seen[key] = true
			for k := range 3 {
				sum[k] += p[k]
			}
		}
	}
	if len(seen) == 0 {
		return sum
	}
	inv := 1 / float64(len(seen))
	return [3]float64{sum[0] * inv, sum[1] * inv, sum[2] * inv}
}

func mcastDeformVertex(p, center [3]float64, targetRadius float64, opts CastOptions, axisMask [3]bool) [3]float64 {
	if opts.Factor == 0 || targetRadius <= 0 {
		return p
	}

	dx := p[0] - center[0]
	dy := p[1] - center[1]
	dz := p[2] - center[2]

	if opts.LimitRadius > 0 {
		dist3D := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if dist3D > opts.LimitRadius {
			return p
		}
	}

	target := p
	switch opts.Shape {
	case CastSphere:
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d <= mcastZeroEps {
			return p
		}
		scale := targetRadius / d
		target = [3]float64{
			center[0] + dx*scale,
			center[1] + dy*scale,
			center[2] + dz*scale,
		}

	case CastCylinder:
		_, u, v := mcastCylinderAxes(opts.Axis)
		du := p[u] - center[u]
		dv := p[v] - center[v]
		r := math.Sqrt(du*du + dv*dv)
		if r <= mcastZeroEps {
			return p
		}
		scale := targetRadius / r
		target[u] = center[u] + du*scale
		target[v] = center[v] + dv*scale

	case CastCuboid:
		m := math.Max(math.Abs(dx), math.Max(math.Abs(dy), math.Abs(dz)))
		if m <= mcastZeroEps {
			return p
		}
		scale := targetRadius / m
		target = [3]float64{
			center[0] + dx*scale,
			center[1] + dy*scale,
			center[2] + dz*scale,
		}
	}

	out := p
	for k := range 3 {
		if axisMask[k] {
			out[k] = p[k] + opts.Factor*(target[k]-p[k])
		}
	}
	return out
}
