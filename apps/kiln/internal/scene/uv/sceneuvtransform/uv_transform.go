package sceneuvtransform

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// UVTransformOptions configures TransformBuiltUVs for Blender-style 2D UV
// transforms, mirroring, and aspect-preserving normalization.
type UVTransformOptions struct {
	// Scale multiplies UV coordinates around Pivot (defaults to (0.5, 0.5)).
	// Zero components default to 1 (no scaling on that axis).
	Scale [2]float64
	// Offset translates UVs by (du, dv) after scaling and rotation.
	Offset [2]float64
	// RotateDeg rotates UVs counter-clockwise in UV space around Pivot in degrees.
	RotateDeg float64
	// Pivot is the center for scaling and rotation; when HasPivot is false, (0.5, 0.5) is used.
	Pivot    [2]float64
	HasPivot bool
	// FlipU mirrors U coordinates around 0.5 (u' = 1 - u).
	FlipU bool
	// FlipV mirrors V coordinates around 0.5 (v' = 1 - v).
	FlipV bool
	// Normalize fits all UVs tightly into [0,1]^2 preserving aspect ratio, with optional Margin/Size padding.
	Normalize bool
	// Margin is the pixel padding around the border when Normalize is true (clamped to >= 0).
	Margin int
	// Size is the reference atlas size in pixels used with Margin during Normalize (defaults to DefaultUVSize = 1024).
	Size int
}

// HasOps reports whether opts specifies at least one UV modification.
func (opts UVTransformOptions) HasOps() bool {
	sx, sy := opts.Scale[0], opts.Scale[1]
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	return sx != 1 || sy != 1 || opts.Offset[0] != 0 || opts.Offset[1] != 0 || opts.RotateDeg != 0 || opts.FlipU || opts.FlipV || opts.Normalize
}

// UVTransformReport summarizes what TransformBuiltUVs modified.
type UVTransformReport struct {
	Parts    int `json:"parts"`
	Vertices int `json:"vertices"`
}

// UDIMPackOptions configures PackBuiltUDIM for multi-tile UDIM packing.
type UDIMPackOptions struct {
	// Tiles is the target number of UDIM tiles (e.g. 4 -> 1001..1004) when ByMaterial is false.
	Tiles int
	// ByMaterial assigns each distinct material its own UDIM tile (1001, 1002, ...).
	ByMaterial bool
	// PackOpts configures per-tile packing (Size, Margin, TexelDensity, NoRotate).
	PackOpts sceneuvpack.UVPackOptions
}

// UDIMTileReport summarizes one packed UDIM tile.
type UDIMTileReport struct {
	Tile         int     `json:"tile"`
	Material     string  `json:"material,omitempty"`
	Charts       int     `json:"charts"`
	Coverage     float64 `json:"coverage"`
	TexelDensity float64 `json:"texelDensity,omitempty"`
}

// UDIMPackReport summarizes what PackBuiltUDIM produced.
type UDIMPackReport struct {
	Tiles        []UDIMTileReport `json:"tiles"`
	UDIMTiles    []int            `json:"udimTiles"`
	Charts       int              `json:"charts"`
	TexelDensity float64          `json:"texelDensity,omitempty"`
}

// UDIMTileForIndex returns the standard Mari/Blender UDIM tile number for a
// 0-based tile index (0 -> 1001, 9 -> 1010, 10 -> 1011, ...).
func UDIMTileForIndex(idx int) int {
	if idx < 0 {
		return 1001
	}
	uTile := idx % 10
	vTile := idx / 10
	return 1001 + uTile + vTile*10
}

// UDIMTileForUV returns the standard Mari/Blender UDIM tile number containing
// (u, v), with 10 columns per row (u in [0, 10), v >= 0). Coordinates outside
// that non-negative 10-column grid return (0, false).
func UDIMTileForUV(u, v float64) (int, bool) {
	if math.IsNaN(u) || math.IsNaN(v) || math.IsInf(u, 0) || math.IsInf(v, 0) {
		return 0, false
	}
	if u < -1e-4 || v < -1e-4 {
		return 0, false
	}
	if u < 0 {
		u = 0
	}
	if v < 0 {
		v = 0
	}
	uTile := int(math.Floor(u))
	vTile := int(math.Floor(v))
	if uTile >= 10 {
		return 0, false
	}
	return 1001 + uTile + vTile*10, true
}

// TransformBuiltUVs applies Blender-style 2D UV transforms (flip, scale,
// rotate, offset, and aspect-preserving normalize) to visible drawables in b
// (or objectID and its descendants when non-empty) and regenerates glTF
// tangents on every modified part.
func TransformBuiltUVs(b *scenemodel.Built, objectID string, opts UVTransformOptions) (UVTransformReport, error) {
	if b == nil {
		return UVTransformReport{}, errors.New("uv transform: nil built scene")
	}
	for _, v := range []float64{opts.Scale[0], opts.Scale[1], opts.Offset[0], opts.Offset[1], opts.RotateDeg, opts.Pivot[0], opts.Pivot[1]} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return UVTransformReport{}, errors.New("uv transform: non-finite transform parameter")
		}
	}
	sx, sy := opts.Scale[0], opts.Scale[1]
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	pivot := [2]float64{0.5, 0.5}
	if opts.HasPivot {
		pivot = opts.Pivot
	}

	size := opts.Size
	if size <= 0 {
		size = scenemesh.DefaultUVSize
	}
	margin := max(opts.Margin, 0)
	if opts.Normalize && margin*2 >= size {
		return UVTransformReport{}, fmt.Errorf("uv transform: margin %d is too large for %dpx atlas", margin, size)
	}

	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVTransformReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	type partRef struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
	}
	var refs []partRef
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				continue
			}
			refs = append(refs, partRef{D: d, Pi: pi})
		}
	}
	if len(refs) == 0 {
		return UVTransformReport{}, errors.New("uv transform: no visible mesh parts with UVs to transform")
	}

	rad := opts.RotateDeg * math.Pi / 180.0
	cosR, sinR := math.Cos(rad), math.Sin(rad)
	hasRot := opts.RotateDeg != 0

	totalVerts := 0
	minU, maxU := math.Inf(1), math.Inf(-1)
	minV, maxV := math.Inf(1), math.Inf(-1)

	for _, ref := range refs {
		m := &ref.D.Parts[ref.Pi].Mesh
		syncUV2 := len(m.UV2s) == len(m.UVs)
		for i, uv := range m.UVs {
			u, v := float64(uv.X), float64(uv.Y)
			if opts.FlipU {
				u = 1.0 - u
			}
			if opts.FlipV {
				v = 1.0 - v
			}
			if sx != 1 || sy != 1 {
				u = pivot[0] + (u-pivot[0])*sx
				v = pivot[1] + (v-pivot[1])*sy
			}
			if hasRot {
				du, dv := u-pivot[0], v-pivot[1]
				u = pivot[0] + du*cosR - dv*sinR
				v = pivot[1] + du*sinR + dv*cosR
			}
			u += opts.Offset[0]
			v += opts.Offset[1]

			if opts.Normalize {
				minU, maxU = min(minU, u), max(maxU, u)
				minV, maxV = min(minV, v), max(maxV, v)
			}
			outUV := math3d.Vec2{X: float32(u), Y: float32(v)}
			m.UVs[i] = outUV
			if syncUV2 {
				m.UV2s[i] = outUV
			}
		}
		totalVerts += len(m.UVs)
	}

	if opts.Normalize && totalVerts > 0 {
		pad := float64(margin) / float64(size)
		usable := 1.0 - 2.0*pad
		spanU := maxU - minU
		spanV := maxV - minV
		span := max(spanU, spanV)
		for _, ref := range refs {
			m := &ref.D.Parts[ref.Pi].Mesh
			syncUV2 := len(m.UV2s) == len(m.UVs)
			for i, uv := range m.UVs {
				var nu, nv float64
				if span > 1e-12 {
					scale := usable / span
					offU := pad + (usable-spanU*scale)*0.5
					offV := pad + (usable-spanV*scale)*0.5
					nu = offU + (float64(uv.X)-minU)*scale
					nv = offV + (float64(uv.Y)-minV)*scale
				} else {
					nu, nv = 0.5, 0.5
				}
				outUV := math3d.Vec2{X: float32(nu), Y: float32(nv)}
				m.UVs[i] = outUV
				if syncUV2 {
					m.UV2s[i] = outUV
				}
			}
		}
	}

	for _, ref := range refs {
		if err := sceneuvpack.RegeneratePartTangents(&ref.D.Parts[ref.Pi].Mesh); err != nil {
			return UVTransformReport{}, fmt.Errorf("%s part %d tangents: %w", ref.D.Object, ref.Pi, err)
		}
	}

	return UVTransformReport{
		Parts:    len(refs),
		Vertices: totalVerts,
	}, nil
}

// PackBuiltUDIM packs UV islands of visible drawables in b (or objectID and
// its descendants when non-empty) across multiple standard Mari/Blender UDIM
// tiles (1001, 1002, ..., 1010, 1011, ...), either by balancing island area
// across opts.Tiles tiles or by assigning one UDIM tile per distinct material
// when opts.ByMaterial is true. Tangents are regenerated on all modified parts.
func PackBuiltUDIM(b *scenemodel.Built, objectID string, opts UDIMPackOptions) (UDIMPackReport, error) {
	if b == nil {
		return UDIMPackReport{}, errors.New("uv udim: nil built scene")
	}
	if opts.ByMaterial && opts.Tiles > 0 {
		return UDIMPackReport{}, errors.New("uv udim: Tiles and ByMaterial cannot both be set")
	}
	if !opts.ByMaterial && opts.Tiles < 1 {
		return UDIMPackReport{}, fmt.Errorf("uv udim: tile count must be >= 1, got %d", opts.Tiles)
	}

	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UDIMPackReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	type partRef struct {
		d        *scenemodel.Drawable
		pi       int
		matKey   string
		matLabel string
	}
	var (
		refs   []partRef
		meshes []*render3d.Mesh
		pos    [][][3]float64
	)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			wpos := sceneuvpack.UvPartWorldPos(d, p, wm, jms)
			key, label := udimMaterialKey(p)
			refs = append(refs, partRef{d: d, pi: pi, matKey: key, matLabel: label})
			meshes = append(meshes, &p.Mesh)
			pos = append(pos, wpos)
		}
	}
	if len(meshes) == 0 {
		return UDIMPackReport{}, errors.New("uv udim: no visible mesh parts to pack")
	}

	type tileBucket struct {
		tile     int
		material string
		charts   []sceneuvpack.UvPackChart
		area     float64
	}
	var buckets []tileBucket

	if opts.ByMaterial {
		matIdx := make(map[string]int)
		for mi, m := range meshes {
			cs, err := sceneuvpack.UvIslandsOpts(m, pos[mi], mi, !opts.PackOpts.NoRotate)
			if err != nil {
				return UDIMPackReport{}, err
			}
			if len(cs) == 0 {
				continue
			}
			bi, ok := matIdx[refs[mi].matKey]
			if !ok {
				bi = len(buckets)
				matIdx[refs[mi].matKey] = bi
				buckets = append(buckets, tileBucket{
					tile:     UDIMTileForIndex(bi),
					material: refs[mi].matLabel,
				})
			}
			buckets[bi].charts = append(buckets[bi].charts, cs...)
			for _, c := range cs {
				buckets[bi].area += c.Area
			}
		}
		if len(buckets) == 0 {
			return UDIMPackReport{}, errors.New("uv udim: the meshes have no UV triangles")
		}
	} else {
		var allCharts []sceneuvpack.UvPackChart
		for mi, m := range meshes {
			cs, err := sceneuvpack.UvIslandsOpts(m, pos[mi], mi, !opts.PackOpts.NoRotate)
			if err != nil {
				return UDIMPackReport{}, err
			}
			allCharts = append(allCharts, cs...)
		}
		if len(allCharts) == 0 {
			return UDIMPackReport{}, errors.New("uv udim: the meshes have no UV triangles")
		}
		numTiles := min(opts.Tiles, len(allCharts))
		buckets = make([]tileBucket, numTiles)
		for ti := range numTiles {
			buckets[ti] = tileBucket{tile: UDIMTileForIndex(ti)}
		}
		// Sort islands largest area first (longest-processing-time greedy bin balancing).
		order := make([]int, len(allCharts))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int {
			if c := cmp.Compare(allCharts[b].Area, allCharts[a].Area); c != 0 {
				return c
			}
			ma := max(allCharts[a].W, allCharts[a].H)
			mb := max(allCharts[b].W, allCharts[b].H)
			if c := cmp.Compare(mb, ma); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		for _, ci := range order {
			bestB := 0
			for bi := 1; bi < len(buckets); bi++ {
				if buckets[bi].area < buckets[bestB].area {
					bestB = bi
				}
			}
			buckets[bestB].charts = append(buckets[bestB].charts, allCharts[ci])
			buckets[bestB].area += allCharts[ci].Area
		}
	}

	// For area-balanced multi-tile UDIM packing without an explicit target texel
	// density, compute a shared uniform texel density across all tiles so island
	// scale stays consistent across tile boundaries.
	tilePackOpts := opts.PackOpts
	if !opts.ByMaterial && tilePackOpts.TexelDensity == 0 && len(buckets) > 1 {
		sharedDensity := math.Inf(1)
		for i := range buckets {
			d, err := maxChartPackDensity(buckets[i].charts, tilePackOpts)
			if err != nil {
				return UDIMPackReport{}, err
			}
			if d < sharedDensity {
				sharedDensity = d
			}
		}
		if sharedDensity > 0 && !math.IsInf(sharedDensity, 0) {
			tilePackOpts.TexelDensity = sharedDensity
		}
	}

	rep := UDIMPackReport{
		Tiles:     make([]UDIMTileReport, 0, len(buckets)),
		UDIMTiles: make([]int, 0, len(buckets)),
	}
	minDensity := math.Inf(1)
	for i := range buckets {
		bk := &buckets[i]
		pRep, err := sceneuvpack.PackExplicitCharts(meshes, bk.charts, tilePackOpts, false)
		if err != nil {
			return UDIMPackReport{}, fmt.Errorf("uv udim tile %d: %w", bk.tile, err)
		}
		uOff, vOff, _ := scenecore.UDIMTileOffset(bk.tile)
		if uOff != 0 || vOff != 0 {
			for _, c := range bk.charts {
				m := meshes[c.Part]
				syncUV2 := len(m.UV2s) == len(m.UVs)
				for _, v := range c.Verts {
					m.UVs[v].X += float32(uOff)
					m.UVs[v].Y += float32(vOff)
					if syncUV2 {
						m.UV2s[v] = m.UVs[v]
					}
				}
			}
		}
		rep.Tiles = append(rep.Tiles, UDIMTileReport{
			Tile:         bk.tile,
			Material:     bk.material,
			Charts:       pRep.Charts,
			Coverage:     pRep.Coverage,
			TexelDensity: pRep.TexelDensity,
		})
		rep.UDIMTiles = append(rep.UDIMTiles, bk.tile)
		rep.Charts += pRep.Charts
		if pRep.TexelDensity > 0 && pRep.TexelDensity < minDensity {
			minDensity = pRep.TexelDensity
		}
	}
	if !math.IsInf(minDensity, 0) {
		rep.TexelDensity = scenecore3.Round4Topo(minDensity)
	}

	for _, ref := range refs {
		if err := sceneuvpack.RegeneratePartTangents(&ref.d.Parts[ref.pi].Mesh); err != nil {
			return UDIMPackReport{}, fmt.Errorf("%s part %d tangents: %w", ref.d.Object, ref.pi, err)
		}
	}

	return rep, nil
}

func udimMaterialKey(p *scenemodel.Part) (key, label string) {
	if p.Material.Name != "" {
		return "name:" + p.Material.Name, p.Material.Name
	}
	if p.MaterialID != 0 {
		lbl := fmt.Sprintf("material_%d", p.MaterialID)
		return fmt.Sprintf("id:%d", p.MaterialID), lbl
	}
	return "default", "default"
}

// maxChartPackDensity finds the maximum texel density at which charts fit in a
// single tile under opts without modifying any meshes.
func maxChartPackDensity(charts []sceneuvpack.UvPackChart, opts sceneuvpack.UVPackOptions) (float64, error) {
	size := opts.Size
	if size <= 0 {
		size = scenemesh.DefaultUVSize
	}
	margin := max(opts.Margin, 0)
	if margin*2 >= size {
		return 0, fmt.Errorf("uv pack: margin %d is too large for %dpx atlas", margin, size)
	}
	total := 0.0
	for _, c := range charts {
		total += c.Area
	}
	if !(total > 0) {
		return 0, errors.New("uv pack: the UV islands have no area")
	}
	allowRotate := !opts.NoRotate
	hi := float64(size) / math.Sqrt(total)
	lo := hi / 64
	found := false
	for range 64 {
		if _, ok := sceneuvpack.SkylinePackOpts(charts, lo, size, margin, allowRotate); ok {
			found = true
			break
		}
		lo /= 2
	}
	if !found {
		return 0, errors.New("uv pack: the UV islands do not fit the texture even at a minimal density")
	}
	for range 24 {
		mid := (lo + hi) / 2
		if _, ok := sceneuvpack.SkylinePackOpts(charts, mid, size, margin, allowRotate); ok {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo, nil
}
