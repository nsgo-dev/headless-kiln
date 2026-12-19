package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultVtxBakeSamples is the default hemisphere ray count per vertex for AO and pack modes.
	DefaultVtxBakeSamples = 16
	// MinVtxBakeSamples is the minimum allowed hemisphere ray count per vertex.
	MinVtxBakeSamples = 4
	// MaxVtxBakeSamples is the maximum allowed hemisphere ray count per vertex.
	MaxVtxBakeSamples = 64
	// DefaultVtxBakeContrast is the default contrast multiplier around 0.5.
	DefaultVtxBakeContrast = 1.0
	// MinVtxBakeContrast is the minimum allowed contrast multiplier.
	MinVtxBakeContrast = 0.1
	// MaxVtxBakeContrast is the maximum allowed contrast multiplier.
	MaxVtxBakeContrast = 4.0
	// DefaultVtxBakeSeed is the default deterministic seed for island colors.
	DefaultVtxBakeSeed int64 = 1

	vbakWeldTol     = 1e-5
	vbakBVHLeafSize = 8
	vbakBVHMaxDepth = 48
	vbakGoldenRatio = 0.6180339887498949
)

// VtxBakeMode selects what procedural vertex mask is baked into COLOR_0.
type VtxBakeMode string

const (
	VtxBakeModeAO        VtxBakeMode = "ao"
	VtxBakeModeCurvature VtxBakeMode = "curvature"
	VtxBakeModeHeight    VtxBakeMode = "height"
	VtxBakeModeSlope     VtxBakeMode = "slope"
	VtxBakeModeIsland    VtxBakeMode = "island"
	VtxBakeModePack      VtxBakeMode = "pack"
)

// ListVtxBakeModes returns all supported vertex-bake modes in canonical order.
func ListVtxBakeModes() []VtxBakeMode {
	return []VtxBakeMode{
		VtxBakeModeAO,
		VtxBakeModeCurvature,
		VtxBakeModeHeight,
		VtxBakeModeSlope,
		VtxBakeModeIsland,
		VtxBakeModePack,
	}
}

// ParseVtxBakeMode validates and normalizes a vertex-bake mode string.
func ParseVtxBakeMode(s string) (VtxBakeMode, error) {
	switch VtxBakeMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", VtxBakeModeAO:
		return VtxBakeModeAO, nil
	case VtxBakeModeCurvature:
		return VtxBakeModeCurvature, nil
	case VtxBakeModeHeight:
		return VtxBakeModeHeight, nil
	case VtxBakeModeSlope:
		return VtxBakeModeSlope, nil
	case VtxBakeModeIsland:
		return VtxBakeModeIsland, nil
	case VtxBakeModePack:
		return VtxBakeModePack, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want ao, curvature, height, slope, island or pack)", s)
	}
}

// VtxBakeOptions configures BakeVertexColorsBuilt and BakeVertexColorsGLB.
type VtxBakeOptions struct {
	Mode     VtxBakeMode
	Samples  int
	Radius   float64
	Contrast float64
	Invert   bool
	Seed     int64
}

func (o *VtxBakeOptions) vbakNormalize() error {
	mode, err := ParseVtxBakeMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("vtxbake: %w", err)
	}
	o.Mode = mode

	if o.Samples == 0 {
		o.Samples = DefaultVtxBakeSamples
	}
	if o.Samples < MinVtxBakeSamples || o.Samples > MaxVtxBakeSamples {
		return fmt.Errorf("vtxbake: samples must be between %d and %d, got %d", MinVtxBakeSamples, MaxVtxBakeSamples, o.Samples)
	}

	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
		return fmt.Errorf("vtxbake: radius must be >= 0, got %v", o.Radius)
	}

	if o.Contrast == 0 {
		o.Contrast = DefaultVtxBakeContrast
	}
	if math.IsNaN(o.Contrast) || math.IsInf(o.Contrast, 0) || o.Contrast < MinVtxBakeContrast || o.Contrast > MaxVtxBakeContrast {
		return fmt.Errorf("vtxbake: contrast must be between %.1f and %.1f, got %v", MinVtxBakeContrast, MaxVtxBakeContrast, o.Contrast)
	}

	if o.Seed == 0 {
		o.Seed = DefaultVtxBakeSeed
	}
	return nil
}

// VtxBakeReport summarizes the baked COLOR_0 attributes produced by a vertex bake.
type VtxBakeReport struct {
	Input     string     `json:"input,omitempty"`
	Output    string     `json:"output,omitempty"`
	Mode      string     `json:"mode"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Islands   int        `json:"islands"`
	MeanRGBA  [4]float64 `json:"meanRGBA"`
	MinRGBA   [4]float64 `json:"minRGBA"`
	MaxRGBA   [4]float64 `json:"maxRGBA"`
}

type vbakPartData struct {
	part      *scenemodel.Part
	wPos      [][3]float64
	wNorm     [][3]float64
	weldedIDs []int
	flip      bool
}

type vbakWeldKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type vbakTriangle struct {
	a, b, c [3]float64
	bMin    [3]float64
	bMax    [3]float64
	cent    [3]float64
}

type vbakBVHNode struct {
	bMin  [3]float64
	bMax  [3]float64
	left  int
	right int
	start int
	count int
}

type vbakBVH struct {
	nodes []vbakBVHNode
	tris  []vbakTriangle
}

// BakeVertexColorsGLB loads a GLB file from inPath, bakes procedural vertex colors into COLOR_0
// according to opts, and atomically writes the resulting GLB to outPath while preserving
// existing geometry, normals, UVs, tangents, materials, skinning and animations.
func BakeVertexColorsGLB(inPath, outPath string, opts VtxBakeOptions) (VtxBakeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return VtxBakeReport{}, errors.New("vtxbake: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return VtxBakeReport{}, errors.New("vtxbake: output path is required")
	}
	if err := opts.vbakNormalize(); err != nil {
		return VtxBakeReport{}, err
	}

	built, err := vbakLoadGLB(inPath)
	if err != nil {
		return VtxBakeReport{}, fmt.Errorf("vtxbake: load %s: %w", inPath, err)
	}

	rep, err := BakeVertexColorsBuilt(built, opts)
	if err != nil {
		return VtxBakeReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	outBytes, _, err := sceneexportglb.ExportGLB(built, modelAnims)
	if err != nil {
		return VtxBakeReport{}, fmt.Errorf("vtxbake: export %s: %w", outPath, err)
	}

	if err := vbakWriteAtomic(outPath, outBytes); err != nil {
		return VtxBakeReport{}, fmt.Errorf("vtxbake: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// BakeVertexColorsBuilt bakes a VEC4 FLOAT32 COLOR_0 attribute onto every primitive of b
// according to opts, preserving all other mesh attributes, skinning and materials.
func BakeVertexColorsBuilt(b *scenemodel.Built, opts VtxBakeOptions) (VtxBakeReport, error) {
	if b == nil {
		return VtxBakeReport{}, errors.New("vtxbake: nil built scene")
	}
	if err := opts.vbakNormalize(); err != nil {
		return VtxBakeReport{}, err
	}

	parts, boundsMin, boundsMax, totalVerts := vbakCollectParts(b)
	rep := VtxBakeReport{
		Mode: string(opts.Mode),
	}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, nil
	}

	diagLen := vbakVecLen(vbakVecSub(boundsMax, boundsMin))
	weldedPos, weldedSmoothNorm, weldedNeighbors, islandOfWelded, islandCount, allTris := vbakBuildTopology(parts)
	rep.Vertices = totalVerts
	rep.Triangles = len(allTris)
	rep.Islands = islandCount

	needAO := opts.Mode == VtxBakeModeAO || opts.Mode == VtxBakeModePack
	needCurv := opts.Mode == VtxBakeModeCurvature || opts.Mode == VtxBakeModePack

	var bvh *vbakBVH
	var aoDirs [][3]float64
	var aoMaxDist, aoEps, aoTMin float64
	if needAO {
		bvh = vbakBuildBVH(allTris)
		aoDirs = vbakHemisphereSamples(opts.Samples)
		aoMaxDist = opts.Radius
		if aoMaxDist <= 0 {
			aoMaxDist = 0.25 * diagLen
		}
		if aoMaxDist < 1e-4 {
			aoMaxDist = 1e-4
		}
		aoEps = math.Max(1e-3*diagLen, 1e-5)
		aoTMin = math.Max(1e-6*diagLen, 1e-7)
	}

	var curvVals []float64
	if needCurv {
		curvVals = vbakComputeCurvature(weldedPos, weldedSmoothNorm, weldedNeighbors)
	}

	var islandPalette [][3]float64
	if opts.Mode == VtxBakeModeIsland {
		islandPalette = make([][3]float64, islandCount)
		for i := range islandCount {
			islandPalette[i] = vbakIslandColor(i, opts.Seed)
		}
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

		hadLinear := len(m.LinearColors) == n
		hadPacked := len(m.Colors) == n
		dst := make([]math3d.Vec4, n)

		for vi := range n {
			wID := pd.weldedIDs[vi]
			var out [4]float64

			switch opts.Mode {
			case VtxBakeModeAO:
				ao := vbakEvalAO(bvh, pd.wPos[vi], pd.wNorm[vi], weldedSmoothNorm[wID], aoDirs, aoEps, aoTMin, aoMaxDist)
				v := vbakApplyCurve(ao, opts.Contrast, opts.Invert)
				out = [4]float64{v, v, v, 1.0}

			case VtxBakeModeCurvature:
				v := vbakApplyCurve(curvVals[wID], opts.Contrast, opts.Invert)
				out = [4]float64{v, v, v, 1.0}

			case VtxBakeModeHeight:
				h := 0.5
				if spanY > 1e-12 {
					h = vbakClamp01((pd.wPos[vi][1] - boundsMin[1]) / spanY)
				}
				v := vbakApplyCurve(h, opts.Contrast, opts.Invert)
				out = [4]float64{v, v, v, 1.0}

			case VtxBakeModeSlope:
				s := vbakClamp01(pd.wNorm[vi][1])
				v := vbakApplyCurve(s, opts.Contrast, opts.Invert)
				out = [4]float64{v, v, v, 1.0}

			case VtxBakeModeIsland:
				rgb := islandPalette[islandOfWelded[wID]]
				out = [4]float64{
					vbakApplyCurve(rgb[0], opts.Contrast, opts.Invert),
					vbakApplyCurve(rgb[1], opts.Contrast, opts.Invert),
					vbakApplyCurve(rgb[2], opts.Contrast, opts.Invert),
					1.0,
				}

			case VtxBakeModePack:
				ao := vbakEvalAO(bvh, pd.wPos[vi], pd.wNorm[vi], weldedSmoothNorm[wID], aoDirs, aoEps, aoTMin, aoMaxDist)
				curv := curvVals[wID]
				h := 0.5
				if spanY > 1e-12 {
					h = vbakClamp01((pd.wPos[vi][1] - boundsMin[1]) / spanY)
				}
				s := vbakClamp01(pd.wNorm[vi][1])
				out = [4]float64{
					vbakApplyCurve(ao, opts.Contrast, opts.Invert),
					vbakApplyCurve(curv, opts.Contrast, opts.Invert),
					vbakApplyCurve(h, opts.Contrast, opts.Invert),
					vbakApplyCurve(s, opts.Contrast, opts.Invert),
				}
			}

			c := math3d.Vec4{
				X: float32(vbakClamp01(out[0])),
				Y: float32(vbakClamp01(out[1])),
				Z: float32(vbakClamp01(out[2])),
				W: float32(vbakClamp01(out[3])),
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
		if hadLinear {
			m.LinearColors = append(m.LinearColors[:0], dst...)
		}
		if hadPacked {
			for vi, c := range dst {
				m.Colors[vi] = vbakPackColor(c)
			}
		}
	}

	invN := 1.0 / float64(totalVerts)
	for k := range 4 {
		rep.MinRGBA[k] = minRGBA[k]
		rep.MaxRGBA[k] = maxRGBA[k]
		rep.MeanRGBA[k] = sumRGBA[k] * invN
	}
	return rep, nil
}

func vbakLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_vtxbake_wrapper.scene.yaml")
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

func vbakWriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-vtxbake-*.tmp")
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

func vbakCollectParts(b *scenemodel.Built) ([]vbakPartData, [3]float64, [3]float64, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []vbakPartData
	totalVerts := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		nmat, flip := vbakNormalMatrix(wm)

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
					tn := vbakMulMat3Vec(nmat, [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)})
					if vbakVecLen(tn) > 1e-12 {
						wNorm[i] = vbakVecNorm(tn)
					}
				}
			}

			// Fallback to area-weighted face normals for any missing or zero-length vertex normal.
			needFallback := !hasNormals
			if !needFallback {
				for i := range n {
					if vbakVecLen(wNorm[i]) < 1e-12 {
						needFallback = true
						break
					}
				}
			}
			if needFallback {
				accum := make([][3]float64, n)
				tris := vbakPartTriangles(p, n)
				for _, t := range tris {
					a, bb, c := wPos[t[0]], wPos[t[1]], wPos[t[2]]
					if flip {
						bb, c = c, bb
					}
					fn := vbakVecCross(vbakVecSub(bb, a), vbakVecSub(c, a))
					accum[t[0]] = vbakVecAdd(accum[t[0]], fn)
					accum[t[1]] = vbakVecAdd(accum[t[1]], fn)
					accum[t[2]] = vbakVecAdd(accum[t[2]], fn)
				}
				for i := range n {
					if vbakVecLen(wNorm[i]) < 1e-12 {
						if vbakVecLen(accum[i]) > 1e-12 {
							wNorm[i] = vbakVecNorm(accum[i])
						} else {
							wNorm[i] = [3]float64{0, 1, 0}
						}
					}
				}
			}

			parts = append(parts, vbakPartData{
				part:  p,
				wPos:  wPos,
				wNorm: wNorm,
				flip:  flip,
			})
			totalVerts += n
		}
	}
	return parts, bMin, bMax, totalVerts
}

func vbakPartTriangles(p *scenemodel.Part, n int) [][3]int {
	if len(p.Mesh.Indices) >= 3 {
		out := make([][3]int, 0, len(p.Mesh.Indices)/3)
		for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
			i0 := int(p.Mesh.Indices[i])
			i1 := int(p.Mesh.Indices[i+1])
			i2 := int(p.Mesh.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				out = append(out, [3]int{i0, i1, i2})
			}
		}
		return out
	}
	out := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		out = append(out, [3]int{i, i + 1, i + 2})
	}
	return out
}

func vbakBuildTopology(parts []vbakPartData) ([][3]float64, [][3]float64, [][]int, []int, int, []vbakTriangle) {
	weldMap := make(map[vbakWeldKey]int)
	var weldedPos [][3]float64
	var weldedNormAccum [][3]float64

	for pi := range parts {
		pd := &parts[pi]
		n := len(pd.wPos)
		pd.weldedIDs = make([]int, n)
		for i := range n {
			pos := pd.wPos[i]
			key := vbakWeldKey{
				X: int64(math.Round(pos[0] / vbakWeldTol)),
				Y: int64(math.Round(pos[1] / vbakWeldTol)),
				Z: int64(math.Round(pos[2] / vbakWeldTol)),
			}
			id, ok := weldMap[key]
			if !ok {
				id = len(weldedPos)
				weldMap[key] = id
				weldedPos = append(weldedPos, pos)
				weldedNormAccum = append(weldedNormAccum, [3]float64{})
			}
			pd.weldedIDs[i] = id
			weldedNormAccum[id] = vbakVecAdd(weldedNormAccum[id], pd.wNorm[i])
		}
	}

	numW := len(weldedPos)
	adjSets := make([]map[int]struct{}, numW)
	var allTris []vbakTriangle

	addEdge := func(u, v int) {
		if u == v {
			return
		}
		if adjSets[u] == nil {
			adjSets[u] = make(map[int]struct{})
		}
		if adjSets[v] == nil {
			adjSets[v] = make(map[int]struct{})
		}
		adjSets[u][v] = struct{}{}
		adjSets[v][u] = struct{}{}
	}

	faceNormAccum := make([][3]float64, numW)
	for pi := range parts {
		pd := &parts[pi]
		tris := vbakPartTriangles(pd.part, len(pd.wPos))
		for _, t := range tris {
			i0, i1, i2 := t[0], t[1], t[2]
			if pd.flip {
				i1, i2 = i2, i1
			}
			a, bb, c := pd.wPos[i0], pd.wPos[i1], pd.wPos[i2]
			w0, w1, w2 := pd.weldedIDs[i0], pd.weldedIDs[i1], pd.weldedIDs[i2]
			addEdge(w0, w1)
			addEdge(w1, w2)
			addEdge(w2, w0)

			fn := vbakVecCross(vbakVecSub(bb, a), vbakVecSub(c, a))
			if vbakVecLen(fn) > 1e-14 {
				faceNormAccum[w0] = vbakVecAdd(faceNormAccum[w0], fn)
				faceNormAccum[w1] = vbakVecAdd(faceNormAccum[w1], fn)
				faceNormAccum[w2] = vbakVecAdd(faceNormAccum[w2], fn)

				bMin := [3]float64{
					math.Min(a[0], math.Min(bb[0], c[0])),
					math.Min(a[1], math.Min(bb[1], c[1])),
					math.Min(a[2], math.Min(bb[2], c[2])),
				}
				bMax := [3]float64{
					math.Max(a[0], math.Max(bb[0], c[0])),
					math.Max(a[1], math.Max(bb[1], c[1])),
					math.Max(a[2], math.Max(bb[2], c[2])),
				}
				cent := [3]float64{
					(a[0] + bb[0] + c[0]) / 3.0,
					(a[1] + bb[1] + c[1]) / 3.0,
					(a[2] + bb[2] + c[2]) / 3.0,
				}
				allTris = append(allTris, vbakTriangle{a: a, b: bb, c: c, bMin: bMin, bMax: bMax, cent: cent})
			}
		}
	}

	weldedSmoothNorm := make([][3]float64, numW)
	weldedNeighbors := make([][]int, numW)
	for i := range numW {
		if vbakVecLen(faceNormAccum[i]) > 1e-12 {
			weldedSmoothNorm[i] = vbakVecNorm(faceNormAccum[i])
		} else if vbakVecLen(weldedNormAccum[i]) > 1e-12 {
			weldedSmoothNorm[i] = vbakVecNorm(weldedNormAccum[i])
		} else {
			weldedSmoothNorm[i] = [3]float64{0, 1, 0}
		}
		if len(adjSets[i]) > 0 {
			nbrs := make([]int, 0, len(adjSets[i]))
			for nb := range adjSets[i] {
				nbrs = append(nbrs, nb)
			}
			sort.Ints(nbrs)
			weldedNeighbors[i] = nbrs
		}
	}

	// Connected components via deterministic BFS over welded vertex indices.
	islandOfWelded := make([]int, numW)
	for i := range numW {
		islandOfWelded[i] = -1
	}
	islandCount := 0
	queue := make([]int, 0, numW)
	for start := range numW {
		if islandOfWelded[start] >= 0 {
			continue
		}
		islandOfWelded[start] = islandCount
		queue = append(queue[:0], start)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			for _, nb := range weldedNeighbors[cur] {
				if islandOfWelded[nb] < 0 {
					islandOfWelded[nb] = islandCount
					queue = append(queue, nb)
				}
			}
		}
		islandCount++
	}

	return weldedPos, weldedSmoothNorm, weldedNeighbors, islandOfWelded, islandCount, allTris
}

// vbakComputeCurvature estimates per-vertex discrete mean curvature mapped cleanly to [0, 1]:
// 0.5 = flat, >0.5 = convex ridge/edge, <0.5 = concave crease.
func vbakComputeCurvature(pos [][3]float64, smoothNorm [][3]float64, neighbors [][]int) []float64 {
	n := len(pos)
	out := make([]float64, n)
	for i := range n {
		nbrs := neighbors[i]
		if len(nbrs) == 0 {
			out[i] = 0.5
			continue
		}
		pi := pos[i]
		ni := smoothNorm[i]
		sum := 0.0
		count := 0
		for _, j := range nbrs {
			e := vbakVecSub(pos[j], pi)
			d := vbakVecLen(e)
			if d < 1e-12 {
				continue
			}
			dir := vbakVecScale(e, 1.0/d)
			// Neighbors behind tangent plane (dot(dir, ni) < 0) and diverging normals
			// (dot(nj - ni, dir) > 0) both indicate positive (convex) curvature.
			geomTerm := -vbakVecDot(dir, ni)
			normTerm := vbakVecDot(vbakVecSub(smoothNorm[j], ni), dir)
			sum += 0.5 * (geomTerm + normTerm)
			count++
		}
		if count == 0 {
			out[i] = 0.5
			continue
		}
		raw := sum / float64(count)
		out[i] = vbakClamp01(0.5 + 0.5*math.Tanh(2.0*raw))
	}
	return out
}

// vbakHemisphereSamples generates n deterministic cosine-weighted Fibonacci hemisphere directions (+Z up).
func vbakHemisphereSamples(n int) [][3]float64 {
	dirs := make([][3]float64, n)
	for i := range n {
		u := (float64(i) + 0.5) / float64(n)
		z := math.Sqrt(u)
		r := math.Sqrt(math.Max(0, 1.0-u))
		phi := 2.0 * math.Pi * float64(i) * vbakGoldenRatio
		dirs[i] = [3]float64{r * math.Cos(phi), r * math.Sin(phi), z}
	}
	return dirs
}

func vbakEvalAO(bvh *vbakBVH, pos, vNorm, sNorm [3]float64, dirs [][3]float64, eps, tMin, maxDist float64) float64 {
	if bvh == nil || len(bvh.nodes) == 0 || len(dirs) == 0 {
		return 1.0
	}
	// Offset origin along the average of vertex and smooth normal so both convex corners
	// and concave creases lift cleanly off incident triangles without grazing self-hits.
	biasDir := vbakVecAdd(vNorm, sNorm)
	if vbakVecLen(biasDir) < 1e-6 {
		biasDir = vNorm
	} else {
		biasDir = vbakVecNorm(biasDir)
	}
	origin := vbakVecAdd(pos, vbakVecScale(biasDir, eps))

	t, b := vbakOrthoBasis(vNorm)
	unoccluded := 0
	for _, d := range dirs {
		worldDir := [3]float64{
			t[0]*d[0] + b[0]*d[1] + vNorm[0]*d[2],
			t[1]*d[0] + b[1]*d[1] + vNorm[1]*d[2],
			t[2]*d[0] + b[2]*d[1] + vNorm[2]*d[2],
		}
		if !bvh.vbakAnyHit(origin, worldDir, tMin, maxDist) {
			unoccluded++
		}
	}
	return float64(unoccluded) / float64(len(dirs))
}

func vbakBuildBVH(tris []vbakTriangle) *vbakBVH {
	if len(tris) == 0 {
		return &vbakBVH{}
	}
	copied := make([]vbakTriangle, len(tris))
	copy(copied, tris)
	bvh := &vbakBVH{
		tris:  copied,
		nodes: make([]vbakBVHNode, 0, len(copied)*2),
	}
	bvh.vbakBuildNode(0, len(copied), 0)
	return bvh
}

func (b *vbakBVH) vbakBuildNode(start, end, depth int) int {
	idx := len(b.nodes)
	b.nodes = append(b.nodes, vbakBVHNode{left: -1, right: -1})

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
	if count <= vbakBVHLeafSize || depth >= vbakBVHMaxDepth {
		b.nodes[idx] = vbakBVHNode{bMin: bMin, bMax: bMax, left: -1, right: -1, start: start, count: count}
		return idx
	}

	axis := 0
	ext := cMax[0] - cMin[0]
	if e := cMax[1] - cMin[1]; e > ext {
		axis = 1
		ext = e
	}
	if e := cMax[2] - cMin[2]; e > ext {
		axis = 2
		ext = e
	}
	if ext < 1e-12 {
		b.nodes[idx] = vbakBVHNode{bMin: bMin, bMax: bMax, left: -1, right: -1, start: start, count: count}
		return idx
	}

	sub := b.tris[start:end]
	sort.Slice(sub, func(i, j int) bool {
		return sub[i].cent[axis] < sub[j].cent[axis]
	})
	mid := start + count/2
	left := b.vbakBuildNode(start, mid, depth+1)
	right := b.vbakBuildNode(mid, end, depth+1)
	b.nodes[idx] = vbakBVHNode{bMin: bMin, bMax: bMax, left: left, right: right}
	return idx
}

func (b *vbakBVH) vbakAnyHit(orig, dir [3]float64, tMin, tMax float64) bool {
	if len(b.nodes) == 0 {
		return false
	}
	invDir := [3]float64{vbakSafeInv(dir[0]), vbakSafeInv(dir[1]), vbakSafeInv(dir[2])}
	var stack [64]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if !vbakRayAABB(orig, invDir, node.bMin, node.bMax, tMin, tMax) {
			continue
		}
		if node.count > 0 {
			for i := node.start; i < node.start+node.count; i++ {
				if vbakRayTriangle(orig, dir, &b.tris[i], tMin, tMax) {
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

// vbakSafeInv returns 1/v, infinite where the ray runs parallel to an axis, which vbakRayAABB tests apart.
func vbakSafeInv(v float64) float64 {
	if math.Abs(v) < 1e-18 {
		return math.Inf(1)
	}
	return 1.0 / v
}

// vbakRayAABB reports whether the ray orig + t*dir, with invDir from vbakSafeInv, meets the box for some t in [tMin, tMax]. An axis the ray runs parallel to (an infinite invDir) bounds no t when orig lies in its slab, faces included, and misses otherwise: the slab formula there would keep only one side of an origin on a face.
func vbakRayAABB(orig, invDir, bMin, bMax [3]float64, tMin, tMax float64) bool {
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

func vbakRayTriangle(orig, dir [3]float64, tr *vbakTriangle, tMin, tMax float64) bool {
	e1 := vbakVecSub(tr.b, tr.a)
	e2 := vbakVecSub(tr.c, tr.a)
	p := vbakVecCross(dir, e2)
	det := vbakVecDot(e1, p)
	if math.Abs(det) < 1e-12 {
		return false
	}
	invDet := 1.0 / det
	tVec := vbakVecSub(orig, tr.a)
	u := vbakVecDot(tVec, p) * invDet
	if u < 0 || u > 1 {
		return false
	}
	q := vbakVecCross(tVec, e1)
	v := vbakVecDot(dir, q) * invDet
	if v < 0 || u+v > 1 {
		return false
	}
	t := vbakVecDot(e2, q) * invDet
	return t >= tMin && t <= tMax
}

func vbakIslandColor(islandID int, seed int64) [3]float64 {
	// Deterministic splitmix64 seed offset + golden-ratio hue spacing so every shell
	// receives a distinct, saturated RGB color controlled by seed.
	h0 := vbakSplitMix64(uint64(seed))
	baseHue := float64(h0&0xffffffff) / float64(uint64(1)<<32)
	hue := math.Mod(baseHue+float64(islandID)*vbakGoldenRatio, 1.0)
	sat := 0.72 + 0.20*float64(vbakSplitMix64(uint64(islandID+1)^h0)&0xff)/255.0
	val := 0.78 + 0.18*float64((vbakSplitMix64(uint64(islandID+17)^h0)>>8)&0xff)/255.0
	return vbakHSVToRGB(hue, sat, val)
}

func vbakSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func vbakHSVToRGB(h, s, v float64) [3]float64 {
	h = math.Mod(h, 1.0)
	if h < 0 {
		h += 1.0
	}
	c := v * s
	hp := h * 6.0
	x := c * (1.0 - math.Abs(math.Mod(hp, 2.0)-1.0))
	m := v - c
	var r, g, b float64
	switch int(hp) % 6 {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return [3]float64{vbakClamp01(r + m), vbakClamp01(g + m), vbakClamp01(b + m)}
}

func vbakApplyCurve(v, contrast float64, invert bool) float64 {
	v = vbakClamp01((v-0.5)*contrast + 0.5)
	if invert {
		v = 1.0 - v
	}
	return vbakClamp01(v)
}

func vbakClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func vbakPackColor(c math3d.Vec4) core.Color {
	toByte := func(v float32) core.Color {
		return core.Color(math.Round(vbakClamp01(float64(v)) * 255.0))
	}
	return (toByte(c.X) << 24) | (toByte(c.Y) << 16) | (toByte(c.Z) << 8) | toByte(c.W)
}

func vbakOrthoBasis(n [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.99 {
		up = [3]float64{1, 0, 0}
	}
	t := vbakVecNorm(vbakVecCross(up, n))
	b := vbakVecCross(n, t)
	return t, b
}

func vbakNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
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

func vbakMulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func vbakVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vbakVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vbakVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func vbakVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func vbakVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vbakVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vbakVecNorm(a [3]float64) [3]float64 {
	l := vbakVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
