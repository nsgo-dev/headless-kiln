package sceneperf

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// SDFBakeDefaultResolution is the default voxel count along the longest axis of the baked volume.
	SDFBakeDefaultResolution = 64
	// SDFBakeMinResolution and SDFBakeMaxResolution bound the voxel count along the longest axis; 256 keeps a float volume under 70 MB and its slice atlas within 4096 pixels.
	SDFBakeMinResolution = 8
	SDFBakeMaxResolution = 256
	// SDFBakeDefaultPadding is the default margin, in voxels, between the mesh bounds and the volume's faces.
	SDFBakeDefaultPadding = 2
)

// SDFBakeOptions configures BakeSDFVolume.
type SDFBakeOptions struct {
	// Resolution is the voxel count along the longest axis of the padded volume; the voxels are cubes, so the other axes get as many as their span needs.
	Resolution int
	// Padding is the margin, in voxels, added on every side of the mesh bounds; it must leave at least one voxel for the mesh along the longest axis.
	Padding int
	// NarrowBand, when > 0, clamps distances to ±NarrowBand metres, so the field only describes the shell around the surface; 0 keeps the true distance everywhere.
	NarrowBand float64
	// FillAtlas grows the Z axis to the next count that fills a columns x rows tile grid exactly (columns = ceil(sqrt(z))), adding real samples on both ends, so an atlas import reads no empty tiles as slices.
	FillAtlas bool
}

// SDFVolume is a dense signed distance field sampled at voxel centres, negative inside the mesh.
type SDFVolume struct {
	// Dims is the voxel count on X, Y and Z.
	Dims [3]int
	// Min and Max are the volume's corners: voxel (i, j, k) is centred at Min + (i+0.5, j+0.5, k+0.5)·Voxel.
	Min, Max [3]float64
	// Voxel is the edge length of every voxel in metres.
	Voxel float64
	// MeshMin and MeshMax bound the baked triangles.
	MeshMin, MeshMax [3]float64
	// Distances holds Dims[0]·Dims[1]·Dims[2] values in metres, X varying fastest, then Y, then Z.
	Distances []float32
	// Columns and Rows lay the Z slices out as an atlas when FillAtlas was set; otherwise both are 0.
	Columns, Rows int
	// Triangles is the number of baked triangles, and Inside the number of voxels with a negative distance.
	Triangles, Inside int
	// MinDistance and MaxDistance are the extreme values in Distances.
	MinDistance, MaxDistance float64
}

// SDFAtlasGrid returns the tile grid an atlas of z slices uses: ceil(sqrt(z)) columns and as many rows as they need.
func SDFAtlasGrid(z int) (columns, rows int) {
	columns = max(int(math.Sqrt(float64(z))), 1)
	if columns*columns < z {
		columns++
	}
	rows = (z + columns - 1) / columns
	return columns, rows
}

// BakeSDFVolume bakes every visible triangle of src into a dense signed distance field. The distance is exact, the closest point on the surface found through a BVH; the sign comes from the hierarchical generalized winding number remesh uses (inside where |w| ≥ 0.5), which stays correct for meshes with holes, open seams or self-intersections where ray-parity voting flips whole regions. Each voxel is computed on its own from float64 maths, so the volume is identical for any worker count.
func BakeSDFVolume(src *scenemodel.Built, opts SDFBakeOptions) (*SDFVolume, error) {
	if src == nil {
		return nil, errors.New("sdfbake: nil source scene")
	}
	if opts.Resolution < SDFBakeMinResolution || opts.Resolution > SDFBakeMaxResolution {
		return nil, fmt.Errorf("sdfbake: resolution must be between %d and %d, got %d", SDFBakeMinResolution, SDFBakeMaxResolution, opts.Resolution)
	}
	if opts.Padding < 0 || 2*opts.Padding >= opts.Resolution {
		return nil, fmt.Errorf("sdfbake: padding must be between 0 and %d for resolution %d, got %d", (opts.Resolution-1)/2, opts.Resolution, opts.Padding)
	}
	if math.IsNaN(opts.NarrowBand) || math.IsInf(opts.NarrowBand, 0) || opts.NarrowBand < 0 {
		return nil, fmt.Errorf("sdfbake: narrow-band must be non-negative, got %v", opts.NarrowBand)
	}

	tris, lo, hi, _, _, _ := scenemesh.CollectRemeshSource(src)
	if len(tris) == 0 {
		return nil, errors.New("sdfbake: input mesh has no visible triangles")
	}
	span := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	maxSpan := max(span[0], span[1], span[2])
	if maxSpan <= 1e-9 {
		return nil, errors.New("sdfbake: input mesh has zero-sized bounds")
	}

	v := &SDFVolume{MeshMin: lo, MeshMax: hi, Triangles: len(tris)}
	v.Voxel = maxSpan / float64(opts.Resolution-2*opts.Padding)
	for a := range 3 {
		n := opts.Resolution
		if span[a] < maxSpan {
			n = min(opts.Resolution, int(math.Ceil(span[a]/v.Voxel-1e-9))+2*opts.Padding)
		}
		v.Dims[a] = max(n, 1)
	}
	if opts.FillAtlas {
		v.Columns, v.Rows = SDFAtlasGrid(v.Dims[2])
		v.Dims[2] = v.Columns * v.Rows
	}
	for a := range 3 {
		centre := 0.5 * (lo[a] + hi[a])
		half := 0.5 * float64(v.Dims[a]) * v.Voxel
		v.Min[a], v.Max[a] = centre-half, centre+half
	}

	bvh := scenecore8.NewSurfaceBVH(tris)
	wn := scenemesh.NewWindingBVH(bvh)
	limit := math.Inf(1)
	if opts.NarrowBand > 0 {
		limit = opts.NarrowBand
	}
	nx, ny, nz := v.Dims[0], v.Dims[1], v.Dims[2]
	v.Distances = make([]float32, nx*ny*nz)

	// Workers take whole Z slices; every voxel is independent, so the order they finish in cannot change a value.
	var next int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), nz) {
		wg.Go(func() {
			for {
				mu.Lock()
				k := next
				next++
				mu.Unlock()
				if k >= nz {
					return
				}
				z := v.Min[2] + (float64(k)+0.5)*v.Voxel
				row := v.Distances[k*nx*ny : (k+1)*nx*ny]
				for j := range ny {
					y := v.Min[1] + (float64(j)+0.5)*v.Voxel
					for i := range nx {
						p := [3]float64{v.Min[0] + (float64(i)+0.5)*v.Voxel, y, z}
						_, d := bvh.ClosestWithin(p, nil, limit)
						if math.Abs(wn.Eval(p)) >= 0.5 {
							d = -d
						}
						row[j*nx+i] = float32(d)
					}
				}
			}
		})
	}
	wg.Wait()

	v.MinDistance, v.MaxDistance = math.Inf(1), math.Inf(-1)
	for _, d := range v.Distances {
		if d < 0 {
			v.Inside++
		}
		v.MinDistance = min(v.MinDistance, float64(d))
		v.MaxDistance = max(v.MaxDistance, float64(d))
	}
	return v, nil
}

// MeshSDF is BakeSDFVolume's signed distance at any point rather than on its own grid, for fields sampled on grids of their own. It is read-only once built, so goroutines may query it together.
type MeshSDF struct {
	// Min and Max bound the triangles.
	Min, Max [3]float64
	// Triangles is the number of visible triangles.
	Triangles int
	bvh       *scenecore7.SurfaceBVH
	wn        *scenemesh.WindingBVH
}

// NewMeshSDF indexes every visible triangle of src for Nearest.
func NewMeshSDF(src *scenemodel.Built) (*MeshSDF, error) {
	if src == nil {
		return nil, errors.New("sdf: nil source scene")
	}
	tris, lo, hi, _, _, _ := scenemesh.CollectRemeshSource(src)
	if len(tris) == 0 {
		return nil, errors.New("sdf: input mesh has no visible triangles")
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	return &MeshSDF{Min: lo, Max: hi, Triangles: len(tris), bvh: bvh, wn: scenemesh.NewWindingBVH(bvh)}, nil
}

// Nearest returns the signed distance at p, negative inside, and the field's gradient there, the unit direction away from the closest surface point outward; the face normal stands in for it on the surface itself. Surfaces farther than limit are not searched: Nearest then returns ±limit and a zero gradient.
func (s *MeshSDF) Nearest(p [3]float64, limit float64) (float64, [3]float64) {
	sign := 1.0
	if math.Abs(s.wn.Eval(p)) >= 0.5 {
		sign = -1
	}
	ti, d := s.bvh.ClosestWithin(p, nil, limit)
	if ti < 0 {
		return sign * d, [3]float64{}
	}
	t := &s.bvh.Tris[ti]
	q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	dir := scenecore3.Sub3(p, q)
	if l := scenesculpt.Norm3(dir); l > 1e-12 {
		return sign * d, [3]float64{sign * dir[0] / l, sign * dir[1] / l, sign * dir[2] / l}
	}
	n := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
	if l := scenesculpt.Norm3(n); l > 0 {
		return 0, [3]float64{n[0] / l, n[1] / l, n[2] / l}
	}
	return 0, [3]float64{}
}
