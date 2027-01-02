package sceneclothedit2

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"
)

// sculptGPUPointsPerKeep is how many points a points test evaluates around each of the places it takes a keep at.
const sculptGPUPointsPerKeep = 64

// sculptGPUPointError evaluates f on the GPU and the CPU around keeps places in its grid, half of them brought to the surface, at random points within two voxels of each, some of them moved onto a plane of a detail layer's lattice or onto the mirror plane. It returns the largest difference in voxels and how many points near the surface it compared.
//
// Where the CPU's field jumps or rises steeply, such as where two sub-segments of a tube are equally near its detail's flow, rounding decides which side a point falls on, so the difference counts from the range of the CPU's values within a thousandth of a voxel of the point, or a fiftieth where a tube has lobes or a band lies on a solid: lobes jump where the nearest sub-segment changes, and by the turn between two of them float32 misplaces that by as much, and a band takes the slope of its solid over a wider step.
func sculptGPUPointError(t *testing.T, s *SculptGPU, f *SculptField, seed uint64, keeps int) (worst float64, near int) {
	t.Helper()
	pf, ok := packGPUField(f)
	if !ok {
		return 0, 0
	}
	rng := rand.New(rand.NewPCG(seed, 2))
	dims := [3]int{f.Nx, f.Ny, f.Nz}
	vx := f.InternalVoxel
	jump := 1e-3
	if slices.ContainsFunc(f.Prims, func(cp scenesculpt.CompiledPrim) bool { return cp.Tube != nil && cp.Panels() != nil || cp.Lay != nil }) {
		jump = 2e-2
	}
	var details []*scenesculpt.CompiledDetail
	f.eachDetail(func(c *scenesculpt.CompiledDetail) { details = append(details, c) })
	var kept []*scenesculpt.SculptKeep
	var pts []sculptGPUPoint
	for n := range keeps {
		var c [3]float64
		for k := range 3 {
			c[k] = f.GridCoord(k, 0) + rng.Float64()*(f.GridCoord(k, dims[k])-f.GridCoord(k, 0))
		}
		if n%2 == 0 {
			// Walk to the surface along the gradient.
			for range 12 {
				d := f.SDF(c[0], c[1], c[2])
				g := f.gradient(c, vx/4)
				g2 := g[0]*g[0] + g[1]*g[1] + g[2]*g[2]
				if g2 < 1e-6 {
					break
				}
				for k := range 3 {
					c[k] = min(max(c[k]-g[k]*d/g2, f.GridCoord(k, 0)), f.GridCoord(k, dims[k]))
				}
			}
		}
		keep := &scenesculpt.SculptKeep{}
		f.Bound(c[0], c[1], c[2], 6*vx, keep)
		if !pf.gpuKeep(f, keep) {
			continue
		}
		kept = append(kept, keep)
		for i := range sculptGPUPointsPerKeep {
			p := c
			for k := range 3 {
				p[k] += (rng.Float64()*4 - 2) * vx
			}
			if i%4 == 0 && len(details) > 0 {
				d := details[rng.IntN(len(details))]
				l := &d.Layers[rng.IntN(len(d.Layers))]
				q, axis, cell := d.Local(p[0], p[1], p[2]), rng.IntN(3), l.Scale
				for range rng.IntN(l.Octaves) {
					cell /= l.Lacunarity
				}
				if step := (math.Round(q[axis]/cell)*cell - q[axis]) * d.S; math.Abs(step) < 2*vx {
					at := p
					for k := range 3 {
						e := at
						e[k] += vx
						p[k] += (d.Local(e[0], e[1], e[2])[axis] - q[axis]) * d.S / vx * step
					}
				}
			}
			if i%16 == 1 && f.MirAx >= 0 && math.Abs(c[f.MirAx]) < 2*vx {
				p[f.MirAx] = []float64{0, 1e-9, -1e-9}[rng.IntN(3)] * vx
			}
			for k := range 3 {
				p[k] = float64(float32(p[k]))
			}
			if scenesculpt.Dist3(p, c) < 6*vx {
				pts = append(pts, sculptGPUPoint{p: p, keep: uint32(len(kept) - 1)})
			}
		}
	}
	vals, err := s.evalPoints(f, pf, kept, pts)
	if err != nil {
		t.Fatal(err)
	}
	var at [3]float64
	jumps := 0
	for n, p := range pts {
		keep, got := kept[p.keep], float64(vals[n])
		want := f.SdfOf(keep, p.p[0], p.p[1], p.p[2])
		if math.Abs(want) < 2*vx {
			near++
		}
		e := math.Abs(got-want) / vx
		if !(e <= sculptGPUPointTolerance) {
			lo, hi := want, want
			for i := range 48 {
				r := vx * []float64{jump, 1e-5, 1e-7, 1e-10}[i%4]
				v := f.SdfOf(keep, p.p[0]+r*(2*rng.Float64()-1), p.p[1]+r*(2*rng.Float64()-1), p.p[2]+r*(2*rng.Float64()-1))
				lo, hi = min(lo, v), max(hi, v)
			}
			if e = max(lo-got, got-hi, 0) / vx; e <= sculptGPUPointTolerance {
				jumps++
			}
		}
		if !(e <= worst) {
			worst, at = e, p.p
		}
	}
	if worst > sculptGPUPointTolerance || testing.Verbose() {
		t.Logf("worst %.3g voxel at %v, %d points, %d near the surface, %d at jumps", worst, at, len(pts), near, jumps)
	}
	return worst, near
}

// sculptGPUPointTolerance is how many voxels the GPU's field may differ from the CPU's by at a point.
const sculptGPUPointTolerance = 1e-3

// sculptGPUPointDocs are sculpts of the features the points test holds, each a list of lines after the document's version, resolution and mirror.
func sculptGPUPointDocs() map[string]string {
	prim := func(detail string) string {
		return fmt.Sprintf("primitives:\n  - {shape: ellipsoid, pos: [0.13, 0.05, -0.02], radii: [0.3, 0.4, 0.25], rot: [0.2, 0.5, -0.3], detail: [%s]}\n", detail)
	}
	docs := map[string]string{}
	for name, d := range map[string]string{
		"fbm":              "{type: fbm, amplitude: 0.012, scale: 0.07, seed: 7}",
		"fbm octaves":      "{type: fbm, amplitude: 0.015, scale: 0.11, octaves: 6, lacunarity: 1.83, gain: 0.63, seed: -3}",
		"fbm ridge invert": "{type: fbm, amplitude: 0.012, scale: 0.09, ridge: true, invert: true}",
		"ridged":           "{type: ridged, amplitude: 0.01, scale: 0.08, octaves: 4}",
		"stripes":          "{type: stripes, amplitude: 0.008, scale: 0.03, dir: [1, 2, -0.5]}",
		"stripes ridge":    "{type: stripes, amplitude: 0.008, scale: 0.05, dir: [0, 1, 0], ridge: true}",
		"voronoi":          "{type: voronoi, amplitude: 0.012, scale: 0.06, seed: 11}",
		"voronoi octaves":  "{type: voronoi, amplitude: 0.012, scale: 0.09, octaves: 3, gain: 0.4, invert: true}",
		"voronoi ridge":    "{type: voronoi, amplitude: 0.012, scale: 0.06, ridge: true}",
		"cracks":           "{type: cracks, amplitude: 0.01, scale: 0.07, octaves: 2}",
		"axis":             "{type: fbm, amplitude: 0.01, scale: 0.05, flow: {axis: [1, 1, 0]}, stretch: 6}, {type: stripes, amplitude: 0.005, scale: 0.04, flow: {axis: [0, 1, 1]}}",
		"toward":           "{type: cracks, amplitude: 0.01, scale: 0.05, flow: {toward: [0.1, 0.2, 0.05]}}, {type: stripes, amplitude: 0.005, scale: 0.04, flow: {toward: [0, 0.5, 0]}}",
		"regions":          "{type: fbm, amplitude: 0.01, scale: 0.05, region: {shape: sphere, pos: [0, 0.2, 0], radius: 0.2}}, {type: voronoi, amplitude: 0.01, scale: 0.05, region: {shape: ellipsoid, pos: [0, -0.2, 0.1], radii: [0.2, 0.1, 0.15], rot: [0.4, 0, 0.3]}, falloff: 0.1}, {type: cracks, amplitude: 0.008, scale: 0.04, region: {shape: capsule, a: [0.2, 0, 0.1], b: [-0.2, 0, 0.2], radius: 0.05, radiusB: 0.1}}, {type: ridged, amplitude: 0.01, scale: 0.05, region: {shape: box, pos: [0.1, 0, -0.2], size: [0.3, 0.2, 0.2], round: 0.02, rot: [0, 0.6, 0]}}",
		"normal":           "{type: fbm, amplitude: 0.01, scale: 0.05, layer: normal}, {type: voronoi, amplitude: 0.004, scale: 0.02, layer: normal}, {type: fbm, amplitude: 0.01, scale: 0.09}",
	} {
		docs[name] = prim(d)
	}
	docs["mirror"] = `mirror: x
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.2, 0.3, 0.2], detail: [{type: fbm, amplitude: 0.012, scale: 0.07}]}
  - {shape: capsule, a: [-0.15, 0.1, 0], b: [-0.4, 0.3, 0.1], radius: 0.07, k: 0.04, detail: [{type: voronoi, amplitude: 0.01, scale: 0.05}]}
  - {shape: box, op: subtract, pos: [0.3, 0.2, 0.05], size: [0.1, 0.1, 0.1], round: 0.02, k: 0.02, detail: [{type: cracks, amplitude: 0.005, scale: 0.04}]}
`
	docs["groups"] = `mirror: x
detail: [{type: fbm, amplitude: 0.006, scale: 0.05, seed: 3}]
groups:
  - {name: plates, k: 0.02, detail: [{type: cracks, amplitude: 0.01, scale: 0.08}, {type: fbm, amplitude: 0.006, scale: 0.04, region: {shape: sphere, pos: [0.2, 0.2, 0.1], radius: 0.15}}]}
  - {name: carve, op: subtract, k: 0.015, detail: [{type: voronoi, amplitude: 0.008, scale: 0.05}]}
primitives:
  - {shape: sphere, group: plates, pos: [0.1, 0.1, 0], radius: 0.25}
  - {shape: ellipsoid, pos: [0, -0.15, 0], radii: [0.25, 0.3, 0.2], k: 0.03, detail: [{type: ridged, amplitude: 0.01, scale: 0.09}]}
  - {shape: box, group: plates, pos: [0.25, 0.2, 0.05], size: [0.2, 0.2, 0.2], k: 0.02}
  - {shape: sphere, group: carve, pos: [0.1, -0.1, 0.2], radius: 0.08}
  - {shape: torus, group: carve, pos: [0.05, -0.25, 0.15], radius: 0.08, tubeRadius: 0.03, rot: [1.2, 0, 0], detail: [{type: stripes, amplitude: 0.004, scale: 0.02, dir: [1, 0, 0]}]}
`
	docs["blend shell"] = `mirror: x
detail: [{type: fbm, amplitude: 0.004, scale: 0.05}]
groups:
  - {name: frill, surface: separate, blend: true, k: 0.03, detail: [{type: fbm, amplitude: 0.008, scale: 0.04}]}
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.4, 0.25]}
  - {shape: ellipsoid, group: frill, pos: [0, -0.1, 0.25], radii: [0.15, 0.06, 0.05]}
`
	docs["repeat"] = `primitives:
  - shape: capsule
    a: [0.1, 0, 0]
    b: [0.3, 0.05, 0.1]
    radius: 0.05
    k: 0.02
    detail: [{type: fbm, amplitude: 0.01, scale: 0.04, region: {shape: sphere, pos: [0.05, 0, 0], radius: 0.08}}, {type: cracks, amplitude: 0.004, scale: 0.05}]
    repeat: {count: 5, rot: [0, 4.5, 0], pivot: [0, 0, 0], scale: 0.5}
  - shape: panel
    pos: [0, 0.2, 0]
    rot: [0.3, 0, 0.2]
    thickness: 0.02
    outline: [[-0.1, -0.1, 0.02], [0.15, -0.08], [0.1, 0.12, 0.03], [0, 0.05], [-0.1, 0.1]]
    roll: 0.012
    repeat: {count: 3, offset: [0.15, 0.1, 0.05], scale: 1.6}
`
	docs["wrapped panel"] = `primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.05, 0.2, 0.05]}
  - {shape: panel, pos: [0, 0.05, 0], rot: [0.1, 0.4, 0], thickness: 0.02, aspect: 0.8, roll: 0.01, k: 0.01, wrap: [[0.07, 0.1], [0.1, 0], [0.18, -0.15]], outline: [[-0.2, 0.01], [0.2, 0.01], [0.3, 0.25, 0.04], [-0.3, 0.25]], detail: [{type: fbm, amplitude: 0.004, scale: 0.05}]}
`
	docs["plates closed underneath"] = `primitives:
  - {name: dome, shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.25, 0.35]}
  - {shape: panel, thickness: 0.03, k: 0.003, detail: [{type: ridged, amplitude: 0.002, scale: 0.06}], cover: {on: dome, size: 0.15, jitter: 0.2}}
  - {name: bar, shape: tube, points: [{pos: [-0.3, 0.5, 0], radius: 0.06}, {pos: [0.3, 0.5, 0], radius: 0.04}]}
  - {shape: panel, thickness: 0.006, k: 0, cover: {on: bar, form: scale, size: 0.04}}
`
	docs["tube flow"] = `primitives:
  - {shape: tube, points: [{pos: [-0.4, 0, 0], radius: 0.06}, {pos: [-0.1, 0.1, 0.05], radius: 0.08, width: 0.04}, {pos: [0.2, 0, 0], radius: 0.05}, {pos: [0.4, 0.15, 0.1], radius: 0.03}], detail: [{type: fbm, amplitude: 0.006, scale: 0.03, flow: {tube: true}, stretch: 5}, {type: stripes, amplitude: 0.004, scale: 0.05, flow: {tube: true}}]}
`
	docs["closed tube flow"] = `mirror: y
primitives:
  - {shape: tube, closed: true, points: [{pos: [-0.3, 0.3, 0], radius: 0.05, width: 0.05}, {pos: [0.1, 0.2, 0.25], radius: 0.03, width: 0.09}, {pos: [0.3, 0.3, -0.1], radius: 0.05, width: 0.03}], detail: [{type: voronoi, amplitude: 0.006, scale: 0.03, flow: {tube: true}, stretch: 2}]}
`
	docs["folded wrap"] = `primitives:
  - {shape: panel, pos: [0, 0, 0], thickness: 0.03, wrap: [[0.2, 0.05], [0.3, -0.008], [0.29, -0.1], [0.18, -0.12], [0.3, -0.25]], outline: [[-0.3, 0.03], [0.3, 0.03], [0.35, 0.45], [-0.35, 0.45]]}
`
	docs["tiny tube"] = `primitives:
  - {shape: tube, points: [{pos: [-0.0002, 0, 0], radius: 0.00002}, {pos: [0, 0.0001, 0.00005], radius: 0.000005, width: 0.00002, twist: 2}, {pos: [0.0001, 0, 0], radius: 0.000015}]}
`
	docs["thin ellipse"] = `primitives:
  - {shape: tube, section: ellipse, edge: 0, points: [{pos: [-0.4, 0, 0], radius: 0.002, width: 0.15}, {pos: [0, 0.1, 0.1], radius: 0.0001, width: 0.2}, {pos: [0.4, 0, 0], radius: 0, width: 0.1}]}
`
	docs["lobes"] = `mirror: x
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.35, 0.24], rot: [0.2, 0.4, 0.1], lobes: 14, detail: [{type: fbm, amplitude: 0.004, scale: 0.05}]}
  - {shape: sphere, pos: [0.35, 0.3, 0.05], radius: 0.12, k: 0.02, lobes: {count: 7, depth: 0.02, sharp: 0.3, phase: 0.3}}
  - {shape: ellipsoid, pos: [0.4, -0.3, 0], radii: [0.12, 0.2, 0.1], lobes: {count: 20, depth: -0.01, sharp: 1, phase: 0.5}}
`
	docs["tube lobes"] = `primitives:
  - {shape: tube, lobes: {count: 9, sharp: 0.6}, points: [{pos: [-0.4, 0, 0], radius: 0.05}, {pos: [-0.1, 0.1, 0.05], radius: 0.1, width: 0.04}, {pos: [0.2, 0, 0], radius: 0.07}, {pos: [0.4, 0.15, 0.1], radius: 0.03}]}
  - {shape: tube, closed: true, lobes: {count: 5, depth: -0.01}, points: [{pos: [-0.3, -0.3, 0], radius: 0.06}, {pos: [0, -0.25, 0.25], radius: 0.05, width: 0.03}, {pos: [0.3, -0.3, -0.1], radius: 0.04}]}
  - {shape: tube, section: ellipse, lobes: 6, points: [{pos: [-0.3, 0.4, 0], radius: 0.05, width: 0.04}, {pos: [0.3, 0.45, 0.1], radius: 0.04, width: 0.06}]}
`
	docs["bands"] = `mirror: x
groups:
  - {name: arm}
primitives:
  - {name: trunk, shape: ellipsoid, pos: [0, 0, 0], radii: [0.25, 0.35, 0.2]}
  - {shape: box, pos: [0, 0.1, 0.2], op: subtract, size: [0.1, 0.06, 0.1], round: 0.02, k: 0.02}
  - {name: upper, group: arm, shape: capsule, a: [0.3, 0.2, 0], b: [0.5, 0, 0.1], radius: 0.07, radiusB: 0.05, k: 0.03}
  - {name: sleeve, group: arm, shape: tube, points: [{pos: [0.45, 0.05, 0.05], radius: 0.06}, {pos: [0.55, -0.1, 0.1], radius: 0.05, width: 0.02}, {pos: [0.55, -0.3, 0.15], radius: 0.06}], k: 0.03}
  - {shape: band, on: trunk, pos: [0, -0.05, 0], width: 0.06, thickness: 0.02, roll: 0.008, k: 0.005}
  - {shape: band, on: trunk, pos: [0, 0.12, 0], rot: [0.3, 0, 0.1], width: 0.04, thickness: 0.015, around: [-1.2, 2], detail: [{type: fbm, amplitude: 0.003, scale: 0.04}]}
  - {shape: band, on: arm, pos: [0.54, -0.15, 0.11], rot: [0.2, 0, 0.3], width: 0.05, thickness: 0.016, roll: 0.006}
  - {shape: band, on: sleeve, pos: [0.55, -0.25, 0.14], width: 0.03, thickness: 0.02, around: [0.5, 1.5]}
`
	docs["bands on lobes"] = `primitives:
  - {name: pumpkin, shape: ellipsoid, pos: [0, 0, 0], radii: [0.35, 0.28, 0.35], lobes: 10}
  - {shape: band, on: pumpkin, pos: [0, 0.05, 0], width: 0.08, thickness: 0.02, roll: 0.006}
`
	docs["sections"] = `primitives:
  - {shape: tube, section: lens, edge: 0.15, points: [{pos: [-0.4, 0, 0], radius: 0.03, width: 0.02}, {pos: [-0.1, 0.1, 0.05], radius: 0.04, width: 0.1, twist: 0.5}, {pos: [0.2, 0, 0], radius: 0.02, width: 0.05}, {pos: [0.4, 0.15, 0.1], radius: 0.01, width: 0}], detail: [{type: fbm, amplitude: 0.004, scale: 0.05}]}
  - {shape: tube, section: ellipse, edge: 0.3, points: [{pos: [-0.4, 0.3, 0], radius: 0.03, width: 0.05}, {pos: [0, 0.35, 0.1], radius: 0.05, width: 0.12}, {pos: [0.35, 0.3, -0.1], radius: 0.03, width: 0.02}]}
  - {shape: tube, section: ellipse, closed: true, points: [{pos: [-0.3, -0.3, 0], radius: 0.03, width: 0.04}, {pos: [0, -0.25, 0.25], radius: 0.03, width: 0.04}, {pos: [0.3, -0.3, 0], radius: 0.02, width: 0.03}, {pos: [0, -0.35, -0.25], radius: 0.03, width: 0.04}]}
  - {shape: tube, section: lens, gather: {count: 4, depth: 0.01, flare: 0.02}, up: [0, 1, 0], points: [{pos: [-0.3, 0.55, 0], radius: 0.012, width: 0.05}, {pos: [0.3, 0.55, 0], radius: 0.012, width: 0.05}]}
`
	return docs
}

// sculptGPUPointFields are the fields of the sculpt src and its shells, without the walls its cuts hold, which the CPU evaluates.
func sculptGPUPointFields(t *testing.T, src string) []*SculptField {
	t.Helper()
	f := compileTestSculpt(t, "version: 1\nresolution: 96\n"+src)
	fields := []*SculptField{f}
	for k := range f.Shells {
		fields = append(fields, f.Shells[k].Field)
	}
	for _, f := range fields {
		f.edges, f.groupEdges, f.held = nil, nil, false
	}
	return fields
}

// TestSculptGPUPointsPack checks, without needing a GPU, that TestSculptGPUPoints compares every primitive of its sculpts.
func TestSculptGPUPointsPack(t *testing.T) {
	for name, src := range sculptGPUPointDocs() {
		for _, f := range sculptGPUPointFields(t, src) {
			pf, ok := packGPUField(f)
			for i, cp := range f.Prims {
				if !ok || !pf.ok[i] {
					t.Errorf("%s: primitive %d (%s) evaluates on the CPU", name, i, cp.Shape)
				}
			}
		}
	}
}

// TestSculptGPUPoints holds the GPU's field within a thousandth of a voxel of the CPU's at points near the surface and away from it, for each kind of detail layer, its flows, regions and frames, for detail on primitives, groups and documents, with and without the normal layers, and for panels and lens and ellipse tubes.
func TestSculptGPUPoints(t *testing.T) {
	s := openSculptGPU(t)
	for name, src := range sculptGPUPointDocs() {
		t.Run(name, func(t *testing.T) {
			for _, f := range sculptGPUPointFields(t, src) {
				for _, normals := range []bool{false, true} {
					if normals && !f.HasNormalLayers() {
						continue
					}
					g := *f
					g.NormalLayers = normals
					worst, near := sculptGPUPointError(t, s, &g, 1, 512)
					if !(worst <= sculptGPUPointTolerance) {
						t.Errorf("a point differs by %.3g voxel between the GPU and the CPU (normal layers %v)", worst, normals)
					}
					if near < 1000 {
						t.Errorf("only %d points are near the surface", near)
					}
				}
			}
		})
	}
}

// TestSculptWGSLTranslates lowers each of the shader's entry points to the languages of the backends the build links, which needs no GPU.
func TestSculptWGSLTranslates(t *testing.T) {
	for _, lays := range []bool{false, true} {
		testWGSLTranslates(t, sculptGPUWGSL(lays))
	}
}

func testWGSLTranslates(t *testing.T, rest string) {
	// TranslateShaderModule translates a module's default entry point, so each goes alone.
	common := ""
	var entries []string
	for {
		i := strings.Index(rest, "@compute")
		if i < 0 {
			common += rest
			break
		}
		n := i + strings.Index(rest[i:], "\n}\n") + 3
		common, entries, rest = common+rest[:i], append(entries, rest[i:n]), rest[n:]
	}
	if len(entries) != 3 {
		t.Fatalf("found %d entry points, want sample, points and place", len(entries))
	}
	for _, e := range entries {
		mod, err := gpu.CompileWGSL(common + e)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := gpu.TranslateShaderModule(mod); err != nil {
			t.Error(err)
		}
	}
}

// TestSculptGPULeavesToCPU keeps on the CPU, without needing a GPU, the primitives the shader does not evaluate, and only those.
func TestSculptGPULeavesToCPU(t *testing.T) {
	f := compileTestSculpt(t, `version: 1
resolution: 48
groups:
  - {name: twisted, deform: [{type: twist, axis: y, angle: 0.5}]}
primitives:
  - {name: body, shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.4, 0.25], detail: [{type: fbm, amplitude: 0.01, scale: 0.05}]}
  - {shape: panel, pos: [0, 0, 0], thickness: 0.02, conform: 0.005, wrap: [[0.32, 0.1], [0.32, -0.1]], outline: [[-0.1, 0], [0.1, 0], [0.1, 0.1], [-0.1, 0.1]]}
  - {shape: capsule, a: [0.2, 0, 0], b: [0.5, 0, 0], radius: 0.05, k: 0.02, sharpWith: [body]}
  - {shape: box, group: twisted, pos: [0, 0.5, 0], size: [0.1, 0.2, 0.1]}
  - {shape: sphere, pos: [0, -0.5, 0], radius: 0.1, detail: [{type: fbm, amplitude: 0.0001, scale: 0.0003, octaves: 6}]}
  - {shape: tube, section: lens, points: [{pos: [-0.3, 0.3, 0], radius: 0.03, width: 0.03}, {pos: [-0.6, 0.3, 0], radius: 0.03, width: 0.03}]}
  - {shape: tube, points: [{pos: [-0.3, 0.3, 0], radius: 0.03}, {pos: [-0.6, 0.3, 0], radius: 0.03}], detail: [{type: fbm, amplitude: 0.0005, scale: 0.001, gain: 1, lacunarity: 3, flow: {tube: true}, stretch: 1}]}
`)
	pf, ok := packGPUField(f)
	if !ok {
		t.Fatal("no primitive goes to the GPU")
	}
	// The last primitive's noise is coarse enough across the grid but not along its tube, once that is a hundred times as long.
	if want := []bool{true, false, false, false, false, true, true}; !slices.Equal(pf.ok, want) {
		t.Errorf("primitives on the GPU: %v, want %v", pf.ok, want)
	}
	f.Prims[6].Detail.Layers[0].Arc[0] = 60
	if pf, _ := packGPUField(f); pf.ok[6] {
		t.Error("noise too fine for float32 along a long tube evaluates on the GPU")
	}
	// The cuts that hollow the cup and the bowl leave walls thinner than the grid can hold, and the one in the block does not.
	f = compileTestSculpt(t, `version: 1
resolution: 48
groups:
  - {name: hollow, op: subtract}
primitives:
  - {shape: box, pos: [0, -0.6, 0], size: [0.6, 0.6, 0.6]}
  - {shape: box, op: subtract, pos: [0, -0.3, 0], size: [0.2, 0.2, 0.2]}
  - {shape: capsule, a: [0, 0, 0], b: [0, 0.3, 0], radius: 0.2}
  - {shape: capsule, op: subtract, a: [0, 0, 0], b: [0, 0.6, 0], radius: 0.19}
  - {shape: sphere, pos: [0.6, 0, 0], radius: 0.2}
  - {shape: sphere, group: hollow, pos: [0.6, 0.05, 0], radius: 0.19}
`)
	if pf, ok = packGPUField(f); !ok {
		t.Fatal("no primitive beside a cup goes to the GPU")
	}
	if want := []bool{true, true, true, false, true, false}; !slices.Equal(pf.ok, want) {
		t.Errorf("primitives on the GPU beside cuts with held walls: %v, want %v", pf.ok, want)
	}
	f = compileTestSculpt(t, "version: 1\nresolution: 48\nprimitives: [{shape: sphere, pos: [200, 0, 0], radius: 0.3}]\n")
	if _, ok := packGPUField(f); ok {
		t.Error("a field too far from the origin for float32 evaluates on the GPU")
	}
}
