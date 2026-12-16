package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// TransferAttr identifies a per-vertex mesh attribute that TransferAttributes can transfer.
type TransferAttr string

const (
	TransferNormals TransferAttr = "normals"
	TransferUV      TransferAttr = "uv"
	TransferColors  TransferAttr = "colors"
	// TransferSkin is the skeleton binding and skin weights, which TransferSkinWeights transfers rather than TransferAttributes.
	TransferSkin TransferAttr = "skin"
)

// TransferOptions configures surface-to-surface or bounding-ellipsoid attribute transfer.
type TransferOptions struct {
	// Attrs are the attributes to transfer (at least one of normals, uv, colors).
	Attrs []TransferAttr
	// Mix is the blend factor in [0, 1] (0 keeps target, 1 replaces with source).
	Mix float64
	// MaxDist limits transfers to vertices within this world-space distance (in metres)
	// of the source surface. 0 means unlimited.
	MaxDist float64
	// FromSphere transfers smooth radial normals from the target's own bounding ellipsoid
	// instead of sampling a source mesh (supports normals only).
	FromSphere bool
}

// TransferReport summarizes what TransferAttributes modified.
type TransferReport struct {
	Attrs             []string `json:"attrs"`
	TotalVertices     int      `json:"totalVertices"`
	MatchedVertices   int      `json:"matchedVertices"`
	UnmatchedVertices int      `json:"unmatchedVertices"`
	PartsProcessed    int      `json:"partsProcessed"`
	MaxDistance       float64  `json:"maxDistance,omitempty"`
}

// ParseTransferAttrs parses a comma-separated list of transfer attribute names
// (normals, uv, colors, skin), deduplicating while preserving order.
func ParseTransferAttrs(s string) ([]TransferAttr, error) {
	if strings.TrimSpace(s) == "" {
		return nil, errors.New("at least one attribute (normals, uv, colors, skin) is required")
	}
	seen := make(map[TransferAttr]bool, 4)
	var out []TransferAttr
	for raw := range strings.SplitSeq(s, ",") {
		name := TransferAttr(strings.ToLower(strings.TrimSpace(raw)))
		switch name {
		case TransferNormals, TransferUV, TransferColors, TransferSkin:
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		default:
			return nil, fmt.Errorf("unknown transfer attribute %q (want normals, uv, colors or skin)", strings.TrimSpace(raw))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one attribute (normals, uv, colors, skin) is required")
	}
	return out, nil
}

// TransferAttributes transfers per-vertex attributes (normals, UV0, vertex colors)
// onto visible meshes of target, either by nearest-surface barycentric interpolation
// from source or from target's own bounding ellipsoid when opts.FromSphere is set.
// Tangents are regenerated in glTF convention whenever normals or UVs change on a
// part with UVs.
func TransferAttributes(target, source *scenemodel.Built, opts TransferOptions) (TransferReport, error) {
	if target == nil {
		return TransferReport{}, errors.New("transfer: nil target scene")
	}
	if len(opts.Attrs) == 0 {
		return TransferReport{}, errors.New("transfer: no attributes requested")
	}
	if math.IsNaN(opts.Mix) || math.IsInf(opts.Mix, 0) || opts.Mix < 0 || opts.Mix > 1 {
		return TransferReport{}, fmt.Errorf("transfer: mix must be in [0, 1], got %v", opts.Mix)
	}
	if math.IsNaN(opts.MaxDist) || math.IsInf(opts.MaxDist, 0) || opts.MaxDist < 0 {
		return TransferReport{}, fmt.Errorf("transfer: max-dist must be non-negative, got %v", opts.MaxDist)
	}

	var wantNormals, wantUV, wantColors bool
	attrNames := make([]string, 0, len(opts.Attrs))
	seen := make(map[TransferAttr]bool, len(opts.Attrs))
	for _, a := range opts.Attrs {
		if seen[a] {
			continue
		}
		seen[a] = true
		switch a {
		case TransferNormals:
			wantNormals = true
		case TransferUV:
			wantUV = true
		case TransferColors:
			wantColors = true
		case TransferSkin:
			return TransferReport{}, errors.New("transfer: skin is transferred by TransferSkinWeights")
		default:
			return TransferReport{}, fmt.Errorf("transfer: unknown attribute %q", a)
		}
		attrNames = append(attrNames, string(a))
	}

	report := TransferReport{Attrs: attrNames}

	if opts.FromSphere {
		if wantUV || wantColors {
			return TransferReport{}, errors.New("transfer: bounding-ellipsoid mode only supports normals")
		}
		if err := transferNormalsFromBounds(target, opts.Mix, &report); err != nil {
			return TransferReport{}, err
		}
		return report, nil
	}

	if source == nil {
		return TransferReport{}, errors.New("transfer: source scene is required when not using bounding-ellipsoid mode")
	}

	srcData, err := buildTransferSource(source, wantUV, wantColors)
	if err != nil {
		return TransferReport{}, err
	}

	var accept func(ti int32) bool
	if (wantUV && !srcData.allHaveUV) || (wantColors && !srcData.allHaveColor) {
		accept = func(ti int32) bool {
			if wantUV && !srcData.hasUV[ti] {
				return false
			}
			if wantColors && !srcData.hasColor[ti] {
				return false
			}
			return true
		}
	}

	mix := float32(opts.Mix)
	maxMatchedDist := 0.0

	for _, d := range target.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		worldToLocalN := wm.Mat3().Transpose()

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n == 0 {
				continue
			}
			report.PartsProcessed++
			report.TotalVertices += n

			hadNormals := len(m.Normals) == n
			if wantNormals && !hadNormals {
				m.Normals = make([]math3d.Vec3, n)
				for i := range m.Normals {
					m.Normals[i] = math3d.Vec3{Y: 1}
				}
			}
			hadUV := len(m.UVs) == n
			if wantUV && !hadUV {
				m.UVs = make([]math3d.Vec2, n)
			}

			var dstColors []math3d.Vec4
			hadLinearColors := len(m.LinearColors) == n
			hadPackedColors := len(m.Colors) == n
			if wantColors {
				dstColors = extractOrInitLinearColors(p, m)
			}

			partMatched := 0
			for vi := range n {
				wp := wm.TransformPoint(m.Positions[vi])
				p64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				ti, dist := srcData.bvh.closest(p64, accept)
				if ti < 0 || (opts.MaxDist > 0 && dist > opts.MaxDist) {
					report.UnmatchedVertices++
					continue
				}
				report.MatchedVertices++
				partMatched++
				if dist > maxMatchedDist {
					maxMatchedDist = dist
				}

				t := &srcData.tris[ti]
				_, u, v := closestPointOnTri(p64, t[0], t[1], t[2])
				w0 := 1.0 - u - v

				if wantNormals {
					sn := srcData.normals[ti]
					wn := [3]float64{
						w0*sn[0][0] + u*sn[1][0] + v*sn[2][0],
						w0*sn[0][1] + u*sn[1][1] + v*sn[2][1],
						w0*sn[0][2] + u*sn[1][2] + v*sn[2][2],
					}
					wn = unitVec3(wn)
					ln := worldToLocalN.MulVec3(math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])})
					if ln.LenSq() > 1e-12 {
						ln = ln.Norm()
						m.Normals[vi] = blendNormal(m.Normals[vi], ln, mix, hadNormals)
					}
				}
				if wantUV {
					su := srcData.uvs[ti]
					srcUV := math3d.Vec2{
						X: float32(w0*float64(su[0].X) + u*float64(su[1].X) + v*float64(su[2].X)),
						Y: float32(w0*float64(su[0].Y) + u*float64(su[1].Y) + v*float64(su[2].Y)),
					}
					if mix >= 1 || !hadUV {
						m.UVs[vi] = srcUV
					} else {
						oldUV := m.UVs[vi]
						m.UVs[vi] = math3d.Vec2{
							X: oldUV.X + (srcUV.X-oldUV.X)*mix,
							Y: oldUV.Y + (srcUV.Y-oldUV.Y)*mix,
						}
					}
				}
				if wantColors {
					sc := srcData.colors[ti]
					srcCol := math3d.Vec4{
						X: float32(w0*float64(sc[0].X) + u*float64(sc[1].X) + v*float64(sc[2].X)),
						Y: float32(w0*float64(sc[0].Y) + u*float64(sc[1].Y) + v*float64(sc[2].Y)),
						Z: float32(w0*float64(sc[0].Z) + u*float64(sc[1].Z) + v*float64(sc[2].Z)),
						W: float32(w0*float64(sc[0].W) + u*float64(sc[1].W) + v*float64(sc[2].W)),
					}
					if mix >= 1 {
						dstColors[vi] = srcCol
					} else {
						dstColors[vi] = lerpVec4(dstColors[vi], srcCol, mix)
					}
				}
			}

			if partMatched > 0 {
				if wantColors {
					p.VertexColors = dstColors
					if hadLinearColors {
						m.LinearColors = append(m.LinearColors[:0], dstColors...)
					}
					if hadPackedColors {
						for i, c := range dstColors {
							m.Colors[i] = packLinearColor(c)
						}
					}
				}
				if (wantNormals || wantUV) && len(m.UVs) == n {
					if err := regeneratePartTangents(m); err != nil {
						return TransferReport{}, fmt.Errorf("transfer: regenerate tangents on %q: %w", d.Object, err)
					}
				}
			}
		}
	}

	report.MaxDistance = maxMatchedDist
	return report, nil
}

// transferNormalsFromBounds assigns smooth radial normals derived from the target's
// combined world-space bounding ellipsoid.
func transferNormalsFromBounds(target *scenemodel.Built, mixF float64, report *TransferReport) error {
	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, d := range target.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			for _, pos := range d.Parts[pi].Mesh.Positions {
				w := wm.TransformPoint(pos)
				anyVert = true
				bmin[0], bmax[0] = min(bmin[0], float64(w.X)), max(bmax[0], float64(w.X))
				bmin[1], bmax[1] = min(bmin[1], float64(w.Y)), max(bmax[1], float64(w.Y))
				bmin[2], bmax[2] = min(bmin[2], float64(w.Z)), max(bmax[2], float64(w.Z))
			}
		}
	}
	if !anyVert {
		return nil
	}

	center := [3]float64{
		0.5 * (bmin[0] + bmax[0]),
		0.5 * (bmin[1] + bmax[1]),
		0.5 * (bmin[2] + bmax[2]),
	}
	radii := [3]float64{
		0.5 * (bmax[0] - bmin[0]),
		0.5 * (bmax[1] - bmin[1]),
		0.5 * (bmax[2] - bmin[2]),
	}
	maxR := max(radii[0], max(radii[1], max(radii[2], 1e-6)))
	for a := range 3 {
		if radii[a] < 1e-6 {
			radii[a] = maxR
		}
	}

	mix := float32(mixF)
	for _, d := range target.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		worldToLocalN := wm.Mat3().Transpose()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n == 0 {
				continue
			}
			report.PartsProcessed++
			report.TotalVertices += n

			hadNormals := len(m.Normals) == n
			if !hadNormals {
				m.Normals = make([]math3d.Vec3, n)
				for i := range m.Normals {
					m.Normals[i] = math3d.Vec3{Y: 1}
				}
			}

			partMatched := 0
			for vi := range n {
				wp := wm.TransformPoint(m.Positions[vi])
				rx := (float64(wp.X) - center[0]) / radii[0]
				ry := (float64(wp.Y) - center[1]) / radii[1]
				rz := (float64(wp.Z) - center[2]) / radii[2]
				lenSq := rx*rx + ry*ry + rz*rz
				if lenSq <= 1e-18 {
					report.UnmatchedVertices++
					continue
				}
				invLen := 1.0 / math.Sqrt(lenSq)
				wn := math3d.Vec3{
					X: float32(rx * invLen),
					Y: float32(ry * invLen),
					Z: float32(rz * invLen),
				}
				ln := worldToLocalN.MulVec3(wn)
				if ln.LenSq() <= 1e-12 {
					report.UnmatchedVertices++
					continue
				}
				ln = ln.Norm()
				m.Normals[vi] = blendNormal(m.Normals[vi], ln, mix, hadNormals)
				report.MatchedVertices++
				partMatched++
			}

			if partMatched > 0 && len(m.UVs) == n {
				if err := regeneratePartTangents(m); err != nil {
					return fmt.Errorf("transfer: regenerate tangents on %q: %w", d.Object, err)
				}
			}
		}
	}
	return nil
}

type transferSource struct {
	bvh          *surfaceBVH
	tris         [][3][3]float64
	normals      [][3][3]float64
	uvs          [][3]math3d.Vec2
	colors       [][3]math3d.Vec4
	hasUV        []bool
	hasColor     []bool
	allHaveUV    bool
	allHaveColor bool
}

func buildTransferSource(source *scenemodel.Built, wantUV, wantColors bool) (*transferSource, error) {
	ts := &transferSource{
		allHaveUV:    true,
		allHaveColor: true,
	}
	anyUV := false
	anyColor := false

	for _, d := range source.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := mat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}

			wPos := make([][3]float64, n)
			for i, pos := range m.Positions {
				w := wm.TransformPoint(pos)
				wPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}

			var wNorm [][3]float64
			if len(m.Normals) == n {
				wNorm = make([][3]float64, n)
				for i, nrm := range m.Normals {
					wn := normalMat.MulVec3(nrm)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					} else {
						wn = math3d.Vec3{Y: 1}
					}
					wNorm[i] = [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}
				}
			}

			partHasUV := len(m.UVs) == n
			partColors, partHasColor := readPartLinearColors(p, &m)

			forEachTriangle(m, func(i0, i1, i2 int) {
				if flip {
					i1, i2 = i2, i1
				}
				p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
				ts.tris = append(ts.tris, [3][3]float64{p0, p1, p2})

				if wNorm != nil {
					ts.normals = append(ts.normals, [3][3]float64{wNorm[i0], wNorm[i1], wNorm[i2]})
				} else {
					fn := unitVec3(cross3(sub3(p1, p0), sub3(p2, p0)))
					ts.normals = append(ts.normals, [3][3]float64{fn, fn, fn})
				}

				if wantUV {
					ts.hasUV = append(ts.hasUV, partHasUV)
					if partHasUV {
						anyUV = true
						ts.uvs = append(ts.uvs, [3]math3d.Vec2{m.UVs[i0], m.UVs[i1], m.UVs[i2]})
					} else {
						ts.allHaveUV = false
						ts.uvs = append(ts.uvs, [3]math3d.Vec2{})
					}
				}
				if wantColors {
					ts.hasColor = append(ts.hasColor, partHasColor)
					if partHasColor {
						anyColor = true
						ts.colors = append(ts.colors, [3]math3d.Vec4{partColors[i0], partColors[i1], partColors[i2]})
					} else {
						ts.allHaveColor = false
						ts.colors = append(ts.colors, [3]math3d.Vec4{})
					}
				}
			})
		}
	}

	if len(ts.tris) == 0 {
		return nil, errors.New("transfer: source mesh has no visible triangles")
	}
	if wantUV && !anyUV {
		return nil, errors.New("transfer: source mesh has no UVs")
	}
	if wantColors && !anyColor {
		return nil, errors.New("transfer: source mesh has no vertex colors")
	}
	ts.bvh = newSurfaceBVH(ts.tris)
	return ts, nil
}

func blendNormal(oldN, newN math3d.Vec3, mix float32, hadOld bool) math3d.Vec3 {
	if mix >= 1 || !hadOld || oldN.LenSq() <= 1e-12 {
		return newN
	}
	if mix <= 0 {
		return oldN
	}
	inv := 1 - mix
	b := math3d.Vec3{
		X: oldN.X*inv + newN.X*mix,
		Y: oldN.Y*inv + newN.Y*mix,
		Z: oldN.Z*inv + newN.Z*mix,
	}
	if b.LenSq() <= 1e-12 {
		return newN
	}
	return b.Norm()
}

func unitVec3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func readPartLinearColors(p *scenemodel.Part, m *render3d.Mesh) ([]math3d.Vec4, bool) {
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
			out[i] = unpackLinearColor(c)
		}
		return out, true
	}
	return nil, false
}

func extractOrInitLinearColors(p *scenemodel.Part, m *render3d.Mesh) []math3d.Vec4 {
	n := len(m.Positions)
	if existing, ok := readPartLinearColors(p, m); ok {
		out := make([]math3d.Vec4, n)
		copy(out, existing)
		return out
	}
	out := make([]math3d.Vec4, n)
	for i := range out {
		out[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	return out
}

func unpackLinearColor(c core.Color) math3d.Vec4 {
	return math3d.Vec4{
		X: float32((c>>24)&0xFF) / 255.0,
		Y: float32((c>>16)&0xFF) / 255.0,
		Z: float32((c>>8)&0xFF) / 255.0,
		W: float32(c&0xFF) / 255.0,
	}
}

func packLinearColor(v math3d.Vec4) core.Color {
	clampByte := func(x float32) core.Color {
		b := math.Round(float64(x) * 255.0)
		b = min(max(b, 0), 255)
		return core.Color(b)
	}
	return (clampByte(v.X) << 24) | (clampByte(v.Y) << 16) | (clampByte(v.Z) << 8) | clampByte(v.W)
}
