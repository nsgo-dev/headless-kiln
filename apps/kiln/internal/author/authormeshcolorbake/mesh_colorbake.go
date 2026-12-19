package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshColorBakeMode is the default procedural color bake mode.
	DefaultMeshColorBakeMode = "ao"
	// DefaultMeshColorBakeSamples is the default hemisphere ray count for AO baking.
	DefaultMeshColorBakeSamples = 32
	// DefaultMeshColorBakeContrast is the default gamma/contrast exponent.
	DefaultMeshColorBakeContrast = 1.0
	// DefaultMeshColorBakeColorA is the default low/occluded/bottom hex color.
	DefaultMeshColorBakeColorA = "#1E293B"
	// DefaultMeshColorBakeColorB is the default high/exposed/top hex color.
	DefaultMeshColorBakeColorB = "#FFFFFF"
	// DefaultMeshColorBakeMix is the default blend factor with existing COLOR_0.
	DefaultMeshColorBakeMix = 1.0

	mcbkMinSamples     = 8
	mcbkMaxSamples     = 128
	mcbkMinContrast    = 0.1
	mcbkMaxContrast    = 8.0
	mcbkWeldTolerance  = 1e-5
	mcbkBVHLeafSize    = 8
	mcbkBVHMaxDepth    = 48
	mcbkGoldenRatio    = 0.6180339887498949
	mcbkAutoRadiusFrac = 0.5
)

// MeshColorBakeOptions configures ColorBakeMeshBuilt and ColorBakeMeshGLB.
type MeshColorBakeOptions struct {
	Mode     string
	Samples  int
	Radius   float64
	Contrast float64
	ColorA   string
	ColorB   string
	Invert   bool
	Mix      float64
	MixSet   bool
}

// DefaultMeshColorBakeOptions returns the default vertex color baking options.
func DefaultMeshColorBakeOptions() MeshColorBakeOptions {
	return MeshColorBakeOptions{
		Mode:     DefaultMeshColorBakeMode,
		Samples:  DefaultMeshColorBakeSamples,
		Radius:   0.0,
		Contrast: DefaultMeshColorBakeContrast,
		ColorA:   DefaultMeshColorBakeColorA,
		ColorB:   DefaultMeshColorBakeColorB,
		Invert:   false,
		Mix:      DefaultMeshColorBakeMix,
		MixSet:   true,
	}
}

// MeshColorBakeReport summarizes the baked COLOR_0 attributes written to a mesh.
type MeshColorBakeReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	PrimitivesProcessed int     `json:"primitivesProcessed"`
	VerticesBaked       int     `json:"verticesBaked"`
	Mode                string  `json:"mode"`
	Samples             int     `json:"samples"`
	MinValue            float64 `json:"minValue"`
	MaxValue            float64 `json:"maxValue"`
	MeanValue           float64 `json:"meanValue"`
}

type mcbkNormalizedOpts struct {
	mode     string
	samples  int
	radius   float64
	contrast float64
	colorA   [3]float64
	colorB   [3]float64
	invert   bool
	mix      float64
}

func mcbkNormalizeOptions(opts MeshColorBakeOptions) (mcbkNormalizedOpts, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = DefaultMeshColorBakeMode
	}
	switch mode {
	case "ao", "height", "slope", "curvature", "ao-height":
	default:
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: unknown mode %q (want ao, height, slope, curvature or ao-height)", opts.Mode)
	}

	samples := opts.Samples
	if samples == 0 {
		samples = DefaultMeshColorBakeSamples
	}
	if samples < mcbkMinSamples || samples > mcbkMaxSamples {
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: samples must be in [%d, %d], got %d", mcbkMinSamples, mcbkMaxSamples, samples)
	}

	if math.IsNaN(opts.Radius) || math.IsInf(opts.Radius, 0) || opts.Radius < 0 {
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: radius must be finite and >= 0, got %v", opts.Radius)
	}

	contrast := opts.Contrast
	if contrast == 0 {
		contrast = DefaultMeshColorBakeContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < mcbkMinContrast || contrast > mcbkMaxContrast {
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: contrast must be in [%.1f, %.1f], got %v", mcbkMinContrast, mcbkMaxContrast, contrast)
	}

	hexA := strings.TrimSpace(opts.ColorA)
	if hexA == "" {
		hexA = DefaultMeshColorBakeColorA
	}
	colA, err := mcbkParseHexRGB(hexA)
	if err != nil {
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: color-a: %w", err)
	}

	hexB := strings.TrimSpace(opts.ColorB)
	if hexB == "" {
		hexB = DefaultMeshColorBakeColorB
	}
	colB, err := mcbkParseHexRGB(hexB)
	if err != nil {
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: color-b: %w", err)
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = DefaultMeshColorBakeMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return mcbkNormalizedOpts{}, fmt.Errorf("meshcolorbake: mix must be in [0.0, 1.0], got %v", mix)
	}

	return mcbkNormalizedOpts{
		mode:     mode,
		samples:  samples,
		radius:   opts.Radius,
		contrast: contrast,
		colorA:   colA,
		colorB:   colB,
		invert:   opts.Invert,
		mix:      mix,
	}, nil
}

func mcbkParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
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

type mcbkPartData struct {
	part      *scenemodel.Part
	wPos      [][3]float64
	wNorm     [][3]float64
	weldedIDs []int
	flip      bool
}

type mcbkWeldKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mcbkTriangle struct {
	a, b, c [3]float64
	bMin    [3]float64
	bMax    [3]float64
	cent    [3]float64
}

type mcbkBVHNode struct {
	bMin  [3]float64
	bMax  [3]float64
	left  int
	right int
	start int
	count int
}

type mcbkBVH struct {
	nodes []mcbkBVHNode
	tris  []mcbkTriangle
}

// ColorBakeMeshGLB loads a GLB file from inPath, bakes procedural geometric shading
// into COLOR_0 RGBA vertex colors, and atomically writes the result to outPath while
// preserving positions, normals, UVs, tangents, materials, skinning, and animations.
func ColorBakeMeshGLB(inPath, outPath string, opts MeshColorBakeOptions) (MeshColorBakeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshColorBakeReport{}, errors.New("meshcolorbake: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshColorBakeReport{}, errors.New("meshcolorbake: output path is required")
	}
	if _, err := mcbkNormalizeOptions(opts); err != nil {
		return MeshColorBakeReport{}, err
	}

	built, err := mcbkLoadGLB(inPath)
	if err != nil {
		return MeshColorBakeReport{}, fmt.Errorf("meshcolorbake: load %s: %w", inPath, err)
	}

	rep, err := ColorBakeMeshBuilt(built, opts)
	if err != nil {
		return MeshColorBakeReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	outBytes, _, err := sceneexportglb.ExportGLB(built, modelAnims)
	if err != nil {
		return MeshColorBakeReport{}, fmt.Errorf("meshcolorbake: export %s: %w", outPath, err)
	}

	if err := mcbkWriteAtomic(outPath, outBytes); err != nil {
		return MeshColorBakeReport{}, fmt.Errorf("meshcolorbake: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// ColorBakeMeshBuilt bakes a VEC4 float32 COLOR_0 attribute onto every primitive of b
// according to opts, preserving all other mesh attributes, materials, and skinning.
func ColorBakeMeshBuilt(b *scenemodel.Built, opts MeshColorBakeOptions) (MeshColorBakeReport, error) {
	if b == nil {
		return MeshColorBakeReport{}, errors.New("meshcolorbake: nil built scene")
	}
	cfg, err := mcbkNormalizeOptions(opts)
	if err != nil {
		return MeshColorBakeReport{}, err
	}

	parts, bMin, bMax, totalVerts := mcbkCollectParts(b)
	rep := MeshColorBakeReport{
		PrimitivesProcessed: len(parts),
		VerticesBaked:       totalVerts,
		Mode:                cfg.mode,
		Samples:             cfg.samples,
	}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, nil
	}

	diagLen := mcbkVecLen(mcbkVecSub(bMax, bMin))
	spanY := bMax[1] - bMin[1]

	weldedPos, weldedNorm, weldedNeighbors, allTris := mcbkBuildTopology(parts)

	var aoByWelded []float64
	if cfg.mode == "ao" || cfg.mode == "ao-height" {
		bvh := mcbkBuildBVH(allTris)
		dirs := mcbkHemisphereSamples(cfg.samples)
		maxDist := cfg.radius
		if maxDist <= 0 {
			maxDist = mcbkAutoRadiusFrac * diagLen
		}
		if maxDist < 1e-4 {
			maxDist = 1e-4
		}
		eps := math.Max(1e-3*diagLen, 1e-5)
		tMin := math.Max(1e-6*diagLen, 1e-7)

		aoByWelded = make([]float64, len(weldedPos))
		for wi := range weldedPos {
			aoByWelded[wi] = mcbkEvalAO(bvh, weldedPos[wi], weldedNorm[wi], dirs, eps, tMin, maxDist)
		}
	}

	var curvByWelded []float64
	if cfg.mode == "curvature" {
		curvByWelded = mcbkComputeCurvature(weldedPos, weldedNorm, weldedNeighbors)
	}

	minVal := math.Inf(1)
	maxVal := math.Inf(-1)
	sumVal := 0.0

	for pi := range parts {
		pd := &parts[pi]
		p := pd.part
		m := &p.Mesh
		n := len(m.Positions)

		existing, hasExisting := mcbkReadExistingColors(p, m)
		hadPacked := len(m.Colors) == n
		dst := make([]math3d.Vec4, n)

		for vi := range n {
			wID := pd.weldedIDs[vi]
			var t float64
			switch cfg.mode {
			case "ao":
				t = aoByWelded[wID]
			case "height":
				if spanY > 1e-12 {
					t = mcbkClamp01((pd.wPos[vi][1] - bMin[1]) / spanY)
				} else {
					t = 0.5
				}
			case "slope":
				t = mcbkClamp01(pd.wNorm[vi][1])
			case "curvature":
				t = curvByWelded[wID]
			case "ao-height":
				h := 0.5
				if spanY > 1e-12 {
					h = mcbkClamp01((pd.wPos[vi][1] - bMin[1]) / spanY)
				}
				t = aoByWelded[wID] * h
			}

			t = mcbkClamp01(t)
			if cfg.contrast != 1.0 {
				if t <= 0 {
					t = 0
				} else {
					t = math.Pow(t, cfg.contrast)
				}
			}
			if cfg.invert {
				t = 1.0 - t
			}
			t = mcbkClamp01(t)

			if t < minVal {
				minVal = t
			}
			if t > maxVal {
				maxVal = t
			}
			sumVal += t

			baked := [4]float64{
				mcbkLerp(cfg.colorA[0], cfg.colorB[0], t),
				mcbkLerp(cfg.colorA[1], cfg.colorB[1], t),
				mcbkLerp(cfg.colorA[2], cfg.colorB[2], t),
				1.0,
			}

			base := [4]float64{1, 1, 1, 1}
			if hasExisting {
				ec := existing[vi]
				base = [4]float64{float64(ec.X), float64(ec.Y), float64(ec.Z), float64(ec.W)}
			}

			out := [4]float64{
				mcbkClamp01(mcbkLerp(base[0], baked[0], cfg.mix)),
				mcbkClamp01(mcbkLerp(base[1], baked[1], cfg.mix)),
				mcbkClamp01(mcbkLerp(base[2], baked[2], cfg.mix)),
				mcbkClamp01(mcbkLerp(base[3], baked[3], cfg.mix)),
			}

			dst[vi] = math3d.Vec4{
				X: float32(out[0]),
				Y: float32(out[1]),
				Z: float32(out[2]),
				W: float32(out[3]),
			}
		}

		p.VertexColors = dst
		m.LinearColors = slices.Clone(dst)
		if hadPacked {
			for vi, c := range dst {
				m.Colors[vi] = mcbkPackColor(c)
			}
		}
	}

	rep.MinValue = minVal
	rep.MaxValue = maxVal
	rep.MeanValue = sumVal / float64(totalVerts)
	return rep, nil
}

func mcbkCollectParts(b *scenemodel.Built) ([]mcbkPartData, [3]float64, [3]float64, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []mcbkPartData
	totalVerts := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		nmat, flip := mcbkNormalMatrix(wm)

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
			hasNormals := len(p.Mesh.Normals) == n
			if hasNormals {
				for i, nm := range p.Mesh.Normals {
					tn := mcbkMulMat3Vec(nmat, [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)})
					if mcbkVecLen(tn) > 1e-12 {
						wNorm[i] = mcbkVecNorm(tn)
					}
				}
			}

			needFallback := !hasNormals
			if !needFallback {
				for i := range n {
					if mcbkVecLen(wNorm[i]) < 1e-12 {
						needFallback = true
						break
					}
				}
			}
			if needFallback {
				mcbkFallbackNormals(wPos, p.Mesh.Indices, flip, wNorm)
			}

			parts = append(parts, mcbkPartData{
				part:      p,
				wPos:      wPos,
				wNorm:     wNorm,
				weldedIDs: make([]int, n),
				flip:      flip,
			})
			totalVerts += n
		}
	}

	return parts, bMin, bMax, totalVerts
}

func mcbkFallbackNormals(wPos [][3]float64, indices []uint32, flip bool, out [][3]float64) {
	n := len(wPos)
	accum := make([][3]float64, n)
	triCount := len(indices) / 3
	if len(indices) == 0 {
		triCount = n / 3
	}
	for ti := range triCount {
		var i0, i1, i2 int
		if len(indices) > 0 {
			i0 = int(indices[ti*3])
			i1 = int(indices[ti*3+1])
			i2 = int(indices[ti*3+2])
		} else {
			i0, i1, i2 = ti*3, ti*3+1, ti*3+2
		}
		if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
			continue
		}
		a, b, c := wPos[i0], wPos[i1], wPos[i2]
		if flip {
			b, c = c, b
		}
		fn := mcbkVecCross(mcbkVecSub(b, a), mcbkVecSub(c, a))
		accum[i0] = mcbkVecAdd(accum[i0], fn)
		accum[i1] = mcbkVecAdd(accum[i1], fn)
		accum[i2] = mcbkVecAdd(accum[i2], fn)
	}
	for i := range n {
		if mcbkVecLen(out[i]) < 1e-12 {
			if mcbkVecLen(accum[i]) > 1e-12 {
				out[i] = mcbkVecNorm(accum[i])
			} else {
				out[i] = [3]float64{0, 1, 0}
			}
		}
	}
}

func mcbkBuildTopology(parts []mcbkPartData) (
	weldedPos [][3]float64,
	weldedNorm [][3]float64,
	weldedNeighbors [][]int,
	allTris []mcbkTriangle,
) {
	weldMap := make(map[mcbkWeldKey]int)
	var posSum [][3]float64
	var posCount []int
	var normAccum [][3]float64
	var fallbackNormAccum [][3]float64

	invTol := 1.0 / mcbkWeldTolerance
	for pi := range parts {
		pd := &parts[pi]
		for vi, pt := range pd.wPos {
			key := mcbkWeldKey{
				X: int64(math.Round(pt[0] * invTol)),
				Y: int64(math.Round(pt[1] * invTol)),
				Z: int64(math.Round(pt[2] * invTol)),
			}
			id, ok := weldMap[key]
			if !ok {
				id = len(posSum)
				weldMap[key] = id
				posSum = append(posSum, [3]float64{})
				posCount = append(posCount, 0)
				normAccum = append(normAccum, [3]float64{})
				fallbackNormAccum = append(fallbackNormAccum, [3]float64{})
			}
			pd.weldedIDs[vi] = id
			posSum[id] = mcbkVecAdd(posSum[id], pt)
			posCount[id]++
			fallbackNormAccum[id] = mcbkVecAdd(fallbackNormAccum[id], pd.wNorm[vi])
		}
	}

	numWelded := len(posSum)
	weldedPos = make([][3]float64, numWelded)
	for i := range numWelded {
		inv := 1.0 / float64(posCount[i])
		weldedPos[i] = [3]float64{posSum[i][0] * inv, posSum[i][1] * inv, posSum[i][2] * inv}
	}

	neighborSets := make([]map[int]struct{}, numWelded)
	addEdge := func(u, v int) {
		if u == v {
			return
		}
		if neighborSets[u] == nil {
			neighborSets[u] = make(map[int]struct{})
		}
		if neighborSets[v] == nil {
			neighborSets[v] = make(map[int]struct{})
		}
		neighborSets[u][v] = struct{}{}
		neighborSets[v][u] = struct{}{}
	}

	for pi := range parts {
		pd := &parts[pi]
		m := &pd.part.Mesh
		n := len(pd.wPos)
		triCount := len(m.Indices) / 3
		if len(m.Indices) == 0 {
			triCount = n / 3
		}
		for ti := range triCount {
			var i0, i1, i2 int
			if len(m.Indices) > 0 {
				i0 = int(m.Indices[ti*3])
				i1 = int(m.Indices[ti*3+1])
				i2 = int(m.Indices[ti*3+2])
			} else {
				i0, i1, i2 = ti*3, ti*3+1, ti*3+2
			}
			if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
				continue
			}
			a, b, c := pd.wPos[i0], pd.wPos[i1], pd.wPos[i2]
			if pd.flip {
				b, c = c, b
			}
			fn := mcbkVecCross(mcbkVecSub(b, a), mcbkVecSub(c, a))
			if mcbkVecLen(fn) < 1e-14 {
				continue
			}

			w0, w1, w2 := pd.weldedIDs[i0], pd.weldedIDs[i1], pd.weldedIDs[i2]
			normAccum[w0] = mcbkVecAdd(normAccum[w0], fn)
			normAccum[w1] = mcbkVecAdd(normAccum[w1], fn)
			normAccum[w2] = mcbkVecAdd(normAccum[w2], fn)

			addEdge(w0, w1)
			addEdge(w1, w2)
			addEdge(w2, w0)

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
			allTris = append(allTris, mcbkTriangle{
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

	weldedNorm = make([][3]float64, numWelded)
	weldedNeighbors = make([][]int, numWelded)
	for i := range numWelded {
		if mcbkVecLen(normAccum[i]) > 1e-12 {
			weldedNorm[i] = mcbkVecNorm(normAccum[i])
		} else if mcbkVecLen(fallbackNormAccum[i]) > 1e-12 {
			weldedNorm[i] = mcbkVecNorm(fallbackNormAccum[i])
		} else {
			weldedNorm[i] = [3]float64{0, 1, 0}
		}
		if len(neighborSets[i]) > 0 {
			nbrs := make([]int, 0, len(neighborSets[i]))
			for nb := range neighborSets[i] {
				nbrs = append(nbrs, nb)
			}
			sort.Ints(nbrs)
			weldedNeighbors[i] = nbrs
		}
	}

	return weldedPos, weldedNorm, weldedNeighbors, allTris
}

func mcbkComputeCurvature(weldedPos, weldedNorm [][3]float64, weldedNeighbors [][]int) []float64 {
	out := make([]float64, len(weldedPos))
	for i := range weldedPos {
		nbrs := weldedNeighbors[i]
		if len(nbrs) == 0 {
			out[i] = 0.5
			continue
		}
		p := weldedPos[i]
		n := weldedNorm[i]
		sum := 0.0
		count := 0
		for _, j := range nbrs {
			e := mcbkVecSub(weldedPos[j], p)
			le := mcbkVecLen(e)
			if le < 1e-12 {
				continue
			}
			// Neighbors bending away from the outward normal indicate convex ridges (> 0);
			// neighbors bending toward the outward normal indicate concave cavities (< 0).
			proj := -mcbkVecDot(e, n) / le
			sum += proj
			count++
		}
		if count == 0 {
			out[i] = 0.5
			continue
		}
		mean := sum / float64(count)
		out[i] = mcbkClamp01(0.5 + 0.5*mean)
	}
	return out
}

func mcbkHemisphereSamples(n int) [][3]float64 {
	dirs := make([][3]float64, n)
	for i := range n {
		z := (float64(i) + 0.5) / float64(n)
		r := math.Sqrt(math.Max(0, 1.0-z*z))
		phi := 2.0 * math.Pi * float64(i) * mcbkGoldenRatio
		dirs[i] = [3]float64{r * math.Cos(phi), r * math.Sin(phi), z}
	}
	return dirs
}

func mcbkOrthoBasis(n [3]float64) ([3]float64, [3]float64) {
	var up [3]float64
	if math.Abs(n[1]) < 0.9 {
		up = [3]float64{0, 1, 0}
	} else {
		up = [3]float64{1, 0, 0}
	}
	t := mcbkVecNorm(mcbkVecCross(up, n))
	b := mcbkVecCross(n, t)
	return t, b
}

func mcbkEvalAO(bvh *mcbkBVH, pos, normal [3]float64, localDirs [][3]float64, eps, tMin, maxDist float64) float64 {
	if bvh == nil || len(bvh.nodes) == 0 || len(localDirs) == 0 {
		return 1.0
	}
	tangent, bitangent := mcbkOrthoBasis(normal)
	origin := mcbkVecAdd(pos, mcbkVecScale(normal, eps))

	unoccluded := 0
	for _, d := range localDirs {
		worldDir := [3]float64{
			tangent[0]*d[0] + bitangent[0]*d[1] + normal[0]*d[2],
			tangent[1]*d[0] + bitangent[1]*d[1] + normal[1]*d[2],
			tangent[2]*d[0] + bitangent[2]*d[1] + normal[2]*d[2],
		}
		if !bvh.AnyHit(origin, worldDir, tMin, maxDist) {
			unoccluded++
		}
	}
	return float64(unoccluded) / float64(len(localDirs))
}

func mcbkBuildBVH(tris []mcbkTriangle) *mcbkBVH {
	bvh := &mcbkBVH{
		tris: make([]mcbkTriangle, len(tris)),
	}
	copy(bvh.tris, tris)
	if len(bvh.tris) == 0 {
		return bvh
	}
	bvh.nodes = make([]mcbkBVHNode, 0, len(bvh.tris)*2)
	bvh.BuildNode(0, len(bvh.tris), 0)
	return bvh
}

func (b *mcbkBVH) BuildNode(start, end, depth int) int {
	idx := len(b.nodes)
	b.nodes = append(b.nodes, mcbkBVHNode{left: -1, right: -1})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		tr := &b.tris[i]
		for k := range 3 {
			if tr.bMin[k] < bMin[k] {
				bMin[k] = tr.bMin[k]
			}
			if tr.bMax[k] > bMax[k] {
				bMax[k] = tr.bMax[k]
			}
			if tr.cent[k] < cMin[k] {
				cMin[k] = tr.cent[k]
			}
			if tr.cent[k] > cMax[k] {
				cMax[k] = tr.cent[k]
			}
		}
	}

	count := end - start
	b.nodes[idx].bMin = bMin
	b.nodes[idx].bMax = bMax

	if count <= mcbkBVHLeafSize || depth >= mcbkBVHMaxDepth {
		b.nodes[idx].start = start
		b.nodes[idx].count = count
		return idx
	}

	axis := 0
	ext0 := cMax[0] - cMin[0]
	ext1 := cMax[1] - cMin[1]
	ext2 := cMax[2] - cMin[2]
	if ext1 > ext0 {
		axis = 1
		ext0 = ext1
	}
	if ext2 > ext0 {
		axis = 2
	}

	sub := b.tris[start:end]
	sort.Slice(sub, func(i, j int) bool {
		if sub[i].cent[axis] != sub[j].cent[axis] {
			return sub[i].cent[axis] < sub[j].cent[axis]
		}
		if sub[i].cent[0] != sub[j].cent[0] {
			return sub[i].cent[0] < sub[j].cent[0]
		}
		if sub[i].cent[1] != sub[j].cent[1] {
			return sub[i].cent[1] < sub[j].cent[1]
		}
		return sub[i].cent[2] < sub[j].cent[2]
	})

	mid := start + count/2
	left := b.BuildNode(start, mid, depth+1)
	right := b.BuildNode(mid, end, depth+1)
	b.nodes[idx].left = left
	b.nodes[idx].right = right
	return idx
}

func (b *mcbkBVH) AnyHit(orig, dir [3]float64, tMin, tMax float64) bool {
	if len(b.nodes) == 0 {
		return false
	}
	var invDir [3]float64
	for k := range 3 {
		if math.Abs(dir[k]) > 1e-15 {
			invDir[k] = 1.0 / dir[k]
		} else {
			invDir[k] = math.Inf(1)
		}
	}

	var stack [64]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if !mcbkRayIntersectsAABB(orig, invDir, node.bMin, node.bMax, tMin, tMax) {
			continue
		}
		if node.count > 0 {
			for i := node.start; i < node.start+node.count; i++ {
				if mcbkRayIntersectsTri(orig, dir, &b.tris[i], tMin, tMax) {
					return true
				}
			}
			continue
		}
		if node.left >= 0 && sp < len(stack) {
			stack[sp] = node.left
			sp++
		}
		if node.right >= 0 && sp < len(stack) {
			stack[sp] = node.right
			sp++
		}
	}
	return false
}

// mcbkRayIntersectsAABB reports whether the ray orig + t*dir meets the box for some t in [tMin, tMax]. An axis the ray runs parallel to (an infinite invDir) bounds no t when orig lies in its slab, faces included, and misses otherwise: the slab formula there would keep only one side of an origin on a face.
func mcbkRayIntersectsAABB(orig, invDir, bMin, bMax [3]float64, tMin, tMax float64) bool {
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
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMax < tMin {
			return false
		}
	}
	return true
}

func mcbkRayIntersectsTri(orig, dir [3]float64, tr *mcbkTriangle, tMin, tMax float64) bool {
	e1 := mcbkVecSub(tr.b, tr.a)
	e2 := mcbkVecSub(tr.c, tr.a)
	p := mcbkVecCross(dir, e2)
	det := mcbkVecDot(e1, p)
	if math.Abs(det) < 1e-12 {
		return false
	}
	invDet := 1.0 / det
	tVec := mcbkVecSub(orig, tr.a)
	u := mcbkVecDot(tVec, p) * invDet
	if u < 0 || u > 1 {
		return false
	}
	q := mcbkVecCross(tVec, e1)
	v := mcbkVecDot(dir, q) * invDet
	if v < 0 || u+v > 1 {
		return false
	}
	t := mcbkVecDot(e2, q) * invDet
	return t >= tMin && t <= tMax
}

func mcbkReadExistingColors(p *scenemodel.Part, m *render3d.Mesh) ([]math3d.Vec4, bool) {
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
			out[i] = mcbkUnpackColor(c)
		}
		return out, true
	}
	return nil, false
}

func mcbkUnpackColor(c core.Color) math3d.Vec4 {
	return math3d.Vec4{
		X: float32((c>>24)&0xff) / 255.0,
		Y: float32((c>>16)&0xff) / 255.0,
		Z: float32((c>>8)&0xff) / 255.0,
		W: float32(c&0xff) / 255.0,
	}
}

func mcbkPackColor(v math3d.Vec4) core.Color {
	toByte := func(x float32) core.Color {
		return core.Color(math.Round(mcbkClamp01(float64(x)) * 255.0))
	}
	return (toByte(v.X) << 24) | (toByte(v.Y) << 16) | (toByte(v.Z) << 8) | toByte(v.W)
}

func mcbkLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_meshcolorbake_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("asset", "asset", base), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, errors.New(d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, errors.New("empty built scene")
	}
	return sc.Built, nil
}

func mcbkWriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-meshcolorbake-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func mcbkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mcbkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mcbkNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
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
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, det < 0
}

func mcbkMulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func mcbkVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcbkVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcbkVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcbkVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcbkVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcbkVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcbkVecNorm(a [3]float64) [3]float64 {
	l := mcbkVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
