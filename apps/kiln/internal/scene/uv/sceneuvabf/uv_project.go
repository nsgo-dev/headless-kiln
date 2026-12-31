package sceneuvabf

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strings"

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
	case sceneuvproject.UVProjectSmart, sceneuvproject.UVProjectBox, sceneuvproject.UVProjectCylinder, sceneuvproject.UVProjectSphere, sceneuvproject.UVProjectUnfold, sceneuvproject.UVProjectLSCM, sceneuvproject.UVProjectABF, sceneuvproject.UVProjectSlim, sceneuvproject.UVProjectFollowQuads:
	default:
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("unknown UV projection mode %q (want smart, box, cylinder, sphere, unfold, lscm, abf, slim or follow-quads)", opts.Mode)
	}
	edgeLength, err := sceneuvfollow.ValidEdgeLengthMode(sceneuvfollow.UVEdgeLengthMode(strings.ToLower(strings.TrimSpace(string(opts.EdgeLength)))))
	if err != nil {
		return sceneuvproject.UVProjectReport{}, err
	}
	if mode == sceneuvproject.UVProjectFollowQuads && opts.PairQuads == nil {
		return sceneuvproject.UVProjectReport{}, errors.New("uv project: follow-quads needs a quad pairer")
	}
	spec, err := sceneuvlscm.ParseUVSeams(string(opts.Seams), os.ReadFile)
	if err != nil {
		return sceneuvproject.UVProjectReport{}, err
	}
	seams := spec.Mode
	seamable := mode == sceneuvproject.UVProjectSmart || mode == sceneuvproject.UVProjectLSCM || mode == sceneuvproject.UVProjectABF || mode == sceneuvproject.UVProjectSlim || mode == sceneuvproject.UVProjectFollowQuads
	if spec.Explicit() && !seamable {
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("uv project: seam sources material, vgroup, edges and keep apply to smart, lscm, abf, slim and follow-quads, not %s", mode)
	}
	angleLimit := opts.AngleLimit
	if angleLimit == 0 {
		angleLimit = sceneuvproject.DefaultSmartAngleLimit
	}
	if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit <= 0 || angleLimit >= 90 {
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("angle-limit must be in (0, 90) degrees, got %v", angleLimit)
	}
	maxStretch := opts.MaxStretch
	if maxStretch == 0 {
		maxStretch = sceneuvproject.DefaultMaxStretch
	}
	if !(maxStretch > 1) {
		return sceneuvproject.UVProjectReport{}, fmt.Errorf("max-stretch must be above 1, the stretch of a flat sheet, got %v", maxStretch)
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
	needsExplicitPack := mode == sceneuvproject.UVProjectSmart || mode == sceneuvproject.UVProjectBox || mode == sceneuvproject.UVProjectUnfold || mode == sceneuvproject.UVProjectLSCM || mode == sceneuvproject.UVProjectABF || mode == sceneuvproject.UVProjectSlim || mode == sceneuvproject.UVProjectFollowQuads
	var abfFallbacks, slimFallbacks, nQuads int

	// unwrap lays src out by mode, cutting the welded edges in extra beside the angle mode.
	unwrap := func(src render3d.Mesh, srcWM math3d.Mat4, extra map[[2]int]bool) partUnwrap {
		var u partUnwrap
		switch mode {
		case sceneuvproject.UVProjectSmart:
			u.cornerUV, u.triChart = sceneuvproject.SmartProjectChartsSeams(src, srcWM, angleLimit, extra)
		case sceneuvproject.UVProjectBox:
			u.cornerUV, u.triChart = sceneuvproject.BoxProjectCharts(src, srcWM)
		case sceneuvproject.UVProjectUnfold:
			u.cornerUV, u.triChart = sceneuvproject.UnfoldProjectCharts(src, srcWM)
		case sceneuvproject.UVProjectLSCM:
			u.cornerUV, u.triChart = lscmProjectCharts(src, srcWM, angleLimit, seams, extra)
		case sceneuvproject.UVProjectABF:
			var fb int
			u.cornerUV, u.triChart, fb = UnwrapProjectChartsSeams(src, srcWM, angleLimit, seams, extra, true)
			abfFallbacks += fb
		case sceneuvproject.UVProjectSlim:
			var fb int
			u.cornerUV, u.triChart, fb = SlimProjectCharts(src, srcWM, angleLimit, seams, extra, maxStretch)
			slimFallbacks += fb
		case sceneuvproject.UVProjectFollowQuads:
			var nq int
			u.cornerUV, u.triChart, u.quadRegions, nq = FollowQuadsProjectChartsSeams(src, srcWM, edgeLength, angleLimit, seams, extra, opts.PairQuads)
			nQuads += nq
		case sceneuvproject.UVProjectCylinder:
			u.cornerUV = sceneuvproject.CylinderProjectUV(src, srcWM, axis)
		case sceneuvproject.UVProjectSphere:
			u.cornerUV = sceneuvproject.SphereProjectUV(src, srcWM, axis)
		}
		if u.triChart != nil && srcWM.Det() < 0 {
			// The charts are laid out as seen from the side their winding faces, which a mirroring node turns to the inside.
			for i := range u.cornerUV {
				u.cornerUV[i][0] = -u.cornerUV[i][0]
			}
		}
		return u
	}
	// orient turns a follow-quads chart for packing: quad grids keep their axis-aligned orientation; only the LSCM charts of leftover triangles turn to their smallest rectangle.
	orient := func(c sceneuvpack.UvPackChart, quadGrid bool) sceneuvpack.UvPackChart {
		if mode != sceneuvproject.UVProjectFollowQuads {
			return c
		}
		if opts.PackOpts.NoRotate || quadGrid {
			c.Pts, c.W, c.H = sceneuvpack.TranslateToOrigin(c.Pts)
		} else {
			c.Pts, c.W, c.H = sceneuvpack.OrientMinRect(c.Pts)
		}
		return c
	}
	seamTally := newUVSeamTally(spec)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		wm := d.Node.WorldMatrix()
		var srcs []uvSeamPart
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
			srcs = append(srcs, uvSeamPart{pi: pi, src: src, wm: srcWM})
		}

		// With material seams, the parts of one drawable unwrap as one surface, cut where their materials differ.
		joint := spec.Material && seamable && len(srcs) > 1
		unwraps := make([]partUnwrap, len(srcs))
		if joint {
			jm, in, triOff := joinSeamParts(d, srcs, spec, seamTally)
			extra := seamTally.mark(jm, math3d.Mat4Identity(), in)
			u := unwrap(jm, math3d.Mat4Identity(), extra)
			for j := range srcs {
				lo, hi := triOff[j], triOff[j+1]
				unwraps[j] = partUnwrap{cornerUV: u.cornerUV[lo*3 : hi*3], triChart: u.triChart[lo:hi], quadRegions: u.quadRegions}
			}
		} else {
			for j, sp := range srcs {
				var extra map[[2]int]bool
				if spec.Explicit() && seamable {
					extra = seamTally.mark(sp.src, sp.wm, partSeamInputs(d, &d.Parts[sp.pi], spec, seamTally))
				}
				unwraps[j] = unwrap(sp.src, sp.wm, extra)
			}
		}

		jointCharts := map[int][]sceneuvpack.UvPackChart{}
		for j, sp := range srcs {
			pi, u := sp.pi, unwraps[j]
			p := &d.Parts[pi]
			outMesh, srcIdx, vertChart := sceneuvproject.ApplyProjectedUV(p.Mesh, u.cornerUV, u.triChart)
			p.Mesh = outMesh
			if srcIdx != nil {
				p.VertexColors = scenemesh.ExpandVec4(p.VertexColors, srcIdx, len(sp.src.Positions))
				if p.Skin != nil {
					p.Skin = scenemesh.ExpandSkin(p.Skin, srcIdx)
				}
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					expanded := sceneuvproject.ExpandMorphTargets(targets, srcIdx, len(sp.src.Positions))
					if err := d.SetMorphTargets(pi, expanded); err != nil {
						return sceneuvproject.UVProjectReport{}, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
					}
				}
			}

			partIdx := len(meshes)
			refs = append(refs, partRef{D: d, Pi: pi})
			meshes = append(meshes, &p.Mesh)
			if needsExplicitPack {
				for _, c := range sceneuvproject.BuildExplicitCharts(&p.Mesh, vertChart, partIdx) {
					id := vertChart[c.Verts[0]]
					if joint {
						jointCharts[id] = append(jointCharts[id], c)
						continue
					}
					allCharts = append(allCharts, orient(c, id < u.quadRegions))
				}
			} else if opts.Pack {
				worldPos = append(worldPos, sceneuvpack.UvPartWorldPos(d, p, wm, jms))
			}
		}
		if joint {
			ids := slices.Sorted(maps.Keys(jointCharts))
			for _, id := range ids {
				allCharts = append(allCharts, orient(sceneuvpack.JoinPartCharts(jointCharts[id]), id < unwraps[0].quadRegions))
			}
		}
	}
	if err := seamTally.err(); err != nil {
		return sceneuvproject.UVProjectReport{}, err
	}

	if len(meshes) == 0 {
		return sceneuvproject.UVProjectReport{}, errors.New("uv project: no visible mesh parts to project")
	}

	rep := sceneuvproject.UVProjectReport{Mode: mode, ABFFallbacks: abfFallbacks, SlimFallbacks: slimFallbacks, Quads: nQuads, SeamEdges: seamTally.edges}
	switch {
	case needsExplicitPack:
		opts.PackOpts.Nest = opts.PackOpts.Nest || mode == sceneuvproject.UVProjectSmart || mode == sceneuvproject.UVProjectSlim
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
