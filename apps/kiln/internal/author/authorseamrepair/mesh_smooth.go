package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultSmoothIterations is the default number of smoothing iterations.
	DefaultSmoothIterations = 5
	// MaxSmoothIterations is the maximum number of smoothing iterations.
	MaxSmoothIterations = 200
	// DefaultSmoothFactor is the default smoothing strength in [0, 1].
	DefaultSmoothFactor = 0.5
	// DefaultSmoothAlpha is the default HC original-position anchor weight in [0, 1].
	DefaultSmoothAlpha = 0.1
	// DefaultSmoothBeta is the default HC push-back weight in [0, 1].
	DefaultSmoothBeta = 0.5
	// DefaultSmoothHardAngleDeg is the default crease angle in degrees when recalculating normals.
	DefaultSmoothHardAngleDeg = 60.0

	msmoothPosInvTol     = 1e5 // 1e-5 m spatial welding tolerance for watertight UV seams
	msmoothTaubinMuRatio = -1.02
	msmoothMoveEps       = 1e-9
)

// SmoothMode selects the mesh smoothing algorithm.
type SmoothMode string

const (
	SmoothTaubin    SmoothMode = "taubin"
	SmoothLaplacian SmoothMode = "laplacian"
	SmoothHC        SmoothMode = "hc"
	// SmoothSharpen is the inverse filter (Blender Mesh Filter Sharpen): it pushes each vertex away from a volume-preserving Taubin low-pass of the surface by Factor, exaggerating detail along curvature while leaving the overall shape in place.
	SmoothSharpen SmoothMode = "sharpen"
)

// ParseSmoothMode validates a smoothing algorithm name.
func ParseSmoothMode(s string) (SmoothMode, error) {
	switch SmoothMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", SmoothTaubin:
		return SmoothTaubin, nil
	case SmoothLaplacian:
		return SmoothLaplacian, nil
	case SmoothHC:
		return SmoothHC, nil
	case SmoothSharpen:
		return SmoothSharpen, nil
	default:
		return "", fmt.Errorf("unknown smooth mode %q (want taubin, laplacian, hc or sharpen)", s)
	}
}

// SmoothWeight selects the neighbour weights of the laplacian mode.
type SmoothWeight string

const (
	// SmoothWeightCotangent weights each neighbour by the cotangents of the angles opposite their edge, which keeps triangles from sliding along the surface.
	SmoothWeightCotangent SmoothWeight = "cotangent"
	// SmoothWeightUniform averages the neighbours equally (the umbrella operator), which also evens out triangle sizes along the surface.
	SmoothWeightUniform SmoothWeight = "uniform"
)

// ParseSmoothWeight validates a laplacian weight name; empty is cotangent.
func ParseSmoothWeight(s string) (SmoothWeight, error) {
	switch w := SmoothWeight(strings.ToLower(strings.TrimSpace(s))); w {
	case "":
		return SmoothWeightCotangent, nil
	case SmoothWeightCotangent, SmoothWeightUniform:
		return w, nil
	default:
		return "", fmt.Errorf("unknown smooth weight %q (want cotangent or uniform)", s)
	}
}

// ParseSmoothAxes validates a non-empty subset of "xyz" and returns the per-axis mask and canonical string.
func ParseSmoothAxes(s string) ([3]bool, string, error) {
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
			return [3]bool{}, "", fmt.Errorf("invalid smooth axes %q (want a non-empty subset of xyz)", s)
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

// SmoothOptions configures SmoothMesh and SmoothBuilt.
type SmoothOptions struct {
	Mode           SmoothMode
	Iterations     int
	Factor         float64
	FactorSet      bool
	Alpha          float64
	AlphaSet       bool
	Beta           float64
	BetaSet        bool
	PinBoundaries  bool
	PreserveVolume bool
	Axes           string
	RecalcNormals  bool
	HardAngleDeg   float64
	HardAngleSet   bool
	// Weight is the laplacian mode's neighbour weighting (default cotangent); the other modes always average neighbours uniformly.
	Weight SmoothWeight
}

// DefaultSmoothOptions returns the default smoothing options (Taubin, 5 iterations, factor 0.5, pin boundaries, recalc normals at 60 deg).
func DefaultSmoothOptions() SmoothOptions {
	return SmoothOptions{
		Mode:           SmoothTaubin,
		Iterations:     DefaultSmoothIterations,
		Factor:         DefaultSmoothFactor,
		FactorSet:      true,
		Alpha:          DefaultSmoothAlpha,
		AlphaSet:       true,
		Beta:           DefaultSmoothBeta,
		BetaSet:        true,
		PinBoundaries:  true,
		PreserveVolume: false,
		Axes:           "xyz",
		RecalcNormals:  true,
		HardAngleDeg:   DefaultSmoothHardAngleDeg,
		HardAngleSet:   true,
	}
}

func (o *SmoothOptions) Normalize() ([3]bool, error) {
	mode, err := ParseSmoothMode(string(o.Mode))
	if err != nil {
		return [3]bool{}, fmt.Errorf("smooth: %w", err)
	}
	o.Mode = mode

	if o.Iterations == 0 {
		o.Iterations = DefaultSmoothIterations
	}
	if o.Iterations < 1 {
		o.Iterations = 1
	}
	if o.Iterations > MaxSmoothIterations {
		o.Iterations = MaxSmoothIterations
	}

	if !o.FactorSet && o.Factor == 0 {
		o.Factor = DefaultSmoothFactor
	}
	if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) || o.Factor < 0 || o.Factor > 1 {
		return [3]bool{}, fmt.Errorf("smooth: factor must be in [0, 1], got %v", o.Factor)
	}

	if !o.AlphaSet && o.Alpha == 0 {
		o.Alpha = DefaultSmoothAlpha
	}
	if math.IsNaN(o.Alpha) || math.IsInf(o.Alpha, 0) || o.Alpha < 0 || o.Alpha > 1 {
		return [3]bool{}, fmt.Errorf("smooth: alpha must be in [0, 1], got %v", o.Alpha)
	}

	if !o.BetaSet && o.Beta == 0 {
		o.Beta = DefaultSmoothBeta
	}
	if math.IsNaN(o.Beta) || math.IsInf(o.Beta, 0) || o.Beta < 0 || o.Beta > 1 {
		return [3]bool{}, fmt.Errorf("smooth: beta must be in [0, 1], got %v", o.Beta)
	}

	if !o.HardAngleSet && o.HardAngleDeg == 0 {
		o.HardAngleDeg = DefaultSmoothHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return [3]bool{}, fmt.Errorf("smooth: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}

	weight, err := ParseSmoothWeight(string(o.Weight))
	if err != nil {
		return [3]bool{}, fmt.Errorf("smooth: %w", err)
	}
	o.Weight = weight

	mask, canon, err := ParseSmoothAxes(o.Axes)
	if err != nil {
		return [3]bool{}, fmt.Errorf("smooth: %w", err)
	}
	o.Axes = canon
	return mask, nil
}

// SmoothBounds records the axis-aligned bounding box of the smoothed geometry in metres.
type SmoothBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// SmoothReport summarizes smoothing settings, displacement metrics, volume change and bounds.
type SmoothReport struct {
	Mode                   SmoothMode   `json:"mode"`
	Iterations             int          `json:"iterations"`
	Factor                 float64      `json:"factor"`
	VerticesTotal          int          `json:"verticesTotal"`
	VerticesMoved          int          `json:"verticesMoved"`
	BoundaryVerticesPinned int          `json:"boundaryVerticesPinned"`
	MeanDisplacement       float64      `json:"meanDisplacement"`
	MaxDisplacement        float64      `json:"maxDisplacement"`
	VolumeBefore           float64      `json:"volumeBefore"`
	VolumeAfter            float64      `json:"volumeAfter"`
	Bounds                 SmoothBounds `json:"bounds"`
}

type msmoothPartWork struct {
	part     *scenemodel.Part
	sm       authormeshchair.SeamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	// lod, when set, is the level of detail this work smooths instead of part, and level its number; it is smoothed on its own and stays out of the report.
	lod   *scenemodel.PartLOD
	level int
}

type msmoothPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	Home    int   `json:"-" yaml:"-" xml:"-"`
}

type msmoothEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type msmoothGraph struct {
	vertToGroup []int
	groupPos    [][3]float64
	tris        [][3]int
	adj         [][]int
	isBoundary  []bool
	hasBoundary bool
}

// SmoothMesh applies a smoothing modifier to a single mesh and returns the smoothed mesh and report.
func SmoothMesh(m render3d.Mesh, opts SmoothOptions) (render3d.Mesh, SmoothReport, error) {
	axisMask, err := opts.Normalize()
	if err != nil {
		return render3d.Mesh{}, SmoothReport{}, err
	}
	if len(m.Positions) == 0 {
		return m, SmoothReport{
			Mode:       opts.Mode,
			Iterations: opts.Iterations,
			Factor:     opts.Factor,
		}, nil
	}
	part := scenemodel.Part{Mesh: m}
	ident := math3d.Mat4Identity()
	work := []msmoothPartWork{{
		part:     &part,
		sm:       NewSeamMesh(m, nil, nil),
		worldMat: ident,
		invWorld: ident,
		hasWorld: false,
	}}
	rep := msmoothRunWork(work, opts, axisMask)
	return part.Mesh, rep, nil
}

// SmoothBuilt applies a smoothing modifier to all visible drawable parts of b in place.
func SmoothBuilt(b *scenemodel.Built, opts SmoothOptions) (SmoothReport, error) {
	if b == nil {
		return SmoothReport{}, errors.New("smooth: nil built scene")
	}
	axisMask, err := opts.Normalize()
	if err != nil {
		return SmoothReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []msmoothPartWork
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
			work = append(work, msmoothPartWork{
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
				work = append(work, msmoothPartWork{
					part:     p,
					lod:      lod,
					level:    li + 1,
					sm:       NewSeamMesh(lod.Mesh, lod.VertexColors, nil),
					worldMat: wm,
					invWorld: invWM,
					hasWorld: hasWorld,
				})
			}
		}
	}

	if len(work) == 0 {
		return SmoothReport{
			Mode:       opts.Mode,
			Iterations: opts.Iterations,
			Factor:     opts.Factor,
		}, nil
	}

	return msmoothRunWork(work, opts, axisMask), nil
}

func msmoothRunWork(work []msmoothPartWork, opts SmoothOptions, axisMask [3]bool) SmoothReport {
	afterMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	afterMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var (
		vertsTotal     int
		vertsMoved     int
		boundaryPinned int
		sumDisp        float64
		maxDisp        float64
		volBefore      float64
		volAfter       float64
	)

	places := make([][]math3d.Vec3, len(work))
	for wi := range work {
		w := &work[wi]
		places[wi] = slices.Clone(w.sm.Positions)
		if w.hasWorld {
			for i, p := range places[wi] {
				places[wi][i] = w.worldMat.TransformPoint(p)
			}
		}
	}
	surfaces := joinSurfaces(work, places)

	for _, group := range surfaces.groups {
		// The parts of one surface are smoothed as the one mesh they are pieces of.
		var (
			origWorld [][3]float64
			tris      [][3]uint32
			home      []int
			held      []bool
		)
		for _, wi := range group {
			w := &work[wi]
			base := uint32(len(origWorld))
			hold := opts.holdsTexture() && scenemesh.ReadsTexture(w.part)
			for _, wp := range places[wi] {
				h := wi + 1
				if surfaces.borders[wi].Shared(wp) {
					h = 0
				}
				origWorld = append(origWorld, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)})
				home = append(home, h)
				held = append(held, hold)
			}
			for _, t := range w.sm.Tris {
				tris = append(tris, [3]uint32{base + t[0], base + t[1], base + t[2]})
			}
		}

		isLOD := work[group[0]].lod != nil
		g := msmoothBuildGraph(origWorld, home, tris)
		partVolBefore := msmoothSignedVolume(g.groupPos, g.tris)
		if !isLOD {
			volBefore += math.Abs(partVolBefore)
		}

		pinned := make([]bool, len(g.groupPos))
		if opts.PinBoundaries {
			copy(pinned, g.isBoundary)
			for _, gid := range g.vertToGroup {
				if pinned[gid] && !isLOD {
					boundaryPinned++
				}
			}
		}

		smoothed := msmoothIterate(g, pinned, opts, axisMask)
		if slices.Contains(held, true) {
			msmoothHoldTexture(g, smoothed, held)
		}

		partVolAfter := msmoothSignedVolume(smoothed, g.tris)
		if opts.PreserveVolume && !g.hasBoundary && math.Abs(partVolBefore) > 1e-12 && math.Abs(partVolAfter) > 1e-12 {
			msmoothRestoreVolume(smoothed, pinned, math.Abs(partVolBefore), math.Abs(partVolAfter), axisMask)
			partVolAfter = msmoothSignedVolume(smoothed, g.tris)
		}
		if !isLOD {
			volAfter += math.Abs(partVolAfter)
		}

		// Map welded group positions back to original vertices so UV/hard-edge seams stay watertight.
		first := 0
		for _, wi := range group {
			w := &work[wi]
			for i := range w.sm.Positions {
				gid := g.vertToGroup[first+i]
				op := origWorld[first+i]
				np := op
				if !pinned[gid] {
					gp := smoothed[gid]
					for k := range 3 {
						if axisMask[k] {
							np[k] = gp[k]
						}
					}
				}

				if !isLOD {
					dx, dy, dz := np[0]-op[0], np[1]-op[1], np[2]-op[2]
					d := math.Sqrt(dx*dx + dy*dy + dz*dz)
					if d > msmoothMoveEps {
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
			first += len(w.sm.Positions)
		}

		if opts.RecalcNormals {
			sms := make([]borderMesh, 0, len(group))
			for _, wi := range group {
				w := &work[wi]
				if len(w.sm.Tris) == 0 {
					continue
				}
				ComputeWeightedNormals(&w.sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, 1.0)
				bm := borderMesh{sm: &w.sm}
				if w.hasWorld {
					bm.world = &w.worldMat
				}
				sms = append(sms, bm)
			}
			joinBorderNormals(sms, opts.HardAngleDeg)
			for _, bm := range sms {
				if sm := bm.sm; len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
					tmp, _, _ := sm.ToMesh()
					if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
						sm.Tangents = tmp.Tangents
					}
				}
			}
		}

		for _, wi := range group {
			w := &work[wi]
			if isLOD {
				w.lod.Mesh, w.lod.VertexColors, _ = w.sm.ToMesh()
				continue
			}
			w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.ToMesh()
		}
	}

	meanDisp := 0.0
	if vertsTotal > 0 {
		meanDisp = sumDisp / float64(vertsTotal)
	}

	var bounds SmoothBounds
	if vertsTotal > 0 && !math.IsInf(afterMin[0], 1) {
		bounds = SmoothBounds{
			Min: afterMin,
			Max: afterMax,
			Size: [3]float64{
				afterMax[0] - afterMin[0],
				afterMax[1] - afterMin[1],
				afterMax[2] - afterMin[2],
			},
		}
	}

	return SmoothReport{
		Mode:                   opts.Mode,
		Iterations:             opts.Iterations,
		Factor:                 opts.Factor,
		VerticesTotal:          vertsTotal,
		VerticesMoved:          vertsMoved,
		BoundaryVerticesPinned: boundaryPinned,
		MeanDisplacement:       meanDisp,
		MaxDisplacement:        maxDisp,
		VolumeBefore:           volBefore,
		VolumeAfter:            volAfter,
		Bounds:                 bounds,
	}
}

// msmoothSurfaces are the parts that are pieces of one surface, numbered as in the work they come from, with the borders between them by part.
type msmoothSurfaces struct {
	groups  [][]int
	borders []scenemesh.PartBorders
}

// joinSurfaces finds which parts of work, their vertices at places, meet; the parts of each level of detail meet only each other.
func joinSurfaces(work []msmoothPartWork, places [][]math3d.Vec3) msmoothSurfaces {
	out := msmoothSurfaces{borders: make([]scenemesh.PartBorders, len(work))}
	byLevel := map[int][]int{}
	for wi, w := range work {
		byLevel[w.level] = append(byLevel[w.level], wi)
	}
	// root is the first part of each part's surface, slot the surface's place in out.groups by its root.
	root, slot := make([]int, len(work)), map[int]int{}
	for wi, w := range work {
		level := byLevel[w.level]
		if level[0] == wi {
			parts := make([]scenemesh.BorderPart, len(level))
			for i, li := range level {
				idx := make([]uint32, 0, 3*len(work[li].sm.Tris))
				for _, t := range work[li].sm.Tris {
					idx = append(idx, t[0], t[1], t[2])
				}
				parts[i] = scenemesh.BorderPart{Positions: places[li], Indices: idx}
			}
			borders := scenemesh.MeetingParts(parts)
			for i, li := range level {
				out.borders[li] = borders
				root[li] = level[borders.Group[i]]
			}
		}
		if root[wi] == wi {
			slot[wi] = len(out.groups)
			out.groups = append(out.groups, nil)
		}
		gi := slot[root[wi]]
		out.groups[gi] = append(out.groups[gi], wi)
	}
	return out
}

// holdsTexture reports whether the filter keeps the vertices of a textured part at their places in its texture: every one but the uniform Laplacian, which is asked for to even out the triangles along the surface.
func (o SmoothOptions) holdsTexture() bool {
	return o.Mode != SmoothLaplacian || o.Weight != SmoothWeightUniform
}

// msmoothHoldTexture leaves the vertices held marks only their way across the smoothed surface, along its normal: the way along it slides the texture over the surface, which bends a painted eye that has no bump to smooth.
func msmoothHoldTexture(g msmoothGraph, smoothed [][3]float64, held []bool) {
	normals := make([][3]float64, len(smoothed))
	for _, t := range g.tris {
		c := hfillCross3(hfillSub3(smoothed[t[1]], smoothed[t[0]]), hfillSub3(smoothed[t[2]], smoothed[t[0]]))
		for _, v := range t {
			for k := range 3 {
				normals[v][k] += c[k]
			}
		}
	}
	done := make([]bool, len(smoothed))
	for i, h := range held {
		gid := g.vertToGroup[i]
		if !h || done[gid] {
			continue
		}
		done[gid] = true
		n := normals[gid]
		l := hfillDot3(n, n)
		if l < 1e-300 {
			continue
		}
		along := hfillDot3(hfillSub3(smoothed[gid], g.groupPos[gid]), n) / l
		for k := range 3 {
			smoothed[gid][k] = g.groupPos[gid][k] + along*n[k]
		}
	}
}

// msmoothBuildGraph welds spatially coincident vertices of one home into groups and constructs deterministic adjacency and boundary flags.
func msmoothBuildGraph(positions [][3]float64, home []int, tris [][3]uint32) msmoothGraph {
	n := len(positions)
	vertToGroup := make([]int, n)
	keyToGroup := make(map[msmoothPosKey]int, n)
	var groupSum [][3]float64
	var groupCount []int

	for i, p := range positions {
		k := msmoothPosKey{
			X:    int64(math.Round(p[0] * msmoothPosInvTol)),
			Y:    int64(math.Round(p[1] * msmoothPosInvTol)),
			Z:    int64(math.Round(p[2] * msmoothPosInvTol)),
			Home: home[i],
		}
		gid, exists := keyToGroup[k]
		if !exists {
			gid = len(groupSum)
			keyToGroup[k] = gid
			groupSum = append(groupSum, [3]float64{})
			groupCount = append(groupCount, 0)
		}
		vertToGroup[i] = gid
		groupSum[gid][0] += p[0]
		groupSum[gid][1] += p[1]
		groupSum[gid][2] += p[2]
		groupCount[gid]++
	}

	numGroups := len(groupSum)
	groupPos := make([][3]float64, numGroups)
	for g := range numGroups {
		inv := 1.0 / float64(groupCount[g])
		groupPos[g] = [3]float64{
			groupSum[g][0] * inv,
			groupSum[g][1] * inv,
			groupSum[g][2] * inv,
		}
	}

	weldedTris := make([][3]int, 0, len(tris))
	edgeCounts := make(map[msmoothEdgeKey]int, len(tris)*3/2)
	adjSets := make([]map[int]struct{}, numGroups)

	for _, t := range tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			continue
		}
		a, b, c := vertToGroup[t[0]], vertToGroup[t[1]], vertToGroup[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		weldedTris = append(weldedTris, [3]int{a, b, c})
		edges := [3][2]int{{a, b}, {b, c}, {c, a}}
		for _, e := range edges {
			ek := msmoothMakeEdge(e[0], e[1])
			edgeCounts[ek]++
			if adjSets[e[0]] == nil {
				adjSets[e[0]] = make(map[int]struct{}, 6)
			}
			if adjSets[e[1]] == nil {
				adjSets[e[1]] = make(map[int]struct{}, 6)
			}
			adjSets[e[0]][e[1]] = struct{}{}
			adjSets[e[1]][e[0]] = struct{}{}
		}
	}

	adj := make([][]int, numGroups)
	for g, set := range adjSets {
		if len(set) == 0 {
			continue
		}
		nbs := make([]int, 0, len(set))
		for nb := range set {
			nbs = append(nbs, nb)
		}
		slices.Sort(nbs)
		adj[g] = nbs
	}

	isBoundary := make([]bool, numGroups)
	hasBoundary := false
	for ek, cnt := range edgeCounts {
		if cnt == 1 {
			isBoundary[ek.A] = true
			isBoundary[ek.B] = true
			hasBoundary = true
		}
	}

	return msmoothGraph{
		vertToGroup: vertToGroup,
		groupPos:    groupPos,
		tris:        weldedTris,
		adj:         adj,
		isBoundary:  isBoundary,
		hasBoundary: hasBoundary,
	}
}

func msmoothMakeEdge(a, b int) msmoothEdgeKey {
	if a > b {
		a, b = b, a
	}
	return msmoothEdgeKey{A: a, B: b}
}

func msmoothIterate(g msmoothGraph, pinned []bool, opts SmoothOptions, axisMask [3]bool) [][3]float64 {
	numGroups := len(g.groupPos)
	orig := make([][3]float64, numGroups)
	copy(orig, g.groupPos)
	cur := make([][3]float64, numGroups)
	copy(cur, g.groupPos)

	if opts.Factor == 0 || numGroups == 0 {
		return cur
	}

	tmp := make([][3]float64, numGroups)
	switch opts.Mode {
	case SmoothTaubin:
		lambda := opts.Factor
		mu := msmoothTaubinMuRatio * opts.Factor
		for range opts.Iterations {
			msmoothUmbrellaStep(cur, tmp, g.adj, pinned, lambda, axisMask)
			msmoothUmbrellaStep(tmp, cur, g.adj, pinned, mu, axisMask)
		}

	case SmoothLaplacian:
		for range opts.Iterations {
			if opts.Weight == SmoothWeightUniform {
				msmoothUmbrellaStep(cur, tmp, g.adj, pinned, opts.Factor, axisMask)
			} else {
				msmoothCotangentStep(cur, tmp, g.tris, g.adj, pinned, opts.Factor, axisMask)
			}
			cur, tmp = tmp, cur
		}

	case SmoothSharpen:
		// Unsharp mask: Iterations sets the detail scale of the low-pass, Factor how far each vertex moves away from it. Sharpening the original once, rather than inverting a smoothing step per iteration, keeps the filter stable at any iteration count.
		lambda := DefaultSmoothFactor
		mu := msmoothTaubinMuRatio * lambda
		for range opts.Iterations {
			msmoothUmbrellaStep(cur, tmp, g.adj, pinned, lambda, axisMask)
			msmoothUmbrellaStep(tmp, cur, g.adj, pinned, mu, axisMask)
		}
		for i := range numGroups {
			for k := range 3 {
				cur[i][k] = orig[i][k] + opts.Factor*(orig[i][k]-cur[i][k])
			}
		}

	case SmoothHC:
		bVec := make([][3]float64, numGroups)
		alpha := opts.Alpha
		beta := opts.Beta
		for range opts.Iterations {
			// Step 1: Laplacian pass p_i = q_i + factor * (avg(q_j) - q_i).
			msmoothUmbrellaStep(cur, tmp, g.adj, pinned, opts.Factor, axisMask)

			// Step 2: Compute difference vector b_i = p_i - (alpha*o_i + (1-alpha)*q_i).
			for i := range numGroups {
				if pinned[i] || len(g.adj[i]) == 0 {
					bVec[i] = [3]float64{}
					continue
				}
				for k := range 3 {
					bVec[i][k] = tmp[i][k] - (alpha*orig[i][k] + (1.0-alpha)*cur[i][k])
				}
			}

			// Step 3: Push back p'_i = p_i - (beta*b_i + (1-beta)*avg(b_j)).
			for i := range numGroups {
				if pinned[i] || len(g.adj[i]) == 0 {
					cur[i] = tmp[i]
					continue
				}
				nbs := g.adj[i]
				var avgB [3]float64
				for _, nb := range nbs {
					avgB[0] += bVec[nb][0]
					avgB[1] += bVec[nb][1]
					avgB[2] += bVec[nb][2]
				}
				inv := 1.0 / float64(len(nbs))
				avgB[0] *= inv
				avgB[1] *= inv
				avgB[2] *= inv

				next := cur[i]
				for k := range 3 {
					if axisMask[k] {
						next[k] = tmp[i][k] - (beta*bVec[i][k] + (1.0-beta)*avgB[k])
					}
				}
				cur[i] = next
			}
		}
	}

	return cur
}

func msmoothUmbrellaStep(src, dst [][3]float64, adj [][]int, pinned []bool, weight float64, axisMask [3]bool) {
	for i := range src {
		p := src[i]
		nbs := adj[i]
		if pinned[i] || len(nbs) == 0 {
			dst[i] = p
			continue
		}
		var sum [3]float64
		for _, nb := range nbs {
			q := src[nb]
			sum[0] += q[0]
			sum[1] += q[1]
			sum[2] += q[2]
		}
		inv := 1.0 / float64(len(nbs))
		out := p
		for k := range 3 {
			if axisMask[k] {
				out[k] = p[k] + weight*(sum[k]*inv-p[k])
			}
		}
		dst[i] = out
	}
}

func msmoothCotangentStep(src, dst [][3]float64, tris [][3]int, adj [][]int, pinned []bool, factor float64, axisMask [3]bool) {
	edgeWeights := make(map[msmoothEdgeKey]float64, len(tris)*3/2)
	for _, t := range tris {
		a, b, c := t[0], t[1], t[2]
		pa, pb, pc := src[a], src[b], src[c]
		cotA := msmoothCotangent(pb, pc, pa)
		cotB := msmoothCotangent(pc, pa, pb)
		cotC := msmoothCotangent(pa, pb, pc)
		if cotC > 0 {
			edgeWeights[msmoothMakeEdge(a, b)] += 0.5 * cotC
		}
		if cotA > 0 {
			edgeWeights[msmoothMakeEdge(b, c)] += 0.5 * cotA
		}
		if cotB > 0 {
			edgeWeights[msmoothMakeEdge(c, a)] += 0.5 * cotB
		}
	}

	for i := range src {
		p := src[i]
		nbs := adj[i]
		if pinned[i] || len(nbs) == 0 {
			dst[i] = p
			continue
		}
		var sum [3]float64
		var sumW float64
		for _, nb := range nbs {
			w := edgeWeights[msmoothMakeEdge(i, nb)]
			if w <= 0 {
				continue
			}
			q := src[nb]
			sum[0] += w * q[0]
			sum[1] += w * q[1]
			sum[2] += w * q[2]
			sumW += w
		}
		var avg [3]float64
		if sumW > 1e-12 {
			inv := 1.0 / sumW
			avg = [3]float64{sum[0] * inv, sum[1] * inv, sum[2] * inv}
		} else {
			// Fallback to uniform umbrella weights when all adjacent triangles are obtuse or degenerate.
			var u [3]float64
			for _, nb := range nbs {
				q := src[nb]
				u[0] += q[0]
				u[1] += q[1]
				u[2] += q[2]
			}
			inv := 1.0 / float64(len(nbs))
			avg = [3]float64{u[0] * inv, u[1] * inv, u[2] * inv}
		}

		out := p
		for k := range 3 {
			if axisMask[k] {
				out[k] = p[k] + factor*(avg[k]-p[k])
			}
		}
		dst[i] = out
	}
}

// msmoothCotangent returns max(0, cot(angle at apex)) clamped for numerical stability.
func msmoothCotangent(p1, p2, apex [3]float64) float64 {
	u := [3]float64{p1[0] - apex[0], p1[1] - apex[1], p1[2] - apex[2]}
	v := [3]float64{p2[0] - apex[0], p2[1] - apex[1], p2[2] - apex[2]}
	dot := u[0]*v[0] + u[1]*v[1] + u[2]*v[2]
	cx := u[1]*v[2] - u[2]*v[1]
	cy := u[2]*v[0] - u[0]*v[2]
	cz := u[0]*v[1] - u[1]*v[0]
	crossLen := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if crossLen <= 1e-12 {
		return 0
	}
	cot := dot / crossLen
	if cot < 0 {
		return 0
	}
	if cot > 1e6 {
		return 1e6
	}
	return cot
}

func msmoothSignedVolume(pos [][3]float64, tris [][3]int) float64 {
	var vol6 float64
	for _, t := range tris {
		p0, p1, p2 := pos[t[0]], pos[t[1]], pos[t[2]]
		cx := p1[1]*p2[2] - p1[2]*p2[1]
		cy := p1[2]*p2[0] - p1[0]*p2[2]
		cz := p1[0]*p2[1] - p1[1]*p2[0]
		vol6 += p0[0]*cx + p0[1]*cy + p0[2]*cz
	}
	return vol6 / 6.0
}

func msmoothRestoreVolume(pos [][3]float64, pinned []bool, volBefore, volAfter float64, axisMask [3]bool) {
	activeAxes := 0
	for k := range 3 {
		if axisMask[k] {
			activeAxes++
		}
	}
	if activeAxes == 0 || volBefore <= 1e-12 || volAfter <= 1e-12 {
		return
	}

	scale := math.Pow(volBefore/volAfter, 1.0/float64(activeAxes))
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return
	}
	if scale < 0.5 {
		scale = 0.5
	} else if scale > 2.0 {
		scale = 2.0
	}

	var centroid [3]float64
	var count int
	for i, p := range pos {
		if pinned[i] {
			continue
		}
		centroid[0] += p[0]
		centroid[1] += p[1]
		centroid[2] += p[2]
		count++
	}
	if count == 0 {
		return
	}
	inv := 1.0 / float64(count)
	centroid[0] *= inv
	centroid[1] *= inv
	centroid[2] *= inv

	for i := range pos {
		if pinned[i] {
			continue
		}
		for k := range 3 {
			if axisMask[k] {
				pos[i][k] = centroid[k] + (pos[i][k]-centroid[k])*scale
			}
		}
	}
}
