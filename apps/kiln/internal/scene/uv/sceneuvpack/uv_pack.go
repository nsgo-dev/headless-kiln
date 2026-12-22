package sceneuvpack

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// uvPackPadding is how many texels the tight packer keeps between two charts and between a chart and the texture's border: twice projectDilation, so neighbouring charts grown by a projection bake never reach each other.
const uvPackPadding = 2 * scenecore3.ProjectDilation

// DefaultUVPackMargin is the default pixel margin between packed UV islands for kiln uv -pack.
const DefaultUVPackMargin = 4

// UVPackOptions controls how PackUVCharts and PackBuiltUVs pack UV islands into a square atlas.
type UVPackOptions struct {
	// Size is the target texture size in pixels per side (defaults to DefaultUVSize = 1024 when <= 0).
	Size int
	// Margin is the pixel padding between adjacent islands and around the border (clamped to >= 0).
	Margin int
	// TexelDensity is an optional target texel density in pixels per metre; 0 maximizes atlas fill while keeping uniform world-scale texel density across all islands.
	TexelDensity float64
	// Tile is the UDIM tile (1001-1100) the packed islands land in; 0 means 1001.
	Tile int
	// PinMaterials and PinObjects name the materials and objects (with their descendants) whose UV islands PackBuiltUVs keeps where they are, packing the rest around those that sit in Tile.
	PinMaterials, PinObjects []string
	// pinned marks the meshes whose islands stay in place; PackBuiltUVs fills it from PinMaterials and PinObjects.
	pinned []bool
	// NoRotate locks each island's UV orientation instead of rotating to its minimum-area bounding box or quarter-turning during skyline packing.
	NoRotate bool
	// DensityScale optionally multiplies individual meshes' relative texel density (indexed by mesh).
	DensityScale []float64
	// MergeOverlapping packs islands that overlap in UV space as one, keeping intentionally stacked islands stacked (Blender's Merge Overlapping).
	MergeOverlapping bool
	// Channel is the UV set PackUVCharts and PackBuiltUVs pack: 0 packs the UVs (and keeps UV2s equal to them where a mesh has both), 1 packs the UV2s alone, leaving the UVs and tangents as they were, and skips meshes without UV2s. MergeOverlapping needs channel 0.
	Channel int
	// KeepScale keeps each island's size in UV space relative to the others instead of scaling it to the density its world area gives, so islands packed by hand at different texel densities keep them; TexelDensity then counts pixels per UV unit instead of per metre, and MergeOverlapping cannot be used.
	KeepScale bool
}

// uvPackChart is one UV island the tight packer moves as a whole: the part it belongs to, its vertices, and their positions in metres on the island's plane, turned so the island's smallest-area bounding rectangle is axis-aligned with its corner at the origin.
type UvPackChart struct {
	Part  int `json:"-" yaml:"-" xml:"-"`
	Verts []int
	// vparts is the part of each of verts when the chart merges islands of several parts; nil when all are part.
	vparts []int
	Pts    [][2]float64 `json:"-" yaml:"-" xml:"-"`
	W, H   float64      `json:"-" yaml:"-" xml:"-"` // the rectangle's size in metres
	Area   float64      `json:"-" yaml:"-" xml:"-"` // the island's UV triangles' area in metres squared
}

// partOf is the part chart vertex k belongs to.
func (c *UvPackChart) partOf(k int) int {
	if c.vparts != nil {
		return c.vparts[k]
	}
	return c.Part
}

// UVPackReport is what repackUVCharts / PackBuiltUVs did: how many charts it packed, the share of the texture their triangles cover, and the achieved texel density in px/m.
type UVPackReport struct {
	Charts       int     `json:"charts"`
	Coverage     float64 `json:"coverage"`
	TexelDensity float64 `json:"texelDensity,omitempty"`
	// MergedIslands is how many islands MergeOverlapping packed together with an island they overlap.
	MergedIslands int `json:"mergedIslands,omitempty"`
	// PinnedIslands is how many islands stayed in place for PinMaterials and PinObjects; Charts does not count them.
	PinnedIslands int `json:"pinnedIslands,omitempty"`
}

// repackUVCharts packs the UV islands of meshes, positioned in world space by pos (one world position per vertex of each mesh), into one size x size texture, rewriting the meshes' UVs (and UV2s when present) in place, so islands of separate parts share one atlas without overlapping. An island is the triangles linked through a shared vertex or an identical UV: what an unwrap that splits vertices along chart seams writes. Each island keeps its shape but is scaled to one texel density shared by every island, so parts that were packed into textures of their own get texels by world area, times density[mesh] for a mesh that should get more (or fewer) texels per metre than the rest when density is not nil, such as a character's face; it is turned to its smallest-area bounding rectangle (rotating calipers over its convex hull) and packed by a bottom-left skyline that may turn a rectangle by a quarter turn, at the largest density that fits, with uvPackPadding texels between rectangles. Vertex counts never change, so skins, morph targets and colours stay valid. It runs in a fixed order, so the UVs depend only on the inputs.
func RepackUVCharts(meshes []*render3d.Mesh, pos [][][3]float64, size int, density []float64) (UVPackReport, error) {
	return PackUVCharts(meshes, pos, UVPackOptions{
		Size:         size,
		Margin:       uvPackPadding,
		DensityScale: density,
	})
}

// PackUVCharts packs the existing UV islands of meshes, positioned in world space by pos, into one square atlas according to opts, rewriting UVs (and UV2s when present) in place without changing vertex counts.
func PackUVCharts(meshes []*render3d.Mesh, pos [][][3]float64, opts UVPackOptions) (UVPackReport, error) {
	if opts.Channel != 0 && opts.Channel != 1 {
		return UVPackReport{}, fmt.Errorf("uv pack: channel must be 0 or 1, got %d", opts.Channel)
	}
	if opts.MergeOverlapping && (opts.Channel != 0 || opts.KeepScale) {
		return UVPackReport{}, errors.New("uv pack: merging overlapping islands needs channel 0 and world-scale islands")
	}
	var charts []UvPackChart
	for mi, m := range meshes {
		uvs := m.UVs
		if opts.Channel == 1 {
			uvs = m.UV2s
		}
		cs, err := uvIslandsOf(m, uvs, pos[mi], mi, !opts.NoRotate, opts.KeepScale)
		if err != nil {
			return UVPackReport{}, err
		}
		charts = append(charts, cs...)
	}
	merged := 0
	if opts.MergeOverlapping {
		charts, merged = mergeOverlappingCharts(meshes, pos, charts, !opts.NoRotate)
	}
	rep, err := PackExplicitChartsChannel(meshes, charts, opts, false, opts.Channel)
	rep.MergedIslands = merged
	return rep, err
}

// packExplicitCharts packs pre-built charts (in world metres) for meshes according to opts, writing to UV0 (and UV2 when present). When orient is true, each chart's points are oriented (or translated to origin when NoRotate is set) before packing.
func PackExplicitCharts(meshes []*render3d.Mesh, charts []UvPackChart, opts UVPackOptions, orient bool) (UVPackReport, error) {
	return PackExplicitChartsChannel(meshes, charts, opts, orient, 0)
}

// packExplicitChartsChannel packs pre-built charts into targetChannel (0 for UVs + synced UV2s, 1 for UV2s only without modifying UVs).
func PackExplicitChartsChannel(meshes []*render3d.Mesh, charts []UvPackChart, opts UVPackOptions, orient bool, targetChannel int) (UVPackReport, error) {
	size := opts.Size
	if size <= 0 {
		size = scenemesh.DefaultUVSize
	}
	margin := max(opts.Margin, 0)
	if margin*2 >= size {
		return UVPackReport{}, fmt.Errorf("uv pack: margin %d is too large for %dpx atlas", margin, size)
	}
	if opts.TexelDensity < 0 || math.IsNaN(opts.TexelDensity) || math.IsInf(opts.TexelDensity, 0) {
		return UVPackReport{}, fmt.Errorf("uv pack: invalid texel density %v", opts.TexelDensity)
	}
	tileU, tileV, err := uvPackTileOffset(opts.Tile)
	if err != nil {
		return UVPackReport{}, err
	}
	if len(charts) == 0 {
		return UVPackReport{}, errors.New("uv pack: the meshes have no UV triangles")
	}
	charts, obstacles, pinnedN := splitPinnedCharts(meshes, charts, opts.pinned, targetChannel, size, margin, tileU, tileV)
	if len(charts) == 0 {
		return UVPackReport{}, errors.New("uv pack: every UV island is pinned")
	}

	if orient {
		for ci := range charts {
			c := &charts[ci]
			if opts.NoRotate {
				c.Pts, c.W, c.H = TranslateToOrigin(c.Pts)
			} else {
				c.Pts, c.W, c.H = OrientMinRect(c.Pts)
			}
		}
	}

	if len(opts.DensityScale) > 0 {
		for ci := range charts {
			c := &charts[ci]
			if c.Part < len(opts.DensityScale) && opts.DensityScale[c.Part] > 0 && opts.DensityScale[c.Part] != 1 {
				d := opts.DensityScale[c.Part]
				for k := range c.Pts {
					c.Pts[k] = [2]float64{c.Pts[k][0] * d, c.Pts[k][1] * d}
				}
				c.W, c.H, c.Area = c.W*d, c.H*d, c.Area*d*d
			}
		}
	}

	total := 0.0
	for _, c := range charts {
		total += c.Area
	}
	if !(total > 0) {
		return UVPackReport{}, errors.New("uv pack: the UV islands have no area")
	}

	allowRotate := !opts.NoRotate
	pack := func(d float64) ([]uvPlacement, bool) {
		if len(obstacles) > 0 {
			return maxRectsPackOpts(charts, d, size, margin, allowRotate, obstacles)
		}
		return SkylinePackOpts(charts, d, size, margin, allowRotate)
	}
	var (
		density float64
		best    []uvPlacement
	)

	maxFitDensity := func() (float64, []uvPlacement, bool) {
		hi := float64(size) / math.Sqrt(total)
		lo := hi / 64
		var fit []uvPlacement
		for range 64 {
			if pl, ok := pack(lo); ok {
				fit = pl
				break
			}
			lo /= 2
		}
		if fit == nil {
			return 0, nil, false
		}
		for range 24 {
			mid := (lo + hi) / 2
			if pl, ok := pack(mid); ok {
				lo, fit = mid, pl
			} else {
				hi = mid
			}
		}
		return lo, fit, true
	}

	if opts.TexelDensity > 0 {
		if pl, ok := pack(opts.TexelDensity); ok {
			density, best = opts.TexelDensity, pl
		} else {
			maxD, _, ok := maxFitDensity()
			if ok {
				return UVPackReport{}, fmt.Errorf("uv pack: %d UV islands do not fit %dx%d atlas with %dpx margin at %.1f px/m (max fitting density: %.1f px/m)", len(charts), size, size, margin, opts.TexelDensity, maxD)
			}
			return UVPackReport{}, fmt.Errorf("uv pack: %d UV islands do not fit %dx%d atlas with %dpx margin at %.1f px/m", len(charts), size, size, margin, opts.TexelDensity)
		}
	} else {
		var ok bool
		density, best, ok = maxFitDensity()
		if !ok && len(obstacles) > 0 {
			return UVPackReport{}, errors.New("uv pack: the UV islands do not fit beside the pinned islands even at a minimal density")
		}
		if !ok {
			return UVPackReport{}, errors.New("uv pack: the UV islands do not fit the texture even at a minimal density")
		}
	}

	fs := float64(size)
	covered := 0.0
	for ci, c := range charts {
		pl := best[ci]
		for k, v := range c.Verts {
			m := meshes[c.partOf(k)]
			x, y := c.Pts[k][0]*density, c.Pts[k][1]*density
			if pl.turned {
				x, y = c.H*density-y, x
			}
			uv := math3d.Vec2{X: float32((pl.x+x)/fs + tileU), Y: float32((pl.y+y)/fs + tileV)}
			if targetChannel == 1 {
				m.UV2s[v] = uv
			} else {
				m.UVs[v] = uv
				if len(m.UV2s) == len(m.UVs) {
					m.UV2s[v] = uv
				}
			}
		}
		covered += c.Area * density * density
	}
	return UVPackReport{
		Charts:        len(charts),
		PinnedIslands: pinnedN,
		Coverage:      scenecore3.Round4Topo(covered / (fs * fs)),
		TexelDensity:  scenecore3.Round4Topo(density),
	}, nil
}

// PackBuiltUVs repacks existing UV islands across visible drawables in b (or objectID and its descendants when non-empty), equalizing texel density and regenerating tangents on modified parts.
func PackBuiltUVs(b *scenemodel.Built, objectID string, opts UVPackOptions) (UVPackReport, error) {
	if b == nil {
		return UVPackReport{}, errors.New("uv pack: nil built scene")
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVPackReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}
	pin, err := newUVPinMatcher(b, opts.PinMaterials, opts.PinObjects)
	if err != nil {
		return UVPackReport{}, err
	}
	opts.pinned = nil
	type partRef struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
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
			if opts.Channel == 1 && len(p.Mesh.UV2s) != len(p.Mesh.Positions) {
				continue
			}
			wpos := UvPartWorldPos(d, p, wm, jms)
			refs = append(refs, partRef{D: d, Pi: pi})
			opts.pinned = append(opts.pinned, pin.match(d, p))
			meshes = append(meshes, &p.Mesh)
			pos = append(pos, wpos)
		}
	}
	if len(meshes) == 0 && opts.Channel == 1 {
		return UVPackReport{}, errors.New("uv pack: no visible mesh parts with UV2s to pack")
	}
	if len(meshes) == 0 {
		return UVPackReport{}, errors.New("uv pack: no visible mesh parts to pack")
	}
	if err := pin.unmatched(); err != nil {
		return UVPackReport{}, err
	}
	rep, err := PackUVCharts(meshes, pos, opts)
	if err != nil {
		return UVPackReport{}, err
	}
	for i, ref := range refs {
		// Tangents follow the UVs, which packing UV2s leaves alone.
		if opts.pinned[i] || opts.Channel == 1 {
			continue
		}
		if err := RegeneratePartTangents(&ref.D.Parts[ref.Pi].Mesh); err != nil {
			return UVPackReport{}, fmt.Errorf("%s part %d tangents: %w", ref.D.Object, ref.Pi, err)
		}
	}
	return rep, nil
}

// uvPartWorldPos returns world-space vertex positions for p in metres, evaluating rest bind pose for skinned parts.
func UvPartWorldPos(d *scenemodel.Drawable, p *scenemodel.Part, wm math3d.Mat4, jms map[*scenemodel.Skin][]math3d.Mat4) [][3]float64 {
	n := len(p.Mesh.Positions)
	out := make([][3]float64, n)
	if scenecore2.PartSkinned(d, p) {
		if d.Skin.WorldSpace {
			for i, v := range p.Mesh.Positions {
				out[i] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			}
			return out
		}
		jm, ok := jms[d.Skin]
		if !ok {
			jm = scenecore2.SkinRestJointMatrices(d.Skin)
			jms[d.Skin] = jm
		}
		for i, v := range p.Mesh.Positions {
			w := scenecore2.BlendRestMatrix(p.Skin.Joints[i], p.Skin.Weights[i], jm).TransformPoint(v)
			out[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
		}
		return out
	}
	for i, v := range p.Mesh.Positions {
		w := wm.TransformPoint(v)
		out[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
	return out
}

// regeneratePartTangents rebuilds glTF-convention tangents on m after its UVs changed.
func RegeneratePartTangents(m *render3d.Mesh) error {
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n {
		return nil
	}
	hadNormals := len(m.Normals) == n
	if err := scenemesh.GltfTangents(m); err != nil {
		return err
	}
	if !hadNormals {
		m.Normals = nil
	}
	return nil
}

// translateToOrigin shifts pts so their bounding box lower corner sits at (0, 0) without rotating them.
func TranslateToOrigin(pts [][2]float64) ([][2]float64, float64, float64) {
	if len(pts) == 0 {
		return nil, 0, 0
	}
	x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		x0, x1 = min(x0, p[0]), max(x1, p[0])
		y0, y1 = min(y0, p[1]), max(y1, p[1])
	}
	out := make([][2]float64, len(pts))
	for k, p := range pts {
		out[k] = [2]float64{p[0] - x0, p[1] - y0}
	}
	return out, max(x1-x0, 0), max(y1-y0, 0)
}

// UVIslands labels each vertex of a triangle list with its UV island, numbered from 0 in the order of each island's lowest vertex, or -1 for a vertex no triangle uses: an island is the triangles linked through a shared vertex or an identical UV, what an unwrap that splits vertices along chart seams writes. indices may be nil for an unindexed list.
func UVIslands(uvs []math3d.Vec2, indices []uint32) ([]int, int) {
	n := len(uvs)
	tri := func(t, k int) int {
		if len(indices) > 0 {
			return int(indices[3*t+k])
		}
		return 3*t + k
	}
	nt := n / 3
	if len(indices) > 0 {
		nt = len(indices) / 3
	}
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int32) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	byUV := make(map[math3d.Vec2]int32, n)
	used := make([]bool, n)
	for t := range nt {
		a, b, c := tri(t, 0), tri(t, 1), tri(t, 2)
		union(int32(a), int32(b))
		union(int32(a), int32(c))
		for _, v := range [3]int{a, b, c} {
			used[v] = true
			if o, ok := byUV[uvs[v]]; ok {
				union(o, int32(v))
			} else {
				byUV[uvs[v]] = int32(v)
			}
		}
	}
	island := make([]int, n)
	index := map[int32]int{}
	for v := range n {
		island[v] = -1
		if !used[v] {
			continue
		}
		r := find(int32(v))
		ci, ok := index[r]
		if !ok {
			ci = len(index)
			index[r] = ci
		}
		island[v] = ci
	}
	return island, len(index)
}

// uvIslands splits mesh m of part into its UV islands, with each island's vertices placed on its plane in metres: its UVs scaled by the square root of its world area over its UV area.
func UvIslands(m *render3d.Mesh, pos [][3]float64, part int) ([]UvPackChart, error) {
	return UvIslandsOpts(m, pos, part, true)
}

func UvIslandsOpts(m *render3d.Mesh, pos [][3]float64, part int, allowRotate bool) ([]UvPackChart, error) {
	return uvIslandsOf(m, m.UVs, pos, part, allowRotate, false)
}

// uvIslandsOf is UvIslandsOpts over the UV set uvs of m; keepScale leaves each island at its UV size instead of scaling it by the square root of its world area over its UV area.
func uvIslandsOf(m *render3d.Mesh, uvs []math3d.Vec2, pos [][3]float64, part int, allowRotate, keepScale bool) ([]UvPackChart, error) {
	n := len(m.Positions)
	if len(uvs) != n || len(pos) != n {
		return nil, errors.New("uv pack: a mesh has no UV per vertex")
	}
	tri := func(t, k int) int {
		if len(m.Indices) > 0 {
			return int(m.Indices[3*t+k])
		}
		return 3*t + k
	}
	nt := n / 3
	if len(m.Indices) > 0 {
		nt = len(m.Indices) / 3
	}
	island, count := UVIslands(uvs, m.Indices)
	charts := make([]UvPackChart, count)
	uvArea, worldArea := make([]float64, count), make([]float64, count)
	for v := range n {
		if island[v] < 0 {
			continue
		}
		ci := island[v]
		charts[ci].Part = part
		charts[ci].Verts = append(charts[ci].Verts, v)
	}
	for t := range nt {
		a, b, c := tri(t, 0), tri(t, 1), tri(t, 2)
		ci := island[a]
		ua, ub, uc := uvs[a], uvs[b], uvs[c]
		uvArea[ci] += 0.5 * math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X)))
		worldArea[ci] += 0.5 * scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(pos[b], pos[a]), scenecore3.Sub3(pos[c], pos[a])))
	}
	for ci := range charts {
		c := &charts[ci]
		scale := 0.0
		if keepScale {
			scale = 1
		} else if uvArea[ci] > 1e-18 && worldArea[ci] > 0 {
			scale = math.Sqrt(worldArea[ci] / uvArea[ci])
		}
		c.Area = uvArea[ci] * scale * scale
		pts := make([][2]float64, len(c.Verts))
		for k, v := range c.Verts {
			pts[k] = [2]float64{float64(uvs[v].X) * scale, float64(uvs[v].Y) * scale}
		}
		if allowRotate {
			c.Pts, c.W, c.H = OrientMinRect(pts)
		} else {
			c.Pts, c.W, c.H = TranslateToOrigin(pts)
		}
	}
	return charts, nil
}

// orientMinRect turns pts so their smallest-area bounding rectangle is axis-aligned with its lower corner at the origin, and returns them with the rectangle's width and height. Of rectangles equally small, the first hull edge's wins.
func OrientMinRect(pts [][2]float64) ([][2]float64, float64, float64) {
	hull := ConvexHull2(pts)
	bestA, bestCos, bestSin := math.Inf(1), 1.0, 0.0
	for i := range hull {
		j := (i + 1) % len(hull)
		dx, dy := hull[j][0]-hull[i][0], hull[j][1]-hull[i][1]
		l := math.Hypot(dx, dy)
		if l < 1e-15 {
			continue
		}
		c, s := dx/l, dy/l
		x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			x, y := c*p[0]+s*p[1], -s*p[0]+c*p[1]
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
		if a := (x1 - x0) * (y1 - y0); a < bestA-1e-15 {
			bestA, bestCos, bestSin = a, c, s
		}
	}
	out := make([][2]float64, len(pts))
	x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for k, p := range pts {
		x, y := bestCos*p[0]+bestSin*p[1], -bestSin*p[0]+bestCos*p[1]
		out[k] = [2]float64{x, y}
		x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
	}
	for k := range out {
		out[k][0] -= x0
		out[k][1] -= y0
	}
	return out, max(x1-x0, 0), max(y1-y0, 0)
}

// convexHull2 is the convex hull of pts, counter-clockwise without collinear points (Andrew's monotone chain).
func ConvexHull2(pts [][2]float64) [][2]float64 {
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b [2]float64) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	ps = slices.Compact(ps)
	if len(ps) < 3 {
		return ps
	}
	turn := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	hull := make([][2]float64, 0, 2*len(ps))
	for _, p := range ps {
		for len(hull) >= 2 && turn(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	lower := len(hull) + 1
	for i := len(ps) - 2; i >= 0; i-- {
		p := ps[i]
		for len(hull) >= lower && turn(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	return hull[:len(hull)-1]
}

// uvPlacement is where skylinePack put a chart: the texel corner of its content and whether it is turned a quarter turn.
type uvPlacement struct {
	x, y   float64
	turned bool
}

// skylinePackOpts places every chart at density texels per metre in a size x size texture with padding texels between charts and around the border, largest first in the first of three orders that fits them all, each at the bottom-left skyline position that keeps its top lowest (trying a quarter turn when allowRotate is true), and reports false when one does not fit.
func SkylinePackOpts(charts []UvPackChart, density float64, size, padding int, allowRotate bool) ([]uvPlacement, bool) {
	for order := range 3 {
		if pl, ok := skylinePackOrdered(charts, density, size, padding, allowRotate, order); ok {
			return pl, true
		}
	}
	return nil, false
}

// skylinePackOrdered is skylinePackOpts with the cells taken in one order: by longer side (0), shorter side (1) or area (2), largest first, ties by the next key and then input order.
func skylinePackOrdered(charts []UvPackChart, density float64, size, padding int, allowRotate bool, order int) ([]uvPlacement, bool) {
	type cell struct {
		i, w, h int
	}
	cells := make([]cell, len(charts))
	for i, c := range charts {
		cells[i] = cell{i, max(int(math.Ceil(c.W*density)), 1) + padding, max(int(math.Ceil(c.H*density)), 1) + padding}
	}
	slices.SortStableFunc(cells, func(a, b cell) int {
		ka := [3]int{max(a.w, a.h), min(a.w, a.h), a.w * a.h}
		kb := [3]int{max(b.w, b.h), min(b.w, b.h), b.w * b.h}
		for k := range 3 {
			if c := cmp.Compare(kb[(order+k)%3], ka[(order+k)%3]); c != 0 {
				return c
			}
		}
		return 0
	})
	inner := size - padding
	if inner <= 0 {
		return nil, false
	}
	type seg struct{ x, y, w int }
	sky := []seg{{0, 0, inner}}
	// fit is the height a w-wide cell starting at segment i rests at, or -1 when it runs past the right edge.
	fit := func(i, w int) int {
		if sky[i].x+w > inner {
			return -1
		}
		y, left := 0, w
		for j := i; left > 0; j++ {
			y = max(y, sky[j].y)
			left -= sky[j].w
		}
		return y
	}
	orientCount := 1
	if allowRotate {
		orientCount = 2
	}
	out := make([]uvPlacement, len(charts))
	for _, c := range cells {
		bestI, bestY, bestTop, turned := -1, 0, math.MaxInt, false
		for o := range orientCount {
			w, h := c.w, c.h
			if o == 1 {
				if w == h {
					break
				}
				w, h = h, w
			}
			for i := range sky {
				y := fit(i, w)
				if y < 0 {
					break
				}
				if top := y + h; top <= inner && top < bestTop {
					bestI, bestY, bestTop, turned = i, y, top, o == 1
				}
			}
		}
		if bestI < 0 {
			return nil, false
		}
		w, h := c.w, c.h
		if turned {
			w, h = h, w
		}
		x := sky[bestI].x
		out[c.i] = uvPlacement{x: float64(x + padding), y: float64(bestY + padding), turned: turned}
		// The cell's top replaces the skyline over [x, x+w).
		var next []seg
		next = append(next, sky[:bestI]...)
		next = append(next, seg{x, bestY + h, w})
		for j := bestI; j < len(sky); j++ {
			s := sky[j]
			end := s.x + s.w
			if end <= x+w {
				continue
			}
			if s.x < x+w {
				s.w = end - (x + w)
				s.x = x + w
			}
			next = append(next, s)
		}
		// Merge neighbours at one height.
		sky = sky[:0]
		for _, s := range next {
			if n := len(sky); n > 0 && sky[n-1].y == s.y {
				sky[n-1].w += s.w
				continue
			}
			sky = append(sky, s)
		}
	}
	return out, true
}
