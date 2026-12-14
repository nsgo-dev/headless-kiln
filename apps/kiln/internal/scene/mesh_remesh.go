package scene

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// RemeshDefaultResolution is the default voxel grid resolution along the longest axis.
	RemeshDefaultResolution = 64
	// RemeshMaxSmooth is the maximum number of Taubin smoothing iterations.
	RemeshMaxSmooth = sculptMaxSmooth
)

// RemeshOptions configures Blender-style voxel and sharp SDF remeshing of a triangle mesh.
type RemeshOptions struct {
	// Name is the object name assigned to the remeshed scene (defaults to "remeshed").
	Name string
	// Resolution is the voxel count along the longest side of the input bounds
	// (SculptMinResolution..SculptMaxResolution, defaults to 64 when VoxelSize == 0).
	Resolution int
	// VoxelSize, when > 0, sizes the voxel grid to this target cell size in metres
	// instead of using Resolution (the derived resolution is clamped to
	// SculptMinResolution..SculptMaxResolution).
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
	Bounds           Box      `json:"bounds"`
}

// RemeshBuilt converts any visible triangle mesh in src into a clean, watertight,
// uniform-density surface by evaluating its signed distance field (exact BVH
// distance signed by a hierarchical generalized winding number) onto a sparse
// voxel grid and extracting it with Kiln's Surface Nets / sharp dual-contouring
// polygonizer. Optional Taubin smoothing, QEM target-triangle decimation, UV
// unwrapping and attribute re-projection run on the extracted mesh.
func RemeshBuilt(src *scenemodel.Built, opts RemeshOptions) (*Scene, RemeshReport, error) {
	if src == nil {
		return nil, RemeshReport{}, errors.New("remesh: nil source scene")
	}
	if math.IsNaN(opts.VoxelSize) || math.IsInf(opts.VoxelSize, 0) || opts.VoxelSize < 0 {
		return nil, RemeshReport{}, fmt.Errorf("remesh: voxel-size must be non-negative, got %v", opts.VoxelSize)
	}
	if opts.Smooth < 0 || opts.Smooth > RemeshMaxSmooth {
		return nil, RemeshReport{}, fmt.Errorf("remesh: smooth must be between 0 and %d, got %d", RemeshMaxSmooth, opts.Smooth)
	}
	if opts.TargetTriangles < 0 {
		return nil, RemeshReport{}, fmt.Errorf("remesh: target-tris must be non-negative, got %d", opts.TargetTriangles)
	}

	tris, lo, hi, beforeVerts, baseMat, hasColors := collectRemeshSource(src)
	if len(tris) == 0 {
		return nil, RemeshReport{}, errors.New("remesh: input mesh has no visible triangles")
	}

	span := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	maxSpan := max(span[0], max(span[1], span[2]))
	if maxSpan <= 1e-9 {
		return nil, RemeshReport{}, errors.New("remesh: input mesh has zero-sized bounds")
	}

	res := opts.Resolution
	if opts.VoxelSize > 0 {
		// sculptPadVoxel adds 2.5 exterior voxels on each side so voxel = span / (res - 5).
		derived := int(math.Round(maxSpan/opts.VoxelSize)) + 5
		res = max(SculptMinResolution, min(SculptMaxResolution, derived))
	} else {
		if res == 0 {
			res = RemeshDefaultResolution
		}
		if res < SculptMinResolution || res > SculptMaxResolution {
			return nil, RemeshReport{}, fmt.Errorf("remesh: resolution must be between %d and %d, got %d", SculptMinResolution, SculptMaxResolution, res)
		}
	}

	bvh := newSurfaceBVH(tris)
	wn := newWindingBVH(bvh)
	sdf := func(x, y, z float64) float64 {
		p := [3]float64{x, y, z}
		_, dist := bvh.closest(p, nil)
		if math.Abs(wn.eval(p)) >= 0.5 {
			return -dist
		}
		return dist
	}

	var pos, size [3]float64
	for c := range 3 {
		pos[c] = 0.5 * (lo[c] + hi[c])
		size[c] = max(hi[c]-lo[c], 1e-6)
	}
	k := 0.0
	doc := &SculptDoc{
		Version:    1,
		Resolution: res,
		Primitives: []SculptPrimitive{{
			Shape: "box",
			Pos:   pos,
			Size:  size,
			K:     &k,
			Sharp: opts.Sharp,
		}},
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		return nil, RemeshReport{}, fmt.Errorf("remesh: compile grid: %w", err)
	}
	f.prims[0].sdf = sdf

	mesh, _, ext, err := f.PolygonizeStats()
	if err != nil {
		return nil, RemeshReport{}, fmt.Errorf("remesh: polygonize: %w", err)
	}

	if opts.Smooth > 0 {
		mesh = taubinSmoothMesh(mesh, opts.Smooth, opts.Sharp)
	}

	name := opts.Name
	if name == "" {
		name = "remeshed"
	}
	sc := WrapSculptAsScene(name, []scenemodel.Part{{
		Mesh:     mesh,
		Material: baseMat,
	}})
	sc.Path = name + ".glb"

	if opts.TargetTriangles > 0 && len(mesh.Indices)/3 > opts.TargetTriangles {
		if _, err := ApplyMeshModifiers(sc.Built, MeshProcessOptions{
			TargetTriangles: opts.TargetTriangles,
		}); err != nil {
			return nil, RemeshReport{}, fmt.Errorf("remesh: decimate: %w", err)
		}
	}

	uvCharts := 0
	if opts.UnwrapUV {
		mrep, err := ApplyMeshModifiers(sc.Built, MeshProcessOptions{
			UnwrapUV: true,
		})
		if err != nil {
			return nil, RemeshReport{}, fmt.Errorf("remesh: unwrap uv: %w", err)
		}
		uvCharts = mrep.UVCharts
	}

	var projectedAttrs []string
	if opts.ProjectDetails {
		attrs := []TransferAttr{TransferNormals}
		if hasColors {
			attrs = append(attrs, TransferColors)
		}
		trep, err := TransferAttributes(sc.Built, src, TransferOptions{
			Attrs: attrs,
			Mix:   1.0,
		})
		if err != nil {
			return nil, RemeshReport{}, fmt.Errorf("remesh: project details: %w", err)
		}
		projectedAttrs = trep.Attrs
	}

	finalMesh := sc.Built.Drawables[0].Parts[0].Mesh
	boundary, nonManifold := countWeldedOpenEdges(finalMesh)
	bb := finalMesh.Bounds()

	report := RemeshReport{
		BeforeVertices:   beforeVerts,
		BeforeTriangles:  len(tris),
		Vertices:         len(finalMesh.Positions),
		Triangles:        len(finalMesh.Indices) / 3,
		Resolution:       res,
		VoxelSize:        f.voxel,
		Sharp:            opts.Sharp,
		FeatureVertices:  ext.FeatureVertices,
		Smooth:           opts.Smooth,
		TargetTriangles:  opts.TargetTriangles,
		Watertight:       boundary == 0 && nonManifold == 0,
		BoundaryEdges:    boundary,
		NonManifoldEdges: nonManifold,
		ProjectedAttrs:   projectedAttrs,
		UVCharts:         uvCharts,
		Bounds: Box{
			Min: Vec{float64(bb.Min.X), float64(bb.Min.Y), float64(bb.Min.Z)},
			Max: Vec{float64(bb.Max.X), float64(bb.Max.Y), float64(bb.Max.Z)},
		},
	}
	return sc, report, nil
}

// collectRemeshSource extracts world-space triangles, bounds, vertex count, dominant
// base material and whether any visible source part carries vertex colours.
func collectRemeshSource(src *scenemodel.Built) (tris [][3][3]float64, lo, hi [3]float64, verts int, baseMat scenemodel.Material, hasColors bool) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	baseMat = scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1.0},
		Roughness: 0.5,
	}
	bestPartTris := -1

	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		flip := mat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}
			verts += n
			if _, ok := readPartLinearColors(p, &m); ok {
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
			forEachTriangle(m, func(i0, i1, i2 int) {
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
}

type windingBVH struct {
	bvh   *surfaceBVH
	nodes []windingNode
}

// newWindingBVH builds a hierarchical dipole table aligned 1:1 with bvh.nodes.
func newWindingBVH(bvh *surfaceBVH) *windingBVH {
	w := &windingBVH{
		bvh:   bvh,
		nodes: make([]windingNode, len(bvh.nodes)),
	}
	if len(bvh.nodes) > 0 {
		w.buildNode(0)
	}
	return w
}

func (w *windingBVH) buildNode(idx int32) float64 {
	n := &w.bvh.nodes[idx]
	wn := &w.nodes[idx]

	var totalArea float64
	var weightedCentroid [3]float64

	if n.left < 0 {
		for _, ti := range w.bvh.order[n.start : n.start+n.count] {
			t := &w.bvh.tris[ti]
			e1, e2 := sub3(t[1], t[0]), sub3(t[2], t[0])
			av := scale3(cross3(e1, e2), 0.5)
			area := norm3(av)
			wn.areaVec = add3(wn.areaVec, av)
			if area > 0 {
				tc := [3]float64{
					(t[0][0] + t[1][0] + t[2][0]) / 3,
					(t[0][1] + t[1][1] + t[2][1]) / 3,
					(t[0][2] + t[1][2] + t[2][2]) / 3,
				}
				weightedCentroid = add3(weightedCentroid, scale3(tc, area))
				totalArea += area
			}
		}
	} else {
		la := w.buildNode(n.left)
		ra := w.buildNode(n.right)
		ln := &w.nodes[n.left]
		rn := &w.nodes[n.right]
		wn.areaVec = add3(ln.areaVec, rn.areaVec)
		totalArea = la + ra
		weightedCentroid = add3(scale3(ln.centroid, la), scale3(rn.centroid, ra))
	}

	if totalArea > 1e-18 {
		wn.centroid = scale3(weightedCentroid, 1.0/totalArea)
	} else {
		wn.centroid = [3]float64{
			0.5 * (n.lo[0] + n.hi[0]),
			0.5 * (n.lo[1] + n.hi[1]),
			0.5 * (n.lo[2] + n.hi[2]),
		}
	}

	var r2 float64
	for a := range 3 {
		d := max(wn.centroid[a]-n.lo[a], n.hi[a]-wn.centroid[a])
		r2 += d * d
	}
	wn.radiusSq = r2
	return totalArea
}

// eval computes the generalized winding number of the surface about p using the
// BVH dipole approximation for far nodes and exact Van Oosterom-Strackee solid
// angles at near leaves.
func (w *windingBVH) eval(p [3]float64) float64 {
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
		n := &w.bvh.nodes[idx]
		wn := &w.nodes[idx]
		diff := sub3(wn.centroid, p)
		distSq := dot3(diff, diff)
		if n.left >= 0 && distSq > betaSq*wn.radiusSq && distSq > 1e-24 {
			sum += dot3(diff, wn.areaVec) / (distSq * math.Sqrt(distSq))
			continue
		}
		if n.left < 0 {
			for _, ti := range w.bvh.order[n.start : n.start+n.count] {
				t := &w.bvh.tris[ti]
				a := sub3(t[0], p)
				b := sub3(t[1], p)
				c := sub3(t[2], p)
				la, lb, lc := norm3(a), norm3(b), norm3(c)
				num := dot3(a, cross3(b, c))
				den := la*lb*lc + dot3(a, b)*lc + dot3(b, c)*la + dot3(c, a)*lb
				sum += 2 * math.Atan2(num, den)
			}
			continue
		}
		stack[sp], stack[sp+1] = n.right, n.left
		sp += 2
	}
	return sum / (4 * math.Pi)
}

// countWeldedOpenEdges checks topological watertightness by welding vertices that
// share identical 3D positions (e.g. split crease normals or UV chart seams) before
// counting boundary and non-manifold edges.
func countWeldedOpenEdges(m render3d.Mesh) (boundary, nonManifold int) {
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
	return countOpenEdges(welded)
}
