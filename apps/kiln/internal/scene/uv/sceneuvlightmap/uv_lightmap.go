package sceneuvlightmap

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultUV2Size is the default lightmap atlas resolution in pixels per side.
	DefaultUV2Size = scenemesh.DefaultUVSize
	// DefaultUV2Margin is the default pixel margin between packed lightmap UV2 charts and the atlas border.
	DefaultUV2Margin = sceneuvpack.DefaultUVPackMargin
	// DefaultUV2AngleLimit is the default face angle limit in degrees for Smart UV2 lightmap charting.
	DefaultUV2AngleLimit = sceneuvproject.DefaultSmartAngleLimit
)

// UV2GenerateOptions configures GenerateBuiltUV2.
type UV2GenerateOptions struct {
	// Size is the target lightmap atlas resolution in pixels per side (defaults to DefaultUV2Size = 1024 when <= 0).
	Size int
	// Margin is the pixel padding between packed UV2 charts and around the atlas border (clamped to >= 0).
	Margin int
	// AngleLimit is the face angle threshold in degrees in (0, 90) for Smart UV charting (defaults to DefaultUV2AngleLimit = 66 when 0).
	AngleLimit float64
	// NoRotate locks each chart's orientation instead of rotating to its minimum-area bounding box during packing.
	NoRotate bool
}

// UV2GenerateReport summarizes what GenerateBuiltUV2 produced.
type UV2GenerateReport struct {
	Charts       int     `json:"charts"`
	Coverage     float64 `json:"coverage"`
	TexelDensity float64 `json:"texelDensity,omitempty"`
	Size         int     `json:"size"`
	Margin       int     `json:"margin"`
	AngleLimit   float64 `json:"angleLimit"`
}

// UVChannelOpReport summarizes a multi-UV channel operation (copy, swap, or drop).
type UVChannelOpReport struct {
	Parts    int `json:"parts"`
	Vertices int `json:"vertices"`
}

// GenerateBuiltUV2 generates strictly non-overlapping [0,1]^2 lightmap UVs into
// part.Mesh.UV2s (TEXCOORD_1) for visible drawables in b (or objectID and its
// descendants when non-empty) using Smart UV Project charting and tight margin
// packing. Existing TEXCOORD_0 (UVs) are preserved verbatim (even when tiled,
// overlapping, or mirrored). Where UV2 chart seams split vertices, all vertex
// attributes (Positions, Normals, Tangents, UVs, Colors, LinearColors,
// VertexColors, Skin joints/weights, and MorphTargets) are duplicated cleanly.
// Meshes that have no UVs at all receive a copy of the generated coordinates in
// UVs so glTF 2.0 TEXCOORD_1 export remains valid.
func GenerateBuiltUV2(b *scenemodel.Built, objectID string, opts UV2GenerateOptions) (UV2GenerateReport, error) {
	if b == nil {
		return UV2GenerateReport{}, errors.New("uv2 generate: nil built scene")
	}
	size := opts.Size
	if size <= 0 {
		size = DefaultUV2Size
	}
	margin := max(opts.Margin, 0)
	if margin*2 >= size {
		return UV2GenerateReport{}, fmt.Errorf("uv2 generate: margin %d is too large for %dpx atlas", margin, size)
	}
	angleLimit := opts.AngleLimit
	if angleLimit == 0 {
		angleLimit = DefaultUV2AngleLimit
	}
	if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit <= 0 || angleLimit >= 90 {
		return UV2GenerateReport{}, fmt.Errorf("uv2 generate: angle-limit must be in (0, 90) degrees, got %v", angleLimit)
	}

	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UV2GenerateReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	if err := freeSecond(b, root); err != nil {
		return UV2GenerateReport{}, fmt.Errorf("uv2 generate: %w", err)
	}

	type partRef struct {
		d      *scenemodel.Drawable
		pi     int
		hadUV0 bool
	}
	var (
		refs      []partRef
		meshes    []*render3d.Mesh
		allCharts []sceneuvpack.UvPackChart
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
			origVertCount := len(p.Mesh.Positions)
			src, srcWM := p.Mesh, wm
			if scenecore2.PartSkinned(d, p) {
				srcWM = math3d.Mat4Identity()
				if !d.Skin.WorldSpace {
					jm, ok := jms[d.Skin]
					if !ok {
						jm = scenecore2.SkinRestJointMatrices(d.Skin)
						jms[d.Skin] = jm
					}
					src = scenecore2.CloneMesh(p.Mesh)
					for v, pos := range src.Positions {
						src.Positions[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
					}
				}
			}

			cornerUV2, triChart := sceneuvproject.SmartProjectCharts(src, srcWM, angleLimit)
			outMesh, srcIdx, vertChart, hadUV0 := applyProjectedUV2(p.Mesh, cornerUV2, triChart)
			p.Mesh = outMesh
			if srcIdx != nil {
				p.VertexColors = scenemesh.ExpandVec4(p.VertexColors, srcIdx, origVertCount)
				if p.Skin != nil {
					p.Skin = scenemesh.ExpandSkin(p.Skin, srcIdx)
				}
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					expanded := sceneuvproject.ExpandMorphTargets(targets, srcIdx, origVertCount)
					if err := d.SetMorphTargets(pi, expanded); err != nil {
						return UV2GenerateReport{}, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
					}
				}
			}

			partIdx := len(meshes)
			refs = append(refs, partRef{d: d, pi: pi, hadUV0: hadUV0})
			meshes = append(meshes, &p.Mesh)
			partCharts := buildExplicitUV2Charts(&p.Mesh, vertChart, partIdx)
			allCharts = append(allCharts, partCharts...)
		}
	}

	if len(meshes) == 0 {
		return UV2GenerateReport{}, errors.New("uv2 generate: no visible mesh parts to unwrap")
	}

	packRep, err := sceneuvpack.PackExplicitChartsChannel(meshes, allCharts, sceneuvpack.UVPackOptions{
		Size:     size,
		Margin:   margin,
		NoRotate: opts.NoRotate,
		Nest:     true,
	}, true, 1)
	if err != nil {
		return UV2GenerateReport{}, err
	}

	// For meshes that had no UV0 before, populate UV0 from UV2 so glTF 2.0
	// export writes TEXCOORD_1 (glTF requires TEXCOORD_0 before TEXCOORD_1).
	for _, ref := range refs {
		if !ref.hadUV0 {
			m := &ref.d.Parts[ref.pi].Mesh
			m.UVs = slices.Clone(m.UV2s)
			if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
				return UV2GenerateReport{}, fmt.Errorf("%s part %d tangents: %w", ref.d.Object, ref.pi, err)
			}
		}
	}

	return UV2GenerateReport{
		Charts:       packRep.Charts,
		Coverage:     packRep.Coverage,
		TexelDensity: packRep.TexelDensity,
		Size:         size,
		Margin:       margin,
		AngleLimit:   angleLimit,
	}, nil
}

// CopyBuiltUVChannel copies UV coordinates from srcChannel to dstChannel (0->1
// or 1->0) across visible drawables in b (or objectID and its descendants when
// non-empty). When dstChannel is 0, glTF tangents are regenerated for the new
// UV0.
func CopyBuiltUVChannel(b *scenemodel.Built, objectID string, srcChannel, dstChannel int) (UVChannelOpReport, error) {
	if b == nil {
		return UVChannelOpReport{}, errors.New("uv copy: nil built scene")
	}
	if (srcChannel != 0 && srcChannel != 1) || (dstChannel != 0 && dstChannel != 1) || srcChannel == dstChannel {
		return UVChannelOpReport{}, fmt.Errorf("uv copy: unsupported channel copy %d:%d (want 0:1 or 1:0)", srcChannel, dstChannel)
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVChannelOpReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	var rep UVChannelOpReport
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}
			if srcChannel == 0 {
				if len(m.UVs) != n {
					continue
				}
				m.UV2s = slices.Clone(m.UVs)
			} else {
				if len(m.UV2s) != n {
					continue
				}
				m.UVs = slices.Clone(m.UV2s)
				if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
					return UVChannelOpReport{}, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
				}
			}
			rep.Parts++
			rep.Vertices += n
		}
	}
	if rep.Parts == 0 {
		return UVChannelOpReport{}, fmt.Errorf("uv copy: no visible mesh parts with UV%d", srcChannel)
	}
	return rep, nil
}

// SwapBuiltUVChannels swaps UV0 (TEXCOORD_0) and UV1 (TEXCOORD_1) on visible
// drawables in b (or objectID and its descendants when non-empty) and
// regenerates glTF tangents for the new UV0.
func SwapBuiltUVChannels(b *scenemodel.Built, objectID string) (UVChannelOpReport, error) {
	if b == nil {
		return UVChannelOpReport{}, errors.New("uv swap: nil built scene")
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVChannelOpReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	var rep UVChannelOpReport
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			n := len(m.Positions)
			if n < 3 || len(m.UVs) != n || len(m.UV2s) != n {
				continue
			}
			m.UVs, m.UV2s = m.UV2s, m.UVs
			if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
				return UVChannelOpReport{}, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
			rep.Parts++
			rep.Vertices += n
		}
	}
	if rep.Parts == 0 {
		return UVChannelOpReport{}, errors.New("uv swap: no visible mesh parts with both UV0 and UV1")
	}
	return rep, nil
}

// DropBuiltUV2 strips TEXCOORD_1 (UV2s) from visible drawables in b (or
// objectID and its descendants when non-empty) to save game VRAM.
func DropBuiltUV2(b *scenemodel.Built, objectID string) (UVChannelOpReport, error) {
	if b == nil {
		return UVChannelOpReport{}, errors.New("uv drop-uv2: nil built scene")
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVChannelOpReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	if err := freeSecond(b, root); err != nil {
		return UVChannelOpReport{}, fmt.Errorf("uv drop-uv2: %w", err)
	}

	var rep UVChannelOpReport
	visibleParts := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			visibleParts++
			if len(m.UV2s) > 0 {
				rep.Parts++
				rep.Vertices += len(m.UV2s)
				m.UV2s = nil
			}
		}
	}
	if visibleParts == 0 {
		return UVChannelOpReport{}, errors.New("uv drop-uv2: no visible mesh parts")
	}
	return rep, nil
}

// freeSecond moves the coordinates of the maps the visible drawables of b, or of root and its descendants, read at UV1 to UV0.
func freeSecond(b *scenemodel.Built, root *scene3d.Node) error {
	return sceneuvsets.FreeSecond(b, func(d *scenemodel.Drawable, p *scenemodel.Part) bool {
		return d.Node != nil && scenecore4.NodeChainVisible(d.Node) && (root == nil || scenecore4.IsDescendantOrSelf(d.Node, root)) && len(p.Mesh.Positions) >= 3
	})
}

// applyProjectedUV2 splits vertices along UV2 chart seams while preserving all
// existing per-vertex mesh attributes (Positions, Normals, Tangents, UVs,
// Colors, LinearColors) verbatim and writing cornerUV2 into UV2s.
func applyProjectedUV2(m render3d.Mesh, cornerUV2 [][2]float64, triChart []int) (out render3d.Mesh, srcIdx []int, vertChart []int, hadUV0 bool) {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	nOrig := len(m.Positions)
	nVerts := triCount * 3
	out = render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, nVerts),
		UV2s:      make([]math3d.Vec2, 0, nVerts),
		Indices:   make([]uint32, 0, nVerts),
	}
	srcIdx = make([]int, 0, nVerts)
	vertChart = make([]int, 0, nVerts)

	hasNorm := len(m.Normals) == nOrig && nOrig > 0
	if hasNorm {
		out.Normals = make([]math3d.Vec3, 0, nVerts)
	}
	hasTan := len(m.Tangents) == nOrig && nOrig > 0
	if hasTan {
		out.Tangents = make([]math3d.Vec4, 0, nVerts)
	}
	hadUV0 = len(m.UVs) == nOrig && nOrig > 0
	if hadUV0 {
		out.UVs = make([]math3d.Vec2, 0, nVerts)
	}
	hasColor := len(m.Colors) == nOrig && len(m.Colors) > 0
	if hasColor {
		out.Colors = make([]core.Color, 0, nVerts)
	}
	hasLinearColor := len(m.LinearColors) == nOrig && len(m.LinearColors) > 0
	if hasLinearColor {
		out.LinearColors = make([]math3d.Vec4, 0, nVerts)
	}

	type cornerKey struct {
		src   int
		chart int
		uv2   math3d.Vec2
	}
	welded := make(map[cornerKey]uint32, nOrig)
	for ti := range triCount {
		ci := 0
		if ti < len(triChart) {
			ci = triChart[ti]
		}
		for k := range 3 {
			corner := ti*3 + k
			src := corner
			if indexed {
				src = int(m.Indices[corner])
			}
			if src >= nOrig {
				continue
			}
			var uv2 math3d.Vec2
			if corner < len(cornerUV2) {
				uv2 = math3d.Vec2{X: float32(cornerUV2[corner][0]), Y: float32(cornerUV2[corner][1])}
			}
			if indexed {
				key := cornerKey{src: src, chart: ci, uv2: uv2}
				if vi, ok := welded[key]; ok {
					out.Indices = append(out.Indices, vi)
					continue
				}
				welded[key] = uint32(len(out.Positions))
			}
			srcIdx = append(srcIdx, src)
			vertChart = append(vertChart, ci)
			out.Positions = append(out.Positions, m.Positions[src])
			if hasNorm {
				out.Normals = append(out.Normals, m.Normals[src])
			}
			if hasTan {
				out.Tangents = append(out.Tangents, m.Tangents[src])
			}
			if hadUV0 {
				out.UVs = append(out.UVs, m.UVs[src])
			}
			if hasColor {
				out.Colors = append(out.Colors, m.Colors[src])
			}
			if hasLinearColor {
				out.LinearColors = append(out.LinearColors, m.LinearColors[src])
			}
			out.UV2s = append(out.UV2s, uv2)
			out.Indices = append(out.Indices, uint32(len(out.Positions)-1))
		}
	}
	meshfaces.Carry(&out, &m)
	return out, srcIdx, vertChart, hadUV0
}

// buildExplicitUV2Charts constructs uvPackChart entries from m's pre-pack UV2s
// (in world metres) and per-vertex chart IDs.
func buildExplicitUV2Charts(m *render3d.Mesh, vertChart []int, part int) []sceneuvpack.UvPackChart {
	index := make(map[int]int)
	var charts []sceneuvpack.UvPackChart
	for v, ci := range vertChart {
		idx, ok := index[ci]
		if !ok {
			idx = len(charts)
			index[ci] = idx
			charts = append(charts, sceneuvpack.UvPackChart{Part: part})
		}
		charts[idx].Verts = append(charts[idx].Verts, v)
		charts[idx].Pts = append(charts[idx].Pts, [2]float64{float64(m.UV2s[v].X), float64(m.UV2s[v].Y)})
	}
	nt := len(m.Indices) / 3
	for t := range nt {
		a, b, c := int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		if a >= len(vertChart) || b >= len(vertChart) || c >= len(vertChart) {
			continue
		}
		idx := index[vertChart[a]]
		ua, ub, uc := m.UV2s[a], m.UV2s[b], m.UV2s[c]
		charts[idx].Area += 0.5 * math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X)))
	}
	return charts
}

// uv2AuditChart holds one connected UV2 island's bounding box and 2D triangles for margin analysis.
type uv2AuditChart struct {
	bbox [4]float64 // minU, minV, maxU, maxV
	tris [][3][2]float64
}

// auditUV2ChartMetrics detects connected UV2 charts across meshes and computes
// the chart count and minimum chart separation (including border margin) in
// pixels at uvSize.
func AuditUV2ChartMetrics(meshes []render3d.Mesh, uvSize int) (chartCount int, minMarginPx float64) {
	var charts []uv2AuditChart
	for _, m := range meshes {
		n := len(m.Positions)
		if n < 3 || len(m.UV2s) != n {
			continue
		}
		indexed := len(m.Indices) >= 3
		nt := n / 3
		if indexed {
			nt = len(m.Indices) / 3
		}
		if nt == 0 {
			continue
		}
		triIdx := func(t, k int) int {
			if indexed {
				return int(m.Indices[3*t+k])
			}
			return 3*t + k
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
		for t := range nt {
			a, b, c := triIdx(t, 0), triIdx(t, 1), triIdx(t, 2)
			if a >= n || b >= n || c >= n {
				continue
			}
			union(int32(a), int32(b))
			union(int32(a), int32(c))
			for _, v := range [3]int{a, b, c} {
				if o, ok := byUV[m.UV2s[v]]; ok {
					union(o, int32(v))
				} else {
					byUV[m.UV2s[v]] = int32(v)
				}
			}
		}
		chartIdx := make(map[int32]int)
		base := len(charts)
		for t := range nt {
			a, b, c := triIdx(t, 0), triIdx(t, 1), triIdx(t, 2)
			if a >= n || b >= n || c >= n {
				continue
			}
			r := find(int32(a))
			ci, ok := chartIdx[r]
			if !ok {
				ci = len(charts) - base
				chartIdx[r] = ci
				charts = append(charts, uv2AuditChart{
					bbox: [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)},
				})
			}
			ch := &charts[base+ci]
			p0 := [2]float64{float64(m.UV2s[a].X), float64(m.UV2s[a].Y)}
			p1 := [2]float64{float64(m.UV2s[b].X), float64(m.UV2s[b].Y)}
			p2 := [2]float64{float64(m.UV2s[c].X), float64(m.UV2s[c].Y)}
			ch.tris = append(ch.tris, [3][2]float64{p0, p1, p2})
			for _, p := range [3][2]float64{p0, p1, p2} {
				ch.bbox[0] = min(ch.bbox[0], p[0])
				ch.bbox[1] = min(ch.bbox[1], p[1])
				ch.bbox[2] = max(ch.bbox[2], p[0])
				ch.bbox[3] = max(ch.bbox[3], p[1])
			}
		}
	}
	if len(charts) == 0 {
		return 0, 0
	}

	// Start with the tightest border margin across all charts in [0,1]^2.
	bestDist := math.Inf(1)
	for _, ch := range charts {
		border := min(min(ch.bbox[0], ch.bbox[1]), min(1.0-ch.bbox[2], 1.0-ch.bbox[3]))
		if border < 0 {
			border = 0
		}
		if border < bestDist {
			bestDist = border
		}
	}

	// Check pairwise chart-to-chart separation with AABB lower-bound pruning.
	for i := 0; i < len(charts) && bestDist > 0; i++ {
		for j := i + 1; j < len(charts) && bestDist > 0; j++ {
			boxDist := aabbDist2D(charts[i].bbox, charts[j].bbox)
			if boxDist >= bestDist {
				continue
			}
			d := chartDist2D(charts[i].tris, charts[j].tris, bestDist)
			if d < bestDist {
				bestDist = d
			}
		}
	}
	if math.IsInf(bestDist, 0) || bestDist < 0 {
		bestDist = 0
	}
	return len(charts), scenecore3.Round4Topo(bestDist * float64(uvSize))
}

func aabbDist2D(a, b [4]float64) float64 {
	dx := max(0.0, max(a[0]-b[2], b[0]-a[2]))
	dy := max(0.0, max(a[1]-b[3], b[1]-a[3]))
	return math.Hypot(dx, dy)
}

func triBBox2D(t [3][2]float64) [4]float64 {
	return [4]float64{
		min(t[0][0], min(t[1][0], t[2][0])),
		min(t[0][1], min(t[1][1], t[2][1])),
		max(t[0][0], max(t[1][0], t[2][0])),
		max(t[0][1], max(t[1][1], t[2][1])),
	}
}

func chartDist2D(trisA, trisB [][3][2]float64, limit float64) float64 {
	best := limit
	boxesB := make([][4]float64, len(trisB))
	for j, tb := range trisB {
		boxesB[j] = triBBox2D(tb)
	}
	for _, ta := range trisA {
		ba := triBBox2D(ta)
		for j, tb := range trisB {
			if aabbDist2D(ba, boxesB[j]) >= best {
				continue
			}
			d := triTriDist2D(ta, tb)
			if d < best {
				best = d
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}

func triTriDist2D(a, b [3][2]float64) float64 {
	for k := range 3 {
		if pointInTri2D(a[k], b) || pointInTri2D(b[k], a) {
			return 0
		}
	}
	best := math.Inf(1)
	for i := range 3 {
		a0, a1 := a[i], a[(i+1)%3]
		for j := range 3 {
			b0, b1 := b[j], b[(j+1)%3]
			d := segSegDist2D(a0, a1, b0, b1)
			if d < best {
				best = d
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}

func pointInTri2D(p [2]float64, t [3][2]float64) bool {
	cross := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	c0 := cross(t[0], t[1], p)
	c1 := cross(t[1], t[2], p)
	c2 := cross(t[2], t[0], p)
	hasNeg := c0 < -1e-12 || c1 < -1e-12 || c2 < -1e-12
	hasPos := c0 > 1e-12 || c1 > 1e-12 || c2 > 1e-12
	return !(hasNeg && hasPos)
}

func segSegDist2D(p0, p1, q0, q1 [2]float64) float64 {
	if segmentsIntersect2D(p0, p1, q0, q1) {
		return 0
	}
	d := pointSegDist2D(p0, q0, q1)
	d = min(d, pointSegDist2D(p1, q0, q1))
	d = min(d, pointSegDist2D(q0, p0, p1))
	d = min(d, pointSegDist2D(q1, p0, p1))
	return d
}

func segmentsIntersect2D(a, b, c, d [2]float64) bool {
	orient := func(p, q, r [2]float64) float64 {
		return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0])
	}
	onSeg := func(p, q, r [2]float64) bool {
		return q[0] >= min(p[0], r[0])-1e-12 && q[0] <= max(p[0], r[0])+1e-12 &&
			q[1] >= min(p[1], r[1])-1e-12 && q[1] <= max(p[1], r[1])+1e-12
	}
	o1 := orient(a, b, c)
	o2 := orient(a, b, d)
	o3 := orient(c, d, a)
	o4 := orient(c, d, b)
	if (o1 > 1e-12 && o2 < -1e-12 || o1 < -1e-12 && o2 > 1e-12) &&
		(o3 > 1e-12 && o4 < -1e-12 || o3 < -1e-12 && o4 > 1e-12) {
		return true
	}
	if math.Abs(o1) <= 1e-12 && onSeg(a, c, b) {
		return true
	}
	if math.Abs(o2) <= 1e-12 && onSeg(a, d, b) {
		return true
	}
	if math.Abs(o3) <= 1e-12 && onSeg(c, a, d) {
		return true
	}
	if math.Abs(o4) <= 1e-12 && onSeg(c, b, d) {
		return true
	}
	return false
}

func pointSegDist2D(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	if l2 <= 1e-18 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / l2
	t = max(0.0, min(1.0, t))
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}
