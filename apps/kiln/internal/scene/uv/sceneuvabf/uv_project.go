package sceneuvabf

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvfollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ProjectBuiltUVs generates UVs for visible drawables in b (or objectID and its descendants when non-empty) using opts.Mode, packs them when required or requested, expands per-vertex data across seams, and regenerates glTF tangents.
func ProjectBuiltUVs(b *scenemodel.Built, objectID string, opts sceneuvproject.UVProjectOptions) (sceneuvproject.UVProjectReport, error) {
	if b == nil {
		return sceneuvproject.UVProjectReport{}, errors.New("uv project: nil built scene")
	}
	mode := sceneuvproject.UVProjectMode(strings.ToLower(strings.TrimSpace(string(opts.Mode))))
	switch mode {
	case sceneuvproject.UVProjectSmart, sceneuvproject.UVProjectBox, sceneuvproject.UVProjectCylinder, sceneuvproject.UVProjectSphere, sceneuvproject.UVProjectUnfold, sceneuvproject.UVProjectLSCM, sceneuvproject.UVProjectABF, sceneuvproject.UVProjectFollowQuads:
	default:
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("unknown UV projection mode %q (want smart, box, cylinder, sphere, unfold, lscm, abf or follow-quads)", opts.Mode)
	}
	edgeLength, err := sceneuvfollow.ValidEdgeLengthMode(sceneuvfollow.UVEdgeLengthMode(strings.ToLower(strings.TrimSpace(string(opts.EdgeLength)))))
	if err != nil {
		return sceneuvproject.UVProjectReport{}, err
	}
	if mode == sceneuvproject.UVProjectFollowQuads && opts.PairQuads == nil {
		return sceneuvproject.UVProjectReport{}, errors.New("uv project: follow-quads needs a quad pairer")
	}
	seams := scenecore.UVSeamMode(strings.ToLower(strings.TrimSpace(string(opts.Seams))))
	if seams == "" {
		seams = sceneuvlscm.UVSeamAuto
	}
	switch seams {
	case sceneuvlscm.UVSeamAuto, sceneuvlscm.UVSeamSharp, sceneuvlscm.UVSeamSymmetry:
	default:
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("unknown UV seam mode %q (want auto, sharp or symmetry)", opts.Seams)
	}
	angleLimit := opts.AngleLimit
	if angleLimit == 0 {
		angleLimit = sceneuvproject.DefaultSmartAngleLimit
	}
	if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit <= 0 || angleLimit >= 90 {
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("angle-limit must be in (0, 90) degrees, got %v", angleLimit)
	}
	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = sceneuvproject.DefaultProjectAxis
	}
	if axis != "x" && axis != "y" && axis != "z" {
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("axis must be x, y or z, got %q", opts.Axis)
	}

	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return sceneuvproject.UVProjectReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	type partRef struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
	}
	var (
		refs      []partRef
		meshes    []*render3d.Mesh
		allCharts []sceneuvpack.UvPackChart
		worldPos  [][][3]float64
	)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	needsExplicitPack := mode == sceneuvproject.UVProjectSmart || mode == sceneuvproject.UVProjectBox || mode == sceneuvproject.UVProjectUnfold || mode == sceneuvproject.UVProjectLSCM || mode == sceneuvproject.UVProjectABF || mode == sceneuvproject.UVProjectFollowQuads
	var abfFallbacks, nQuads int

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

			var (
				cornerUV    [][2]float64
				triChart    []int
				quadRegions int
			)
			switch mode {
			case sceneuvproject.UVProjectSmart:
				cornerUV, triChart = sceneuvproject.SmartProjectCharts(src, srcWM, angleLimit)
			case sceneuvproject.UVProjectBox:
				cornerUV, triChart = sceneuvproject.BoxProjectCharts(src, srcWM)
			case sceneuvproject.UVProjectUnfold:
				cornerUV, triChart = sceneuvproject.UnfoldProjectCharts(src, srcWM)
			case sceneuvproject.UVProjectLSCM:
				cornerUV, triChart = lscmProjectCharts(src, srcWM, angleLimit, seams)
			case sceneuvproject.UVProjectABF:
				var fb int
				cornerUV, triChart, fb = UnwrapProjectCharts(src, srcWM, angleLimit, seams, true)
				abfFallbacks += fb
			case sceneuvproject.UVProjectFollowQuads:
				var nq int
				cornerUV, triChart, quadRegions, nq = FollowQuadsProjectCharts(src, srcWM, edgeLength, angleLimit, seams, opts.PairQuads)
				nQuads += nq
			case sceneuvproject.UVProjectCylinder:
				cornerUV = sceneuvproject.CylinderProjectUV(src, srcWM, axis)
			case sceneuvproject.UVProjectSphere:
				cornerUV = sceneuvproject.SphereProjectUV(src, srcWM, axis)
			}

			outMesh, srcIdx, vertChart := sceneuvproject.ApplyProjectedUV(p.Mesh, cornerUV, triChart)
			p.Mesh = outMesh
			if srcIdx != nil {
				p.VertexColors = scenemesh.ExpandVec4(p.VertexColors, srcIdx, len(src.Positions))
				if p.Skin != nil {
					p.Skin = scenemesh.ExpandSkin(p.Skin, srcIdx)
				}
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					expanded := sceneuvproject.ExpandMorphTargets(targets, srcIdx, len(src.Positions))
					if err := d.SetMorphTargets(pi, expanded); err != nil {
						return sceneuvproject.UVProjectReport{}, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
					}
				}
			}

			partIdx := len(meshes)
			refs = append(refs, partRef{D: d, Pi: pi})
			meshes = append(meshes, &p.Mesh)
			if needsExplicitPack {
				partCharts := sceneuvproject.BuildExplicitCharts(&p.Mesh, vertChart, partIdx)
				if mode == sceneuvproject.UVProjectFollowQuads {
					// Quad grids keep their axis-aligned orientation; only the LSCM charts of leftover triangles turn to their smallest rectangle.
					for ci := range partCharts {
						c := &partCharts[ci]
						if opts.PackOpts.NoRotate || vertChart[c.Verts[0]] < quadRegions {
							c.Pts, c.W, c.H = sceneuvpack.TranslateToOrigin(c.Pts)
						} else {
							c.Pts, c.W, c.H = sceneuvpack.OrientMinRect(c.Pts)
						}
					}
				}
				allCharts = append(allCharts, partCharts...)
			} else if opts.Pack {
				worldPos = append(worldPos, sceneuvpack.UvPartWorldPos(d, p, wm, jms))
			}
		}
	}

	if len(meshes) == 0 {
		return sceneuvproject.UVProjectReport{}, errors.New("uv project: no visible mesh parts to project")
	}

	rep := sceneuvproject.UVProjectReport{Mode: mode, ABFFallbacks: abfFallbacks, Quads: nQuads}
	switch {
	case needsExplicitPack:
		packRep, err := sceneuvpack.PackExplicitCharts(meshes, allCharts, opts.PackOpts, mode != sceneuvproject.UVProjectFollowQuads)
		if err != nil {
			return sceneuvproject.UVProjectReport{}, err
		}
		rep.Charts = packRep.Charts
		rep.Coverage = packRep.Coverage
		rep.TexelDensity = packRep.TexelDensity
	case opts.Pack:
		packRep, err := sceneuvpack.PackUVCharts(meshes, worldPos, opts.PackOpts)
		if err != nil {
			return sceneuvproject.UVProjectReport{}, err
		}
		rep.Charts = packRep.Charts
		rep.Coverage = packRep.Coverage
		rep.TexelDensity = packRep.TexelDensity
	default:
		rep.Charts = len(meshes)
		var cov float64
		for _, m := range meshes {
			cov += scenemeshops.UvCoverage(*m)
		}
		rep.Coverage = scenecore3.Round4Topo(min(cov, 1.0))
	}

	for _, ref := range refs {
		if err := sceneuvpack.RegeneratePartTangents(&ref.D.Parts[ref.Pi].Mesh); err != nil {
			return sceneuvproject.UVProjectReport{}, fmt.Errorf("%s part %d tangents: %w", ref.D.Object, ref.Pi, err)
		}
	}
	return rep, nil
}
