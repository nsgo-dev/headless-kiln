package authoruv

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// UVTransformOptions configures TransformBuiltUV.
type UVTransformOptions struct {
	// Channel selects the target UV attribute: 0 (TEXCOORD_0 / UVs, default) or 1 (TEXCOORD_1 / UV2s).
	Channel int
	// FlipV mirrors V across 0.5 (v' = 1 - v), converting between OpenGL/DirectX/OBJ/glTF conventions.
	FlipV bool
	// FlipU mirrors U across 0.5 (u' = 1 - u).
	FlipU bool
	// Scale scales UVs around the scale pivot (defaults to {1, 1} when HasScale is false and Scale is {0, 0}).
	Scale [2]float64
	// HasScale records that Scale was explicitly provided.
	HasScale bool
	// Offset translates UVs by (du, dv).
	Offset [2]float64
	// RotateDeg rotates UVs counter-clockwise in degrees around the rotation pivot.
	RotateDeg float64
	// Pivot overrides the pivot point for both Scale and RotateDeg when HasPivot is true.
	// When HasPivot is false, Scale and RotateDeg pivot around the UV centre (0.5, 0.5), as kiln uv -uv-scale and -uv-rotate do.
	Pivot [2]float64
	// HasPivot records that Pivot was explicitly provided.
	HasPivot bool
	// Normalize uniformly remaps the UV bounding box into [Margin, 1-Margin] preserving aspect ratio.
	Normalize bool
	// Margin is the uniform inset in [0, 0.5) applied when Normalize is true (default 0).
	Margin float64
	// Stretch makes Normalize fill [Margin, 1-Margin] on each axis on its own instead of preserving the aspect ratio.
	Stretch bool
	// HasMaterial restricts the transform to the primitives whose material index is MaterialIndex; the others keep their UVs.
	HasMaterial   bool
	MaterialIndex int
	// Match restricts the transform to the primitives whose material name contains it, in any case; "" matches all.
	Match string
	// TexelDensity, when > 0, first scales the whole layout around the scale pivot by the one factor that gives the selected primitives this area-weighted texel density, in px/m, on a square texture of TexSize pixels. Scale then multiplies it. Not with Normalize.
	TexelDensity float64
	TexSize      int
	// Clamp clamps all UVs in the target channel into [0, 1].
	Clamp bool
	// SwapChannels swaps TEXCOORD_0 (UVs) and TEXCOORD_1 (UV2s) on every mesh primitive.
	SwapChannels bool
	// CopyToUV2 copies the transformed TEXCOORD_0 (UVs) into TEXCOORD_1 (UV2s).
	CopyToUV2 bool
	// RecalcTangents recomputes glTF-convention tangents whenever TEXCOORD_0 is modified.
	RecalcTangents bool
}

// DefaultUVTransformOptions returns the default UV transform settings (channel 0, unit scale, RecalcTangents=true).
func DefaultUVTransformOptions() UVTransformOptions {
	return UVTransformOptions{
		Channel:        0,
		Scale:          [2]float64{1, 1},
		RecalcTangents: true,
	}
}

// UVTransformReport summarizes a UV transform pass over a built scene.
type UVTransformReport struct {
	Channel         int        `json:"channel"`
	VerticesUpdated int        `json:"verticesUpdated"`
	BoundsBeforeMin [2]float64 `json:"boundsBeforeMin"`
	BoundsBeforeMax [2]float64 `json:"boundsBeforeMax"`
	BoundsAfterMin  [2]float64 `json:"boundsAfterMin"`
	BoundsAfterMax  [2]float64 `json:"boundsAfterMax"`
	OutOfUnitBefore int        `json:"outOfUnitBefore"`
	OutOfUnitAfter  int        `json:"outOfUnitAfter"`
	// TexelDensityBefore and TexelDensityAfter are the area-weighted texel density in px/m around a TexelDensity transform, which scaled the layout by DensityScale.
	TexelDensityBefore float64 `json:"texelDensityBefore,omitempty"`
	TexelDensityAfter  float64 `json:"texelDensityAfter,omitempty"`
	DensityScale       float64 `json:"densityScale,omitempty"`
}

// ParseUVScale parses either a uniform float ("2") or a "su,sv" pair ("2,3") into [2]float64.
func ParseUVScale(s string) ([2]float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return [2]float64{1, 1}, nil
	}
	parts := strings.Split(trimmed, ",")
	switch len(parts) {
	case 1:
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
			return [2]float64{}, fmt.Errorf("invalid scale %q (must be a finite non-zero number)", s)
		}
		return [2]float64{v, v}, nil
	case 2:
		su, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(su) || math.IsInf(su, 0) || su == 0 {
			return [2]float64{}, fmt.Errorf("invalid U scale %q (must be finite and non-zero)", parts[0])
		}
		sv, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || math.IsNaN(sv) || math.IsInf(sv, 0) || sv == 0 {
			return [2]float64{}, fmt.Errorf("invalid V scale %q (must be finite and non-zero)", parts[1])
		}
		return [2]float64{su, sv}, nil
	default:
		return [2]float64{}, fmt.Errorf("expected s or su,sv scale, got %q", s)
	}
}

// ParseUVVec2 parses a "u,v" coordinate pair into [2]float64.
func ParseUVVec2(s string) ([2]float64, error) {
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
		return [2]float64{}, fmt.Errorf("invalid U value %q", parts[0])
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return [2]float64{}, fmt.Errorf("invalid V value %q", parts[1])
	}
	return [2]float64{u, v}, nil
}

type uvfxPartWork struct {
	mesh *render3d.Mesh
	uvs  [][2]float64
	// lod marks a level of detail of a primitive: it follows the primitive's transform but stays out of the counts and bounds.
	lod bool
}

// TransformBuiltUV applies composable UV transforms (texel density, flip, scale, rotate, offset, normalize, clamp, channel swap, copy to UV2, and glTF tangent recomputation) to all mesh primitives in b, or those of the materials opts selects, and to their levels of detail, while preserving positions, normals, materials, vertex colors, skinning, and morph targets.
func TransformBuiltUV(b *scenemodel.Built, opts UVTransformOptions) (UVTransformReport, error) {
	if b == nil {
		return UVTransformReport{}, errors.New("uvfix: nil built scene")
	}
	if opts.Channel != 0 && opts.Channel != 1 {
		return UVTransformReport{}, fmt.Errorf("uvfix: channel must be 0 or 1, got %d", opts.Channel)
	}
	if opts.HasMaterial && opts.MaterialIndex < 0 {
		return UVTransformReport{}, fmt.Errorf("uvfix: material index must be >= 0, got %d", opts.MaterialIndex)
	}
	scale := opts.Scale
	if !opts.HasScale && scale[0] == 0 && scale[1] == 0 {
		scale = [2]float64{1, 1}
	}
	if err := uvfxValidateOptions(scale, opts); err != nil {
		return UVTransformReport{}, err
	}

	scalePivot := [2]float64{0.5, 0.5}
	rotPivot := [2]float64{0.5, 0.5}
	if opts.HasPivot {
		scalePivot = opts.Pivot
		rotPivot = opts.Pivot
	}

	match := strings.ToLower(strings.TrimSpace(opts.Match))
	if match != "" {
		scenelod.HydrateMaterialNames(b)
	}
	pick := func(p *scenemodel.Part) bool {
		return (!opts.HasMaterial || int(p.MaterialID) == opts.MaterialIndex) && (match == "" || strings.Contains(strings.ToLower(p.Material.Name), match))
	}

	density, densityBefore := 1.0, 0.0
	if opts.TexelDensity > 0 {
		channel := opts.Channel
		if opts.SwapChannels {
			channel = 1 - channel // the swap comes first
		}
		if densityBefore = uvfxTexelDensity(b, pick, channel, opts.TexSize); densityBefore > 0 {
			density = opts.TexelDensity / densityBefore
		}
	}

	hasScale := scale[0] != 1 || scale[1] != 1 || density != 1
	hasRot := math.Abs(opts.RotateDeg) > 1e-12
	rad := opts.RotateDeg * math.Pi / 180.0
	cosR, sinR := math.Cos(rad), math.Sin(rad)
	hasOffset := opts.Offset[0] != 0 || opts.Offset[1] != 0

	// Measure before-state on the target channel across the selected mesh parts.
	beforeMin, beforeMax, outBefore, hasBefore := uvfxMeasureChannel(b, pick, opts.Channel)

	var (
		worked      []uvfxPartWork
		allMeshes   []*render3d.Mesh
		swappedAny  bool
		copiedAny   bool
		updatedVert int
		// primaryMeshes are the selected primitives without their levels of detail, which the counts cover.
		primaryMeshes []*render3d.Mesh
	)

	transform := func(target []math3d.Vec2) [][2]float64 {
		uvs := make([][2]float64, len(target))
		for i, tc := range target {
			u, v := float64(tc.X), float64(tc.Y)
			if hasScale {
				u = (u-scalePivot[0])*density*scale[0] + scalePivot[0]
				v = (v-scalePivot[1])*density*scale[1] + scalePivot[1]
			}
			if hasRot {
				du := u - rotPivot[0]
				dv := v - rotPivot[1]
				u = du*cosR - dv*sinR + rotPivot[0]
				v = du*sinR + dv*cosR + rotPivot[1]
			}
			if opts.FlipU {
				u = 1.0 - u
			}
			if opts.FlipV {
				v = 1.0 - v
			}
			if hasOffset {
				u += opts.Offset[0]
				v += opts.Offset[1]
			}
			uvs[i] = [2]float64{u, v}
		}
		return uvs
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !pick(p) {
				continue
			}
			meshes := []*render3d.Mesh{&p.Mesh}
			for li := range p.LODs {
				meshes = append(meshes, &p.LODs[li].Mesh)
			}
			for mi, m := range meshes {
				nPos := len(m.Positions)
				if nPos == 0 {
					continue
				}
				lod := mi > 0

				if opts.SwapChannels {
					if len(m.UVs) == nPos || len(m.UV2s) == nPos {
						m.UVs, m.UV2s = m.UV2s, m.UVs
						swappedAny = swappedAny || !lod
					}
				}

				target := uvfxChannelSlice(m, opts.Channel)
				if len(target) == nPos {
					worked = append(worked, uvfxPartWork{mesh: m, uvs: transform(target), lod: lod})
					if !lod {
						updatedVert += nPos
					}
				}
				allMeshes = append(allMeshes, m)
				if !lod {
					primaryMeshes = append(primaryMeshes, m)
				}
			}
		}
	}

	if !slices.ContainsFunc(worked, func(w uvfxPartWork) bool { return !w.lod }) && !swappedAny {
		if match != "" {
			return UVTransformReport{}, fmt.Errorf("uvfix: no mesh vertices with UV channel %d and a material whose name contains %q found", opts.Channel, opts.Match)
		}
		if opts.HasMaterial {
			return UVTransformReport{}, fmt.Errorf("uvfix: no mesh vertices with UV channel %d and material %d found", opts.Channel, opts.MaterialIndex)
		}
		return UVTransformReport{}, fmt.Errorf("uvfix: no mesh vertices with UV channel %d found", opts.Channel)
	}

	if opts.TexelDensity > 0 && densityBefore == 0 {
		return UVTransformReport{}, fmt.Errorf("uvfix: UV channel %d has no texel density to scale: no triangle has an area both in the scene and in the UVs", opts.Channel)
	}

	if opts.Normalize && len(worked) > 0 {
		uvfxNormalizeWorked(worked, opts.Margin, opts.Stretch)
	}

	// Write back transformed UVs (applying Clamp if requested).
	for _, w := range worked {
		target := uvfxChannelSlice(w.mesh, opts.Channel)
		for i, uv := range w.uvs {
			u, v := uv[0], uv[1]
			if opts.Clamp {
				u = uvfxClamp01(u)
				v = uvfxClamp01(v)
			}
			fu, fv := float32(u), float32(v)
			if opts.Normalize {
				lo := float32(opts.Margin)
				hi := float32(1.0 - opts.Margin)
				fu = uvfxClampF32(fu, lo, hi)
				fv = uvfxClampF32(fv, lo, hi)
			}
			if opts.Clamp {
				fu = uvfxClampF32(fu, 0, 1)
				fv = uvfxClampF32(fv, 0, 1)
			}
			target[i] = math3d.Vec2{X: fu, Y: fv}
		}
	}

	if opts.CopyToUV2 {
		for _, m := range allMeshes {
			if len(m.UVs) == len(m.Positions) && len(m.UVs) > 0 {
				cp := make([]math3d.Vec2, len(m.UVs))
				copy(cp, m.UVs)
				m.UV2s = cp
				copiedAny = true
			}
		}
		if updatedVert == 0 && copiedAny {
			for _, m := range primaryMeshes {
				if len(m.UV2s) == len(m.Positions) {
					updatedVert += len(m.UV2s)
				}
			}
		}
	}

	// Recompute glTF tangents whenever TEXCOORD_0 was modified.
	uv0Modified := opts.Channel == 0 || opts.SwapChannels
	if opts.RecalcTangents && uv0Modified {
		for _, m := range allMeshes {
			uvfxRecalcTangents(m)
		}
	}

	afterMin, afterMax, outAfter, hasAfter := uvfxMeasureChannel(b, pick, opts.Channel)

	rep := UVTransformReport{
		Channel:         opts.Channel,
		VerticesUpdated: updatedVert,
		OutOfUnitBefore: outBefore,
		OutOfUnitAfter:  outAfter,
	}
	if opts.TexelDensity > 0 {
		rep.TexelDensityBefore, rep.DensityScale = densityBefore, density
		rep.TexelDensityAfter = uvfxTexelDensity(b, pick, opts.Channel, opts.TexSize)
	}
	if hasBefore {
		rep.BoundsBeforeMin = [2]float64{uvfxRound6(beforeMin[0]), uvfxRound6(beforeMin[1])}
		rep.BoundsBeforeMax = [2]float64{uvfxRound6(beforeMax[0]), uvfxRound6(beforeMax[1])}
	}
	if hasAfter {
		rep.BoundsAfterMin = [2]float64{uvfxRound6(afterMin[0]), uvfxRound6(afterMin[1])}
		rep.BoundsAfterMax = [2]float64{uvfxRound6(afterMax[0]), uvfxRound6(afterMax[1])}
	}
	return rep, nil
}

func uvfxValidateOptions(scale [2]float64, opts UVTransformOptions) error {
	if math.IsNaN(scale[0]) || math.IsInf(scale[0], 0) || scale[0] == 0 ||
		math.IsNaN(scale[1]) || math.IsInf(scale[1], 0) || scale[1] == 0 {
		return fmt.Errorf("uvfix: scale must be finite and non-zero, got %v", scale)
	}
	if math.IsNaN(opts.Offset[0]) || math.IsInf(opts.Offset[0], 0) ||
		math.IsNaN(opts.Offset[1]) || math.IsInf(opts.Offset[1], 0) {
		return fmt.Errorf("uvfix: offset must be finite, got %v", opts.Offset)
	}
	if math.IsNaN(opts.RotateDeg) || math.IsInf(opts.RotateDeg, 0) {
		return fmt.Errorf("uvfix: rotate must be finite, got %v", opts.RotateDeg)
	}
	if opts.HasPivot {
		if math.IsNaN(opts.Pivot[0]) || math.IsInf(opts.Pivot[0], 0) ||
			math.IsNaN(opts.Pivot[1]) || math.IsInf(opts.Pivot[1], 0) {
			return fmt.Errorf("uvfix: pivot must be finite, got %v", opts.Pivot)
		}
	}
	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) || opts.Margin < 0 || opts.Margin >= 0.5 {
		return fmt.Errorf("uvfix: margin must be in [0, 0.5), got %v", opts.Margin)
	}
	if !uvfxFinite(opts.TexelDensity) || opts.TexelDensity < 0 {
		return fmt.Errorf("uvfix: texel density must be finite and >= 0, got %v", opts.TexelDensity)
	}
	if opts.TexelDensity > 0 && opts.TexSize < MinUVTexSize {
		return fmt.Errorf("uvfix: texture size must be >= %d, got %d", MinUVTexSize, opts.TexSize)
	}
	if opts.TexelDensity > 0 && opts.Normalize {
		return errors.New("uvfix: normalizing would undo the texel density")
	}
	return nil
}

func uvfxChannelSlice(m *render3d.Mesh, channel int) []math3d.Vec2 {
	if channel == 1 {
		return m.UV2s
	}
	return m.UVs
}

func uvfxMeasureChannel(b *scenemodel.Built, pick func(*scenemodel.Part) bool, channel int) (minB, maxB [2]float64, outOfUnit int, ok bool) {
	minU, minV := math.Inf(1), math.Inf(1)
	maxU, maxV := math.Inf(-1), math.Inf(-1)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if !pick(&d.Parts[pi]) {
				continue
			}
			m := &d.Parts[pi].Mesh
			nPos := len(m.Positions)
			if nPos == 0 {
				continue
			}
			sl := uvfxChannelSlice(m, channel)
			if len(sl) != nPos {
				continue
			}
			for _, tc := range sl {
				u, v := float64(tc.X), float64(tc.Y)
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
				if tc.X < 0 || tc.X > 1 || tc.Y < 0 || tc.Y > 1 {
					outOfUnit++
				}
				ok = true
			}
		}
	}
	if !ok {
		return [2]float64{}, [2]float64{}, 0, false
	}
	return [2]float64{minU, minV}, [2]float64{maxU, maxV}, outOfUnit, true
}

// uvfxNormalizeWorked remaps the UVs of the selected primitives into [margin, 1-margin], uniformly unless stretch, measuring the bounds on the primitives and moving their levels of detail with them.
func uvfxNormalizeWorked(worked []uvfxPartWork, margin float64, stretch bool) {
	minU, minV := math.Inf(1), math.Inf(1)
	maxU, maxV := math.Inf(-1), math.Inf(-1)
	for _, w := range worked {
		if w.lod {
			continue
		}
		for _, uv := range w.uvs {
			if uv[0] < minU {
				minU = uv[0]
			}
			if uv[0] > maxU {
				maxU = uv[0]
			}
			if uv[1] < minV {
				minV = uv[1]
			}
			if uv[1] > maxV {
				maxV = uv[1]
			}
		}
	}
	if math.IsInf(minU, 1) {
		return
	}
	spanU := maxU - minU
	spanV := maxV - minV
	maxSpan := max(spanU, spanV)
	avail := 1.0 - 2.0*margin

	for wi := range worked {
		for i, uv := range worked[wi].uvs {
			var nu, nv float64
			switch {
			case stretch:
				nu, nv = 0.5, 0.5
				if spanU > 1e-12 {
					nu = margin + (uv[0]-minU)*avail/spanU
				}
				if spanV > 1e-12 {
					nv = margin + (uv[1]-minV)*avail/spanV
				}
			case maxSpan > 1e-12:
				s := avail / maxSpan
				nu = margin + (uv[0]-minU)*s
				nv = margin + (uv[1]-minV)*s
			default:
				nu = 0.5
				nv = 0.5
			}
			worked[wi].uvs[i] = [2]float64{nu, nv}
		}
	}
}

func uvfxRecalcTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if n < 3 || len(m.UVs) != n {
		m.Tangents = nil
		return
	}
	hadNormals := len(m.Normals) == n
	m.Tangents = nil
	if err := authorcore.GenerateGLTFAwareTangents(m); err != nil {
		m.Tangents = nil
		if !hadNormals {
			m.Normals = nil
		}
		return
	}
	for i := range m.Tangents {
		m.Tangents[i].W = -m.Tangents[i].W
	}
	if !hadNormals {
		m.Normals = nil
	}
}

func uvfxClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func uvfxClampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func uvfxRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
