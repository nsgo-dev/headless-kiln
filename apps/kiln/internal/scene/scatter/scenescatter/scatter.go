package scenescatter

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultScatterCount is the target instance count when neither Count nor Density is specified.
const DefaultScatterCount = 100

// ScatterOptions configures deterministic Poisson-disk surface point distribution and per-instance transform synthesis.
type ScatterOptions struct {
	// Count is the target number of placed points (> 0 takes precedence; if both Count and Density are 0, DefaultScatterCount is used).
	Count int
	// Density is the target density in points per square metre of eligible surface area (used when Count == 0 and Density > 0).
	Density float64
	// MinDist is the minimum Euclidean spacing in metres between any two placed points (0 disables Poisson-disk spacing).
	MinDist float64
	// Seed seeds the deterministic PCG PRNG.
	Seed int64
	// MaxSlopeDeg rejects faces whose angle from world +Y exceeds MaxSlopeDeg (degrees in [0, 180]; <= 0 only accepts flat horizontal faces unless MaxSlopeSet is false, in which case 90 is used).
	MaxSlopeDeg float64
	// MaxSlopeSet distinguishes an explicit MaxSlopeDeg == 0 (flat faces only) from an unset default (90 deg).
	MaxSlopeSet bool
	// MinSlopeDeg rejects faces flatter than MinSlopeDeg degrees from world +Y (0 accepts every face MaxSlopeDeg allows).
	MinSlopeDeg float64
	// HasMinHeight / MinHeight reject points with Y < MinHeight.
	HasMinHeight bool
	MinHeight    float64
	// HasMaxHeight / MaxHeight reject points with Y > MaxHeight.
	HasMaxHeight bool
	MaxHeight    float64
	// NormalAlign blends each instance's up-axis from world +Y (0) to the surface normal (1).
	NormalAlign float64
	// ScaleMin and ScaleMax bound the uniform random scale per instance (0,0 defaults to 1,1).
	ScaleMin float64
	ScaleMax float64
	// YawRandom rotates each instance by a uniform random angle in [0, 360) degrees around its aligned up-axis.
	YawRandom bool
	// TiltMaxDeg adds random pitch/roll jitter up to TiltMaxDeg degrees from the aligned up-axis.
	TiltMaxDeg float64
	// Sink offsets each placed instance along its negative aligned up-axis by Sink metres so bases embed cleanly into slopes.
	Sink float64
	// InstanceCount is the number of distinct instance meshes to pick from (<= 0 defaults to 1).
	InstanceCount int
	// Weights optionally weights selection across the InstanceCount meshes (non-negative; empty means uniform).
	Weights []float64
	// MaxAttempts caps candidate sampling trials (<= 0 derives a deterministic default from target count).
	MaxAttempts int
	// DensityField optionally scales density over the surface by a per-point factor, so Density and Count spread over the factor-weighted area and factor-0 regions get no points.
	DensityField *ScatterDensityField
	// DensityAttr makes ScatterPointsFromScene build DensityField from a surface attribute.
	DensityAttr *ScatterDensityAttr
	// Reject, when set, drops candidate positions (after Sink) for which it returns true, such as keep-out zones; Density then spreads over the share of the eligible area it accepts.
	Reject func(p [3]float64) bool
}

// ScatterPoint is one placed instance transform on a surface mesh.
type ScatterPoint struct {
	Pos           [3]float64 `json:"pos"`
	Normal        [3]float64 `json:"normal"`
	RotDeg        [3]float64 `json:"rotDeg"`
	Quat          [4]float64 `json:"-"`
	Scale         float64    `json:"scale"`
	InstanceIndex int        `json:"instanceIndex"`
	Density       float64    `json:"density,omitempty"`
	// Layer names the kiln scatter -rules layer that placed the point.
	Layer string `json:"layer,omitempty"`
}

// ScatterStats summarizes surface eligibility and placement results.
type ScatterStats struct {
	SurfaceTriangles int     `json:"surfaceTriangles"`
	SurfaceArea      float64 `json:"surfaceArea"`
	EligibleArea     float64 `json:"eligibleArea"`
	WeightedArea     float64 `json:"weightedArea,omitempty"`
	TargetCount      int     `json:"targetCount"`
	Attempts         int     `json:"attempts"`
	PlacedCount      int     `json:"placedCount"`
	// AllowedArea estimates the eligible (or weighted) area Reject accepts, set only with Reject.
	AllowedArea float64 `json:"allowedArea,omitempty"`
}

type scatterTri struct {
	a, b, c [3]float64
	normal  [3]float64
	area    float64
	idx     [3]int32
	bound   float64
}

type scatterGridKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

// ScatterPoints distributes points deterministically over a triangle mesh using area-weighted sampling,
// slope/elevation filters, and an optional 3D spatial-hash Poisson-disk minimum-distance constraint.
func ScatterPoints(verts [][3]float64, tris [][3]int32, opts ScatterOptions) ([]ScatterPoint, ScatterStats, error) {
	if err := validateScatterOptions(&opts); err != nil {
		return nil, ScatterStats{}, err
	}
	field := opts.DensityField
	if field != nil {
		if err := field.Validate(len(verts)); err != nil {
			return nil, ScatterStats{}, err
		}
	}
	stats := ScatterStats{SurfaceTriangles: len(tris)}
	if len(tris) == 0 || len(verts) == 0 {
		return []ScatterPoint{}, stats, nil
	}

	maxSlope := opts.MaxSlopeDeg
	if !opts.MaxSlopeSet && maxSlope == 0 {
		maxSlope = 90
	}
	cosMaxSlope := math.Cos(maxSlope * math.Pi / 180)
	cosMinSlope := math.Cos(opts.MinSlopeDeg * math.Pi / 180)

	eligible := make([]scatterTri, 0, len(tris))
	cdf := make([]float64, 0, len(tris))
	var totalArea, eligibleArea, samplingArea, weightedArea float64

	for _, t := range tris {
		if int(t[0]) < 0 || int(t[0]) >= len(verts) ||
			int(t[1]) < 0 || int(t[1]) >= len(verts) ||
			int(t[2]) < 0 || int(t[2]) >= len(verts) {
			continue
		}
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		e1 := SVecSub(b, a)
		e2 := SVecSub(c, a)
		cr := SVecCross(e1, e2)
		crLen := SVecLen(cr)
		area := 0.5 * crLen
		if area <= 1e-12 || math.IsNaN(area) || math.IsInf(area, 0) {
			continue
		}
		totalArea += area
		n := [3]float64{cr[0] / crLen, cr[1] / crLen, cr[2] / crLen}

		// Slope filter: angle between face normal and world +Y.
		if n[1] < cosMaxSlope-1e-9 {
			continue
		}
		if opts.MinSlopeDeg > 0 && n[1] > cosMinSlope+1e-9 {
			continue
		}

		// Fast triangle elevation rejection & exact clipped eligible area.
		minY := min(a[1], min(b[1], c[1]))
		maxY := max(a[1], max(b[1], c[1]))
		if opts.HasMinHeight && maxY < opts.MinHeight-1e-12 {
			continue
		}
		if opts.HasMaxHeight && minY > opts.MaxHeight+1e-12 {
			continue
		}

		bandArea := area
		if opts.HasMinHeight || opts.HasMaxHeight {
			bandArea = clippedTriHeightArea(a, b, c, opts.HasMinHeight, opts.MinHeight, opts.HasMaxHeight, opts.MaxHeight)
			if bandArea <= 1e-12 {
				continue
			}
		}
		eligibleArea += bandArea
		bound := 1.0
		if field != nil {
			var mean float64
			bound, mean = field.triStats(t)
			if bound <= 0 {
				continue
			}
			weightedArea += bandArea * mean
		}
		// Rejection sampling against bound keeps placement density proportional to the factor.
		samplingArea += area * bound
		eligible = append(eligible, scatterTri{a: a, b: b, c: c, normal: n, area: area, idx: t, bound: bound})
		cdf = append(cdf, samplingArea)
	}

	stats.SurfaceArea = Round6(totalArea)
	stats.EligibleArea = Round6(eligibleArea)
	effectiveArea := eligibleArea
	if field != nil {
		stats.WeightedArea = Round6(weightedArea)
		effectiveArea = weightedArea
	}
	// The share of samples Reject accepts scales the area Density spreads over and the attempt budget.
	acceptShare := 1.0
	if opts.Reject != nil && len(eligible) > 0 {
		acceptShare = scatterAcceptShare(eligible, cdf, samplingArea, opts)
		effectiveArea *= acceptShare
		stats.AllowedArea = Round6(effectiveArea)
	}

	target := opts.Count
	if target == 0 {
		if opts.Density > 0 {
			target = int(math.Round(opts.Density * effectiveArea))
		} else {
			target = DefaultScatterCount
		}
	}
	stats.TargetCount = target
	if target == 0 || len(eligible) == 0 {
		return []ScatterPoint{}, stats, nil
	}

	// Build optional normalized instance weight CDF.
	instCount := opts.InstanceCount
	if instCount <= 0 {
		instCount = 1
	}
	var weightCDF []float64
	if len(opts.Weights) > 0 {
		weightCDF = make([]float64, len(opts.Weights))
		var sum float64
		for i, w := range opts.Weights {
			sum += w
			weightCDF[i] = sum
		}
		for i := range weightCDF {
			weightCDF[i] /= sum
		}
	}

	scaleMin, scaleMax := opts.ScaleMin, opts.ScaleMax
	if scaleMin == 0 && scaleMax == 0 {
		scaleMin, scaleMax = 1, 1
	}

	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		// Scale attempt budget if height clipping leaves only a fraction of samplingArea eligible.
		ratio := 1.0
		if field != nil {
			// Density rejections also spend attempts, so budget for the share of samples the factor accepts.
			if effectiveArea > 0 && samplingArea > effectiveArea {
				ratio = min(samplingArea/effectiveArea, 100.0)
			}
		} else if eligibleArea > 0 && samplingArea > eligibleArea {
			ratio = min(samplingArea/eligibleArea, 20.0)
		}
		if opts.Reject != nil {
			ratio = min(ratio/max(acceptShare, 0.01), 100.0)
		}
		maxAttempts = max(int(math.Ceil(float64(target)*30*ratio)), 1000)
	}
	maxConsecutiveRejects := max(target*15, 2000)

	// Deterministic PCG PRNG seeded from opts.Seed.
	rng := rand.New(rand.NewPCG(uint64(opts.Seed), uint64(opts.Seed)^0x9e3779b97f4a7c15))

	usePoisson := opts.MinDist > 0
	minDistSq := opts.MinDist * opts.MinDist
	var grid map[scatterGridKey][][3]float64
	if usePoisson {
		grid = make(map[scatterGridKey][][3]float64, target)
	}

	points := make([]ScatterPoint, 0, target)
	consecutiveRejects := 0

	for attempt := 0; attempt < maxAttempts && len(points) < target; attempt++ {
		stats.Attempts++

		// Pick triangle proportional to area.
		uArea := rng.Float64() * samplingArea
		ti := sort.SearchFloat64s(cdf, uArea)
		if ti >= len(eligible) {
			ti = len(eligible) - 1
		}
		tri := eligible[ti]

		// Uniform barycentric sample on triangle.
		r1 := rng.Float64()
		r2 := rng.Float64()
		sq := math.Sqrt(r1)
		b0 := 1 - sq
		b1 := sq * (1 - r2)
		b2 := sq * r2
		p := [3]float64{
			b0*tri.a[0] + b1*tri.b[0] + b2*tri.c[0],
			b0*tri.a[1] + b1*tri.b[1] + b2*tri.c[1],
			b0*tri.a[2] + b1*tri.b[2] + b2*tri.c[2],
		}

		// Elevation band check on exact sampled point.
		if (opts.HasMinHeight && p[1] < opts.MinHeight) || (opts.HasMaxHeight && p[1] > opts.MaxHeight) {
			consecutiveRejects++
			if consecutiveRejects >= maxConsecutiveRejects {
				break
			}
			continue
		}

		// Density factor: thresholded points never place, others place with probability factor/bound. These rejections are expected, so they do not count toward the stall limit.
		var density float64
		if field != nil {
			density = field.Value(tri.idx, b0, b1, b2)
			if density <= 0 || rng.Float64()*tri.bound >= density {
				continue
			}
		}

		// Alignment quaternion from world +Y toward surface normal by opts.NormalAlign.
		qAlign := AlignUpQuat(tri.normal, opts.NormalAlign)
		alignedUp := QuatRotateVec(qAlign, [3]float64{0, 1, 0})

		// Apply sink along negative aligned up-axis before Poisson spacing check so returned Pos satisfies MinDist.
		finalPos := [3]float64{
			p[0] - alignedUp[0]*opts.Sink,
			p[1] - alignedUp[1]*opts.Sink,
			p[2] - alignedUp[2]*opts.Sink,
		}

		// Rejected zones are expected, like density rejections, so they do not count toward the stall limit.
		if opts.Reject != nil && opts.Reject(finalPos) {
			continue
		}

		if usePoisson {
			cell := scatterCellKey(finalPos, opts.MinDist)
			if poissonConflict(grid, cell, finalPos, minDistSq) {
				consecutiveRejects++
				if consecutiveRejects >= maxConsecutiveRejects {
					break
				}
				continue
			}
			grid[cell] = append(grid[cell], finalPos)
		}

		consecutiveRejects = 0

		// Compose local yaw, random pitch/roll tilt, and surface alignment.
		q := qAlign
		if opts.TiltMaxDeg > 0 {
			tiltRad := rng.Float64() * opts.TiltMaxDeg * math.Pi / 180
			azim := rng.Float64() * 2 * math.Pi
			tiltAxis := [3]float64{math.Cos(azim), 0, math.Sin(azim)}
			q = scenecore3.QuatMul(q, QuatFromAxisAngle(tiltAxis, tiltRad))
		}
		if opts.YawRandom {
			yawRad := rng.Float64() * 2 * math.Pi
			q = scenecore3.QuatMul(q, QuatFromAxisAngle([3]float64{0, 1, 0}, yawRad))
		}
		q = QuatNormalize(q)
		rotDeg := QuatToEulerYXZDeg(q)

		scale := scaleMin
		if scaleMax > scaleMin {
			scale = scaleMin + rng.Float64()*(scaleMax-scaleMin)
		}

		instIdx := 0
		if instCount > 1 {
			if len(weightCDF) > 0 {
				uw := rng.Float64()
				instIdx = sort.SearchFloat64s(weightCDF, uw)
				if instIdx >= instCount {
					instIdx = instCount - 1
				}
			} else {
				instIdx = rng.IntN(instCount)
			}
		}

		points = append(points, ScatterPoint{
			Pos:           [3]float64{Round6(finalPos[0]), Round6(finalPos[1]), Round6(finalPos[2])},
			Normal:        [3]float64{Round6(tri.normal[0]), Round6(tri.normal[1]), Round6(tri.normal[2])},
			RotDeg:        [3]float64{Round4(rotDeg[0]), Round4(rotDeg[1]), Round4(rotDeg[2])},
			Quat:          q,
			Scale:         Round6(scale),
			InstanceIndex: instIdx,
			Density:       Round6(density),
		})
	}

	stats.PlacedCount = len(points)
	return points, stats, nil
}

func CloneSceneLayersInto(b *scenemodel.Built, parent *scene3d.Node, nodeMap map[*scene3d.Node]*scene3d.Node) {
	layerNames := make([]string, 0, len(b.Layers))
	for ln := range b.Layers {
		layerNames = append(layerNames, ln)
	}
	sort.Strings(layerNames)
	for _, ln := range layerNames {
		layerNode := b.Layers[ln]
		if layerNode == nil || !layerNode.Visible {
			continue
		}
		for _, ch := range layerNode.Children() {
			if ch == nil || !ch.Visible {
				continue
			}
			if ch.HasTag(scenecore8.ModelFileTag) && ch.Local == math3d.TransformIdentity() {
				// The object that draws a model file is no node of the model.
				nodeMap[ch] = parent
				for _, r := range ch.Children() {
					if r.Visible {
						_ = parent.AddChild(cloneNodeSubtree(r, nodeMap))
					}
				}
				continue
			}
			_ = parent.AddChild(cloneNodeSubtree(ch, nodeMap))
		}
	}
}

func cloneNodeSubtree(src *scene3d.Node, nodeMap map[*scene3d.Node]*scene3d.Node) *scene3d.Node {
	dst := scene3d.NewNode(src.Name)
	dst.SetLocal(src.Local)
	dst.SetLocalBounds(src.LocalBounds)
	dst.Visible = src.Visible
	dst.Enabled = src.Enabled
	dst.Layer = src.Layer
	if extras, ok := src.Attachment(scenemodel.ExtrasAttachmentKey); ok {
		dst.SetAttachment(scenemodel.ExtrasAttachmentKey, extras)
	}
	nodeMap[src] = dst
	for _, ch := range src.Children() {
		if ch == nil || !ch.Visible {
			continue
		}
		_ = dst.AddChild(cloneNodeSubtree(ch, nodeMap))
	}
	return dst
}

// scatterAcceptShare estimates the share of area-weighted surface samples opts.Reject accepts, from a fixed number of samples drawn by their own PRNG so the placement sequence is unchanged.
func scatterAcceptShare(eligible []scatterTri, cdf []float64, samplingArea float64, opts ScatterOptions) float64 {
	const samples = 4096
	rng := rand.New(rand.NewPCG(uint64(opts.Seed)^0x6b6565706f7574, uint64(opts.Seed)+0x2545f4914f6cdd1d))
	accepted := 0
	for range samples {
		ti := sort.SearchFloat64s(cdf, rng.Float64()*samplingArea)
		if ti >= len(eligible) {
			ti = len(eligible) - 1
		}
		tri := eligible[ti]
		sq := math.Sqrt(rng.Float64())
		r2 := rng.Float64()
		b0, b1, b2 := 1-sq, sq*(1-r2), sq*r2
		p := [3]float64{
			b0*tri.a[0] + b1*tri.b[0] + b2*tri.c[0],
			b0*tri.a[1] + b1*tri.b[1] + b2*tri.c[1],
			b0*tri.a[2] + b1*tri.b[2] + b2*tri.c[2],
		}
		up := QuatRotateVec(AlignUpQuat(tri.normal, opts.NormalAlign), [3]float64{0, 1, 0})
		p = [3]float64{p[0] - up[0]*opts.Sink, p[1] - up[1]*opts.Sink, p[2] - up[2]*opts.Sink}
		if !opts.Reject(p) {
			accepted++
		}
	}
	return float64(accepted) / samples
}

func validateScatterOptions(opts *ScatterOptions) error {
	if opts.Count < 0 {
		return fmt.Errorf("scene: scatter count must be >= 0, got %d", opts.Count)
	}
	if math.IsNaN(opts.Density) || math.IsInf(opts.Density, 0) || opts.Density < 0 {
		return fmt.Errorf("scene: scatter density must be finite and >= 0, got %v", opts.Density)
	}
	if opts.Count > 0 && opts.Density > 0 {
		return errors.New("scene: scatter count and density are mutually exclusive")
	}
	if math.IsNaN(opts.MinDist) || math.IsInf(opts.MinDist, 0) || opts.MinDist < 0 {
		return fmt.Errorf("scene: scatter min-dist must be finite and >= 0, got %v", opts.MinDist)
	}
	if math.IsNaN(opts.MaxSlopeDeg) || math.IsInf(opts.MaxSlopeDeg, 0) || opts.MaxSlopeDeg < 0 || opts.MaxSlopeDeg > 180 {
		return fmt.Errorf("scene: scatter max-slope must be in [0, 180], got %v", opts.MaxSlopeDeg)
	}
	if math.IsNaN(opts.MinSlopeDeg) || math.IsInf(opts.MinSlopeDeg, 0) || opts.MinSlopeDeg < 0 || opts.MinSlopeDeg > 180 {
		return fmt.Errorf("scene: scatter min-slope must be in [0, 180], got %v", opts.MinSlopeDeg)
	}
	if opts.HasMinHeight && (math.IsNaN(opts.MinHeight) || math.IsInf(opts.MinHeight, 0)) {
		return fmt.Errorf("scene: scatter min-height must be finite, got %v", opts.MinHeight)
	}
	if opts.HasMaxHeight && (math.IsNaN(opts.MaxHeight) || math.IsInf(opts.MaxHeight, 0)) {
		return fmt.Errorf("scene: scatter max-height must be finite, got %v", opts.MaxHeight)
	}
	if opts.HasMinHeight && opts.HasMaxHeight && opts.MinHeight > opts.MaxHeight {
		return fmt.Errorf("scene: scatter min-height (%v) exceeds max-height (%v)", opts.MinHeight, opts.MaxHeight)
	}
	if math.IsNaN(opts.NormalAlign) || math.IsInf(opts.NormalAlign, 0) || opts.NormalAlign < 0 || opts.NormalAlign > 1 {
		return fmt.Errorf("scene: scatter normal-align must be in [0, 1], got %v", opts.NormalAlign)
	}
	if opts.ScaleMin != 0 || opts.ScaleMax != 0 {
		if math.IsNaN(opts.ScaleMin) || math.IsInf(opts.ScaleMin, 0) || math.IsNaN(opts.ScaleMax) || math.IsInf(opts.ScaleMax, 0) || opts.ScaleMin <= 0 || opts.ScaleMin > opts.ScaleMax {
			return fmt.Errorf("scene: scatter scale range must satisfy 0 < min <= max, got [%v, %v]", opts.ScaleMin, opts.ScaleMax)
		}
	}
	if math.IsNaN(opts.TiltMaxDeg) || math.IsInf(opts.TiltMaxDeg, 0) || opts.TiltMaxDeg < 0 || opts.TiltMaxDeg > 180 {
		return fmt.Errorf("scene: scatter tilt-max must be in [0, 180], got %v", opts.TiltMaxDeg)
	}
	if math.IsNaN(opts.Sink) || math.IsInf(opts.Sink, 0) {
		return fmt.Errorf("scene: scatter sink must be finite, got %v", opts.Sink)
	}
	if len(opts.Weights) > 0 {
		instCount := opts.InstanceCount
		if instCount <= 0 {
			instCount = len(opts.Weights)
			opts.InstanceCount = instCount
		}
		if len(opts.Weights) != instCount {
			return fmt.Errorf("scene: scatter weights length (%d) must match instance count (%d)", len(opts.Weights), instCount)
		}
		var sum float64
		for i, w := range opts.Weights {
			if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
				return fmt.Errorf("scene: scatter weight[%d] must be finite and >= 0, got %v", i, w)
			}
			sum += w
		}
		if sum <= 0 {
			return errors.New("scene: scatter weights must have positive sum")
		}
	}
	return nil
}

func scatterCellKey(p [3]float64, cellSize float64) scatterGridKey {
	return scatterGridKey{
		X: int64(math.Floor(p[0] / cellSize)),
		Y: int64(math.Floor(p[1] / cellSize)),
		Z: int64(math.Floor(p[2] / cellSize)),
	}
}

func poissonConflict(grid map[scatterGridKey][][3]float64, cell scatterGridKey, p [3]float64, minDistSq float64) bool {
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				k := scatterGridKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
				for _, q := range grid[k] {
					rx, ry, rz := p[0]-q[0], p[1]-q[1], p[2]-q[2]
					if rx*rx+ry*ry+rz*rz < minDistSq {
						return true
					}
				}
			}
		}
	}
	return false
}

// clippedTriHeightArea clips triangle (a,b,c) against optional horizontal planes y >= minY and y <= maxY
// using Sutherland-Hodgman polygon clipping and returns the resulting planar area.
func clippedTriHeightArea(a, b, c [3]float64, hasMin bool, minY float64, hasMax bool, maxY float64) float64 {
	poly := [][3]float64{a, b, c}
	if hasMin {
		poly = clipPolyY(poly, minY, true)
		if len(poly) < 3 {
			return 0
		}
	}
	if hasMax {
		poly = clipPolyY(poly, maxY, false)
		if len(poly) < 3 {
			return 0
		}
	}
	var area float64
	p0 := poly[0]
	for i := 1; i+1 < len(poly); i++ {
		e1 := SVecSub(poly[i], p0)
		e2 := SVecSub(poly[i+1], p0)
		area += 0.5 * SVecLen(SVecCross(e1, e2))
	}
	return area
}

func clipPolyY(poly [][3]float64, planeY float64, keepAbove bool) [][3]float64 {
	inside := func(p [3]float64) bool {
		if keepAbove {
			return p[1] >= planeY
		}
		return p[1] <= planeY
	}
	out := make([][3]float64, 0, len(poly)+1)
	n := len(poly)
	for i := range n {
		cur := poly[i]
		prev := poly[(i+n-1)%n]
		curIn := inside(cur)
		prevIn := inside(prev)
		if curIn != prevIn {
			dy := cur[1] - prev[1]
			if math.Abs(dy) > 1e-15 {
				t := (planeY - prev[1]) / dy
				out = append(out, [3]float64{
					prev[0] + t*(cur[0]-prev[0]),
					planeY,
					prev[2] + t*(cur[2]-prev[2]),
				})
			}
		}
		if curIn {
			out = append(out, cur)
		}
	}
	return out
}

func AlignUpQuat(normal [3]float64, align float64) [4]float64 {
	if align <= 0 {
		return [4]float64{0, 0, 0, 1}
	}
	dot := max(-1.0, min(1.0, normal[1])) // dot((0,1,0), normal)
	angle := math.Acos(dot) * align
	if angle < 1e-12 {
		return [4]float64{0, 0, 0, 1}
	}
	// cross((0,1,0), normal) = (normal.z, 0, -normal.x)
	axis := [3]float64{normal[2], 0, -normal[0]}
	axisLen := SVecLen(axis)
	if axisLen < 1e-9 {
		axis = [3]float64{1, 0, 0}
	} else {
		axis[0] /= axisLen
		axis[1] /= axisLen
		axis[2] /= axisLen
	}
	return QuatFromAxisAngle(axis, angle)
}

func QuatFromAxisAngle(axis [3]float64, angle float64) [4]float64 {
	half := 0.5 * angle
	s := math.Sin(half)
	c := math.Cos(half)
	return [4]float64{axis[0] * s, axis[1] * s, axis[2] * s, c}
}

func QuatNormalize(q [4]float64) [4]float64 {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l < 1e-12 {
		return [4]float64{0, 0, 0, 1}
	}
	return [4]float64{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
}

func QuatRotateVec(q [4]float64, v [3]float64) [3]float64 {
	qv := [3]float64{q[0], q[1], q[2]}
	t := SVecCross(qv, v)
	t = [3]float64{2 * t[0], 2 * t[1], 2 * t[2]}
	c := SVecCross(qv, t)
	return [3]float64{
		v[0] + q[3]*t[0] + c[0],
		v[1] + q[3]*t[1] + c[1],
		v[2] + q[3]*t[2] + c[2],
	}
}

// quatToEulerYXZDeg converts a unit quaternion to intrinsic YXZ Euler degrees (pitch X, yaw Y, roll Z),
// matching math3d.QuatFromEuler(pitch, yaw, roll).
func QuatToEulerYXZDeg(q [4]float64) [3]float64 {
	qx, qy, qz, qw := q[0], q[1], q[2], q[3]
	sinPitch := max(-1.0, min(1.0, 2*(qw*qx-qy*qz)))
	pitch := math.Asin(sinPitch)
	var yaw, roll float64
	if math.Abs(math.Cos(pitch)) > 1e-6 {
		r02 := 2 * (qx*qz + qw*qy)
		r22 := 1 - 2*(qx*qx+qy*qy)
		yaw = math.Atan2(r02, r22)
		r10 := 2 * (qx*qy + qw*qz)
		r11 := 1 - 2*(qx*qx+qz*qz)
		roll = math.Atan2(r10, r11)
	} else {
		r20 := 2 * (qx*qz - qw*qy)
		r00 := 1 - 2*(qy*qy+qz*qz)
		yaw = math.Atan2(-r20, r00)
		roll = 0
	}
	const radToDeg = 180 / math.Pi
	return [3]float64{pitch * radToDeg, yaw * radToDeg, roll * radToDeg}
}

func SVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func SVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func SVecLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func Round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func Round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
