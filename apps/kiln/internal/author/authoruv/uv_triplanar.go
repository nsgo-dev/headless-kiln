package authoruv

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultTriplanarTileSize is the default world-space distance in metres covered by one 0..1 UV tile.
	DefaultTriplanarTileSize = 1.0
)

type tripuvPlane uint8

const (
	tripuvPlanePosX tripuvPlane = iota
	tripuvPlaneNegX
	tripuvPlanePosY
	tripuvPlaneNegY
	tripuvPlanePosZ
	tripuvPlaneNegZ
)

// TriplanarUVOptions configures ProjectBuiltTriplanarUV.
type TriplanarUVOptions struct {
	// TileSize is the world-space distance in metres per 0..1 UV tile (defaults to DefaultTriplanarTileSize when 0; must be > 0).
	TileSize float64
	// RotateDeg rotates projected UVs counter-clockwise in 2D UV space by RotateDeg degrees.
	RotateDeg float64
	// Offset shifts projected UVs in 2D UV space after rotation.
	Offset [2]float64
	// Channel selects the target UV attribute: 0 (TEXCOORD_0 / UVs, default) or 1 (TEXCOORD_1 / UV2s).
	Channel int
	// Normalize remaps projected UVs into [0, 1] while preserving aspect ratio.
	Normalize bool
	// Stretch makes Normalize fill [0, 1] on each axis on its own instead of preserving the aspect ratio.
	Stretch bool
	// Local projects each mesh in its own space instead of world space, so the UVs ignore the node's transform.
	Local bool
	// Outward lays out each face's UVs as seen from outside it, so no face shows its texture mirrored; by default the X and Y faces mirror theirs, as Blender's Cube Projection does.
	Outward bool
	// RecalcTangents regenerates glTF-convention tangents after projection so normal maps align with the projected UVs.
	RecalcTangents bool
}

// DefaultTriplanarUVOptions returns the default world-scale triplanar UV projection settings.
func DefaultTriplanarUVOptions() TriplanarUVOptions {
	return TriplanarUVOptions{
		TileSize:       DefaultTriplanarTileSize,
		Channel:        0,
		RecalcTangents: true,
	}
}

// TriplanarUVReport summarizes a world-scale triplanar UV projection pass.
type TriplanarUVReport struct {
	TileSize       float64    `json:"tileSize"`
	Channel        int        `json:"channel"`
	VerticesBefore int        `json:"verticesBefore"`
	VerticesAfter  int        `json:"verticesAfter"`
	Triangles      int        `json:"triangles"`
	XPlaneTris     int        `json:"xPlaneTris"`
	YPlaneTris     int        `json:"yPlaneTris"`
	ZPlaneTris     int        `json:"zPlaneTris"`
	UVBoundsMin    [2]float64 `json:"uvBoundsMin"`
	UVBoundsMax    [2]float64 `json:"uvBoundsMax"`
}

// ParseTriplanarUVOffset parses a "u,v" offset pair into [2]float64.
func ParseTriplanarUVOffset(s string) ([2]float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return [2]float64{}, nil
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("expected u,v pair, got %q", s)
	}
	u, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || math.IsNaN(u) || math.IsInf(u, 0) {
		return [2]float64{}, fmt.Errorf("invalid U offset %q", parts[0])
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return [2]float64{}, fmt.Errorf("invalid V offset %q", parts[1])
	}
	return [2]float64{u, v}, nil
}

type tripuvSplitKey struct {
	src   int
	plane tripuvPlane
}

type tripuvPartWork struct {
	drawable *scenemodel.Drawable
	partIdx  int
	uvs      [][2]float64
}

// ProjectBuiltTriplanarUV projects distortion-free world-scale triplanar (Blender Cube/Box) UVs
// onto all visible mesh parts in b. Vertices are split only where adjacent triangles map to
// different dominant projection planes, preserving positions, normals, non-target UVs, colors,
// skinning, morph targets, and materials.
func ProjectBuiltTriplanarUV(b *scenemodel.Built, opts TriplanarUVOptions) (TriplanarUVReport, error) {
	if b == nil {
		return TriplanarUVReport{}, errors.New("triplanar: nil built scene")
	}
	tileSize := opts.TileSize
	if tileSize == 0 {
		tileSize = DefaultTriplanarTileSize
	}
	if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize <= 0 {
		return TriplanarUVReport{}, fmt.Errorf("triplanar: tile-size must be > 0, got %v", opts.TileSize)
	}
	if math.IsNaN(opts.RotateDeg) || math.IsInf(opts.RotateDeg, 0) {
		return TriplanarUVReport{}, fmt.Errorf("triplanar: rotate must be finite, got %v", opts.RotateDeg)
	}
	if math.IsNaN(opts.Offset[0]) || math.IsInf(opts.Offset[0], 0) ||
		math.IsNaN(opts.Offset[1]) || math.IsInf(opts.Offset[1], 0) {
		return TriplanarUVReport{}, fmt.Errorf("triplanar: offset must be finite, got %v", opts.Offset)
	}
	if opts.Channel != 0 && opts.Channel != 1 {
		return TriplanarUVReport{}, fmt.Errorf("triplanar: channel must be 0 or 1, got %d", opts.Channel)
	}
	if opts.Channel == 1 {
		if err := sceneuvsets.FreeSecond(b, func(d *scenemodel.Drawable, _ *scenemodel.Part) bool {
			return d.Node != nil && tripuvNodeChainVisible(d.Node)
		}); err != nil {
			return TriplanarUVReport{}, fmt.Errorf("triplanar: %w", err)
		}
	}

	hasRot := math.Abs(opts.RotateDeg) > 1e-12
	rad := opts.RotateDeg * math.Pi / 180.0
	cosR, sinR := math.Cos(rad), math.Sin(rad)

	rep := TriplanarUVReport{
		TileSize: tileSize,
		Channel:  opts.Channel,
	}

	minU, minV := math.Inf(1), math.Inf(1)
	maxU, maxV := math.Inf(-1), math.Inf(-1)
	var worked []tripuvPartWork

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !tripuvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		if opts.Local {
			wm = math3d.Mat4Identity()
		}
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
				worldPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}

			src := p.Mesh
			hasNormals := len(src.Normals) == nPos
			hasUV0 := len(src.UVs) == nPos
			hasUV1 := len(src.UV2s) == nPos
			hasTangents := len(src.Tangents) == nPos && !opts.RecalcTangents
			hasColors := len(src.Colors) == nPos
			hasLinColors := len(src.LinearColors) == nPos
			hasVertColors := len(p.VertexColors) == nPos
			hasSkin := p.Skin != nil && len(p.Skin.Joints) == nPos && len(p.Skin.Weights) == nPos
			origMorphs := d.MorphTargets(pi)

			out := render3d.Mesh{
				Positions: make([]math3d.Vec3, 0, nPos),
				Indices:   make([]uint32, 0, triCount*3),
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
			projUVs := make([][2]float64, 0, nPos)
			splitMap := make(map[tripuvSplitKey]uint32, nPos)

			for ti := range triCount {
				var c [3]int
				if indexed {
					c[0] = int(src.Indices[3*ti])
					c[1] = int(src.Indices[3*ti+1])
					c[2] = int(src.Indices[3*ti+2])
				} else {
					c[0], c[1], c[2] = 3*ti, 3*ti+1, 3*ti+2
				}
				if c[0] >= nPos || c[1] >= nPos || c[2] >= nPos {
					continue
				}

				n := tripuvTriangleNormal(worldPos[c[0]], worldPos[c[1]], worldPos[c[2]], src.Normals, c, wm)
				plane := tripuvDominantPlane(n)
				switch plane {
				case tripuvPlanePosX, tripuvPlaneNegX:
					rep.XPlaneTris++
				case tripuvPlanePosY, tripuvPlaneNegY:
					rep.YPlaneTris++
				default:
					rep.ZPlaneTris++
				}
				rep.Triangles++

				for k := range 3 {
					vi := c[k]
					key := tripuvSplitKey{src: vi, plane: plane}
					if existing, ok := splitMap[key]; ok {
						out.Indices = append(out.Indices, existing)
						continue
					}

					uv := tripuvProjectPoint(worldPos[vi], plane, tileSize, opts.Outward)
					u, v := uv[0], uv[1]
					if hasRot {
						u, v = u*cosR-v*sinR, u*sinR+v*cosR
					}
					u += opts.Offset[0]
					v += opts.Offset[1]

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
					projUVs = append(projUVs, [2]float64{u, v})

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
				p.VertexColors = tripuvExpandVec4(p.VertexColors, srcIdx)
			}
			if hasSkin {
				p.Skin = tripuvExpandSkin(p.Skin, srcIdx)
			}
			if len(origMorphs) > 0 {
				expanded := tripuvExpandMorphTargets(origMorphs, srcIdx, nPos)
				if err := d.SetMorphTargets(pi, expanded); err != nil {
					return TriplanarUVReport{}, fmt.Errorf("triplanar: %s part %d morph targets: %w", d.Object, pi, err)
				}
			}

			worked = append(worked, tripuvPartWork{
				drawable: d,
				partIdx:  pi,
				uvs:      projUVs,
			})
		}
	}

	if rep.Triangles == 0 {
		return TriplanarUVReport{}, errors.New("triplanar: no visible mesh triangles found")
	}

	if opts.Normalize {
		spanU := maxU - minU
		spanV := maxV - minV
		maxSpan := max(spanU, spanV)
		newMinU, newMinV := math.Inf(1), math.Inf(1)
		newMaxU, newMaxV := math.Inf(-1), math.Inf(-1)
		for _, w := range worked {
			m := &w.drawable.Parts[w.partIdx].Mesh
			target := m.UVs
			if opts.Channel == 1 {
				target = m.UV2s
			}
			for i, uv := range w.uvs {
				var nu, nv float64
				switch {
				case opts.Stretch:
					if spanU > 1e-12 {
						nu = (uv[0] - minU) / spanU
					}
					if spanV > 1e-12 {
						nv = (uv[1] - minV) / spanV
					}
				case maxSpan > 1e-12:
					nu = (uv[0] - minU) / maxSpan
					nv = (uv[1] - minV) / maxSpan
				}
				target[i] = math3d.Vec2{X: float32(nu), Y: float32(nv)}
				if nu < newMinU {
					newMinU = nu
				}
				if nu > newMaxU {
					newMaxU = nu
				}
				if nv < newMinV {
					newMinV = nv
				}
				if nv > newMaxV {
					newMaxV = nv
				}
			}
		}
		minU, minV = newMinU, newMinV
		maxU, maxV = newMaxU, newMaxV
	}

	if opts.RecalcTangents {
		for _, w := range worked {
			m := &w.drawable.Parts[w.partIdx].Mesh
			if err := tripuvRecalcTangents(m); err != nil {
				return TriplanarUVReport{}, fmt.Errorf("triplanar: %s part %d tangents: %w", w.drawable.Object, w.partIdx, err)
			}
		}
	}

	rep.UVBoundsMin = [2]float64{tripuvRound6(minU), tripuvRound6(minV)}
	rep.UVBoundsMax = [2]float64{tripuvRound6(maxU), tripuvRound6(maxV)}
	return rep, nil
}

func tripuvNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func tripuvSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func tripuvCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func tripuvTriangleNormal(p0, p1, p2 [3]float64, normals []math3d.Vec3, c [3]int, wm math3d.Mat4) [3]float64 {
	n := tripuvCross(tripuvSub(p1, p0), tripuvSub(p2, p0))
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if l > 1e-18 {
		return [3]float64{n[0] / l, n[1] / l, n[2] / l}
	}
	if len(normals) > c[0] && len(normals) > c[1] && len(normals) > c[2] {
		avg := normals[c[0]].Add(normals[c[1]]).Add(normals[c[2]])
		wn := wm.TransformDir(avg)
		nl := math.Sqrt(float64(wn.X)*float64(wn.X) + float64(wn.Y)*float64(wn.Y) + float64(wn.Z)*float64(wn.Z))
		if nl > 1e-12 {
			return [3]float64{float64(wn.X) / nl, float64(wn.Y) / nl, float64(wn.Z) / nl}
		}
	}
	return [3]float64{0, 1, 0}
}

func tripuvDominantPlane(n [3]float64) tripuvPlane {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ax >= ay && ax >= az:
		if n[0] >= 0 {
			return tripuvPlanePosX
		}
		return tripuvPlaneNegX
	case ay >= ax && ay >= az:
		if n[1] >= 0 {
			return tripuvPlanePosY
		}
		return tripuvPlaneNegY
	default:
		if n[2] >= 0 {
			return tripuvPlanePosZ
		}
		return tripuvPlaneNegZ
	}
}

// tripuvProjectPoint projects p onto plane at tileSize metres per tile; outward negates the axis that the X and Y faces otherwise mirror.
func tripuvProjectPoint(p [3]float64, plane tripuvPlane, tileSize float64, outward bool) [2]float64 {
	inv := 1.0 / tileSize
	if outward {
		switch plane {
		case tripuvPlanePosX:
			return [2]float64{-p[2] * inv, p[1] * inv}
		case tripuvPlaneNegX:
			return [2]float64{p[2] * inv, p[1] * inv}
		case tripuvPlanePosY:
			return [2]float64{p[0] * inv, -p[2] * inv}
		case tripuvPlaneNegY:
			return [2]float64{p[0] * inv, p[2] * inv}
		}
	}
	switch plane {
	case tripuvPlanePosX:
		return [2]float64{p[2] * inv, p[1] * inv}
	case tripuvPlaneNegX:
		return [2]float64{-p[2] * inv, p[1] * inv}
	case tripuvPlanePosY:
		return [2]float64{p[0] * inv, p[2] * inv}
	case tripuvPlaneNegY:
		return [2]float64{p[0] * inv, -p[2] * inv}
	case tripuvPlanePosZ:
		return [2]float64{p[0] * inv, p[1] * inv}
	default:
		return [2]float64{-p[0] * inv, p[1] * inv}
	}
}

func tripuvRecalcTangents(m *render3d.Mesh) error {
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n {
		m.Tangents = nil
		return nil
	}
	hadNormals := len(m.Normals) == n
	m.Tangents = nil
	if err := authorcore.GenerateGLTFAwareTangents(m); err != nil {
		return err
	}
	for i := range m.Tangents {
		m.Tangents[i].W = -m.Tangents[i].W
	}
	if !hadNormals {
		m.Normals = nil
	}
	return nil
}

func tripuvExpandVec4(src []math3d.Vec4, srcIdx []int) []math3d.Vec4 {
	out := make([]math3d.Vec4, len(srcIdx))
	for i, s := range srcIdx {
		out[i] = src[s]
	}
	return out
}

func tripuvExpandSkin(ps *scenemodel.PartSkin, srcIdx []int) *scenemodel.PartSkin {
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

func tripuvExpandMorphTargets(targets []scenemodel.MorphTarget, srcIdx []int, srcVertCount int) []scenemodel.MorphTarget {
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

func tripuvRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
