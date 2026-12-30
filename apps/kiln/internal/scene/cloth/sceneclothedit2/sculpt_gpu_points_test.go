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

// sculptGPUPointGroups is how many keeps a points test spreads over the field, each folded at sculptGPUPointsPerGroup points around it.
const (
	sculptGPUPointGroups    = 512
	sculptGPUPointsPerGroup = 64
)

// sculptGPUTestAspect is the wrapped test panel's depth scale.
const sculptGPUTestAspect = 0.8

// sculptGPUPointError evaluates f on the GPU and the CPU at random points of its grid, half of them brought to within two voxels of the surface, and returns the largest difference in voxels and how many points near the surface it compared. It leaves out, and counts, the points tie says rounding decides.
func sculptGPUPointError(t *testing.T, s *SculptGPU, f *SculptField, tie func(p [3]float64) bool) (worst float64, near int) {
	t.Helper()
	pf, ok := packGPUField(f)
	if !ok {
		t.Fatal("the field does not pack for the GPU")
	}
	for i, cp := range f.Prims {
		if cp.Op != "paint" && !pf.ok[i] {
			t.Fatalf("primitive %d (%s) evaluates on the CPU", i, cp.Shape)
		}
	}
	rng := rand.New(rand.NewPCG(1, 2))
	dims := [3]int{f.Nx, f.Ny, f.Nz}
	vx := f.InternalVoxel
	var keeps []*scenesculpt.SculptKeep
	var pts []sculptGPUPoint
	for n := range sculptGPUPointGroups {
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
					c[k] -= g[k] * d / g2
				}
			}
		}
		keep := &scenesculpt.SculptKeep{}
		f.Bound(c[0], c[1], c[2], 4*vx, keep)
		keeps = append(keeps, keep)
		for range sculptGPUPointsPerGroup {
			p := c
			for k := range 3 {
				p[k] = float64(float32(p[k] + (rng.Float64()*4-2)*vx))
			}
			pts = append(pts, sculptGPUPoint{p: p, keep: uint32(n)})
		}
	}
	vals, err := s.evalPoints(f, pf, keeps, pts)
	if err != nil {
		t.Fatal(err)
	}
	var at [3]float64
	ties := 0
	for n, p := range pts {
		if tie != nil && tie(p.p) {
			ties++
			continue
		}
		want := f.SdfOf(keeps[p.keep], p.p[0], p.p[1], p.p[2])
		if math.Abs(want) < 2*vx {
			near++
		}
		if e := math.Abs(float64(vals[n])-want) / vx; !(e <= worst) {
			worst, at = e, p.p
		}
	}
	t.Logf("worst %.3g voxel at %.4f, %d points near the surface, %d ties", worst, at, near, ties)
	return worst, near
}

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
	docs["tube flow"] = `primitives:
  - {shape: tube, points: [{pos: [-0.4, 0, 0], radius: 0.06}, {pos: [-0.1, 0.1, 0.05], radius: 0.08, width: 0.04}, {pos: [0.2, 0, 0], radius: 0.05}, {pos: [0.4, 0.15, 0.1], radius: 0.03}], detail: [{type: fbm, amplitude: 0.006, scale: 0.03, flow: {tube: true}, stretch: 5}, {type: stripes, amplitude: 0.004, scale: 0.05, flow: {tube: true}}]}
`
	docs["sections"] = `primitives:
  - {shape: tube, section: lens, edge: 0.15, points: [{pos: [-0.4, 0, 0], radius: 0.03, width: 0.02}, {pos: [-0.1, 0.1, 0.05], radius: 0.04, width: 0.1, twist: 0.5}, {pos: [0.2, 0, 0], radius: 0.02, width: 0.05}, {pos: [0.4, 0.15, 0.1], radius: 0.01, width: 0}], detail: [{type: fbm, amplitude: 0.004, scale: 0.05}]}
  - {shape: tube, section: ellipse, edge: 0.3, points: [{pos: [-0.4, 0.3, 0], radius: 0.03, width: 0.05}, {pos: [0, 0.35, 0.1], radius: 0.05, width: 0.12}, {pos: [0.35, 0.3, -0.1], radius: 0.03, width: 0.02}]}
  - {shape: tube, section: ellipse, closed: true, points: [{pos: [-0.3, -0.3, 0], radius: 0.03, width: 0.04}, {pos: [0, -0.25, 0.25], radius: 0.03, width: 0.04}, {pos: [0.3, -0.3, 0], radius: 0.02, width: 0.03}, {pos: [0, -0.35, -0.25], radius: 0.03, width: 0.04}]}
  - {shape: tube, section: lens, gather: {count: 4, depth: 0.01, flare: 0.02}, up: [0, 1, 0], points: [{pos: [-0.3, 0.55, 0], radius: 0.012, width: 0.05}, {pos: [0.3, 0.55, 0], radius: 0.012, width: 0.05}]}
`
	return docs
}

// sculptGPUTie reports whether two sub-segments of a tube its detail flows along, or two edges of a wrapped panel's meridian, are equally near p to within rounding, as everywhere on the outside of a turn. Which of them float64 rounding picks there turns the flow's frame or the sheet's normal by the angle between them, so float32 need not pick the same.
func sculptGPUTie(f *SculptField, p [3]float64) bool {
	seg := func(p, a, b [3]float64) float64 {
		var ab, ap, l2 float64
		for k := range 3 {
			ab, ap = b[k]-a[k], p[k]-a[k]
			l2 += ab * ab
		}
		h := 0.0
		for k := range 3 {
			h += (p[k] - a[k]) * (b[k] - a[k]) / l2
		}
		h, ap = min(max(h, 0), 1), 0
		for k := range 3 {
			ap += scenesculpt.Sq(p[k] - a[k] - h*(b[k]-a[k]))
		}
		return math.Sqrt(ap)
	}
	for i := range f.Prims {
		cp := &f.Prims[i]
		d1, d2 := math.Inf(1), math.Inf(1)
		add := func(d float64) {
			if d < d1 {
				d1, d2 = d, d1
			} else {
				d2 = min(d2, d)
			}
		}
		switch {
		case cp.Tube != nil && cp.Detail != nil:
			for _, sg := range cp.Tube.Segs {
				add(seg(p, sg.A, sg.B))
			}
		case cp.Panel != nil && cp.Panel.Wrap != nil:
			x, y, z := cp.Local(p[0], p[1], p[2])
			rho := math.Hypot(x, z/sculptGPUTestAspect)
			for k := 1; k < len(cp.Panel.Wrap); k++ {
				a, b := cp.Panel.Wrap[k-1], cp.Panel.Wrap[k]
				add(seg([3]float64{rho, y}, [3]float64{a[0], a[1]}, [3]float64{b[0], b[1]}))
			}
		default:
			continue
		}
		if d2-d1 < 1e-5 {
			return true
		}
	}
	return false
}

// TestSculptGPUPoints holds the GPU's field within a thousandth of a voxel of the CPU's at points near the surface and away from it, for each kind of detail layer, its flows, regions and frames, for detail on primitives, groups and documents, with and without the normal layers, and for panels and lens and ellipse tubes.
func TestSculptGPUPoints(t *testing.T) {
	s := openSculptGPU(t)
	for name, src := range sculptGPUPointDocs() {
		t.Run(name, func(t *testing.T) {
			f := compileTestSculpt(t, "version: 1\nresolution: 96\n"+src)
			fields := []*SculptField{f}
			for k := range f.Shells {
				fields = append(fields, f.Shells[k].Field)
			}
			for _, f := range fields {
				var tie func(p [3]float64) bool
				if name == "wrapped panel" || name == "tube flow" {
					tie = func(p [3]float64) bool { return sculptGPUTie(f, p) }
				}
				for _, normals := range []bool{false, true} {
					if normals && !f.HasNormalLayers() {
						continue
					}
					g := *f
					g.NormalLayers = normals
					worst, near := sculptGPUPointError(t, s, &g, tie)
					if !(worst <= 1e-3) {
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
	// TranslateShaderModule translates a module's default entry point, so each goes alone.
	common, rest := "", sculptGPUWGSL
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
`)
	pf, ok := packGPUField(f)
	if !ok {
		t.Fatal("no primitive goes to the GPU")
	}
	if want := []bool{true, false, false, false, false, true}; !slices.Equal(pf.ok, want) {
		t.Errorf("primitives on the GPU: %v, want %v", pf.ok, want)
	}
}
