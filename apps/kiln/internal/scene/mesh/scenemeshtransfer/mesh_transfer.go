package scenemeshtransfer

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TransferAttributes transfers per-vertex attributes (normals, UV0, vertex colors)
// onto visible meshes of target by nearest-surface barycentric interpolation from source.
// Tangents are regenerated in glTF convention whenever normals or UVs change on a
// part with UVs.
func TransferAttributes(target, source *scenemodel.Built, opts scenemesh.TransferOptions) (scenemesh.TransferReport, error) {
	if target == nil {
		return scenemesh.TransferReport{}, errors.New("transfer: nil target scene")
	}
	if len(opts.Attrs) == 0 {
		return scenemesh.TransferReport{}, errors.New("transfer: no attributes requested")
	}
	if math.IsNaN(opts.Mix) || math.IsInf(opts.Mix, 0) || opts.Mix < 0 || opts.Mix > 1 {
		return scenemesh.TransferReport{}, fmt.Errorf("transfer: mix must be in [0, 1], got %v", opts.Mix)
	}
	if math.IsNaN(opts.MaxDist) || math.IsInf(opts.MaxDist, 0) || opts.MaxDist < 0 {
		return scenemesh.TransferReport{}, fmt.Errorf("transfer: max-dist must be non-negative, got %v", opts.MaxDist)
	}

	var wantNormals, wantUV, wantColors bool
	attrNames := make([]string, 0, len(opts.Attrs))
	seen := make(map[scenemesh.TransferAttr]bool, len(opts.Attrs))
	for _, a := range opts.Attrs {
		if seen[a] {
			continue
		}
		seen[a] = true
		switch a {
		case scenemesh.TransferNormals:
			wantNormals = true
		case scenemesh.TransferUV:
			wantUV = true
		case scenemesh.TransferColors:
			wantColors = true
		case scenemesh.TransferSkin:
			return scenemesh.TransferReport{}, errors.New("transfer: skin is transferred by TransferSkinWeights")
		default:
			return scenemesh.TransferReport{}, fmt.Errorf("transfer: unknown attribute %q", a)
		}
		attrNames = append(attrNames, string(a))
	}

	report := scenemesh.TransferReport{Attrs: attrNames}

	if source == nil {
		return scenemesh.TransferReport{}, errors.New("transfer: source scene is required")
	}

	if wantUV {
		report.Left = alignUVs(target, source)
	}

	srcData, err := scenemesh.BuildTransferSource(source, wantUV, wantColors)
	if err != nil {
		return scenemesh.TransferReport{}, err
	}

	var accept func(ti int32) bool
	if (wantUV && !srcData.AllHaveUV) || (wantColors && !srcData.AllHaveColor) {
		accept = func(ti int32) bool {
			if wantUV && !srcData.HasUV[ti] {
				return false
			}
			if wantColors && !srcData.HasColor[ti] {
				return false
			}
			return true
		}
	}

	mix := float32(opts.Mix)
	maxMatchedDist := 0.0

	for _, d := range target.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
				dstColors = scenemesh.ExtractOrInitLinearColors(p, m)
			}

			partMatched := 0
			for vi := range n {
				wp := wm.TransformPoint(m.Positions[vi])
				p64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				ti, dist := srcData.Bvh.Closest(p64, accept)
				if ti < 0 || (opts.MaxDist > 0 && dist > opts.MaxDist) {
					report.UnmatchedVertices++
					continue
				}
				report.MatchedVertices++
				partMatched++
				if dist > maxMatchedDist {
					maxMatchedDist = dist
				}

				t := &srcData.Tris[ti]
				_, u, v := scenecore4.ClosestPointOnTri(p64, t[0], t[1], t[2])
				w0 := 1.0 - u - v

				if wantNormals {
					sn := srcData.Normals[ti]
					wn := [3]float64{
						w0*sn[0][0] + u*sn[1][0] + v*sn[2][0],
						w0*sn[0][1] + u*sn[1][1] + v*sn[2][1],
						w0*sn[0][2] + u*sn[1][2] + v*sn[2][2],
					}
					wn = scenecore2.UnitVec3(wn)
					ln := worldToLocalN.MulVec3(math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])})
					if ln.LenSq() > 1e-12 {
						ln = ln.Norm()
						m.Normals[vi] = scenemesh.BlendNormal(m.Normals[vi], ln, mix, hadNormals)
					}
				}
				if wantUV {
					su := srcData.Uvs[ti]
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
					sc := srcData.Colors[ti]
					srcCol := math3d.Vec4{
						X: float32(w0*float64(sc[0].X) + u*float64(sc[1].X) + v*float64(sc[2].X)),
						Y: float32(w0*float64(sc[0].Y) + u*float64(sc[1].Y) + v*float64(sc[2].Y)),
						Z: float32(w0*float64(sc[0].Z) + u*float64(sc[1].Z) + v*float64(sc[2].Z)),
						W: float32(w0*float64(sc[0].W) + u*float64(sc[1].W) + v*float64(sc[2].W)),
					}
					if mix >= 1 {
						dstColors[vi] = srcCol
					} else {
						dstColors[vi] = scenemesh.LerpVec4(dstColors[vi], srcCol, mix)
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
							m.Colors[i] = scenemesh.PackLinearColor(c)
						}
					}
				}
				if (wantNormals || wantUV) && len(m.UVs) == n {
					if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
						return scenemesh.TransferReport{}, fmt.Errorf("transfer: regenerate tangents on %q: %w", d.Object, err)
					}
				}
			}
		}
	}

	report.MaxDistance = maxMatchedDist
	return report, nil
}

// alignUVs moves the coordinates the base colours are read at into the first UV set, which is the one transferred. A source without a map says nothing about a scale of the target's, so that stays.
func alignUVs(target, source *scenemodel.Built) []sceneuvsets.Left {
	textured := false
	for _, d := range source.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			textured = textured || sceneuvsets.HasMaps(&d.Parts[pi].Material)
		}
	}
	sceneuvsets.ToFirst(source, nil)
	return sceneuvsets.ToFirst(target, func(_ *scenemodel.Drawable, p *scenemodel.Part) bool {
		return textured || sceneuvsets.Resolve(&p.Material, sceneuvsets.BaseColor).UVSet == 1
	})
}
