package sceneterraingen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenecurvefrommesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// MeshEdgeCurvePaths selects edges of every visible object in s and chains them into paths, the Convert Mesh to Curve step before sweeping.
func MeshEdgeCurvePaths(s *sceneclothedit1.Scene, opts scenescatter.MeshCurveOptions) (scenescatter.MeshCurveReport, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Edges))
	if mode == "" {
		mode = scenescatter.MeshCurveEdgesBoundary
	}
	if mode != scenescatter.MeshCurveEdgesBoundary && mode != scenescatter.MeshCurveEdgesSharp {
		return scenescatter.MeshCurveReport{}, fmt.Errorf("scene: unsupported mesh curve edges %q (want boundary or sharp)", opts.Edges)
	}
	angle := opts.SharpAngleDeg
	if math.IsNaN(angle) || angle < 0 || angle > 180 {
		return scenescatter.MeshCurveReport{}, fmt.Errorf("scene: sharp angle must be in [0, 180], got %v", angle)
	}
	rep := scenescatter.MeshCurveReport{Edges: mode, Paths: []scenescatter.MeshCurvePath{}}
	for _, wm := range sceneclothedit3.WorldMeshes(s) {
		edges := scenecurvefrommesh.SelectMeshCurveEdges(wm, mode, angle)
		rep.Selected += len(edges)
		chains, junctions := scenescatter.ChainMeshEdges(len(wm.Verts), edges)
		rep.Junctions += junctions
		for _, c := range chains {
			p := scenescatter.MeshCurvePath{Object: wm.Object, Closed: c.Closed, Vertices: len(c.Verts)}
			for _, v := range c.Verts {
				p.Points = append(p.Points, wm.Verts[v])
			}
			for i := 1; i < len(p.Points); i++ {
				p.ArcLength += scenecore1.CVecDist(p.Points[i-1], p.Points[i])
			}
			if p.Closed {
				p.ArcLength += scenecore1.CVecDist(p.Points[len(p.Points)-1], p.Points[0])
				rep.Closed++
			} else {
				rep.Open++
			}
			p.ArcLength = scenescatter.Round6(p.ArcLength)
			rep.Paths = append(rep.Paths, p)
		}
	}
	return rep, nil
}

// BuildCurvesFromMeshPaths sweeps spec along every path into one scene, one object per path named <spec.Name>_path<N>, with V running along each path's own arc length. The spec's points and closed flag come from each path.
func BuildCurvesFromMeshPaths(spec scenescatter.CurveMeshSpec, paths []scenescatter.MeshCurvePath) (*sceneclothedit1.Scene, scenescatter.CurveMeshStats, error) {
	if len(paths) == 0 {
		return nil, scenescatter.CurveMeshStats{}, fmt.Errorf("scene: no mesh edges to convert into curves")
	}
	if spec.Name == "" {
		spec.Name = "curve"
	}
	var out *sceneclothedit1.Scene
	var total scenescatter.CurveMeshStats
	for i, p := range scenescatter.MeshCurvePathSpecs(spec, paths) {
		sc, st, err := BuildCurveMesh(p)
		if err != nil {
			return nil, scenescatter.CurveMeshStats{}, fmt.Errorf("scene: mesh curve path %d: %w", i, err)
		}
		total.ControlPoints += st.ControlPoints
		total.SamplePoints += st.SamplePoints
		total.ArcLength += st.ArcLength
		total.Vertices += st.Vertices
		total.Triangles += st.Triangles
		total.Caps = total.Caps || st.Caps
		if i == 0 {
			out = sc
			total.Spline, total.Profile = st.Spline, st.Profile
			total.Closed, total.HasTangents, total.HasVertexColors = st.Closed, st.HasTangents, st.HasVertexColors
			continue
		}
		total.Closed = total.Closed && st.Closed
		total.HasTangents = total.HasTangents && st.HasTangents
		d := sc.Built.Drawables[0]
		if err := out.Built.Layers["main"].AddChild(d.Node); err != nil {
			return nil, scenescatter.CurveMeshStats{}, err
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = uint32(len(out.Built.Drawables) + 1)
		}
		out.Built.Drawables = append(out.Built.Drawables, d)
		out.Built.Objects[d.Object] = d.Node
		out.Built.Meshes = len(out.Built.Drawables)
	}
	total.ArcLength = scenescatter.Round6(total.ArcLength)
	out.Path = spec.Name + ".curve.glb"
	out.MaterialNames = map[uint32]string{1: scenescatter.CurveMaterialName(spec)}
	return out, total, nil
}
