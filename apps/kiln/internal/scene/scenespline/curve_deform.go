package scenespline

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// LoadDeformMesh loads a standalone .glb, .gltf, .obj or .stl model file as a Scene
// preserving all materials, textures, UVs, vertex colors and node transforms.
func LoadDeformMesh(modelPath string) (*sceneclothedit1.Scene, error) {
	absModel, err := filepath.Abs(modelPath)
	if err != nil {
		return nil, fmt.Errorf("scene: resolve deform mesh %q: %w", modelPath, err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return nil, fmt.Errorf("scene: deform mesh %q: %w", modelPath, err)
	}
	mDir := filepath.Dir(absModel)
	base := filepath.Base(absModel)
	stem := scenecore2.SanitizeImportID(strings.TrimSuffix(base, filepath.Ext(base)))
	wrapper := filepath.Join(mDir, "_kiln_curve_deform_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(stem, stem, base), scenecore2.LoadOptions{
		FS:                os.DirFS(mDir),
		SkipAutoLightmaps: true,
	})
	if err != nil {
		return nil, fmt.Errorf("scene: load deform mesh %q: %w", modelPath, err)
	}
	ds = scenecore4.WrappedModelDiagnostics(wrapper, modelPath, ds)
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, fmt.Errorf("scene: load deform mesh %q: %s", modelPath, d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("scene: deform mesh %q produced an empty scene", modelPath)
	}
	return sc, nil
}

// DeformMeshAlongCurve maps src's geometry along the 3D spline defined by spec,
// supporting Blender-style Curve Deform, Array-Fit-Curve tiling, stretch-to-fit,
// and rigid tangent-aligned instancing.
func DeformMeshAlongCurve(src *sceneclothedit1.Scene, spec scenescatter.CurveMeshSpec, opts scenescatter.CurveDeformOptions) (*sceneclothedit1.Scene, scenescatter.CurveDeformStats, error) {
	if src == nil || src.Built == nil {
		return nil, scenescatter.CurveDeformStats{}, errors.New("scene: curve deform source scene is nil")
	}

	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = scenescatter.CurveDeformAxisZ
	}
	switch axis {
	case scenescatter.CurveDeformAxisX, scenescatter.CurveDeformAxisY, scenescatter.CurveDeformAxisZ:
	default:
		return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: unsupported deform axis %q (want x, y or z)", opts.Axis)
	}
	if math.IsNaN(opts.Offset) || math.IsInf(opts.Offset, 0) {
		return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: deform offset must be finite, got %v", opts.Offset)
	}
	if math.IsNaN(opts.ArrayGap) || math.IsInf(opts.ArrayGap, 0) {
		return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: array gap must be finite, got %v", opts.ArrayGap)
	}
	if opts.ArrayCount < 0 {
		return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: array count must be >= 0, got %d", opts.ArrayCount)
	}

	norm, err := scenescatter.NormalizeCurveSpec(spec)
	if err != nil {
		return nil, scenescatter.CurveDeformStats{}, err
	}
	samples, err := scenescatter.SampleCurveSpline(norm)
	if err != nil {
		return nil, scenescatter.CurveDeformStats{}, err
	}
	totalLen := samples[len(samples)-1].ArcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, scenescatter.CurveDeformStats{}, errors.New("scene: curve has zero arc length")
	}

	frames := scenescatter.ComputeBishopFrames(samples, norm.Closed, norm.TwistDeg, totalLen)
	eval := scenescatter.NewCurveArcEvaluator(samples, frames, scenescatter.CurveScaleFunc(norm), norm.Closed)

	srcParts, minU, maxU := scenescatter.ExtractWorldDeformParts(src.Built, axis)
	if len(srcParts) == 0 {
		return nil, scenescatter.CurveDeformStats{}, errors.New("scene: curve deform source mesh has no geometry")
	}
	meshSpan := maxU - minU
	if meshSpan < 0 {
		meshSpan = 0
	}

	// Determine tile/instance count.
	count := 1
	stride := meshSpan + opts.ArrayGap
	if opts.ArrayCount > 0 {
		count = opts.ArrayCount
		if count > 1 && stride <= 1e-6 {
			return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: array stride (mesh span %.6f + gap %.6f) must be positive", meshSpan, opts.ArrayGap)
		}
	} else if opts.ArrayFitCurve {
		if stride <= 1e-6 {
			return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: array-fit-curve stride (mesh span %.6f + gap %.6f) must be positive", meshSpan, opts.ArrayGap)
		}
		count = int(math.Floor(totalLen / stride))
		if count < 1 {
			count = 1
		}
	}

	totalTiledSpan := float64(count)*meshSpan + float64(count-1)*opts.ArrayGap
	if opts.StretchToFit && !opts.RigidInstances && totalTiledSpan <= 1e-6 {
		return nil, scenescatter.CurveDeformStats{}, errors.New("scene: cannot stretch zero-span mesh along curve")
	}

	// Smooth deformation mapping F(p) from tiled source space to world space.
	evalSmoothPos := func(p [3]float64) [3]float64 {
		u, v, w := scenescatter.DecomposeDeformAxis(p, axis)
		uRel := u - minU
		var s float64
		if opts.StretchToFit {
			s = opts.Offset + (uRel/totalTiledSpan)*totalLen
		} else {
			s = opts.Offset + uRel
		}
		cPos, fr, scale := eval.AtArcLen(s)
		return [3]float64{
			cPos[0] + (fr.Right[0]*v+fr.Up[0]*w)*scale,
			cPos[1] + (fr.Right[1]*v+fr.Up[1]*w)*scale,
			cPos[2] + (fr.Right[2]*v+fr.Up[2]*w)*scale,
		}
	}

	// Finite-difference step for Jacobian normal transformation.
	jacEps := scenescatter.ClampFloat(1e-4*totalLen, 1e-5, 1e-3)
	evalSmoothNormal := func(p [3]float64, n [3]float64) [3]float64 {
		inv2e := 0.5 / jacEps
		pxP := evalSmoothPos([3]float64{p[0] + jacEps, p[1], p[2]})
		pxM := evalSmoothPos([3]float64{p[0] - jacEps, p[1], p[2]})
		pyP := evalSmoothPos([3]float64{p[0], p[1] + jacEps, p[2]})
		pyM := evalSmoothPos([3]float64{p[0], p[1] - jacEps, p[2]})
		pzP := evalSmoothPos([3]float64{p[0], p[1], p[2] + jacEps})
		pzM := evalSmoothPos([3]float64{p[0], p[1], p[2] - jacEps})

		col0 := [3]float64{(pxP[0] - pxM[0]) * inv2e, (pxP[1] - pxM[1]) * inv2e, (pxP[2] - pxM[2]) * inv2e}
		col1 := [3]float64{(pyP[0] - pyM[0]) * inv2e, (pyP[1] - pyM[1]) * inv2e, (pyP[2] - pyM[2]) * inv2e}
		col2 := [3]float64{(pzP[0] - pzM[0]) * inv2e, (pzP[1] - pzM[1]) * inv2e, (pzP[2] - pzM[2]) * inv2e}

		// Cofactor matrix columns: cof(J) = det(J) * (J^-1)^T transforms surface normals accurately
		// across curvature, twist, and taper without dividing by det(J).
		c0 := scenescatter.SVecCross(col1, col2)
		c1 := scenescatter.SVecCross(col2, col0)
		c2 := scenescatter.SVecCross(col0, col1)

		out := [3]float64{
			n[0]*c0[0] + n[1]*c1[0] + n[2]*c2[0],
			n[0]*c0[1] + n[1]*c1[1] + n[2]*c2[1],
			n[0]*c0[2] + n[1]*c1[2] + n[2]*c2[2],
		}
		if scenescatter.SVecLen(out) > 1e-12 {
			return scenescatter.CVecNormalize(out)
		}

		// Fallback at degenerate zero-taper tips: rotate normal by local orthonormal frame.
		u, _, _ := scenescatter.DecomposeDeformAxis(p, axis)
		uRel := u - minU
		var s float64
		if opts.StretchToFit {
			s = opts.Offset + (uRel/totalTiledSpan)*totalLen
		} else {
			s = opts.Offset + uRel
		}
		_, fr, _ := eval.AtArcLen(s)
		nu, nv, nw := scenescatter.DecomposeDeformAxis(n, axis)
		return scenescatter.CVecNormalize([3]float64{
			fr.Right[0]*nv + fr.Up[0]*nw + fr.Tangent[0]*nu,
			fr.Right[1]*nv + fr.Up[1]*nw + fr.Tangent[1]*nu,
			fr.Right[2]*nv + fr.Up[2]*nw + fr.Tangent[2]*nu,
		})
	}

	// Precompute rigid instance centers when in rigid-instances mode.
	var rigidCenters []float64
	midU := 0.5 * (minU + maxU)
	if opts.RigidInstances {
		rigidCenters = make([]float64, count)
		for k := range count {
			if opts.StretchToFit {
				switch {
				case count == 1:
					rigidCenters[k] = opts.Offset + 0.5*totalLen
				case norm.Closed:
					rigidCenters[k] = opts.Offset + (float64(k)/float64(count))*totalLen
				case totalLen > meshSpan:
					step := (totalLen - meshSpan) / float64(count-1)
					rigidCenters[k] = opts.Offset + 0.5*meshSpan + float64(k)*step
				default:
					step := totalLen / float64(count)
					rigidCenters[k] = opts.Offset + (float64(k)+0.5)*step
				}
			} else {
				rigidCenters[k] = opts.Offset + float64(k)*stride + 0.5*meshSpan
			}
		}
	}

	outParts := make([]scenemodel.Part, 0, len(srcParts))
	matIDs := make(map[uint32]struct{}, len(srcParts))
	matNames := make(map[uint32]string, len(srcParts))
	totalVerts := 0
	totalTris := 0
	allHaveTangents := true

	for pi, sp := range srcParts {
		srcM := sp.Mesh
		nV := len(srcM.Positions)
		srcIdx := scenemesh.ModifierTriIndices(srcM)

		hasN := len(srcM.Normals) == nV
		hasUV := len(srcM.UVs) == nV
		hasUV2 := len(srcM.UV2s) == nV
		hasC := len(srcM.Colors) == nV
		hasLC := len(srcM.LinearColors) == nV
		hasVC := len(sp.VertexColors) == nV

		outVerts := nV * count
		outMesh := render3d.Mesh{
			Positions: make([]math3d.Vec3, 0, outVerts),
			Indices:   make([]uint32, 0, len(srcIdx)*count),
		}
		if hasN {
			outMesh.Normals = make([]math3d.Vec3, 0, outVerts)
		}
		if hasUV {
			outMesh.UVs = make([]math3d.Vec2, 0, outVerts)
		}
		if hasUV2 {
			outMesh.UV2s = make([]math3d.Vec2, 0, outVerts)
		}
		if hasC {
			outMesh.Colors = make([]core.Color, 0, outVerts)
		}
		if hasLC {
			outMesh.LinearColors = make([]math3d.Vec4, 0, outVerts)
		}
		var outVC []math3d.Vec4
		if hasVC {
			outVC = make([]math3d.Vec4, 0, outVerts)
		}

		for k := range count {
			base := uint32(k * nV)
			if opts.RigidInstances {
				cPos, fr, scale := eval.AtArcLen(rigidCenters[k])
				invScale := 1.0
				if scale > 1e-9 {
					invScale = 1.0 / scale
				}
				for i, p := range srcM.Positions {
					u, v, w := scenescatter.DecomposeDeformAxis([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, axis)
					du := u - midU
					wx := cPos[0] + fr.Tangent[0]*du + (fr.Right[0]*v+fr.Up[0]*w)*scale
					wy := cPos[1] + fr.Tangent[1]*du + (fr.Right[1]*v+fr.Up[1]*w)*scale
					wz := cPos[2] + fr.Tangent[2]*du + (fr.Right[2]*v+fr.Up[2]*w)*scale
					outMesh.Positions = append(outMesh.Positions, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
					if hasN {
						nrm := srcM.Normals[i]
						nu, nv, nw := scenescatter.DecomposeDeformAxis([3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)}, axis)
						nx := fr.Right[0]*(nv*invScale) + fr.Up[0]*(nw*invScale) + fr.Tangent[0]*nu
						ny := fr.Right[1]*(nv*invScale) + fr.Up[1]*(nw*invScale) + fr.Tangent[1]*nu
						nz := fr.Right[2]*(nv*invScale) + fr.Up[2]*(nw*invScale) + fr.Tangent[2]*nu
						nn := scenescatter.CVecNormalize([3]float64{nx, ny, nz})
						outMesh.Normals = append(outMesh.Normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
					}
				}
			} else {
				tileShift := float64(k) * stride
				for i, p := range srcM.Positions {
					pTiled := scenescatter.AddAlongDeformAxis([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, axis, tileShift)
					wp := evalSmoothPos(pTiled)
					outMesh.Positions = append(outMesh.Positions, math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])})
					if hasN {
						nrm := srcM.Normals[i]
						nn := evalSmoothNormal(pTiled, [3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)})
						outMesh.Normals = append(outMesh.Normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
					}
				}
			}

			if hasUV {
				outMesh.UVs = append(outMesh.UVs, srcM.UVs...)
			}
			if hasUV2 {
				outMesh.UV2s = append(outMesh.UV2s, srcM.UV2s...)
			}
			if hasC {
				outMesh.Colors = append(outMesh.Colors, srcM.Colors...)
			}
			if hasLC {
				outMesh.LinearColors = append(outMesh.LinearColors, srcM.LinearColors...)
			}
			if hasVC {
				outVC = append(outVC, sp.VertexColors...)
			}
			for _, idx := range srcIdx {
				outMesh.Indices = append(outMesh.Indices, base+idx)
			}
		}

		if !hasN {
			vertToWeld, nW := scenemesh.SmoothGroups(outMesh)
			scenemesh.RecomputeSmoothNormals(&outMesh, vertToWeld, nW)
		}
		if hasUV {
			if err := sceneuvpack.RegeneratePartTangents(&outMesh); err != nil {
				return nil, scenescatter.CurveDeformStats{}, fmt.Errorf("scene: curve deform tangents: %w", err)
			}
		}
		if len(outMesh.Tangents) != len(outMesh.Positions) {
			allHaveTangents = false
		}

		matID := sp.MaterialID
		if matID == 0 {
			matID = uint32(pi + 1)
		}
		matIDs[matID] = struct{}{}
		if src.MaterialNames != nil {
			if name, ok := src.MaterialNames[matID]; ok && name != "" {
				matNames[matID] = name
			}
		}
		if _, ok := matNames[matID]; !ok {
			matNames[matID] = fmt.Sprintf("%s_mat_%d", norm.Name, matID)
		}

		outParts = append(outParts, scenemodel.Part{
			Mesh:         outMesh,
			MeshID:       uint32(pi + 1),
			MaterialID:   matID,
			Material:     sp.Material,
			VertexColors: outVC,
		})
		totalVerts += len(outMesh.Positions)
		totalTris += len(outMesh.Indices) / 3
	}

	nodeName := norm.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, scenescatter.CurveDeformStats{}, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(matIDs),
	}

	outScene := &sceneclothedit1.Scene{
		Path:          nodeName + ".curve.glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := scenescatter.CurveDeformStats{
		Spline:         norm.Spline,
		DeformAxis:     axis,
		Offset:         scenescatter.Round6(opts.Offset),
		StretchToFit:   opts.StretchToFit,
		ArrayFitCurve:  opts.ArrayFitCurve,
		ArrayCount:     count,
		ArrayGap:       scenescatter.Round6(opts.ArrayGap),
		RigidInstances: opts.RigidInstances,
		ControlPoints:  len(norm.Points),
		SamplePoints:   len(samples),
		ArcLength:      scenescatter.Round6(totalLen),
		SourceSpan:     scenescatter.Round6(meshSpan),
		Parts:          len(outParts),
		Vertices:       totalVerts,
		Triangles:      totalTris,
		Closed:         norm.Closed,
		HasTangents:    allHaveTangents && len(outParts) > 0,
	}
	return outScene, stats, nil
}
