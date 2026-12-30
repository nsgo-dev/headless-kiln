package scenemesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// RemeshDefaultResolution is the default voxel grid resolution along the longest axis.
	RemeshDefaultResolution = 64
	// RemeshMaxSmooth is the maximum number of Taubin smoothing iterations.
	RemeshMaxSmooth = scenesculpt.SculptMaxSmooth
)

// RemeshOptions configures Blender-style voxel and sharp SDF remeshing of a triangle mesh.
type RemeshOptions struct {
	// Name is the object name assigned to the remeshed scene (defaults to "remeshed").
	Name string
	// Resolution is the voxel count along the longest side of the input bounds
	// (SculptMinResolution..SculptMaxResolution, defaults to 64 when VoxelSize == 0).
	Resolution int
	// VoxelSize, when > 0, is the width of the voxels in metres, instead of using Resolution.
	VoxelSize float64
	// Sharp enables dual-contouring QEF crease and corner preservation with split
	// normals along sharp features.
	Sharp bool
	// Smooth is the number of Taubin volume-preserving smoothing iterations (0..50).
	Smooth int
	// TargetTriangles, when > 0, runs QEM decimation after extraction to hit this
	// triangle budget cleanly.
	TargetTriangles int
	// ProjectDetails transfers surface normals and (when present on the source)
	// vertex colours from the original mesh onto the remeshed topology via
	// TransferAttributes.
	ProjectDetails bool
	// UnwrapUV generates clean non-overlapping UV charts after remeshing.
	UnwrapUV bool
}

// RemeshReport summarizes before/after geometry, voxel sizing, watertightness
// and attribute re-projection results from RemeshBuilt.
type RemeshReport struct {
	BeforeVertices   int      `json:"beforeVertices"`
	BeforeTriangles  int      `json:"beforeTriangles"`
	Vertices         int      `json:"vertices"`
	Triangles        int      `json:"triangles"`
	Resolution       int      `json:"resolution"`
	VoxelSize        float64  `json:"voxelSize"`
	Sharp            bool     `json:"sharp"`
	FeatureVertices  int      `json:"featureVertices,omitempty"`
	Smooth           int      `json:"smooth,omitempty"`
	TargetTriangles  int      `json:"targetTriangles,omitempty"`
	Watertight       bool     `json:"watertight"`
	BoundaryEdges    int      `json:"boundaryEdges,omitempty"`
	NonManifoldEdges int      `json:"nonManifoldEdges,omitempty"`
	ProjectedAttrs   []string `json:"projectedAttrs,omitempty"`
	UVCharts         int      `json:"uvCharts,omitempty"`
	// Quads is how many quads the surface is made of; the mesh starts with them as pairs of triangles, as SolidOptions.Quads takes them, unless it was decimated or unwrapped.
	Quads  int            `json:"quads,omitempty"`
	Bounds scenecore4.Box `json:"bounds"`
}

// collectRemeshSource extracts world-space triangles, bounds, vertex count, dominant
// base material and whether any visible source part carries vertex colours.
func CollectRemeshSource(src *scenemodel.Built) (tris [][3][3]float64, lo, hi [3]float64, verts int, baseMat scenemodel.Material, hasColors bool) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	baseMat = scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1.0},
		Roughness: 0.5,
	}
	bestPartTris := -1

	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		flip := scenecore1.Mat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}
			verts += n
			if _, ok := ReadPartLinearColors(p, &m); ok {
				hasColors = true
			}

			wPos := make([][3]float64, n)
			for i, pos := range m.Positions {
				w := wm.TransformPoint(pos)
				v := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				wPos[i] = v
				for a := range 3 {
					lo[a] = min(lo[a], v[a])
					hi[a] = max(hi[a], v[a])
				}
			}

			partStart := len(tris)
			scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
				if flip {
					i1, i2 = i2, i1
				}
				tris = append(tris, [3][3]float64{wPos[i0], wPos[i1], wPos[i2]})
			})
			partTris := len(tris) - partStart
			if partTris > bestPartTris {
				bestPartTris = partTris
				baseMat = scenemodel.Material{
					BaseColor: p.Material.BaseColor,
					Roughness: p.Material.Roughness,
					Metallic:  p.Material.Metallic,
					Emissive:  p.Material.Emissive,
				}
			}
		}
	}
	return tris, lo, hi, verts, baseMat, hasColors
}

// windingNode stores the dipole summary of a surfaceBVH node for fast O(log T)
// generalized winding number evaluation (Barill et al., SIGGRAPH 2018).
type windingNode struct {
	centroid [3]float64
	areaVec  [3]float64
	radiusSq float64
	area     float64
}

type WindingBVH struct {
	bvh   *scenecore7.SurfaceBVH
	nodes []windingNode
}

// newWindingBVH builds a hierarchical dipole table aligned 1:1 with bvh.nodes.
func NewWindingBVH(bvh *scenecore7.SurfaceBVH) *WindingBVH {
	w := &WindingBVH{
		bvh:   bvh,
		nodes: make([]windingNode, len(bvh.Nodes)),
	}
	if len(bvh.Nodes) > 0 {
		w.BuildNode(0)
	}
	return w
}

func (w *WindingBVH) BuildNode(idx int32) float64 {
	n := &w.bvh.Nodes[idx]
	wn := &w.nodes[idx]

	var totalArea float64
	var weightedCentroid [3]float64

	if n.Left < 0 {
		for _, ti := range w.bvh.Order[n.Start : n.Start+n.Count] {
			t := &w.bvh.Tris[ti]
			e1, e2 := scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0])
			av := scenesculpt.Scale3(scenecore3.Cross3(e1, e2), 0.5)
			area := scenesculpt.Norm3(av)
			wn.areaVec = scenecore1.Add3(wn.areaVec, av)
			if area > 0 {
				tc := [3]float64{
					(t[0][0] + t[1][0] + t[2][0]) / 3,
					(t[0][1] + t[1][1] + t[2][1]) / 3,
					(t[0][2] + t[1][2] + t[2][2]) / 3,
				}
				weightedCentroid = scenecore1.Add3(weightedCentroid, scenesculpt.Scale3(tc, area))
				totalArea += area
			}
		}
	} else {
		la := w.BuildNode(n.Left)
		ra := w.BuildNode(n.Right)
		ln := &w.nodes[n.Left]
		rn := &w.nodes[n.Right]
		wn.areaVec = scenecore1.Add3(ln.areaVec, rn.areaVec)
		totalArea = la + ra
		weightedCentroid = scenecore1.Add3(scenesculpt.Scale3(ln.centroid, la), scenesculpt.Scale3(rn.centroid, ra))
	}

	if totalArea > 1e-18 {
		wn.centroid = scenesculpt.Scale3(weightedCentroid, 1.0/totalArea)
	} else {
		wn.centroid = [3]float64{
			0.5 * (n.Lo[0] + n.Hi[0]),
			0.5 * (n.Lo[1] + n.Hi[1]),
			0.5 * (n.Lo[2] + n.Hi[2]),
		}
	}

	var r2 float64
	for a := range 3 {
		d := max(wn.centroid[a]-n.Lo[a], n.Hi[a]-wn.centroid[a])
		r2 += d * d
	}
	wn.radiusSq = r2
	wn.area = totalArea
	return totalArea
}

// eval computes the generalized winding number of the surface about p using the
// BVH dipole approximation for far nodes and exact Van Oosterom-Strackee solid
// angles at near leaves.
func (w *WindingBVH) Eval(p [3]float64) float64 {
	if len(w.nodes) == 0 {
		return 0
	}
	const betaSq = 4.0 // beta = 2.0
	var sum float64
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		idx := stack[sp]
		n := &w.bvh.Nodes[idx]
		wn := &w.nodes[idx]
		diff := scenecore3.Sub3(wn.centroid, p)
		distSq := scenecore3.Dot3(diff, diff)
		if n.Left >= 0 && distSq > betaSq*wn.radiusSq && distSq > 1e-24 {
			sum += scenecore3.Dot3(diff, wn.areaVec) / (distSq * math.Sqrt(distSq))
			continue
		}
		if n.Left < 0 {
			for _, ti := range w.bvh.Order[n.Start : n.Start+n.Count] {
				t := &w.bvh.Tris[ti]
				a := scenecore3.Sub3(t[0], p)
				b := scenecore3.Sub3(t[1], p)
				c := scenecore3.Sub3(t[2], p)
				la, lb, lc := scenesculpt.Norm3(a), scenesculpt.Norm3(b), scenesculpt.Norm3(c)
				num := scenecore3.Dot3(a, scenecore3.Cross3(b, c))
				den := la*lb*lc + scenecore3.Dot3(a, b)*lc + scenecore3.Dot3(b, c)*la + scenecore3.Dot3(c, a)*lb
				sum += 2 * math.Atan2(num, den)
			}
			continue
		}
		stack[sp], stack[sp+1] = n.Right, n.Left
		sp += 2
	}
	return sum / (4 * math.Pi)
}

// EvalNear is Eval at p along with a bound on how much the winding number changes within r of p, which is infinite where a triangle may be that near: about a point D or more away from a surface of area A it changes by at most A/(2 pi D^3) per unit of distance.
func (w *WindingBVH) EvalNear(p [3]float64, r float64) (value, change float64) {
	value = w.Eval(p)
	if len(w.nodes) == 0 || r <= 0 {
		return value, 0
	}
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &w.bvh.Nodes[stack[sp]]
		wn := &w.nodes[stack[sp]]
		away := math.Sqrt(scenecore1.PointAABBDistSq(p, n.Lo, n.Hi))
		if d := away - r; d > 0 && (n.Left < 0 || away*away > wn.radiusSq) {
			change += wn.area * r / (2 * math.Pi * d * d * d)
			continue
		}
		if n.Left < 0 {
			return value, math.Inf(1)
		}
		stack[sp], stack[sp+1] = n.Right, n.Left
		sp += 2
	}
	return value, change
}

// countWeldedOpenEdges checks topological watertightness by welding vertices that
// share identical 3D positions (e.g. split crease normals or UV chart seams) before
// counting boundary and non-manifold edges.
func CountWeldedOpenEdges(m render3d.Mesh) (boundary, nonManifold int) {
	if len(m.Indices) < 3 {
		return 0, 0
	}
	posToID := make(map[[3]float32]uint32, len(m.Positions))
	remap := make([]uint32, len(m.Positions))
	var next uint32
	for i, p := range m.Positions {
		key := [3]float32{p.X, p.Y, p.Z}
		id, ok := posToID[key]
		if !ok {
			id = next
			posToID[key] = id
			next++
		}
		remap[i] = id
	}
	welded := make([]uint32, len(m.Indices))
	for i, idx := range m.Indices {
		welded[i] = remap[idx]
	}
	return scenesculpt.CountOpenEdges(welded)
}
