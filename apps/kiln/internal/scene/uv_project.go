package scene

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// UVProjectMode selects the UV projection or unwrapping algorithm used by ProjectBuiltUVs.
type UVProjectMode string

const (
	UVProjectSmart    UVProjectMode = "smart"
	UVProjectBox      UVProjectMode = "box"
	UVProjectCylinder UVProjectMode = "cylinder"
	UVProjectSphere   UVProjectMode = "sphere"
	UVProjectUnfold   UVProjectMode = "unfold"
	UVProjectLSCM     UVProjectMode = "lscm"
	// UVProjectABF unwraps like UVProjectLSCM but lays each chart out from angles solved by ABF++, Blender's default Angle Based method.
	UVProjectABF UVProjectMode = "abf"
	// UVProjectFollowQuads lays quad regions out on straight grids, Blender's Follow Active Quads.
	UVProjectFollowQuads UVProjectMode = "follow-quads"
)

const (
	// DefaultSmartAngleLimit is the default face angle threshold in degrees for Smart UV Project (matching Blender's 66 deg).
	DefaultSmartAngleLimit = 66.0
	// DefaultProjectAxis is the default symmetry axis for cylindrical and spherical UV projections.
	DefaultProjectAxis = "y"
)

// UVProjectOptions configures ProjectBuiltUVs.
type UVProjectOptions struct {
	Mode       UVProjectMode
	AngleLimit float64       // degrees for smart/lscm mode (default 66, must be in (0, 90))
	Seams      UVSeamMode    // "auto" (default), "sharp", or "symmetry" for lscm mode
	Axis       string        // "x", "y" (default), or "z" for cylinder/sphere
	Pack       bool          // pack islands after projection (always applied for smart, box, unfold, lscm, abf, follow-quads; optional for cylinder/sphere)
	PackOpts   UVPackOptions // Size, Margin, TexelDensity, NoRotate
	// EdgeLength spaces follow-quads grids (default UVEdgeLengthAverage).
	EdgeLength UVEdgeLengthMode
	// PairQuads joins triangles into the quads follow-quads lays out; that mode requires it.
	PairQuads UVQuadPairer
}

// UVProjectReport summarizes what ProjectBuiltUVs generated.
type UVProjectReport struct {
	Mode         UVProjectMode `json:"mode"`
	Charts       int           `json:"charts"`
	Coverage     float64       `json:"coverage"`
	TexelDensity float64       `json:"texelDensity,omitempty"`
	// ABFFallbacks counts the abf charts laid out with plain LSCM because ABF did not converge.
	ABFFallbacks int `json:"abfFallbacks,omitempty"`
	// Quads counts the quads follow-quads laid out on grids.
	Quads int `json:"quads,omitempty"`
}

// ProjectBuiltUVs generates UVs for visible drawables in b (or objectID and its descendants when non-empty) using opts.Mode, packs them when required or requested, expands per-vertex data across seams, and regenerates glTF tangents.
func ProjectBuiltUVs(b *scenemodel.Built, objectID string, opts UVProjectOptions) (UVProjectReport, error) {
	if b == nil {
		return UVProjectReport{}, errors.New("uv project: nil built scene")
	}
	mode := UVProjectMode(strings.ToLower(strings.TrimSpace(string(opts.Mode))))
	switch mode {
	case UVProjectSmart, UVProjectBox, UVProjectCylinder, UVProjectSphere, UVProjectUnfold, UVProjectLSCM, UVProjectABF, UVProjectFollowQuads:
	default:
		return UVProjectReport{}, fmt.Errorf("unknown UV projection mode %q (want smart, box, cylinder, sphere, unfold, lscm, abf or follow-quads)", opts.Mode)
	}
	edgeLength, err := validEdgeLengthMode(UVEdgeLengthMode(strings.ToLower(strings.TrimSpace(string(opts.EdgeLength)))))
	if err != nil {
		return UVProjectReport{}, err
	}
	if mode == UVProjectFollowQuads && opts.PairQuads == nil {
		return UVProjectReport{}, errors.New("uv project: follow-quads needs a quad pairer")
	}
	seams := UVSeamMode(strings.ToLower(strings.TrimSpace(string(opts.Seams))))
	if seams == "" {
		seams = UVSeamAuto
	}
	switch seams {
	case UVSeamAuto, UVSeamSharp, UVSeamSymmetry:
	default:
		return UVProjectReport{}, fmt.Errorf("unknown UV seam mode %q (want auto, sharp or symmetry)", opts.Seams)
	}
	angleLimit := opts.AngleLimit
	if angleLimit == 0 {
		angleLimit = DefaultSmartAngleLimit
	}
	if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit <= 0 || angleLimit >= 90 {
		return UVProjectReport{}, fmt.Errorf("angle-limit must be in (0, 90) degrees, got %v", angleLimit)
	}
	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = DefaultProjectAxis
	}
	if axis != "x" && axis != "y" && axis != "z" {
		return UVProjectReport{}, fmt.Errorf("axis must be x, y or z, got %q", opts.Axis)
	}

	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVProjectReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	type partRef struct {
		d  *scenemodel.Drawable
		pi int
	}
	var (
		refs      []partRef
		meshes    []*render3d.Mesh
		allCharts []uvPackChart
		worldPos  [][][3]float64
	)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	needsExplicitPack := mode == UVProjectSmart || mode == UVProjectBox || mode == UVProjectUnfold || mode == UVProjectLSCM || mode == UVProjectABF || mode == UVProjectFollowQuads
	var abfFallbacks, nQuads int

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !isDescendantOrSelf(d.Node, root) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			src, srcWM := p.Mesh, wm
			if partSkinned(d, p) {
				srcWM = math3d.Mat4Identity()
				if !d.Skin.WorldSpace {
					jm, ok := jms[d.Skin]
					if !ok {
						jm = skinRestJointMatrices(d.Skin)
						jms[d.Skin] = jm
					}
					src = cloneMesh(p.Mesh)
					for v, pos := range src.Positions {
						src.Positions[v] = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
					}
				}
			}

			var (
				cornerUV    [][2]float64
				triChart    []int
				quadRegions int
			)
			switch mode {
			case UVProjectSmart:
				cornerUV, triChart = smartProjectCharts(src, srcWM, angleLimit)
			case UVProjectBox:
				cornerUV, triChart = boxProjectCharts(src, srcWM)
			case UVProjectUnfold:
				cornerUV, triChart = unfoldProjectCharts(src, srcWM)
			case UVProjectLSCM:
				cornerUV, triChart = lscmProjectCharts(src, srcWM, angleLimit, seams)
			case UVProjectABF:
				var fb int
				cornerUV, triChart, fb = unwrapProjectCharts(src, srcWM, angleLimit, seams, true)
				abfFallbacks += fb
			case UVProjectFollowQuads:
				var nq int
				cornerUV, triChart, quadRegions, nq = followQuadsProjectCharts(src, srcWM, edgeLength, angleLimit, seams, opts.PairQuads)
				nQuads += nq
			case UVProjectCylinder:
				cornerUV = cylinderProjectUV(src, srcWM, axis)
			case UVProjectSphere:
				cornerUV = sphereProjectUV(src, srcWM, axis)
			}

			outMesh, srcIdx, vertChart := applyProjectedUV(p.Mesh, cornerUV, triChart)
			p.Mesh = outMesh
			if srcIdx != nil {
				p.VertexColors = expandVec4(p.VertexColors, srcIdx, len(src.Positions))
				if p.Skin != nil {
					p.Skin = expandSkin(p.Skin, srcIdx)
				}
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					expanded := expandMorphTargets(targets, srcIdx, len(src.Positions))
					if err := d.SetMorphTargets(pi, expanded); err != nil {
						return UVProjectReport{}, fmt.Errorf("%s part %d morph targets: %w", d.Object, pi, err)
					}
				}
			}

			partIdx := len(meshes)
			refs = append(refs, partRef{d: d, pi: pi})
			meshes = append(meshes, &p.Mesh)
			if needsExplicitPack {
				partCharts := buildExplicitCharts(&p.Mesh, vertChart, partIdx)
				if mode == UVProjectFollowQuads {
					// Quad grids keep their axis-aligned orientation; only the LSCM charts of leftover triangles turn to their smallest rectangle.
					for ci := range partCharts {
						c := &partCharts[ci]
						if opts.PackOpts.NoRotate || vertChart[c.verts[0]] < quadRegions {
							c.pts, c.w, c.h = translateToOrigin(c.pts)
						} else {
							c.pts, c.w, c.h = orientMinRect(c.pts)
						}
					}
				}
				allCharts = append(allCharts, partCharts...)
			} else if opts.Pack {
				worldPos = append(worldPos, uvPartWorldPos(d, p, wm, jms))
			}
		}
	}

	if len(meshes) == 0 {
		return UVProjectReport{}, errors.New("uv project: no visible mesh parts to project")
	}

	rep := UVProjectReport{Mode: mode, ABFFallbacks: abfFallbacks, Quads: nQuads}
	switch {
	case needsExplicitPack:
		packRep, err := packExplicitCharts(meshes, allCharts, opts.PackOpts, mode != UVProjectFollowQuads)
		if err != nil {
			return UVProjectReport{}, err
		}
		rep.Charts = packRep.Charts
		rep.Coverage = packRep.Coverage
		rep.TexelDensity = packRep.TexelDensity
	case opts.Pack:
		packRep, err := PackUVCharts(meshes, worldPos, opts.PackOpts)
		if err != nil {
			return UVProjectReport{}, err
		}
		rep.Charts = packRep.Charts
		rep.Coverage = packRep.Coverage
		rep.TexelDensity = packRep.TexelDensity
	default:
		rep.Charts = len(meshes)
		var cov float64
		for _, m := range meshes {
			cov += uvCoverage(*m)
		}
		rep.Coverage = round4Topo(min(cov, 1.0))
	}

	for _, ref := range refs {
		if err := regeneratePartTangents(&ref.d.Parts[ref.pi].Mesh); err != nil {
			return UVProjectReport{}, fmt.Errorf("%s part %d tangents: %w", ref.d.Object, ref.pi, err)
		}
	}
	return rep, nil
}

// smartProjectCharts clusters triangles by angleLimitDeg into connected charts and projects each chart onto its area-weighted average normal plane in world metres.
func smartProjectCharts(m render3d.Mesh, world math3d.Mat4, angleLimitDeg float64) ([][2]float64, []int) {
	pos, tri, normals, areas, edges := extractWeldedMesh(m, world)
	triCount := len(tri)
	if triCount == 0 {
		return nil, nil
	}

	order := make([]int, triCount)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if c := cmp.Compare(areas[b], areas[a]); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})

	cosLimit := math.Cos(angleLimitDeg * math.Pi / 180.0)
	triChart := make([]int, triCount)
	for i := range triChart {
		triChart[i] = -1
	}
	var chartTris [][]int
	var chartNormals [][3]float64

	queue := make([]int, 0, triCount)
	for _, seed := range order {
		if triChart[seed] >= 0 {
			continue
		}
		ci := len(chartTris)
		triChart[seed] = ci
		tris := []int{seed}
		w0 := max(areas[seed], 1e-12)
		sumN := uvScale3(normals[seed], w0)
		avgN := uvNorm3(sumN, [3]float64{0, 1, 0})

		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for k := range 3 {
				a, b := tri[cur][k], tri[cur][(k+1)%3]
				e := [2]int{min(a, b), max(a, b)}
				for _, nb := range edges[e] {
					if nb == cur || triChart[nb] >= 0 {
						continue
					}
					if areas[nb] > 1e-18 {
						if uvDot3(normals[nb], avgN) < cosLimit || uvDot3(normals[nb], normals[cur]) < cosLimit {
							continue
						}
					}
					triChart[nb] = ci
					tris = append(tris, nb)
					queue = append(queue, nb)
					if areas[nb] > 1e-18 {
						sumN = uvAdd3(sumN, uvScale3(normals[nb], areas[nb]))
						avgN = uvNorm3(sumN, avgN)
					}
				}
			}
		}
		chartTris = append(chartTris, tris)
		chartNormals = append(chartNormals, avgN)
	}

	cornerUV := make([][2]float64, triCount*3)
	indexed := len(m.Indices) >= 3
	for ci, tris := range chartTris {
		n := chartNormals[ci]
		uAxis, vAxis := chartBasis(n)
		for _, t := range tris {
			for k := range 3 {
				vi := t*3 + k
				if indexed {
					vi = int(m.Indices[vi])
				}
				var p [3]float64
				if vi < len(pos) {
					p = pos[vi]
				}
				// Project with V pointing down (-vAxis) so faces read unmirrored in glTF UV space.
				cornerUV[t*3+k] = [2]float64{uvDot3(p, uAxis), -uvDot3(p, vAxis)}
			}
		}
	}
	return cornerUV, triChart
}

// boxProjectCharts projects every triangle onto its dominant axis plane (via boxProject) and splits each plane into connected face islands.
func boxProjectCharts(m render3d.Mesh, world math3d.Mat4) ([][2]float64, []int) {
	cornerUV, planes := boxProject(m, world)
	triCount := len(planes)
	if triCount == 0 {
		return nil, nil
	}
	_, tri, _, _, edges := extractWeldedMesh(m, world)
	triChart := make([]int, triCount)
	for i := range triChart {
		triChart[i] = -1
	}
	nextChart := 0
	queue := make([]int, 0, triCount)
	for seed := range triCount {
		if triChart[seed] >= 0 {
			continue
		}
		ci := nextChart
		nextChart++
		pl := planes[seed]
		triChart[seed] = ci
		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for k := range 3 {
				a, b := tri[cur][k], tri[cur][(k+1)%3]
				e := [2]int{min(a, b), max(a, b)}
				for _, nb := range edges[e] {
					if nb == cur || triChart[nb] >= 0 || planes[nb] != pl {
						continue
					}
					triChart[nb] = ci
					queue = append(queue, nb)
				}
			}
		}
	}
	return cornerUV, triChart
}

// unfoldProjectCharts uses the crease-aware unfoldUnwrapper to flatten developable regions into undistorted charts in world metres.
func unfoldProjectCharts(m render3d.Mesh, world math3d.Mat4) ([][2]float64, []int) {
	u := newUnfoldUnwrapper(m, world)
	triCount := len(u.flat.Positions) / 3
	if triCount == 0 {
		return nil, nil
	}
	cornerUV := make([][2]float64, triCount*3)
	triChart := make([]int, triCount)
	planeID := make(map[int64]int)
	for t := range triCount {
		p0 := u.flat.Positions[t*3]
		// Each unfolded chart piece sits on its own distinct Y plane in u.flat.
		key := int64(math.Round(float64(p0.Y) * 1e5))
		ci, ok := planeID[key]
		if !ok {
			ci = len(planeID)
			planeID[key] = ci
		}
		triChart[t] = ci
		for k := range 3 {
			p := u.flat.Positions[t*3+k]
			cornerUV[t*3+k] = [2]float64{float64(p.X), float64(p.Z)}
		}
	}
	return cornerUV, triChart
}

// cylinderProjectUV computes cylindrical UV coordinates around axis ("x", "y" or "z") with pole and u=0/1 seam handling.
func cylinderProjectUV(m render3d.Mesh, world math3d.Mat4, axis string) [][2]float64 {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	if triCount == 0 {
		return nil
	}
	wpos := make([][3]float64, len(m.Positions))
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, p := range m.Positions {
		w := world.TransformPoint(p)
		v := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
		wpos[i] = v
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], v[a]), max(hi[a], v[a])
		}
	}
	center := [3]float64{(lo[0] + hi[0]) * 0.5, (lo[1] + hi[1]) * 0.5, (lo[2] + hi[2]) * 0.5}
	axIdx := axisIndex(axis)
	hMin, hMax := lo[axIdx], hi[axIdx]
	hSpan := hMax - hMin
	diag := math.Hypot(math.Hypot(hi[0]-lo[0], hi[1]-lo[1]), hi[2]-lo[2])
	poleEps := max(diag*1e-7, 1e-9)

	cornerUV := make([][2]float64, triCount*3)
	minU, maxU := math.Inf(1), math.Inf(-1)
	for t := range triCount {
		var u, v [3]float64
		var isPole [3]bool
		for k := range 3 {
			vi := t*3 + k
			if indexed {
				vi = int(m.Indices[vi])
			}
			var p [3]float64
			if vi < len(wpos) {
				p = wpos[vi]
			}
			a, b, h := axisCoords(p, center, axis)
			if math.Hypot(a, b) < poleEps {
				isPole[k] = true
				u[k] = 0.5
			} else {
				u[k] = 0.5 + math.Atan2(b, a)/(2*math.Pi)
			}
			if hSpan > 1e-12 {
				v[k] = uvClamp01((hMax - h) / hSpan)
			} else {
				v[k] = 0.5
			}
		}
		unwrapTriSeamAndPoles(&u, isPole)
		for k := range 3 {
			cornerUV[t*3+k] = [2]float64{u[k], v[k]}
			minU, maxU = min(minU, u[k]), max(maxU, u[k])
		}
	}
	normalizeSeamU(cornerUV, minU, maxU)
	return cornerUV
}

// sphereProjectUV computes equirectangular spherical UV coordinates around axis ("x", "y" or "z") with pole and u=0/1 seam handling.
func sphereProjectUV(m render3d.Mesh, world math3d.Mat4, axis string) [][2]float64 {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	if triCount == 0 {
		return nil
	}
	wpos := make([][3]float64, len(m.Positions))
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, p := range m.Positions {
		w := world.TransformPoint(p)
		v := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
		wpos[i] = v
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], v[a]), max(hi[a], v[a])
		}
	}
	center := [3]float64{(lo[0] + hi[0]) * 0.5, (lo[1] + hi[1]) * 0.5, (lo[2] + hi[2]) * 0.5}
	diag := math.Hypot(math.Hypot(hi[0]-lo[0], hi[1]-lo[1]), hi[2]-lo[2])
	poleEps := max(diag*1e-7, 1e-9)

	cornerUV := make([][2]float64, triCount*3)
	minU, maxU := math.Inf(1), math.Inf(-1)
	for t := range triCount {
		var u, v [3]float64
		var isPole [3]bool
		for k := range 3 {
			vi := t*3 + k
			if indexed {
				vi = int(m.Indices[vi])
			}
			var p [3]float64
			if vi < len(wpos) {
				p = wpos[vi]
			}
			a, b, hAbs := axisCoords(p, center, axis)
			h := hAbs - center[axisIndex(axis)]
			r := math.Sqrt(a*a + b*b + h*h)
			if math.Hypot(a, b) < poleEps {
				isPole[k] = true
				u[k] = 0.5
			} else {
				u[k] = 0.5 + math.Atan2(b, a)/(2*math.Pi)
			}
			if r > 1e-12 {
				v[k] = math.Acos(max(-1.0, min(1.0, h/r))) / math.Pi
			} else {
				v[k] = 0.5
			}
		}
		unwrapTriSeamAndPoles(&u, isPole)
		for k := range 3 {
			cornerUV[t*3+k] = [2]float64{u[k], v[k]}
			minU, maxU = min(minU, u[k]), max(maxU, u[k])
		}
	}
	normalizeSeamU(cornerUV, minU, maxU)
	return cornerUV
}

func axisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "z":
		return 2
	default:
		return 1
	}
}

func axisCoords(p, center [3]float64, axis string) (a, b, h float64) {
	switch axis {
	case "x":
		return p[1] - center[1], p[2] - center[2], p[0]
	case "z":
		return p[0] - center[0], p[1] - center[1], p[2]
	default:
		return p[0] - center[0], p[2] - center[2], p[1]
	}
}

func unwrapTriSeamAndPoles(u *[3]float64, isPole [3]bool) {
	var idx [3]int
	nonPole := 0
	for k := range 3 {
		if !isPole[k] {
			idx[nonPole] = k
			nonPole++
		}
	}
	if nonPole == 2 {
		i0, i1 := idx[0], idx[1]
		if u[i0] > u[i1] {
			i0, i1 = i1, i0
		}
		if u[i1]-u[i0] > 0.5 {
			u[i0] += 1.0
		}
	} else if nonPole == 3 {
		// Sort indices by u ascending and cut at the largest circular gap so the triangle always takes the minimum-span arc on [0, 1).
		if u[idx[0]] > u[idx[1]] {
			idx[0], idx[1] = idx[1], idx[0]
		}
		if u[idx[1]] > u[idx[2]] {
			idx[1], idx[2] = idx[2], idx[1]
		}
		if u[idx[0]] > u[idx[1]] {
			idx[0], idx[1] = idx[1], idx[0]
		}
		g0 := u[idx[1]] - u[idx[0]]
		g1 := u[idx[2]] - u[idx[1]]
		g2 := (u[idx[0]] + 1.0) - u[idx[2]]
		if g0 > g2 && g0 >= g1 {
			u[idx[0]] += 1.0
		} else if g1 > g2 && g1 > g0 {
			u[idx[0]] += 1.0
			u[idx[1]] += 1.0
		}
	}
	if nonPole > 0 && nonPole < 3 {
		sum := 0.0
		for j := range nonPole {
			sum += u[idx[j]]
		}
		avg := sum / float64(nonPole)
		for k := range 3 {
			if isPole[k] {
				u[k] = avg
			}
		}
	}
}

func normalizeSeamU(cornerUV [][2]float64, minU, maxU float64) {
	if len(cornerUV) == 0 || (minU >= -1e-6 && maxU <= 1.0+1e-6) {
		return
	}
	span := maxU - minU
	if span <= 1e-12 {
		return
	}
	for i := range cornerUV {
		cornerUV[i][0] = uvClamp01((cornerUV[i][0] - minU) / span)
	}
}

func extractWeldedMesh(m render3d.Mesh, world math3d.Mat4) (pos [][3]float64, tri [][3]int, normals [][3]float64, areas []float64, edges map[[2]int][]int) {
	if world == (math3d.Mat4{}) {
		world = math3d.Mat4Identity()
	}
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	pos = make([][3]float64, len(m.Positions))
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, p := range m.Positions {
		w := world.TransformPoint(p)
		v := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
		pos[i] = v
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], v[a]), max(hi[a], v[a])
		}
	}
	diag := norm3(sub3(hi, lo))
	q := max(diag*1e-7, 1e-12)
	type qkey [3]int64
	ids := make(map[qkey]int, len(pos))
	weld := make([]int, len(pos))
	for i, p := range pos {
		k := qkey{int64(math.Round(p[0] / q)), int64(math.Round(p[1] / q)), int64(math.Round(p[2] / q))}
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		weld[i] = id
	}
	wpos := make([][3]float64, len(ids))
	for i, id := range weld {
		wpos[id] = pos[i]
	}

	tri = make([][3]int, triCount)
	normals = make([][3]float64, triCount)
	areas = make([]float64, triCount)
	edges = make(map[[2]int][]int, triCount*3)
	for t := range triCount {
		for k := range 3 {
			vi := t*3 + k
			if indexed {
				vi = int(m.Indices[vi])
			}
			if vi < len(weld) {
				tri[t][k] = weld[vi]
			}
		}
		a, b, c := wpos[tri[t][0]], wpos[tri[t][1]], wpos[tri[t][2]]
		n := cross3(sub3(b, a), sub3(c, a))
		l := norm3(n)
		areas[t] = 0.5 * l
		if l > 1e-18 {
			normals[t] = uvScale3(n, 1/l)
		}
		for k := range 3 {
			i, j := tri[t][k], tri[t][(k+1)%3]
			e := [2]int{min(i, j), max(i, j)}
			edges[e] = append(edges[e], t)
		}
	}
	return pos, tri, normals, areas, edges
}

func chartBasis(n [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	u = uvNorm3(cross3(ref, n), [3]float64{1, 0, 0})
	v = uvNorm3(cross3(n, u), [3]float64{0, 1, 0})
	return u, v
}

func applyProjectedUV(m render3d.Mesh, cornerUV [][2]float64, triChart []int) (out render3d.Mesh, srcIdx []int, vertChart []int) {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	nVerts := triCount * 3
	out = render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, nVerts),
		UVs:       make([]math3d.Vec2, 0, nVerts),
		UV2s:      make([]math3d.Vec2, 0, nVerts),
		Indices:   make([]uint32, 0, nVerts),
	}
	srcIdx = make([]int, 0, nVerts)
	vertChart = make([]int, 0, nVerts)
	hasNorm := len(m.Normals) == len(m.Positions)
	if hasNorm {
		out.Normals = make([]math3d.Vec3, 0, nVerts)
	}
	hasColor := len(m.Colors) == len(m.Positions) && len(m.Colors) > 0
	if hasColor {
		out.Colors = make([]core.Color, 0, nVerts)
	}
	type cornerKey struct {
		src   int
		chart int
		uv    math3d.Vec2
	}
	welded := make(map[cornerKey]uint32, len(m.Positions))
	for ti := range triCount {
		ci := 0
		if ti < len(triChart) {
			ci = triChart[ti]
		}
		for k := range 3 {
			corner := ti*3 + k
			src := corner
			if indexed {
				src = int(m.Indices[corner])
			}
			if src >= len(m.Positions) {
				continue
			}
			var uv math3d.Vec2
			if corner < len(cornerUV) {
				uv = math3d.Vec2{X: float32(cornerUV[corner][0]), Y: float32(cornerUV[corner][1])}
			}
			if indexed && hasNorm {
				key := cornerKey{src: src, chart: ci, uv: uv}
				if vi, ok := welded[key]; ok {
					out.Indices = append(out.Indices, vi)
					continue
				}
				welded[key] = uint32(len(out.Positions))
			}
			srcIdx = append(srcIdx, src)
			vertChart = append(vertChart, ci)
			out.Positions = append(out.Positions, m.Positions[src])
			if hasNorm {
				out.Normals = append(out.Normals, m.Normals[src])
			}
			if hasColor {
				out.Colors = append(out.Colors, m.Colors[src])
			}
			out.UVs = append(out.UVs, uv)
			out.UV2s = append(out.UV2s, uv)
			out.Indices = append(out.Indices, uint32(len(out.Positions)-1))
		}
	}
	if !hasNorm {
		out.Normals = make([]math3d.Vec3, len(out.Positions))
		for i := 0; i+2 < len(out.Positions); i += 3 {
			n := out.Positions[i+1].Sub(out.Positions[i]).Cross(out.Positions[i+2].Sub(out.Positions[i]))
			if n.LenSq() > 1e-12 {
				n = n.Norm()
			} else {
				n = math3d.Vec3{Y: 1}
			}
			out.Normals[i], out.Normals[i+1], out.Normals[i+2] = n, n, n
		}
	}
	return out, srcIdx, vertChart
}

// buildExplicitCharts constructs uvPackChart entries from m's pre-pack UVs (in world metres) and per-vertex chart IDs.
func buildExplicitCharts(m *render3d.Mesh, vertChart []int, part int) []uvPackChart {
	index := make(map[int]int)
	var charts []uvPackChart
	for v, ci := range vertChart {
		idx, ok := index[ci]
		if !ok {
			idx = len(charts)
			index[ci] = idx
			charts = append(charts, uvPackChart{part: part})
		}
		charts[idx].verts = append(charts[idx].verts, v)
		charts[idx].pts = append(charts[idx].pts, [2]float64{float64(m.UVs[v].X), float64(m.UVs[v].Y)})
	}
	nt := len(m.Indices) / 3
	for t := range nt {
		a, b, c := int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		if a >= len(vertChart) || b >= len(vertChart) || c >= len(vertChart) {
			continue
		}
		idx := index[vertChart[a]]
		ua, ub, uc := m.UVs[a], m.UVs[b], m.UVs[c]
		charts[idx].area += 0.5 * math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X)))
	}
	return charts
}

func expandMorphTargets(targets []scenemodel.MorphTarget, srcIdx []int, srcVertCount int) []scenemodel.MorphTarget {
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

func uvDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func uvAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func uvScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func uvNorm3(a, fallback [3]float64) [3]float64 {
	l := norm3(a)
	if l <= 1e-18 {
		return fallback
	}
	return uvScale3(a, 1/l)
}
