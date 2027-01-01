package authoruv

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	DefaultLowPolyRatio     = 0.25
	DefaultLowPolyJitter    = 0.0
	DefaultLowPolyFlatShade = true
	DefaultLowPolyColorVar  = 0.08
	DefaultLowPolyRoughness = 0.85
	DefaultLowPolySeed      = int64(1)
)

// LowPolyOptions configures StylizedLowPolyBuilt and StylizedLowPolyMesh.
type LowPolyOptions struct {
	// TargetTriangles sets an explicit triangle budget (>0 overrides Ratio).
	TargetTriangles int
	// Ratio is the triangle retention ratio in (0, 1] when TargetTriangles == 0 (default 0.25).
	Ratio    float64
	RatioSet bool
	// Jitter scales organic vertex perturbation by local edge length (>= 0, default 0.0).
	Jitter float64
	// FlatShade splits shared vertices per triangle and assigns crisp geometric face normals (default true).
	FlatShade    bool
	FlatShadeSet bool
	// ColorVar controls per-face lightness and warmth variation in [0, 1] (default 0.08).
	ColorVar    float64
	ColorVarSet bool
	// Roughness sets the matte stylized PBR roughness in [0, 1] (default 0.85).
	Roughness    float64
	RoughnessSet bool
	// PaletteTint is an optional #RRGGBB sRGB tint multiplied into face colors.
	PaletteTint string
	// GradientTop is an optional #RRGGBB sRGB color at the top (max Y) of the model.
	GradientTop string
	// GradientBottom is an optional #RRGGBB sRGB color at the bottom (min Y) of the model.
	GradientBottom string
	// Seed is the deterministic RNG seed for jitter and per-face color variation (default 1).
	Seed    int64
	SeedSet bool
}

// LowPolyBounds records an axis-aligned bounding box in metres.
type LowPolyBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// LowPolyReport summarizes before/after geometry counts, color variation and bounds.
type LowPolyReport struct {
	Parts            int           `json:"parts"`
	BeforeTriangles  int           `json:"beforeTriangles"`
	AfterTriangles   int           `json:"afterTriangles"`
	BeforeVertices   int           `json:"beforeVertices"`
	AfterVertices    int           `json:"afterVertices"`
	ReductionPercent float64       `json:"reductionPercent"`
	DistinctColors   int           `json:"distinctColors"`
	FlatShaded       bool          `json:"flatShaded"`
	Jitter           float64       `json:"jitter"`
	ColorVar         float64       `json:"colorVar"`
	Roughness        float64       `json:"roughness"`
	Seed             int64         `json:"seed"`
	Bounds           LowPolyBounds `json:"bounds"`
}

type normalizedLowPolyOpts struct {
	targetTriangles int
	ratio           float64
	jitter          float64
	flatShade       bool
	colorVar        float64
	roughness       float64
	seed            int64

	hasTint    bool
	tintLin    [3]float64
	hasGradTop bool
	gradTop    [3]float64 // sRGB in [0, 1]
	hasGradBot bool
	gradBot    [3]float64 // sRGB in [0, 1]
}

func (o LowPolyOptions) Normalize() (normalizedLowPolyOpts, error) {
	var out normalizedLowPolyOpts

	if o.TargetTriangles < 0 {
		return out, fmt.Errorf("lowpoly: target-tris must be >= 0, got %d", o.TargetTriangles)
	}
	out.targetTriangles = o.TargetTriangles

	ratio := o.Ratio
	if !o.RatioSet && ratio == 0 {
		ratio = DefaultLowPolyRatio
	}
	if out.targetTriangles == 0 {
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 || ratio > 1 {
			return out, fmt.Errorf("lowpoly: ratio must be in (0, 1], got %v", ratio)
		}
	}
	out.ratio = ratio

	if math.IsNaN(o.Jitter) || math.IsInf(o.Jitter, 0) || o.Jitter < 0 {
		return out, fmt.Errorf("lowpoly: jitter must be >= 0, got %v", o.Jitter)
	}
	out.jitter = o.Jitter

	if o.FlatShadeSet {
		out.flatShade = o.FlatShade
	} else {
		out.flatShade = DefaultLowPolyFlatShade
	}

	colorVar := o.ColorVar
	if !o.ColorVarSet && colorVar == 0 {
		colorVar = DefaultLowPolyColorVar
	}
	if math.IsNaN(colorVar) || math.IsInf(colorVar, 0) || colorVar < 0 || colorVar > 1 {
		return out, fmt.Errorf("lowpoly: color-var must be in [0, 1], got %v", colorVar)
	}
	out.colorVar = colorVar

	roughness := o.Roughness
	if !o.RoughnessSet && roughness == 0 {
		roughness = DefaultLowPolyRoughness
	}
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
		return out, fmt.Errorf("lowpoly: roughness must be in [0, 1], got %v", roughness)
	}
	out.roughness = roughness

	if o.SeedSet || o.Seed != 0 {
		out.seed = o.Seed
	} else {
		out.seed = DefaultLowPolySeed
	}

	if s := strings.TrimSpace(o.PaletteTint); s != "" {
		c, err := sceneproctex.ParseHexColorRGB(s)
		if err != nil {
			return out, diag.Usagef("-palette-tint: %v", err)
		}
		out.hasTint = true
		out.tintLin = lowpolySRGB3ToLinear(c)
	}
	if s := strings.TrimSpace(o.GradientTop); s != "" {
		c, err := sceneproctex.ParseHexColorRGB(s)
		if err != nil {
			return out, fmt.Errorf("lowpoly: gradient-top: %w", err)
		}
		out.hasGradTop = true
		out.gradTop = c
	}
	if s := strings.TrimSpace(o.GradientBottom); s != "" {
		c, err := sceneproctex.ParseHexColorRGB(s)
		if err != nil {
			return out, fmt.Errorf("lowpoly: gradient-bottom: %w", err)
		}
		out.hasGradBot = true
		out.gradBot = c
	}

	return out, nil
}

// StylizedLowPolyMesh runs the stylized low-poly pipeline on a single mesh and returns
// the resulting mesh, baked linear RGBA COLOR_0 vertex colors, and report.
func StylizedLowPolyMesh(m render3d.Mesh, baseColor math3d.Vec4, opts LowPolyOptions) (render3d.Mesh, []math3d.Vec4, LowPolyReport, error) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	_ = root.AddChild(node)
	sc := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{{
			Object: "mesh",
			Node:   node,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "lowpoly", BaseColor: baseColor, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	rep, err := StylizedLowPolyBuilt(context.Background(), sc, opts)
	if err != nil {
		return render3d.Mesh{}, nil, LowPolyReport{}, err
	}
	p := sc.Drawables[0].Parts[0]
	return p.Mesh, p.VertexColors, rep, nil
}

// StylizedLowPolyBuilt converts all visible drawable parts in b into stylized flat-shaded
// low-poly game art in place:
//  1. Target-budget or ratio QEM decimation.
//  2. Optional organic facet vertex jitter scaled by local edge length with boundary and y=0 pinning.
//  3. Hard flat-shading vertex split with exact geometric face normals.
//  4. Per-face stylized vertex color baking (material base color + tint + vertical gradient +
//     deterministic per-face lightness/warmth variation) into COLOR_0 with matte roughness.
func StylizedLowPolyBuilt(ctx context.Context, b *scenemodel.Built, opts LowPolyOptions) (LowPolyReport, error) {
	if b == nil {
		return LowPolyReport{}, errors.New("lowpoly: nil built scene")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return LowPolyReport{}, err
	}

	cfg, err := opts.Normalize()
	if err != nil {
		return LowPolyReport{}, err
	}

	beforeTris, beforeVerts := countVisibleGeometry(b)
	if beforeTris == 0 {
		return LowPolyReport{}, errors.New("lowpoly: model has no visible triangles")
	}

	// Stage 1: Target-budget or ratio QEM decimation.
	if cfg.targetTriangles > 0 && cfg.targetTriangles < beforeTris {
		_, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{
			TargetTriangles: cfg.targetTriangles,
			FreeSeams:       true,
			JoinParts:       true,
		})
		if err != nil {
			return LowPolyReport{}, fmt.Errorf("lowpoly decimate: %w", err)
		}
	} else if cfg.targetTriangles == 0 && cfg.ratio < 1.0 {
		_, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{
			DecimateRatio: float32(cfg.ratio),
			FreeSeams:     true,
		})
		if err != nil {
			return LowPolyReport{}, fmt.Errorf("lowpoly decimate: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return LowPolyReport{}, err
	}

	// Stage 2: Stylized organic vertex jitter (boundary and y=0 ground vertices pinned).
	if cfg.jitter > 0 {
		applyLowPolyJitter(b, cfg.jitter, cfg.seed)
	}
	if err := ctx.Err(); err != nil {
		return LowPolyReport{}, err
	}

	// Stage 3: Hard flat-shading split with exact geometric face normals (or recompute smooth normals).
	if cfg.flatShade {
		applyLowPolyFlatShade(b)
	} else if cfg.jitter > 0 {
		recomputeSmoothNormalsBuilt(b)
	}
	if err := ctx.Err(); err != nil {
		return LowPolyReport{}, err
	}

	// Stage 4: Compute world-space bounds and bake per-face stylized vertex colors into COLOR_0.
	bounds := computeVisibleWorldBounds(b)
	distinctColors := bakeLowPolyVertexColors(b, cfg, bounds)

	afterTris, afterVerts, parts := countVisibleGeometryAndParts(b)
	reduction := 0.0
	if beforeTris > 0 {
		reduction = lowpolyRound(100.0*float64(beforeTris-afterTris)/float64(beforeTris), 2)
	}

	return LowPolyReport{
		Parts:            parts,
		BeforeTriangles:  beforeTris,
		AfterTriangles:   afterTris,
		BeforeVertices:   beforeVerts,
		AfterVertices:    afterVerts,
		ReductionPercent: reduction,
		DistinctColors:   distinctColors,
		FlatShaded:       cfg.flatShade,
		Jitter:           cfg.jitter,
		ColorVar:         cfg.colorVar,
		Roughness:        cfg.roughness,
		Seed:             cfg.seed,
		Bounds:           bounds,
	}, nil
}

func countVisibleGeometry(b *scenemodel.Built) (tris, verts int) {
	tris, verts, _ = countVisibleGeometryAndParts(b)
	return tris, verts
}

func countVisibleGeometryAndParts(b *scenemodel.Built) (tris, verts, parts int) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			parts++
			verts += len(m.Positions)
			if len(m.Indices) >= 3 {
				tris += len(m.Indices) / 3
			} else {
				tris += len(m.Positions) / 3
			}
		}
	}
	return tris, verts, parts
}

func computeVisibleWorldBounds(b *scenemodel.Built) LowPolyBounds {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			for _, p := range d.Parts[pi].Mesh.Positions {
				wp := wm.TransformPoint(p)
				found = true
				lo[0] = math.Min(lo[0], float64(wp.X))
				lo[1] = math.Min(lo[1], float64(wp.Y))
				lo[2] = math.Min(lo[2], float64(wp.Z))
				hi[0] = math.Max(hi[0], float64(wp.X))
				hi[1] = math.Max(hi[1], float64(wp.Y))
				hi[2] = math.Max(hi[2], float64(wp.Z))
			}
		}
	}
	if !found {
		return LowPolyBounds{}
	}
	return LowPolyBounds{
		Min:  [3]float64{lowpolyRound(lo[0], 6), lowpolyRound(lo[1], 6), lowpolyRound(lo[2], 6)},
		Max:  [3]float64{lowpolyRound(hi[0], 6), lowpolyRound(hi[1], 6), lowpolyRound(hi[2], 6)},
		Size: [3]float64{lowpolyRound(hi[0]-lo[0], 6), lowpolyRound(hi[1]-lo[1], 6), lowpolyRound(hi[2]-lo[2], 6)},
	}
}

type quantKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func makeQuantKey(p [3]float64, eps float64) quantKey {
	inv := 1.0 / eps
	return quantKey{
		X: int64(math.Round(p[0] * inv)),
		Y: int64(math.Round(p[1] * inv)),
		Z: int64(math.Round(p[2] * inv)),
	}
}

// applyLowPolyJitter perturbs welded vertices in world space by jitter * localEdgeLength
// while pinning open boundary vertices and vertices on the y=0 ground plane.
func applyLowPolyJitter(b *scenemodel.Built, jitter float64, seed int64) {
	const groundEps = 1e-4

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		invWM, hasInv := wm.Inverse()
		if !hasInv {
			invWM = math3d.Mat4Identity()
			wm = math3d.Mat4Identity()
		}

		// Collect world-space positions and bounding diagonal for weld tolerance.
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		partWPos := make([][][3]float64, len(d.Parts))
		hasAny := false
		for pi := range d.Parts {
			pos := d.Parts[pi].Mesh.Positions
			if len(pos) == 0 {
				continue
			}
			wp := make([][3]float64, len(pos))
			for vi, v := range pos {
				w := wm.TransformPoint(v)
				p := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				wp[vi] = p
				hasAny = true
				for a := range 3 {
					lo[a] = math.Min(lo[a], p[a])
					hi[a] = math.Max(hi[a], p[a])
				}
			}
			partWPos[pi] = wp
		}
		if !hasAny {
			continue
		}

		dx, dy, dz := hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]
		diag := math.Sqrt(dx*dx + dy*dy + dz*dz)
		weldEps := math.Max(1e-5, diag*1e-6)
		meshGrounded := lo[1] >= -groundEps

		// Weld vertices by quantized world position so split seams move together without cracking.
		keyToWeld := make(map[quantKey]int)
		var weldPos [][3]float64
		var weldKeys []quantKey
		partWeld := make([][]int, len(d.Parts))
		for pi := range d.Parts {
			wp := partWPos[pi]
			if len(wp) == 0 {
				continue
			}
			pw := make([]int, len(wp))
			for vi, p := range wp {
				k := makeQuantKey(p, weldEps)
				wid, ok := keyToWeld[k]
				if !ok {
					wid = len(weldPos)
					keyToWeld[k] = wid
					weldPos = append(weldPos, p)
					weldKeys = append(weldKeys, k)
				}
				pw[vi] = wid
			}
			partWeld[pi] = pw
		}

		// Count undirected welded edges to identify boundary vertices and local edge lengths.
		type uEdge struct {
			A, B int `json:"-" yaml:"-" xml:"-"`
		}
		edgeCount := make(map[uEdge]int)
		for pi := range d.Parts {
			pw := partWeld[pi]
			if len(pw) == 0 {
				continue
			}
			idx := effectiveIndices(d.Parts[pi].Mesh)
			for i := 0; i+2 < len(idx); i += 3 {
				wa, wb, wc := pw[idx[i]], pw[idx[i+1]], pw[idx[i+2]]
				if wa == wb || wb == wc || wc == wa {
					continue
				}
				pairs := [3][2]int{{wa, wb}, {wb, wc}, {wc, wa}}
				for _, e := range pairs {
					if e[0] > e[1] {
						e[0], e[1] = e[1], e[0]
					}
					edgeCount[uEdge{A: e[0], B: e[1]}]++
				}
			}
		}

		pinned := make([]bool, len(weldPos))
		edgeLenSum := make([]float64, len(weldPos))
		edgeLenCnt := make([]int, len(weldPos))

		for e, cnt := range edgeCount {
			if cnt == 1 {
				pinned[e.A] = true
				pinned[e.B] = true
			}
			pa, pb := weldPos[e.A], weldPos[e.B]
			ex, ey, ez := pb[0]-pa[0], pb[1]-pa[1], pb[2]-pa[2]
			el := math.Sqrt(ex*ex + ey*ey + ez*ez)
			if el > 0 {
				edgeLenSum[e.A] += el
				edgeLenCnt[e.A]++
				edgeLenSum[e.B] += el
				edgeLenCnt[e.B]++
			}
		}

		// Pin ground y=0 vertices.
		for wid, p := range weldPos {
			if math.Abs(p[1]) <= groundEps {
				pinned[wid] = true
			}
		}

		// Compute deterministic jittered world positions per welded vertex.
		newWeldPos := make([][3]float64, len(weldPos))
		for wid, p := range weldPos {
			if pinned[wid] || edgeLenCnt[wid] == 0 {
				newWeldPos[wid] = p
				continue
			}
			avgEdge := edgeLenSum[wid] / float64(edgeLenCnt[wid])
			k := weldKeys[wid]
			rx := hashToSignedUnit(seed, k.X, k.Y, k.Z, 1)
			ry := hashToSignedUnit(seed, k.X, k.Y, k.Z, 2)
			rz := hashToSignedUnit(seed, k.X, k.Y, k.Z, 3)
			rlen := math.Sqrt(rx*rx + ry*ry + rz*rz)
			if rlen > 1e-9 {
				// Scale inside a sphere of radius jitter * avgEdge.
				mag := 0.35 + 0.65*hashToUnit01(seed, k.X, k.Y, k.Z, 4)
				scale := (jitter * avgEdge * mag) / rlen
				rx *= scale
				ry *= scale
				rz *= scale
			}
			np := [3]float64{p[0] + rx, p[1] + ry, p[2] + rz}
			if meshGrounded && p[1] >= 0 && np[1] < 0 {
				np[1] = 0
			}
			newWeldPos[wid] = np
		}

		// Write back to object space.
		for pi := range d.Parts {
			pw := partWeld[pi]
			if len(pw) == 0 {
				continue
			}
			pos := d.Parts[pi].Mesh.Positions
			for vi, wid := range pw {
				np := newWeldPos[wid]
				local := invWM.TransformPoint(math3d.Vec3{
					X: float32(np[0]),
					Y: float32(np[1]),
					Z: float32(np[2]),
				})
				pos[vi] = local
			}
		}
	}
}

// applyLowPolyFlatShade splits shared vertices per triangle and assigns exact
// geometric face normals to every vertex of each triangle.
func applyLowPolyFlatShade(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			if len(m.Positions) == 0 {
				continue
			}
			idx := effectiveIndices(m)
			numTris := len(idx) / 3
			if numTris == 0 {
				continue
			}

			nVerts := numTris * 3
			newPos := make([]math3d.Vec3, nVerts)
			newNrm := make([]math3d.Vec3, nVerts)
			newIdx := make([]uint32, nVerts)

			hasUV := len(m.UVs) == len(m.Positions)
			var newUV []math3d.Vec2
			if hasUV {
				newUV = make([]math3d.Vec2, nVerts)
			}
			hasUV2 := len(m.UV2s) == len(m.Positions)
			var newUV2 []math3d.Vec2
			if hasUV2 {
				newUV2 = make([]math3d.Vec2, nVerts)
			}
			hasVC := len(p.VertexColors) == len(m.Positions)
			var newVC []math3d.Vec4
			if hasVC {
				newVC = make([]math3d.Vec4, nVerts)
			}
			hasSkin := p.Skin != nil && len(p.Skin.Joints) == len(m.Positions) && len(p.Skin.Weights) == len(m.Positions)
			var newSkin *scenemodel.PartSkin
			if hasSkin {
				newSkin = &scenemodel.PartSkin{
					Joints:  make([][4]uint16, nVerts),
					Weights: make([]math3d.Vec4, nVerts),
				}
			}

			for ti := range numTris {
				i0, i1, i2 := idx[ti*3], idx[ti*3+1], idx[ti*3+2]
				p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
				nrm := exactFaceNormal(p0, p1, p2)

				o := ti * 3
				newPos[o], newPos[o+1], newPos[o+2] = p0, p1, p2
				newNrm[o], newNrm[o+1], newNrm[o+2] = nrm, nrm, nrm
				newIdx[o], newIdx[o+1], newIdx[o+2] = uint32(o), uint32(o+1), uint32(o+2)

				if hasUV {
					newUV[o], newUV[o+1], newUV[o+2] = m.UVs[i0], m.UVs[i1], m.UVs[i2]
				}
				if hasUV2 {
					newUV2[o], newUV2[o+1], newUV2[o+2] = m.UV2s[i0], m.UV2s[i1], m.UV2s[i2]
				}
				if hasVC {
					newVC[o], newVC[o+1], newVC[o+2] = p.VertexColors[i0], p.VertexColors[i1], p.VertexColors[i2]
				}
				if hasSkin {
					newSkin.Joints[o], newSkin.Joints[o+1], newSkin.Joints[o+2] = p.Skin.Joints[i0], p.Skin.Joints[i1], p.Skin.Joints[i2]
					newSkin.Weights[o], newSkin.Weights[o+1], newSkin.Weights[o+2] = p.Skin.Weights[i0], p.Skin.Weights[i1], p.Skin.Weights[i2]
				}
			}

			p.Mesh = render3d.Mesh{
				Positions: newPos,
				Normals:   newNrm,
				UVs:       newUV,
				UV2s:      newUV2,
				Indices:   newIdx,
			}
			meshfaces.Carry(&p.Mesh, &m)
			p.VertexColors = newVC
			p.Skin = newSkin
			p.LODs = nil
		}
	}
}

func recomputeSmoothNormalsBuilt(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			idx := effectiveIndices(*m)
			accum := make([][3]float64, len(m.Positions))
			for i := 0; i+2 < len(idx); i += 3 {
				i0, i1, i2 := idx[i], idx[i+1], idx[i+2]
				p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
				e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
				e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
				cx := e1y*e2z - e1z*e2y
				cy := e1z*e2x - e1x*e2z
				cz := e1x*e2y - e1y*e2x
				for _, vi := range [3]uint32{i0, i1, i2} {
					accum[vi][0] += cx
					accum[vi][1] += cy
					accum[vi][2] += cz
				}
			}
			nrm := make([]math3d.Vec3, len(m.Positions))
			for vi, a := range accum {
				l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
				if l > 1e-12 {
					nrm[vi] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
				} else {
					nrm[vi] = math3d.Vec3{Y: 1}
				}
			}
			m.Normals = nrm
			m.Tangents = nil
		}
	}
}

// bakeLowPolyVertexColors bakes material base color, optional palette tint, optional
// vertical height gradient and deterministic per-face lightness/warmth variation into COLOR_0,
// and configures each part's material for matte textureless rendering.
func bakeLowPolyVertexColors(b *scenemodel.Built, cfg normalizedLowPolyOpts, bounds LowPolyBounds) int {
	nextMeshID := uint32(1)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if d.Parts[pi].MeshID >= nextMeshID {
				nextMeshID = d.Parts[pi].MeshID + 1
			}
		}
	}

	minY := bounds.Min[1]
	spanY := bounds.Max[1] - bounds.Min[1]
	distinct := make(map[[4]uint8]struct{})
	partGlobalIdx := int64(0)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			if len(m.Positions) == 0 {
				continue
			}
			idx := effectiveIndices(*m)
			numTris := len(idx) / 3
			if numTris == 0 {
				continue
			}

			partBase := p.Material.BaseColor
			if partBase.X == 0 && partBase.Y == 0 && partBase.Z == 0 && partBase.W == 0 {
				partBase = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			}
			if partBase.W == 0 {
				partBase.W = 1
			}
			origVC := p.VertexColors
			hasOrigVC := len(origVC) == len(m.Positions)

			nVerts := len(m.Positions)
			outColors := make([]math3d.Vec4, nVerts)
			var accum [][4]float64
			var counts []int
			if !cfg.flatShade {
				accum = make([][4]float64, nVerts)
				counts = make([]int, nVerts)
			}

			for ti := range numTris {
				i0, i1, i2 := idx[ti*3], idx[ti*3+1], idx[ti*3+2]
				baseLin := [3]float64{float64(partBase.X), float64(partBase.Y), float64(partBase.Z)}
				alpha := float64(partBase.W)
				if hasOrigVC {
					c0, c1, c2 := origVC[i0], origVC[i1], origVC[i2]
					baseLin[0] *= float64(c0.X+c1.X+c2.X) / 3.0
					baseLin[1] *= float64(c0.Y+c1.Y+c2.Y) / 3.0
					baseLin[2] *= float64(c0.Z+c1.Z+c2.Z) / 3.0
					alpha *= float64(c0.W+c1.W+c2.W) / 3.0
				}

				if cfg.hasGradTop || cfg.hasGradBot {
					w0 := wm.TransformPoint(m.Positions[i0])
					w1 := wm.TransformPoint(m.Positions[i1])
					w2 := wm.TransformPoint(m.Positions[i2])
					cy := (float64(w0.Y) + float64(w1.Y) + float64(w2.Y)) / 3.0
					t := 0.5
					if spanY > 1e-9 {
						t = lowpolyClamp01((cy - minY) / spanY)
					}
					baseSRGB := lowpolyLinear3ToSRGB(baseLin)
					botSRGB := baseSRGB
					if cfg.hasGradBot {
						botSRGB = cfg.gradBot
					}
					topSRGB := baseSRGB
					if cfg.hasGradTop {
						topSRGB = cfg.gradTop
					}
					gradSRGB := [3]float64{
						botSRGB[0] + (topSRGB[0]-botSRGB[0])*t,
						botSRGB[1] + (topSRGB[1]-botSRGB[1])*t,
						botSRGB[2] + (topSRGB[2]-botSRGB[2])*t,
					}
					baseLin = lowpolySRGB3ToLinear(gradSRGB)
				}

				if cfg.hasTint {
					baseLin[0] *= cfg.tintLin[0]
					baseLin[1] *= cfg.tintLin[1]
					baseLin[2] *= cfg.tintLin[2]
				}

				faceLin := baseLin
				if cfg.colorVar > 0 {
					dLight := hashToSignedUnit(cfg.seed, partGlobalIdx, int64(ti), 11, 1)
					dWarm := hashToSignedUnit(cfg.seed, partGlobalIdx, int64(ti), 23, 2)
					srgb := lowpolyLinear3ToSRGB(baseLin)
					lightDelta := dLight * cfg.colorVar
					warmDelta := dWarm * cfg.colorVar * 0.35
					srgb[0] = lowpolyClamp01(srgb[0]*(1.0+lightDelta*0.6) + lightDelta*0.4 + warmDelta)
					srgb[1] = lowpolyClamp01(srgb[1]*(1.0+lightDelta*0.6) + lightDelta*0.4 + warmDelta*0.25)
					srgb[2] = lowpolyClamp01(srgb[2]*(1.0+lightDelta*0.6) + lightDelta*0.4 - warmDelta)
					faceLin = lowpolySRGB3ToLinear(srgb)
				}

				for c := range 3 {
					faceLin[c] = lowpolyClamp01(faceLin[c])
				}
				alpha = lowpolyClamp01(alpha)

				qSRGB := lowpolyLinear3ToSRGB(faceLin)
				distinct[[4]uint8{
					uint8(math.Round(qSRGB[0] * 255.0)),
					uint8(math.Round(qSRGB[1] * 255.0)),
					uint8(math.Round(qSRGB[2] * 255.0)),
					uint8(math.Round(alpha * 255.0)),
				}] = struct{}{}

				vc := math3d.Vec4{
					X: float32(faceLin[0]),
					Y: float32(faceLin[1]),
					Z: float32(faceLin[2]),
					W: float32(alpha),
				}
				if cfg.flatShade {
					outColors[i0], outColors[i1], outColors[i2] = vc, vc, vc
				} else {
					for _, vi := range [3]uint32{i0, i1, i2} {
						accum[vi][0] += faceLin[0]
						accum[vi][1] += faceLin[1]
						accum[vi][2] += faceLin[2]
						accum[vi][3] += alpha
						counts[vi]++
					}
				}
			}

			if !cfg.flatShade {
				for vi := range nVerts {
					if counts[vi] > 0 {
						inv := 1.0 / float64(counts[vi])
						outColors[vi] = math3d.Vec4{
							X: float32(lowpolyClamp01(accum[vi][0] * inv)),
							Y: float32(lowpolyClamp01(accum[vi][1] * inv)),
							Z: float32(lowpolyClamp01(accum[vi][2] * inv)),
							W: float32(lowpolyClamp01(accum[vi][3] * inv)),
						}
					} else {
						outColors[vi] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
					}
				}
			}

			p.VertexColors = outColors
			m.LinearColors = outColors
			m.Colors = nil

			// Bake material base color into COLOR_0 and set matte textureless PBR parameters.
			p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: partBase.W}
			p.Material.Roughness = float32(cfg.roughness)
			p.Material.BaseColorTexture = nil
			p.Material.MetallicRoughnessTexture = nil
			p.Material.RoughnessTexture = nil
			p.Material.NormalTexture = nil

			p.MeshID = nextMeshID
			nextMeshID++
			p.LODs = nil
			partGlobalIdx++
		}
	}

	return len(distinct)
}

func effectiveIndices(m render3d.Mesh) []uint32 {
	if len(m.Indices) >= 3 {
		return m.Indices
	}
	n := (len(m.Positions) / 3) * 3
	out := make([]uint32, n)
	for i := range n {
		out[i] = uint32(i)
	}
	return out
}

func exactFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
	e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
	e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: float32(nx / l),
		Y: float32(ny / l),
		Z: float32(nz / l),
	}
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func hashToUnit01(seed, a, b, c, salt int64) float64 {
	h := splitMix64(uint64(seed) ^ 0x243f6a8885a308d3)
	h = splitMix64(h ^ uint64(a))
	h = splitMix64(h ^ uint64(b))
	h = splitMix64(h ^ uint64(c))
	h = splitMix64(h ^ uint64(salt))
	// Use top 53 bits for uniform [0, 1) float64.
	return float64(h>>11) * (1.0 / (1 << 53))
}

func hashToSignedUnit(seed, a, b, c, salt int64) float64 {
	return hashToUnit01(seed, a, b, c, salt)*2.0 - 1.0
}

func lowpolySRGBToLinear(c float64) float64 {
	c = lowpolyClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func lowpolyLinearToSRGB(c float64) float64 {
	c = lowpolyClamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func lowpolySRGB3ToLinear(c [3]float64) [3]float64 {
	return [3]float64{lowpolySRGBToLinear(c[0]), lowpolySRGBToLinear(c[1]), lowpolySRGBToLinear(c[2])}
}

func lowpolyLinear3ToSRGB(c [3]float64) [3]float64 {
	return [3]float64{lowpolyLinearToSRGB(c[0]), lowpolyLinearToSRGB(c[1]), lowpolyLinearToSRGB(c[2])}
}

func lowpolyClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lowpolyRound(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}
