package authoruv

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// UVUnwrapModeCylinder wraps U around the projection axis and maps V linearly along it, down from its top as glTF's V points.
	UVUnwrapModeCylinder = "cylinder"
	// UVUnwrapModeSphere projects equirectangular spherical UVs with seam splitting and pole U averaging.
	UVUnwrapModeSphere = "sphere"
	// UVUnwrapModePlanar projects orthographic UVs onto the plane perpendicular to the projection axis.
	UVUnwrapModePlanar = "planar"

	// UVUnwrapAxisX projects along or around the world X axis.
	UVUnwrapAxisX = "x"
	// UVUnwrapAxisY projects along or around the world Y axis.
	UVUnwrapAxisY = "y"
	// UVUnwrapAxisZ projects along or around the world Z axis.
	UVUnwrapAxisZ = "z"

	uvunwPoleEps = 1e-5
)

// UVUnwrapOptions configures UnwrapBuiltUV.
type UVUnwrapOptions struct {
	// Mode selects the projection mode: "cylinder" (default), "sphere", or "planar".
	Mode string
	// Axis selects the projection axis: "y" (default), "x", or "z".
	Axis string
	// SeamAngleDeg rotates the seam azimuth around Axis in degrees (cylinder/sphere).
	SeamAngleDeg float64
	// Tile multiplies projected UVs by (u, v) repeat count; zero components default to 1.
	Tile [2]float64
	// TileSize, when > 0, maps cylinder V and planar U/V at world scale (metres per 1.0 UV tile)
	// instead of normalizing to [0, 1].
	TileSize float64
	// Channel selects the target UV attribute: 0 (TEXCOORD_0, default) or 1 (TEXCOORD_1).
	Channel int
	// RecalcTangents regenerates glTF tangents when Channel == 0.
	RecalcTangents bool
}

// DefaultUVUnwrapOptions returns the default cylindrical UV unwrap settings.
func DefaultUVUnwrapOptions() UVUnwrapOptions {
	return UVUnwrapOptions{
		Mode:           UVUnwrapModeCylinder,
		Axis:           UVUnwrapAxisY,
		Tile:           [2]float64{1, 1},
		Channel:        0,
		RecalcTangents: true,
	}
}

// UVUnwrapReport summarizes a cylindrical, spherical, or planar UV unwrap pass.
type UVUnwrapReport struct {
	Mode               string     `json:"mode"`
	Axis               string     `json:"axis"`
	Channel            int        `json:"channel"`
	VerticesBefore     int        `json:"verticesBefore"`
	VerticesAfter      int        `json:"verticesAfter"`
	SeamTrianglesFixed int        `json:"seamTrianglesFixed"`
	Triangles          int        `json:"triangles"`
	UVBoundsMin        [2]float64 `json:"uvBoundsMin"`
	UVBoundsMax        [2]float64 `json:"uvBoundsMax"`
}

// ParseUVUnwrapTile parses a single float ("2") or "u,v" pair ("2,3") into positive tile repeat factors.
func ParseUVUnwrapTile(s string) ([2]float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return [2]float64{1, 1}, nil
	}
	parts := strings.Split(trimmed, ",")
	switch len(parts) {
	case 1:
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [2]float64{}, fmt.Errorf("invalid tile factor %q (must be > 0)", s)
		}
		return [2]float64{v, v}, nil
	case 2:
		u, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(u) || math.IsInf(u, 0) || u <= 0 {
			return [2]float64{}, fmt.Errorf("invalid U tile factor %q (must be > 0)", parts[0])
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [2]float64{}, fmt.Errorf("invalid V tile factor %q (must be > 0)", parts[1])
		}
		return [2]float64{u, v}, nil
	default:
		return [2]float64{}, fmt.Errorf("expected single float or u,v pair, got %q", s)
	}
}

type uvunwSplitKey struct {
	src int
	qU  int64
	qV  int64
}

type uvunwPartData struct {
	drawable *scenemodel.Drawable
	partIdx  int
	worldPos [][3]float64
	indexed  bool
	triCount int
}

// UnwrapBuiltUV projects Blender-style cylindrical, spherical, or planar UVs onto all visible mesh
// parts in b. In cylinder and sphere modes, seam-crossing triangles are automatically split and
// shifted by +1.0 in U so triangles never stretch backward across the 0/1 seam, and polar vertices
// average the U coordinate of their triangle's other two vertices.
func UnwrapBuiltUV(b *scenemodel.Built, opts UVUnwrapOptions) (UVUnwrapReport, error) {
	if b == nil {
		return UVUnwrapReport{}, errors.New("unwrap: nil built scene")
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = UVUnwrapModeCylinder
	}
	switch mode {
	case UVUnwrapModeCylinder, UVUnwrapModeSphere, UVUnwrapModePlanar:
	default:
		return UVUnwrapReport{}, fmt.Errorf("unwrap: mode must be cylinder, sphere, or planar, got %q", opts.Mode)
	}

	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = UVUnwrapAxisY
	}
	switch axis {
	case UVUnwrapAxisX, UVUnwrapAxisY, UVUnwrapAxisZ:
	default:
		return UVUnwrapReport{}, fmt.Errorf("unwrap: axis must be x, y, or z, got %q", opts.Axis)
	}

	if math.IsNaN(opts.SeamAngleDeg) || math.IsInf(opts.SeamAngleDeg, 0) {
		return UVUnwrapReport{}, fmt.Errorf("unwrap: seam-angle must be finite, got %v", opts.SeamAngleDeg)
	}

	tileU, tileV := opts.Tile[0], opts.Tile[1]
	if tileU == 0 {
		tileU = 1
	}
	if tileV == 0 {
		tileV = 1
	}
	if math.IsNaN(tileU) || math.IsInf(tileU, 0) || tileU <= 0 ||
		math.IsNaN(tileV) || math.IsInf(tileV, 0) || tileV <= 0 {
		return UVUnwrapReport{}, fmt.Errorf("unwrap: tile must be > 0, got %v", opts.Tile)
	}

	if math.IsNaN(opts.TileSize) || math.IsInf(opts.TileSize, 0) || opts.TileSize < 0 {
		return UVUnwrapReport{}, fmt.Errorf("unwrap: tile-size must be >= 0, got %v", opts.TileSize)
	}

	if opts.Channel != 0 && opts.Channel != 1 {
		return UVUnwrapReport{}, fmt.Errorf("unwrap: channel must be 0 or 1, got %d", opts.Channel)
	}
	if opts.Channel == 1 {
		if err := sceneuvsets.FreeSecond(b, func(d *scenemodel.Drawable, _ *scenemodel.Part) bool {
			return d.Node != nil && uvunwNodeChainVisible(d.Node)
		}); err != nil {
			return UVUnwrapReport{}, fmt.Errorf("unwrap: %w", err)
		}
	}

	// Pass 1: gather visible parts and global world-space bounds.
	var parts []uvunwPartData
	minP := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxP := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	minPU, minPV := math.Inf(1), math.Inf(1)
	maxPU, maxPV := math.Inf(-1), math.Inf(-1)
	minH, maxH := math.Inf(1), math.Inf(-1)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !uvunwNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			indexed := len(p.Mesh.Indices) >= 3
			triCount := nPos / 3
			if indexed {
				triCount = len(p.Mesh.Indices) / 3
			}
			if nPos < 3 || triCount == 0 {
				continue
			}

			worldPos := make([][3]float64, nPos)
			for i, pos := range p.Mesh.Positions {
				w := wm.TransformPoint(pos)
				wp := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				worldPos[i] = wp
				for a := range 3 {
					if wp[a] < minP[a] {
						minP[a] = wp[a]
					}
					if wp[a] > maxP[a] {
						maxP[a] = wp[a]
					}
				}
				h := uvunwAxisCoord(wp, axis)
				if h < minH {
					minH = h
				}
				if h > maxH {
					maxH = h
				}
				pu, pv := uvunwPlanarCoords(wp, axis)
				if pu < minPU {
					minPU = pu
				}
				if pu > maxPU {
					maxPU = pu
				}
				if pv < minPV {
					minPV = pv
				}
				if pv > maxPV {
					maxPV = pv
				}
			}

			parts = append(parts, uvunwPartData{
				drawable: d,
				partIdx:  pi,
				worldPos: worldPos,
				indexed:  indexed,
				triCount: triCount,
			})
		}
	}

	if len(parts) == 0 {
		return UVUnwrapReport{}, errors.New("unwrap: no visible mesh triangles found")
	}

	center := [3]float64{
		0.5 * (minP[0] + maxP[0]),
		0.5 * (minP[1] + maxP[1]),
		0.5 * (minP[2] + maxP[2]),
	}
	spanH := maxH - minH
	spanPU := maxPU - minPU
	spanPV := maxPV - minPV
	seamShift := opts.SeamAngleDeg / 360.0
	recalcTangents := opts.RecalcTangents && opts.Channel == 0

	rep := UVUnwrapReport{
		Mode:    mode,
		Axis:    axis,
		Channel: opts.Channel,
	}

	minU, minV := math.Inf(1), math.Inf(1)
	maxU, maxV := math.Inf(-1), math.Inf(-1)

	// Pass 2: project each part with seam-crossing split and pole U averaging.
	for _, pd := range parts {
		d := pd.drawable
		pi := pd.partIdx
		p := &d.Parts[pi]
		src := p.Mesh
		nPos := len(src.Positions)

		baseU := make([]float64, nPos)
		baseV := make([]float64, nPos)
		isPole := make([]bool, nPos)

		for i, wp := range pd.worldPos {
			switch mode {
			case UVUnwrapModeCylinder:
				rx, _, rz := uvunwLocalAxes(wp, center, axis)
				rXZ := math.Hypot(rx, rz)
				if rXZ < uvunwPoleEps {
					isPole[i] = true
					baseU[i] = 0.5
				} else {
					baseU[i] = uvunwWrapUnit(math.Atan2(rx, rz)/(2.0*math.Pi) + 0.5 - seamShift)
				}
				h := uvunwAxisCoord(wp, axis)
				if opts.TileSize > 0 {
					baseV[i] = (maxH - h) / opts.TileSize
				} else if spanH > 1e-12 {
					baseV[i] = (maxH - h) / spanH
				} else {
					baseV[i] = 0.5
				}

			case UVUnwrapModeSphere:
				rx, ry, rz := uvunwLocalAxes(wp, center, axis)
				rXZ := math.Hypot(rx, rz)
				r := math.Sqrt(rx*rx + ry*ry + rz*rz)
				if rXZ < uvunwPoleEps {
					isPole[i] = true
					baseU[i] = 0.5
				} else {
					baseU[i] = uvunwWrapUnit(math.Atan2(rx, rz)/(2.0*math.Pi) + 0.5 - seamShift)
				}
				if r > 1e-12 {
					s := uvunwClamp(ry/r, -1.0, 1.0)
					baseV[i] = 0.5 - math.Asin(s)/math.Pi
				} else {
					baseV[i] = 0.5
				}

			case UVUnwrapModePlanar:
				pu, pv := uvunwPlanarCoords(wp, axis)
				if opts.TileSize > 0 {
					baseU[i] = (pu - minPU) / opts.TileSize
					baseV[i] = (pv - minPV) / opts.TileSize
				} else {
					if spanPU > 1e-12 {
						baseU[i] = (pu - minPU) / spanPU
					}
					if spanPV > 1e-12 {
						baseV[i] = (pv - minPV) / spanPV
					}
				}
			}
		}

		hasNormals := len(src.Normals) == nPos
		hasUV0 := len(src.UVs) == nPos
		hasUV1 := len(src.UV2s) == nPos
		hasTangents := len(src.Tangents) == nPos && !recalcTangents
		hasColors := len(src.Colors) == nPos
		hasLinColors := len(src.LinearColors) == nPos
		hasVertColors := len(p.VertexColors) == nPos
		hasSkin := p.Skin != nil && len(p.Skin.Joints) == nPos && len(p.Skin.Weights) == nPos
		origMorphs := d.MorphTargets(pi)

		out := render3d.Mesh{
			Positions: make([]math3d.Vec3, 0, nPos),
			Indices:   make([]uint32, 0, pd.triCount*3),
		}
		if hasNormals {
			out.Normals = make([]math3d.Vec3, 0, nPos)
		}
		if opts.Channel == 0 || hasUV0 {
			out.UVs = make([]math3d.Vec2, 0, nPos)
		}
		if opts.Channel == 1 || hasUV1 {
			out.UV2s = make([]math3d.Vec2, 0, nPos)
		}
		if hasTangents {
			out.Tangents = make([]math3d.Vec4, 0, nPos)
		}
		if hasColors {
			out.Colors = make([]core.Color, 0, nPos)
		}
		if hasLinColors {
			out.LinearColors = make([]math3d.Vec4, 0, nPos)
		}

		srcIdx := make([]int, 0, nPos)
		splitMap := make(map[uvunwSplitKey]uint32, nPos)

		for ti := range pd.triCount {
			var c [3]int
			if pd.indexed {
				c[0] = int(src.Indices[3*ti])
				c[1] = int(src.Indices[3*ti+1])
				c[2] = int(src.Indices[3*ti+2])
			} else {
				c[0], c[1], c[2] = 3*ti, 3*ti+1, 3*ti+2
			}
			if c[0] >= nPos || c[1] >= nPos || c[2] >= nPos {
				continue
			}

			triU := [3]float64{baseU[c[0]], baseU[c[1]], baseU[c[2]]}
			triV := [3]float64{baseV[c[0]], baseV[c[1]], baseV[c[2]]}

			if mode == UVUnwrapModeCylinder || mode == UVUnwrapModeSphere {
				poles := [3]bool{isPole[c[0]], isPole[c[1]], isPole[c[2]]}
				if uvunwFixTriangleSeamAndPoles(&triU, poles) {
					rep.SeamTrianglesFixed++
				}
			}
			rep.Triangles++

			for k := range 3 {
				vi := c[k]
				u := triU[k] * tileU
				v := triV[k] * tileV

				key := uvunwSplitKey{
					src: vi,
					qU:  int64(math.Round(u * 1e6)),
					qV:  int64(math.Round(v * 1e6)),
				}
				if existing, ok := splitMap[key]; ok {
					out.Indices = append(out.Indices, existing)
					continue
				}

				if u < minU {
					minU = u
				}
				if u > maxU {
					maxU = u
				}
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}

				newIdx := uint32(len(out.Positions))
				splitMap[key] = newIdx
				srcIdx = append(srcIdx, vi)

				out.Positions = append(out.Positions, src.Positions[vi])
				if hasNormals {
					out.Normals = append(out.Normals, src.Normals[vi])
				}
				if opts.Channel == 0 {
					out.UVs = append(out.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
					if hasUV1 {
						out.UV2s = append(out.UV2s, src.UV2s[vi])
					}
				} else {
					if hasUV0 {
						out.UVs = append(out.UVs, src.UVs[vi])
					}
					out.UV2s = append(out.UV2s, math3d.Vec2{X: float32(u), Y: float32(v)})
				}
				if hasTangents {
					out.Tangents = append(out.Tangents, src.Tangents[vi])
				}
				if hasColors {
					out.Colors = append(out.Colors, src.Colors[vi])
				}
				if hasLinColors {
					out.LinearColors = append(out.LinearColors, src.LinearColors[vi])
				}
				out.Indices = append(out.Indices, newIdx)
			}
		}

		rep.VerticesBefore += nPos
		rep.VerticesAfter += len(out.Positions)
		meshfaces.Carry(&out, &src)
		p.Mesh = out

		if hasVertColors {
			p.VertexColors = uvunwExpandVec4(p.VertexColors, srcIdx)
		}
		if hasSkin {
			p.Skin = uvunwExpandSkin(p.Skin, srcIdx)
		}
		if len(origMorphs) > 0 {
			expanded := uvunwExpandMorphTargets(origMorphs, srcIdx, nPos)
			if err := d.SetMorphTargets(pi, expanded); err != nil {
				return UVUnwrapReport{}, fmt.Errorf("unwrap: %s part %d morph targets: %w", d.Object, pi, err)
			}
		}

		if recalcTangents {
			if err := uvunwRecalcTangents(&p.Mesh); err != nil {
				return UVUnwrapReport{}, fmt.Errorf("unwrap: %s part %d tangents: %w", d.Object, pi, err)
			}
		}
	}

	if rep.Triangles == 0 {
		return UVUnwrapReport{}, errors.New("unwrap: no visible mesh triangles found")
	}

	rep.UVBoundsMin = [2]float64{uvunwRound6(minU), uvunwRound6(minV)}
	rep.UVBoundsMax = [2]float64{uvunwRound6(maxU), uvunwRound6(maxV)}
	return rep, nil
}

// uvunwFixTriangleSeamAndPoles shifts seam-crossing U coordinates by +1.0 and averages pole U
// coordinates from the triangle's remaining non-pole vertices. It reports whether a seam crossing
// was fixed.
func uvunwFixTriangleSeamAndPoles(triU *[3]float64, poles [3]bool) bool {
	poleCount := 0
	for _, p := range poles {
		if p {
			poleCount++
		}
	}

	switch poleCount {
	case 3:
		return false
	case 2:
		var uRef float64
		for k := range 3 {
			if !poles[k] {
				uRef = triU[k]
				break
			}
		}
		for k := range 3 {
			if poles[k] {
				triU[k] = uRef
			}
		}
		return false
	case 1:
		var poleIdx int
		var other [2]int
		oi := 0
		for k := range 3 {
			if poles[k] {
				poleIdx = k
			} else {
				other[oi] = k
				oi++
			}
		}
		a, b := other[0], other[1]
		fixed := false
		if math.Abs(triU[a]-triU[b]) > 0.5 {
			if triU[a] < triU[b] {
				triU[a] += 1.0
			} else {
				triU[b] += 1.0
			}
			fixed = true
		}
		triU[poleIdx] = 0.5 * (triU[a] + triU[b])
		return fixed
	}

	// No poles: check if the triangle spans more than 0.5 in U across the 0/1 seam.
	s0, s1, s2 := triU[0], triU[1], triU[2]
	if s0 > s1 {
		s0, s1 = s1, s0
	}
	if s1 > s2 {
		s1, s2 = s2, s1
	}
	if s0 > s1 {
		s0, s1 = s1, s0
	}
	if s2-s0 <= 0.5 {
		return false
	}

	g0 := s1 - s0
	g1 := s2 - s1
	gWrap := (1.0 + s0) - s2
	if gWrap >= g0 && gWrap >= g1 {
		return false
	}

	var threshold float64
	if g0 >= g1 {
		threshold = s0 + 1e-12
	} else {
		threshold = s1 + 1e-12
	}
	for k := range 3 {
		if triU[k] <= threshold {
			triU[k] += 1.0
		}
	}
	return true
}

func uvunwNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func uvunwAxisCoord(p [3]float64, axis string) float64 {
	switch axis {
	case UVUnwrapAxisX:
		return p[0]
	case UVUnwrapAxisZ:
		return p[2]
	default:
		return p[1]
	}
}

// uvunwPlanarCoords returns how far right and down p lies for a viewer who looks at the model from the positive end of axis with Y up, or -Z up when the axis is Y. Faces that look away from that viewer read mirrored, as in any projection through a solid.
func uvunwPlanarCoords(p [3]float64, axis string) (float64, float64) {
	switch axis {
	case UVUnwrapAxisX:
		return -p[2], -p[1]
	case UVUnwrapAxisZ:
		return p[0], -p[1]
	default:
		return p[0], p[2]
	}
}

// uvunwLocalAxes maps world point p relative to center into a right-handed frame (rx, ry, rz)
// where ry lies along the chosen projection axis and (rx, rz) span the perpendicular plane.
func uvunwLocalAxes(p, center [3]float64, axis string) (rx, ry, rz float64) {
	dx := p[0] - center[0]
	dy := p[1] - center[1]
	dz := p[2] - center[2]
	switch axis {
	case UVUnwrapAxisX:
		return dz, dx, dy
	case UVUnwrapAxisZ:
		return dx, dz, -dy
	default:
		return dx, dy, dz
	}
}

func uvunwWrapUnit(u float64) float64 {
	w := u - math.Floor(u)
	if w >= 1.0 || w < 0 {
		return 0
	}
	return w
}

func uvunwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func uvunwRecalcTangents(m *render3d.Mesh) error {
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n {
		m.Tangents = nil
		return nil
	}
	hadNormals := len(m.Normals) == n
	if err := scenemesh.MikkTSpaceTangents(m); err != nil {
		return err
	}
	if !hadNormals {
		m.Normals = nil
	}
	return nil
}

func uvunwExpandVec4(src []math3d.Vec4, srcIdx []int) []math3d.Vec4 {
	out := make([]math3d.Vec4, len(srcIdx))
	for i, s := range srcIdx {
		out[i] = src[s]
	}
	return out
}

func uvunwExpandSkin(ps *scenemodel.PartSkin, srcIdx []int) *scenemodel.PartSkin {
	out := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, len(srcIdx)),
		Weights: make([]math3d.Vec4, len(srcIdx)),
	}
	for i, s := range srcIdx {
		out.Joints[i] = ps.Joints[s]
		out.Weights[i] = ps.Weights[s]
	}
	return out
}

func uvunwExpandMorphTargets(targets []scenemodel.MorphTarget, srcIdx []int, srcVertCount int) []scenemodel.MorphTarget {
	out := make([]scenemodel.MorphTarget, len(targets))
	for i, mt := range targets {
		cp := scenemodel.MorphTarget{Name: mt.Name}
		if len(mt.Positions) == srcVertCount {
			cp.Positions = make([]math3d.Vec3, len(srcIdx))
			for j, s := range srcIdx {
				cp.Positions[j] = mt.Positions[s]
			}
		}
		if len(mt.Normals) == srcVertCount {
			cp.Normals = make([]math3d.Vec3, len(srcIdx))
			for j, s := range srcIdx {
				cp.Normals[j] = mt.Normals[s]
			}
		}
		out[i] = cp
	}
	return out
}

func uvunwRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
