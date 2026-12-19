package scenemeshtransfer

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TransferAttributes transfers per-vertex attributes (normals, UV0, vertex colors)
// onto visible meshes of target, either by nearest-surface barycentric interpolation
// from source or from target's own bounding ellipsoid when opts.FromSphere is set.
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

	if opts.FromSphere {
		if wantUV || wantColors {
			return scenemesh.TransferReport{}, errors.New("transfer: bounding-ellipsoid mode only supports normals")
		}
		if err := transferNormalsFromBounds(target, opts.Mix, &report); err != nil {
			return scenemesh.TransferReport{}, err
		}
		return report, nil
	}

	if source == nil {
		return scenemesh.TransferReport{}, errors.New("transfer: source scene is required when not using bounding-ellipsoid mode")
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

// transferNormalsFromBounds assigns smooth radial normals derived from the target's
// combined world-space bounding ellipsoid.
func transferNormalsFromBounds(target *scenemodel.Built, mixF float64, report *scenemesh.TransferReport) error {
	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, d := range target.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
				m.Normals[vi] = scenemesh.BlendNormal(m.Normals[vi], ln, mix, hadNormals)
				report.MatchedVertices++
				partMatched++
			}

			if partMatched > 0 && len(m.UVs) == n {
				if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
					return fmt.Errorf("transfer: regenerate tangents on %q: %w", d.Object, err)
				}
			}
		}
	}
	return nil
}
