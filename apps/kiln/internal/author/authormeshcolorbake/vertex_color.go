package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultVertexColorContrast is the default contrast multiplier around 0.5 (identity).
	DefaultVertexColorContrast = 1.0
	// DefaultVertexColorSamples is the default hemisphere ray count per vertex for AO mode.
	DefaultVertexColorSamples = 16
	// DefaultVertexColorSlopeThreshold is the default normal.Y threshold for slope mode.
	DefaultVertexColorSlopeThreshold = 0.5
	// DefaultVertexColorSlopeSoftness is the default transition softness for slope mode.
	DefaultVertexColorSlopeSoftness = 0.5

	vcolWeldTolerance = 1e-5
	vcolBVHLeafSize   = 8
	vcolBVHMaxDepth   = 48
	vcolGoldenRatio   = 0.6180339887498949
)

// VertexColorMode selects the geometric or shader baking mode for BakeVertexColorBuilt.
type VertexColorMode string

const (
	VertexColorHeight    VertexColorMode = "height"
	VertexColorAO        VertexColorMode = "ao"
	VertexColorSlope     VertexColorMode = "slope"
	VertexColorWind      VertexColorMode = "wind"
	VertexColorCurvature VertexColorMode = "curvature"
	VertexColorIsland    VertexColorMode = "island"
)

// ParseVertexColorMode validates and normalizes a vertex color baking mode string.
func ParseVertexColorMode(s string) (VertexColorMode, error) {
	switch VertexColorMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", VertexColorHeight:
		return VertexColorHeight, nil
	case VertexColorAO:
		return VertexColorAO, nil
	case VertexColorSlope:
		return VertexColorSlope, nil
	case VertexColorWind:
		return VertexColorWind, nil
	case VertexColorCurvature:
		return VertexColorCurvature, nil
	case VertexColorIsland:
		return VertexColorIsland, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want height, ao, slope, wind, curvature or island)", s)
	}
}

// VertexColorChannel selects which COLOR_0 channel(s) to write.
type VertexColorChannel string

const (
	VertexColorChannelRGBA VertexColorChannel = "rgba"
	VertexColorChannelR    VertexColorChannel = "r"
	VertexColorChannelG    VertexColorChannel = "g"
	VertexColorChannelB    VertexColorChannel = "b"
	VertexColorChannelA    VertexColorChannel = "a"
)

// ParseVertexColorChannel validates and normalizes a COLOR_0 channel target.
func ParseVertexColorChannel(s string) (VertexColorChannel, error) {
	switch VertexColorChannel(strings.ToLower(strings.TrimSpace(s))) {
	case "", VertexColorChannelRGBA:
		return VertexColorChannelRGBA, nil
	case VertexColorChannelR:
		return VertexColorChannelR, nil
	case VertexColorChannelG:
		return VertexColorChannelG, nil
	case VertexColorChannelB:
		return VertexColorChannelB, nil
	case VertexColorChannelA:
		return VertexColorChannelA, nil
	default:
		return "", fmt.Errorf("unknown channel %q (want rgba, r, g, b or a)", s)
	}
}

// ParseVertexColorHexRGB parses a 6-digit hex RGB color ("#rrggbb" or "rrggbb") into [0, 1] channels.
func ParseVertexColorHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #rrggbb)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

// VertexColorOptions configures BakeVertexColorBuilt.
type VertexColorOptions struct {
	Mode              VertexColorMode
	Channel           VertexColorChannel
	Invert            bool
	Contrast          float64
	ContrastSet       bool
	Samples           int
	Radius            float64 // 0 = auto 20% of mesh diagonal
	BottomColor       *[3]float64
	TopColor          *[3]float64
	SlopeThreshold    float64
	SlopeThresholdSet bool
	SlopeSoftness     float64
}

func (o *VertexColorOptions) vcolNormalize() error {
	mode, err := ParseVertexColorMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("vcol: %w", err)
	}
	o.Mode = mode

	ch, err := ParseVertexColorChannel(string(o.Channel))
	if err != nil {
		return fmt.Errorf("vcol: %w", err)
	}
	o.Channel = ch

	if !o.ContrastSet && o.Contrast == 0 {
		o.Contrast = DefaultVertexColorContrast
	}
	if math.IsNaN(o.Contrast) || math.IsInf(o.Contrast, 0) || o.Contrast < 0 {
		return fmt.Errorf("vcol: contrast must be >= 0, got %v", o.Contrast)
	}

	if o.Samples == 0 {
		o.Samples = DefaultVertexColorSamples
	}
	if o.Samples < 1 {
		return fmt.Errorf("vcol: samples must be >= 1, got %d", o.Samples)
	}

	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
		return fmt.Errorf("vcol: radius must be >= 0, got %v", o.Radius)
	}

	if !o.SlopeThresholdSet && o.SlopeThreshold == 0 {
		o.SlopeThreshold = DefaultVertexColorSlopeThreshold
	}
	if math.IsNaN(o.SlopeThreshold) || math.IsInf(o.SlopeThreshold, 0) || o.SlopeThreshold < -1 || o.SlopeThreshold > 1 {
		return fmt.Errorf("vcol: slope-threshold must be in [-1, 1], got %v", o.SlopeThreshold)
	}
	if o.SlopeSoftness == 0 {
		o.SlopeSoftness = DefaultVertexColorSlopeSoftness
	}
	if math.IsNaN(o.SlopeSoftness) || math.IsInf(o.SlopeSoftness, 0) || o.SlopeSoftness <= 0 {
		return fmt.Errorf("vcol: slope-softness must be > 0, got %v", o.SlopeSoftness)
	}
	return nil
}

// VertexColorReport summarizes the baked COLOR_0 attributes across a built scene.
type VertexColorReport struct {
	Mode            string     `json:"mode"`
	Channel         string     `json:"channel"`
	VerticesColored int        `json:"verticesColored"`
	PartsColored    int        `json:"partsColored"`
	MinRGBA         [4]float64 `json:"minRGBA"`
	MaxRGBA         [4]float64 `json:"maxRGBA"`
	MeanRGBA        [4]float64 `json:"meanRGBA"`
	Islands         int        `json:"islands"`
}

type vcolPartData struct {
	part      *scenemodel.Part
	wPos      [][3]float64
	wNorm     [][3]float64
	weldedIDs []int
	flip      bool
}

type vcolWeldKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type vcolTriangle struct {
	a, b, c [3]float64
	bMin    [3]float64
	bMax    [3]float64
	cent    [3]float64
}

type vcolBVHNode struct {
	bMin  [3]float64
	bMax  [3]float64
	left  int
	right int
	start int
	count int
}

type vcolBVH struct {
	nodes []vcolBVHNode
	tris  []vcolTriangle
}

// BakeVertexColorBuilt bakes a VEC4 FLOAT32 COLOR_0 attribute onto every primitive of b
// according to opts, preserving all other mesh attributes, skinning and materials.
func BakeVertexColorBuilt(b *scenemodel.Built, opts VertexColorOptions) (VertexColorReport, error) {
	if b == nil {
		return VertexColorReport{}, errors.New("vcol: nil built scene")
	}
	if err := opts.vcolNormalize(); err != nil {
		return VertexColorReport{}, err
	}

	parts, boundsMin, boundsMax, totalVerts := vcolCollectParts(b)
	rep := VertexColorReport{
		Mode:    string(opts.Mode),
		Channel: string(opts.Channel),
	}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, nil
	}

	diag := vcolVecLen(vcolVecSub(boundsMax, boundsMin))

	// Build global welded topology, smooth normals, neighbor graph, and connected islands.
	weldedPos, weldedSmoothNorm, weldedNeighbors, islandOfWelded, islandCount, allTris := vcolBuildTopology(parts)
	rep.Islands = islandCount

	// Precompute mode-specific global data.
	var bvh *vcolBVH
	var aoDirs [][3]float64
	var aoMaxDist, aoEps, aoTMin float64
	if opts.Mode == VertexColorAO {
		bvh = vcolBuildBVH(allTris)
		aoDirs = vcolHemisphereSamples(opts.Samples)
		aoMaxDist = opts.Radius
		if aoMaxDist <= 0 {
			aoMaxDist = 0.2 * diag
		}
		if aoMaxDist < 1e-4 {
			aoMaxDist = 1e-4
		}
		aoEps = math.Max(1e-3*diag, 1e-5)
		aoTMin = math.Max(1e-6*diag, 1e-7)
	}

	var curvatureVals []float64
	if opts.Mode == VertexColorCurvature {
		curvatureVals = vcolComputeCurvature(weldedPos, weldedSmoothNorm, weldedNeighbors)
	}

	// Wind mode radial bounds around XZ bounding box center.
	cx := 0.5 * (boundsMin[0] + boundsMax[0])
	cz := 0.5 * (boundsMin[2] + boundsMax[2])
	maxRadial := 0.0
	if opts.Mode == VertexColorWind {
		for i := range parts {
			for _, p := range parts[i].wPos {
				r := math.Hypot(p[0]-cx, p[2]-cz)
				if r > maxRadial {
					maxRadial = r
				}
			}
		}
	}

	// Height mode tint endpoints.
	useHeightTint := opts.Mode == VertexColorHeight && (opts.BottomColor != nil || opts.TopColor != nil)
	bottomRGB := [3]float64{0, 0, 0}
	topRGB := [3]float64{1, 1, 1}
	if opts.BottomColor != nil {
		bottomRGB = *opts.BottomColor
	}
	if opts.TopColor != nil {
		topRGB = *opts.TopColor
	}

	spanY := boundsMax[1] - boundsMin[1]
	minRGBA := [4]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)}
	maxRGBA := [4]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var sumRGBA [4]float64

	for pi := range parts {
		pd := &parts[pi]
		p := pd.part
		m := &p.Mesh
		n := len(m.Positions)
		rep.PartsColored++
		rep.VerticesColored += n

		hadLinearColors := len(m.LinearColors) == n
		hadPackedColors := len(m.Colors) == n
		existing, hadExisting := vcolReadExistingColors(p, m)

		dst := make([]math3d.Vec4, n)
		for vi := range n {
			wID := pd.weldedIDs[vi]
			islID := islandOfWelded[wID]

			var rawRGBA [4]float64
			var scalar float64

			switch opts.Mode {
			case VertexColorHeight:
				t := 0.5
				if spanY > 1e-12 {
					t = vcolClamp01((pd.wPos[vi][1] - boundsMin[1]) / spanY)
				}
				scalar = vcolApplyCurve(t, opts.Contrast, opts.Invert)
				if useHeightTint {
					rawRGBA = [4]float64{
						vcolLerp(bottomRGB[0], topRGB[0], scalar),
						vcolLerp(bottomRGB[1], topRGB[1], scalar),
						vcolLerp(bottomRGB[2], topRGB[2], scalar),
						1.0,
					}
				} else {
					rawRGBA = [4]float64{scalar, scalar, scalar, 1.0}
				}

			case VertexColorAO:
				ao := vcolEvalAO(bvh, pd.wPos[vi], pd.wNorm[vi], weldedSmoothNorm[wID], aoDirs, aoEps, aoTMin, aoMaxDist)
				scalar = vcolApplyCurve(ao, opts.Contrast, opts.Invert)
				rawRGBA = [4]float64{scalar, scalar, scalar, 1.0}

			case VertexColorSlope:
				ny := pd.wNorm[vi][1]
				s := vcolClamp01((ny - opts.SlopeThreshold) / opts.SlopeSoftness)
				scalar = vcolApplyCurve(s, opts.Contrast, opts.Invert)
				rawRGBA = [4]float64{scalar, scalar, scalar, 1.0}

			case VertexColorWind:
				h := 0.0
				if spanY > 1e-12 {
					h = vcolClamp01((pd.wPos[vi][1] - boundsMin[1]) / spanY)
				}
				r := 0.0
				if maxRadial > 1e-12 {
					r = vcolClamp01(math.Hypot(pd.wPos[vi][0]-cx, pd.wPos[vi][2]-cz) / maxRadial)
				}
				phase := vcolIslandPhase(islID)
				rOut := vcolApplyCurve(h, opts.Contrast, opts.Invert)
				gOut := vcolApplyCurve(r, opts.Contrast, opts.Invert)
				bOut := vcolApplyCurve(phase, opts.Contrast, opts.Invert)
				scalar = rOut
				rawRGBA = [4]float64{rOut, gOut, bOut, 1.0}

			case VertexColorCurvature:
				c := curvatureVals[wID]
				scalar = vcolApplyCurve(c, opts.Contrast, opts.Invert)
				rawRGBA = [4]float64{scalar, scalar, scalar, 1.0}

			case VertexColorIsland:
				rgb := vcolIslandColor(islID)
				normID := 1.0
				if islandCount > 1 {
					normID = float64(islID) / float64(islandCount-1)
				}
				rOut := vcolApplyCurve(rgb[0], opts.Contrast, opts.Invert)
				gOut := vcolApplyCurve(rgb[1], opts.Contrast, opts.Invert)
				bOut := vcolApplyCurve(rgb[2], opts.Contrast, opts.Invert)
				scalar = vcolApplyCurve(normID, opts.Contrast, opts.Invert)
				rawRGBA = [4]float64{rOut, gOut, bOut, vcolClamp01(normID)}
			}

			var out [4]float64
			if opts.Channel == VertexColorChannelRGBA {
				out = rawRGBA
			} else {
				if hadExisting {
					out = [4]float64{
						float64(existing[vi].X),
						float64(existing[vi].Y),
						float64(existing[vi].Z),
						float64(existing[vi].W),
					}
				} else {
					out = [4]float64{1, 1, 1, 1}
				}
				switch opts.Channel {
				case VertexColorChannelR:
					out[0] = scalar
				case VertexColorChannelG:
					out[1] = scalar
				case VertexColorChannelB:
					out[2] = scalar
				case VertexColorChannelA:
					out[3] = scalar
				}
			}

			c := math3d.Vec4{
				X: float32(vcolClamp01(out[0])),
				Y: float32(vcolClamp01(out[1])),
				Z: float32(vcolClamp01(out[2])),
				W: float32(vcolClamp01(out[3])),
			}
			dst[vi] = c

			vals := [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
			for k := range 4 {
				if vals[k] < minRGBA[k] {
					minRGBA[k] = vals[k]
				}
				if vals[k] > maxRGBA[k] {
					maxRGBA[k] = vals[k]
				}
				sumRGBA[k] += vals[k]
			}
		}

		p.VertexColors = dst
		if hadLinearColors {
			m.LinearColors = append(m.LinearColors[:0], dst...)
		}
		if hadPackedColors {
			for vi, c := range dst {
				m.Colors[vi] = vcolPackColor(c)
			}
		}
	}

	invN := 1.0 / float64(rep.VerticesColored)
	for k := range 4 {
		rep.MinRGBA[k] = minRGBA[k]
		rep.MaxRGBA[k] = maxRGBA[k]
		rep.MeanRGBA[k] = sumRGBA[k] * invN
	}
	return rep, nil
}

func vcolCollectParts(b *scenemodel.Built) ([]vcolPartData, [3]float64, [3]float64, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []vcolPartData
	totalVerts := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		nmat, flip := vcolNormalMatrix(wm)

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			wPos := make([][3]float64, n)
			for i, v := range p.Mesh.Positions {
				wp := wm.TransformPoint(v)
				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = pt
				for k := range 3 {
					if pt[k] < bMin[k] {
						bMin[k] = pt[k]
					}
					if pt[k] > bMax[k] {
						bMax[k] = pt[k]
					}
				}
			}

			wNorm := make([][3]float64, n)
			if len(p.Mesh.Normals) == n {
				for i, nm := range p.Mesh.Normals {
					wn := vcolTransformNormal(nmat, [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)})
					wNorm[i] = vcolVecNorm(wn, [3]float64{0, 1, 0})
				}
			} else {
				vcolComputeFallbackNormals(wPos, p.Mesh.Indices, flip, wNorm)
			}

			parts = append(parts, vcolPartData{
				part:  p,
				wPos:  wPos,
				wNorm: wNorm,
				flip:  flip,
			})
			totalVerts += n
		}
	}

	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	return parts, bMin, bMax, totalVerts
}

func vcolBuildTopology(parts []vcolPartData) ([][3]float64, [][3]float64, [][]int, []int, int, []vcolTriangle) {
	weldMap := make(map[vcolWeldKey]int)
	var weldedPos [][3]float64

	for pi := range parts {
		pd := &parts[pi]
		n := len(pd.wPos)
		pd.weldedIDs = make([]int, n)
		for vi, p := range pd.wPos {
			key := vcolWeldKey{
				X: int64(math.Round(p[0] / vcolWeldTolerance)),
				Y: int64(math.Round(p[1] / vcolWeldTolerance)),
				Z: int64(math.Round(p[2] / vcolWeldTolerance)),
			}
			id, ok := weldMap[key]
			if !ok {
				id = len(weldedPos)
				weldMap[key] = id
				weldedPos = append(weldedPos, p)
			}
			pd.weldedIDs[vi] = id
		}
	}

	numW := len(weldedPos)
	parent := make([]int, numW)
	for i := range numW {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	smoothAcc := make([][3]float64, numW)
	neighborSet := make([]map[int]struct{}, numW)
	addEdge := func(a, b int) {
		if a == b {
			return
		}
		if neighborSet[a] == nil {
			neighborSet[a] = make(map[int]struct{}, 6)
		}
		neighborSet[a][b] = struct{}{}
		if neighborSet[b] == nil {
			neighborSet[b] = make(map[int]struct{}, 6)
		}
		neighborSet[b][a] = struct{}{}
	}

	var allTris []vcolTriangle
	for pi := range parts {
		pd := &parts[pi]
		m := &pd.part.Mesh
		n := len(pd.wPos)
		triCount := vcolTriCount(m)
		for ti := range triCount {
			i0, i1, i2 := vcolTriIndices(m, ti)
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			if pd.flip {
				i1, i2 = i2, i1
			}
			a, b, c := pd.wPos[i0], pd.wPos[i1], pd.wPos[i2]
			e1 := vcolVecSub(b, a)
			e2 := vcolVecSub(c, a)
			fn := vcolVecCross(e1, e2)

			w0, w1, w2 := pd.weldedIDs[i0], pd.weldedIDs[i1], pd.weldedIDs[i2]
			union(w0, w1)
			union(w1, w2)
			addEdge(w0, w1)
			addEdge(w1, w2)
			addEdge(w2, w0)

			if vcolVecLenSq(fn) > 1e-24 {
				smoothAcc[w0] = vcolVecAdd(smoothAcc[w0], fn)
				smoothAcc[w1] = vcolVecAdd(smoothAcc[w1], fn)
				smoothAcc[w2] = vcolVecAdd(smoothAcc[w2], fn)

				tMin := [3]float64{
					math.Min(a[0], math.Min(b[0], c[0])),
					math.Min(a[1], math.Min(b[1], c[1])),
					math.Min(a[2], math.Min(b[2], c[2])),
				}
				tMax := [3]float64{
					math.Max(a[0], math.Max(b[0], c[0])),
					math.Max(a[1], math.Max(b[1], c[1])),
					math.Max(a[2], math.Max(b[2], c[2])),
				}
				allTris = append(allTris, vcolTriangle{
					a: a, b: b, c: c,
					bMin: tMin,
					bMax: tMax,
					cent: [3]float64{
						(a[0] + b[0] + c[0]) / 3.0,
						(a[1] + b[1] + c[1]) / 3.0,
						(a[2] + b[2] + c[2]) / 3.0,
					},
				})
			}
		}
	}

	weldedSmoothNorm := make([][3]float64, numW)
	for i := range numW {
		weldedSmoothNorm[i] = vcolVecNorm(smoothAcc[i], [3]float64{0, 1, 0})
	}

	weldedNeighbors := make([][]int, numW)
	for i, set := range neighborSet {
		if len(set) == 0 {
			continue
		}
		list := make([]int, 0, len(set))
		for nb := range set {
			list = append(list, nb)
		}
		sort.Ints(list)
		weldedNeighbors[i] = list
	}

	// Collect unique island roots and sort them deterministically by min world position.
	type vcolIslandInfo struct {
		root int
		minP [3]float64
	}
	rootMap := make(map[int]int)
	var islands []vcolIslandInfo
	for w := range numW {
		r := find(w)
		idx, ok := rootMap[r]
		if !ok {
			idx = len(islands)
			rootMap[r] = idx
			islands = append(islands, vcolIslandInfo{root: r, minP: weldedPos[w]})
		} else {
			p := weldedPos[w]
			cur := islands[idx].minP
			if p[0] < cur[0] || (p[0] == cur[0] && (p[1] < cur[1] || (p[1] == cur[1] && p[2] < cur[2]))) {
				islands[idx].minP = p
			}
		}
	}

	sort.Slice(islands, func(i, j int) bool {
		a, b := islands[i].minP, islands[j].minP
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if a[1] != b[1] {
			return a[1] < b[1]
		}
		if a[2] != b[2] {
			return a[2] < b[2]
		}
		return islands[i].root < islands[j].root
	})

	rootToIsland := make(map[int]int, len(islands))
	for id, info := range islands {
		rootToIsland[info.root] = id
	}

	islandOfWelded := make([]int, numW)
	for w := range numW {
		islandOfWelded[w] = rootToIsland[find(w)]
	}

	return weldedPos, weldedSmoothNorm, weldedNeighbors, islandOfWelded, len(islands), allTris
}

// vcolComputeCurvature computes a scale-invariant discrete mean curvature mask per welded vertex:
// 0.5 = flat, > 0.5 = convex worn edge, < 0.5 = concave crevice.
func vcolComputeCurvature(pos, smoothNorm [][3]float64, neighbors [][]int) []float64 {
	n := len(pos)
	out := make([]float64, n)
	for i := range n {
		nbs := neighbors[i]
		if len(nbs) == 0 {
			out[i] = 0.5
			continue
		}
		ni := smoothNorm[i]
		pi := pos[i]
		sum := 0.0
		count := 0
		for _, j := range nbs {
			d := vcolVecSub(pos[j], pi)
			l := vcolVecLen(d)
			if l < 1e-12 {
				continue
			}
			u := [3]float64{d[0] / l, d[1] / l, d[2] / l}
			// On a convex surface, neighbor j bends away from ni (-dot(ni, u) > 0)
			// and nj tilts toward u (dot(nj - ni, u) > 0).
			// On a concave crease, both terms are negative; on a flat plane, both are 0.
			term := 0.5 * (vcolVecDot(vcolVecSub(smoothNorm[j], ni), u) - vcolVecDot(ni, u))
			sum += term
			count++
		}
		if count == 0 {
			out[i] = 0.5
			continue
		}
		meanK := sum / float64(count)
		out[i] = vcolClamp01(0.5 + 0.5*meanK)
	}
	return out
}

func vcolHemisphereSamples(n int) [][3]float64 {
	dirs := make([][3]float64, n)
	for i := range n {
		r := math.Sqrt((float64(i) + 0.5) / float64(n))
		phi := 2.0 * math.Pi * vcolFrac(float64(i)*vcolGoldenRatio)
		x := r * math.Cos(phi)
		y := r * math.Sin(phi)
		z := math.Sqrt(math.Max(0, 1.0-r*r))
		dirs[i] = [3]float64{x, y, z}
	}
	return dirs
}

func vcolBuildONB(n [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.999 {
		up = [3]float64{1, 0, 0}
	}
	t := vcolVecNorm(vcolVecCross(up, n), [3]float64{1, 0, 0})
	b := vcolVecCross(n, t)
	return t, b
}

func vcolEvalAO(bvh *vcolBVH, pos, faceNorm, smoothNorm [3]float64, dirs [][3]float64, eps, tMin, maxDist float64) float64 {
	if bvh == nil || len(bvh.nodes) == 0 || len(dirs) == 0 {
		return 1.0
	}
	offsetDir := smoothNorm
	if vcolVecLenSq(offsetDir) < 1e-12 || vcolVecDot(offsetDir, faceNorm) < 0.05 {
		offsetDir = faceNorm
	}
	orig := [3]float64{
		pos[0] + eps*offsetDir[0],
		pos[1] + eps*offsetDir[1],
		pos[2] + eps*offsetDir[2],
	}
	tAxis, bAxis := vcolBuildONB(faceNorm)
	unoccluded := 0
	for _, d := range dirs {
		dir := [3]float64{
			d[0]*tAxis[0] + d[1]*bAxis[0] + d[2]*faceNorm[0],
			d[0]*tAxis[1] + d[1]*bAxis[1] + d[2]*faceNorm[1],
			d[0]*tAxis[2] + d[1]*bAxis[2] + d[2]*faceNorm[2],
		}
		if !bvh.vcolOccluded(orig, dir, tMin, maxDist) {
			unoccluded++
		}
	}
	return float64(unoccluded) / float64(len(dirs))
}

func vcolBuildBVH(tris []vcolTriangle) *vcolBVH {
	if len(tris) == 0 {
		return nil
	}
	bvh := &vcolBVH{
		tris:  append([]vcolTriangle(nil), tris...),
		nodes: make([]vcolBVHNode, 0, len(tris)),
	}
	bvh.vcolBuildNode(0, len(bvh.tris), 0)
	return bvh
}

func (b *vcolBVH) vcolBuildNode(start, end, depth int) int {
	idx := len(b.nodes)
	b.nodes = append(b.nodes, vcolBVHNode{left: -1, right: -1})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		t := &b.tris[i]
		for k := range 3 {
			if t.bMin[k] < bMin[k] {
				bMin[k] = t.bMin[k]
			}
			if t.bMax[k] > bMax[k] {
				bMax[k] = t.bMax[k]
			}
			if t.cent[k] < cMin[k] {
				cMin[k] = t.cent[k]
			}
			if t.cent[k] > cMax[k] {
				cMax[k] = t.cent[k]
			}
		}
	}

	count := end - start
	if count <= vcolBVHLeafSize || depth >= vcolBVHMaxDepth {
		b.nodes[idx] = vcolBVHNode{bMin: bMin, bMax: bMax, left: -1, right: -1, start: start, count: count}
		return idx
	}

	axis := 0
	ext := cMax[0] - cMin[0]
	if e1 := cMax[1] - cMin[1]; e1 > ext {
		axis = 1
		ext = e1
	}
	if e2 := cMax[2] - cMin[2]; e2 > ext {
		axis = 2
		ext = e2
	}
	if ext < 1e-12 {
		b.nodes[idx] = vcolBVHNode{bMin: bMin, bMax: bMax, left: -1, right: -1, start: start, count: count}
		return idx
	}

	midVal := 0.5 * (cMin[axis] + cMax[axis])
	mid := start
	for i := start; i < end; i++ {
		if b.tris[i].cent[axis] < midVal {
			b.tris[mid], b.tris[i] = b.tris[i], b.tris[mid]
			mid++
		}
	}
	if mid == start || mid == end {
		mid = start + count/2
	}

	left := b.vcolBuildNode(start, mid, depth+1)
	right := b.vcolBuildNode(mid, end, depth+1)
	b.nodes[idx] = vcolBVHNode{bMin: bMin, bMax: bMax, left: left, right: right}
	return idx
}

func (b *vcolBVH) vcolOccluded(orig, dir [3]float64, tMin, tMax float64) bool {
	invDir := [3]float64{
		vcolSafeInv(dir[0]),
		vcolSafeInv(dir[1]),
		vcolSafeInv(dir[2]),
	}
	var stack [64]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		nd := &b.nodes[stack[sp]]
		if !vcolRayIntersectsAABB(orig, invDir, nd.bMin, nd.bMax, tMin, tMax) {
			continue
		}
		if nd.left < 0 {
			for i := nd.start; i < nd.start+nd.count; i++ {
				if vcolRayIntersectsTri(orig, dir, &b.tris[i], tMin, tMax) {
					return true
				}
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp] = nd.left
			stack[sp+1] = nd.right
			sp += 2
		}
	}
	return false
}

// vcolSafeInv returns 1/v, infinite where the ray runs parallel to an axis, which vcolRayIntersectsAABB tests apart.
func vcolSafeInv(v float64) float64 {
	if math.Abs(v) < 1e-18 {
		return math.Inf(1)
	}
	return 1.0 / v
}

// vcolRayIntersectsAABB reports whether the ray orig + t*dir, with invDir from vcolSafeInv, meets the box for some t in [tMin, tMax]. An axis the ray runs parallel to (an infinite invDir) bounds no t when orig lies in its slab, faces included, and misses otherwise: the slab formula there would keep only one side of an origin on a face.
func vcolRayIntersectsAABB(orig, invDir, bMin, bMax [3]float64, tMin, tMax float64) bool {
	lo, hi := tMin, tMax
	for k := range 3 {
		if math.IsInf(invDir[k], 0) {
			if orig[k] < bMin[k] || orig[k] > bMax[k] {
				return false
			}
			continue
		}
		t0 := (bMin[k] - orig[k]) * invDir[k]
		t1 := (bMax[k] - orig[k]) * invDir[k]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > lo {
			lo = t0
		}
		if t1 < hi {
			hi = t1
		}
		if hi < lo {
			return false
		}
	}
	return true
}

func vcolRayIntersectsTri(orig, dir [3]float64, tri *vcolTriangle, tMin, tMax float64) bool {
	e1 := vcolVecSub(tri.b, tri.a)
	e2 := vcolVecSub(tri.c, tri.a)
	pvec := vcolVecCross(dir, e2)
	det := vcolVecDot(e1, pvec)
	if math.Abs(det) < 1e-12 {
		return false
	}
	invDet := 1.0 / det
	tvec := vcolVecSub(orig, tri.a)
	u := vcolVecDot(tvec, pvec) * invDet
	if u < 0 || u > 1 {
		return false
	}
	qvec := vcolVecCross(tvec, e1)
	v := vcolVecDot(dir, qvec) * invDet
	if v < 0 || u+v > 1 {
		return false
	}
	t := vcolVecDot(e2, qvec) * invDet
	return t >= tMin && t <= tMax
}

func vcolIslandPhase(id int) float64 {
	return vcolFrac(float64(id+1) * vcolGoldenRatio)
}

func vcolIslandColor(id int) [3]float64 {
	h := vcolFrac(float64(id) * vcolGoldenRatio)
	return vcolHSVToRGB(h, 0.75, 0.90)
}

func vcolHSVToRGB(h, s, v float64) [3]float64 {
	h6 := h * 6.0
	sector := int(math.Floor(h6)) % 6
	f := h6 - math.Floor(h6)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))
	switch sector {
	case 0:
		return [3]float64{v, t, p}
	case 1:
		return [3]float64{q, v, p}
	case 2:
		return [3]float64{p, v, t}
	case 3:
		return [3]float64{p, q, v}
	case 4:
		return [3]float64{t, p, v}
	default:
		return [3]float64{v, p, q}
	}
}

func vcolApplyCurve(v, contrast float64, invert bool) float64 {
	out := vcolClamp01((v-0.5)*contrast + 0.5)
	if invert {
		out = 1.0 - out
	}
	return vcolClamp01(out)
}

func vcolReadExistingColors(p *scenemodel.Part, m *render3d.Mesh) ([]math3d.Vec4, bool) {
	n := len(m.Positions)
	if len(p.VertexColors) == n {
		return p.VertexColors, true
	}
	if len(m.LinearColors) == n {
		return m.LinearColors, true
	}
	if len(m.Colors) == n {
		out := make([]math3d.Vec4, n)
		for i, c := range m.Colors {
			out[i] = vcolUnpackColor(c)
		}
		return out, true
	}
	return nil, false
}

func vcolUnpackColor(c core.Color) math3d.Vec4 {
	return math3d.Vec4{
		X: float32((c>>24)&0xff) / 255.0,
		Y: float32((c>>16)&0xff) / 255.0,
		Z: float32((c>>8)&0xff) / 255.0,
		W: float32(c&0xff) / 255.0,
	}
}

func vcolPackColor(v math3d.Vec4) core.Color {
	toByte := func(x float32) core.Color {
		c := vcolClamp01(float64(x))
		return core.Color(math.Round(c * 255.0))
	}
	return (toByte(v.X) << 24) | (toByte(v.Y) << 16) | (toByte(v.Z) << 8) | toByte(v.W)
}

func vcolNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
	// Upper 3x3 of column-major Mat4.
	a00, a01, a02 := float64(m[0]), float64(m[4]), float64(m[8])
	a10, a11, a12 := float64(m[1]), float64(m[5]), float64(m[9])
	a20, a21, a22 := float64(m[2]), float64(m[6]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10

	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) < 1e-12 {
		return [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, false
	}
	invDet := 1.0 / det
	// Row-major inverse-transpose (cofactor matrix / det).
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, det < 0
}

func vcolTransformNormal(nm [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		nm[0]*v[0] + nm[1]*v[1] + nm[2]*v[2],
		nm[3]*v[0] + nm[4]*v[1] + nm[5]*v[2],
		nm[6]*v[0] + nm[7]*v[1] + nm[8]*v[2],
	}
}

func vcolComputeFallbackNormals(wPos [][3]float64, indices []uint32, flip bool, out [][3]float64) {
	n := len(wPos)
	triCount := len(indices) / 3
	if len(indices) == 0 {
		triCount = n / 3
	}
	for ti := range triCount {
		var i0, i1, i2 int
		if len(indices) > 0 {
			i0, i1, i2 = int(indices[ti*3]), int(indices[ti*3+1]), int(indices[ti*3+2])
		} else {
			i0, i1, i2 = ti*3, ti*3+1, ti*3+2
		}
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		if flip {
			i1, i2 = i2, i1
		}
		fn := vcolVecCross(vcolVecSub(wPos[i1], wPos[i0]), vcolVecSub(wPos[i2], wPos[i0]))
		out[i0] = vcolVecAdd(out[i0], fn)
		out[i1] = vcolVecAdd(out[i1], fn)
		out[i2] = vcolVecAdd(out[i2], fn)
	}
	for i := range n {
		out[i] = vcolVecNorm(out[i], [3]float64{0, 1, 0})
	}
}

func vcolTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func vcolTriIndices(m *render3d.Mesh, ti int) (int, int, int) {
	if len(m.Indices) > 0 {
		return int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
	}
	return ti * 3, ti*3 + 1, ti*3 + 2
}

func vcolClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func vcolFrac(x float64) float64 {
	return x - math.Floor(x)
}

func vcolLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func vcolVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vcolVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vcolVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func vcolVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vcolVecLenSq(v [3]float64) float64 {
	return v[0]*v[0] + v[1]*v[1] + v[2]*v[2]
}

func vcolVecLen(v [3]float64) float64 {
	return math.Sqrt(vcolVecLenSq(v))
}

func vcolVecNorm(v, fallback [3]float64) [3]float64 {
	l := vcolVecLen(v)
	if l < 1e-12 {
		return fallback
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
