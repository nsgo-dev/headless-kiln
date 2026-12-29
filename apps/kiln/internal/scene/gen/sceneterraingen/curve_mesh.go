package sceneterraingen

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildCurveMesh evaluates a 3D spline with optional catenary sag, constructs rotation-minimizing
// parallel transport (Bishop) frames with twist/tilt and radius taper, sweeps the bevel profile,
// generates seamless arc-length UVs, glTF tangents, and optional vertex colors, and returns a built Scene.
func BuildCurveMesh(spec scenescatter.CurveMeshSpec) (*sceneclothedit1.Scene, scenescatter.CurveMeshStats, error) {
	norm, err := scenescatter.NormalizeCurveSpec(spec)
	if err != nil {
		return nil, scenescatter.CurveMeshStats{}, err
	}

	samples, err := scenescatter.SampleCurveSpline(norm)
	if err != nil {
		return nil, scenescatter.CurveMeshStats{}, err
	}

	totalLen := samples[len(samples)-1].ArcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, scenescatter.CurveMeshStats{}, errors.New("scene: curve has zero arc length")
	}

	frames := scenescatter.ComputeBishopFrames(samples, norm.Closed, norm.TwistDeg, totalLen)
	prof, err := scenescatter.BuildCurveProfile(norm)
	if err != nil {
		return nil, scenescatter.CurveMeshStats{}, err
	}

	useCaps := *norm.Caps && prof.Closed && !norm.Closed
	uvScale := *norm.UVScale
	scaleAt := scenescatter.CurveScaleFunc(norm)

	nSamples := len(samples)
	nRing := len(prof.Ring)

	estVerts := nSamples * nRing
	estTris := (nSamples - 1) * nRing * 2
	if useCaps && len(prof.CapPoly) >= 3 {
		estVerts += 2 * (len(prof.CapPoly) + 1)
		estTris += 2 * len(prof.CapPoly)
	}

	positions := make([]math3d.Vec3, 0, estVerts)
	normals := make([]math3d.Vec3, 0, estVerts)
	uvs := make([]math3d.Vec2, 0, estVerts)
	indices := make([]uint32, 0, estTris*3)
	var vcolors []math3d.Vec4
	if norm.VertexColorT {
		vcolors = make([]math3d.Vec4, 0, estVerts)
	}

	ringScale := make([]float64, nSamples)
	for i, smp := range samples {
		t := smp.ArcLen / totalLen
		scale := smp.Radius * scaleAt(t)
		ringScale[i] = scale
		fr := frames[i]
		vCoord := float32(smp.ArcLen * uvScale)

		for _, rv := range prof.Ring {
			px := smp.Pos[0] + (fr.Right[0]*rv.Pos[0]+fr.Up[0]*rv.Pos[1])*scale
			py := smp.Pos[1] + (fr.Right[1]*rv.Pos[0]+fr.Up[1]*rv.Pos[1])*scale
			pz := smp.Pos[2] + (fr.Right[2]*rv.Pos[0]+fr.Up[2]*rv.Pos[1])*scale

			nx := fr.Right[0]*rv.Normal[0] + fr.Up[0]*rv.Normal[1]
			ny := fr.Right[1]*rv.Normal[0] + fr.Up[1]*rv.Normal[1]
			nz := fr.Right[2]*rv.Normal[0] + fr.Up[2]*rv.Normal[1]
			n3 := scenescatter.CVecNormalize([3]float64{nx, ny, nz})

			positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			normals = append(normals, math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])})
			// V follows the curve and the profile runs counter-clockwise about it, so U runs against the profile for the faces to read unmirrored.
			uvs = append(uvs, math3d.Vec2{X: float32(1 - rv.U), Y: vCoord})
			if norm.VertexColorT {
				vcolors = append(vcolors, math3d.Vec4{X: float32(t), Y: float32(rv.U), Z: 0, W: 1})
			}
		}
	}

	// Stitch quads between consecutive rings.
	// With right-handed frame (R, U, T) where R x U = T and CCW 2D profile,
	// outward normal is (v01 - v00) x (v10 - v00), giving CCW triangles (v00, v01, v11) and (v00, v11, v10).
	for i := 0; i < nSamples-1; i++ {
		base0 := uint32(i * nRing)
		base1 := uint32((i + 1) * nRing)
		for j := 0; j < nRing-1; j++ {
			if !prof.Ring[j].ConnectNext {
				continue
			}
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	// Optional start and end caps for closed profiles on open curves.
	capsAdded := false
	if useCaps && len(prof.CapPoly) >= 3 {
		if scenescatter.AddCurveCap(&positions, &normals, &uvs, &indices, &vcolors, norm.VertexColorT,
			samples[0].Pos, frames[0], ringScale[0], prof.CapPoly, 0.0, true) {
			capsAdded = true
		}
		last := nSamples - 1
		if scenescatter.AddCurveCap(&positions, &normals, &uvs, &indices, &vcolors, norm.VertexColorT,
			samples[last].Pos, frames[last], ringScale[last], prof.CapPoly, 1.0, false) {
			capsAdded = true
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if norm.VertexColorT {
		mesh.LinearColors = vcolors
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, scenescatter.CurveMeshStats{}, fmt.Errorf("scene: curve tangents: %w", err)
	}

	baseColor, err := scenescatter.ParseCurveColor(norm.Color)
	if err != nil {
		return nil, scenescatter.CurveMeshStats{}, diag.Usagef("-color: %v", err)
	}
	mat := scenemodel.Material{
		Name:        norm.Material,
		BaseColor:   baseColor,
		Roughness:   float32(*norm.Roughness),
		Metallic:    float32(*norm.Metallic),
		DoubleSided: *norm.DoubleSided,
	}

	nodeName := norm.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, scenescatter.CurveMeshStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".curve.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: scenescatter.CurveMaterialName(norm)},
	}
	stats := scenescatter.CurveMeshStats{
		Spline:          norm.Spline,
		Order:           norm.Order,
		Profile:         norm.Profile,
		ControlPoints:   len(norm.Points),
		SamplePoints:    nSamples,
		ArcLength:       scenescatter.Round6(totalLen),
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Closed:          norm.Closed,
		Caps:            capsAdded,
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: norm.VertexColorT,
	}
	return sc, stats, nil
}
