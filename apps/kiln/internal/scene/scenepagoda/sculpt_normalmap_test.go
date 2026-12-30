package scenepagoda

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// searchSculpts are the sculpts the search tests run over: between them every primitive shape and tube section, every detail type, region and flow, every deform, separate and blend shells, sharp seams and mirrors.
var searchSculpts = map[string]string{
	"rigid shapes": `
smoothness: 0.02
mirror: x
primitives:
  - {shape: sphere, radius: 0.2}
  - {shape: ellipsoid, pos: [0.15, 0.2, 0], radii: [0.2, 0.05, 0.12], rot: [0.3, 0.2, 0.5]}
  - {shape: ellipsoid, pos: [0.1, 0.1, 0.18], radii: [0.03, 0.02, 0.025]}
  - {shape: capsule, a: [0.1, -0.1, 0], b: [0.35, -0.3, 0.1], radius: 0.08, radiusB: 0.02}
  - {shape: box, pos: [0, 0.3, 0], size: [0.3, 0.1, 0.2], round: 0.01, rot: [0, 0.4, 0.2]}
  - {shape: torus, pos: [0, -0.2, 0], radius: 0.2, tubeRadius: 0.03, rot: [0.3, 0, 0], k: 0}
  - {shape: sphere, op: subtract, pos: [0.05, 0, 0.2], radius: 0.08}
  - {shape: box, op: intersect, size: [0.8, 0.8, 0.5], k: 0.005}
  - {shape: sphere, op: subtract, color: "#804020", pos: [0.2, 0.05, 0.1], radius: 0.05, colorBlend: 0.03}
  - {shape: sphere, op: paint, color: "#ff0000", pos: [0, 0.1, 0.15], radius: 0.05, colorBlend: 0.04}
`,
	"tubes": `
primitives:
  - {shape: tube, points: [{pos: [-0.3, 0, 0], radius: 0.05}, {pos: [0, 0.1, 0.05], radius: 0.03}, {pos: [0.3, 0, 0], radius: 0.01}]}
  - {shape: tube, up: [0, 0, 1], points: [{pos: [-0.3, 0.2, 0], radius: 0.012, width: 0.05}, {pos: [0, 0.25, 0], radius: 0.012, width: 0.02, twist: 1.2}, {pos: [0.3, 0.2, 0], radius: 0.01, width: 0.04, twist: 2}]}
  - {shape: tube, section: lens, edge: 0.3, up: [0, 0, 1], k: 0.01, points: [{pos: [-0.3, -0.15, 0], radius: 0.02, width: 0.06}, {pos: [0, -0.2, 0.1], radius: 0.02, width: 0.05}, {pos: [0.3, -0.15, 0], radius: 0.004, width: 0.01}]}
  - {shape: tube, section: ellipse, up: [0, 0, 1], k: 0.01, points: [{pos: [-0.3, -0.35, 0], radius: 0.03, width: 0.04}, {pos: [0, -0.35, 0.1], radius: 0.02, width: 0.05}, {pos: [0.3, -0.35, 0], radius: 0.01, width: 0.01}]}
  - {shape: tube, section: crescent, edge: 0.4, up: [0, 0, 1], points: [{pos: [-0.3, 0.35, 0], radius: 0.01, width: 0.05}, {pos: [0, 0.4, 0], radius: 0.01, width: 0.04}, {pos: [0.3, 0.35, 0], radius: 0.005, width: 0.02}]}
  - {shape: tube, up: [0, 0, 1], gather: {count: 4, depth: 0.012, flare: 0.01, falloff: 1.5}, points: [{pos: [-0.3, 0.5, 0], radius: 0.01, width: 0.06}, {pos: [0.3, 0.5, 0], radius: 0.01, width: 0.06}]}
`,
	"panels": `
primitives:
  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.1}
  - {shape: capsule, a: [0, 0.22, 0], b: [0, 0.05, 0], radius: 0.05}
  - {shape: panel, k: 0, thickness: 0.01, pos: [0, 0.1, 0.12], rot: [0.2, 0, 0], roll: 0.008, outline: [[-0.15, 0], [0.15, 0], [0.1, 0.15, 0.03], [-0.1, 0.15]]}
  - {shape: panel, k: 0, thickness: 0.01, conform: 0.002, wrap: [[0.05, 0.2], [0.1, 0.17], [0.13, 0.12]], outline: [[-0.15, 0], [0.15, 0], [0.15, 0.09, 0.02], [-0.15, 0.09, 0.02]]}
  - {shape: panel, k: 0, thickness: 0.012, pos: [0, -0.1, 0], wrap: [[0.08, 0.2], [0.12, 0.1], [0.2, 0]], outline: [[-0.3, 0], [0.3, 0], [0.3, 0.2], [-0.3, 0.2]]}
`,
	"noise": `
smoothness: 0.01
mirror: x
detail: [{type: fbm, amplitude: 0.003, scale: 0.05, layer: normal}]
groups:
  - {name: g, k: 0.02, detail: [{type: ridged, amplitude: 0.004, scale: 0.06, octaves: 4, region: {shape: sphere, pos: [0.2, 0, 0], radius: 0.1}, falloff: 0.05}]}
primitives:
  - {shape: sphere, radius: 0.2, detail: [{type: voronoi, amplitude: 0.004, scale: 0.05}, {type: stripes, amplitude: 0.002, scale: 0.03, dir: [1, 1, 0]}]}
  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.15, detail: [{type: cracks, amplitude: 0.004, scale: 0.06}, {type: stripes, amplitude: 0.002, scale: 0.03, dir: [0, 1, 0], ridge: true}]}
  - {shape: box, pos: [0.25, 0.1, 0], size: [0.1, 0.3, 0.2], rot: [0.2, 0.1, 0], detail: [{type: voronoi, amplitude: 0.003, scale: 0.05, ridge: true, octaves: 2}]}
  - {shape: capsule, group: g, a: [0, -0.2, 0], b: [0.3, -0.25, 0.1], radius: 0.06}
  - {shape: ellipsoid, group: g, pos: [0.2, -0.05, 0], radii: [0.1, 0.12, 0.08]}
`,
	"flows": `
primitives:
  - {shape: sphere, radius: 0.2, detail: [{type: fbm, amplitude: 0.004, scale: 0.04, flow: {axis: [0, 1, 1]}, stretch: 6}]}
  - {shape: sphere, pos: [0.4, 0, 0], radius: 0.15, detail: [{type: fbm, amplitude: 0.004, scale: 0.04, flow: {toward: [0.05, 0.1, 0]}, invert: true}]}
  - {shape: tube, points: [{pos: [-0.3, 0.3, 0], radius: 0.05}, {pos: [0, 0.35, 0.1], radius: 0.05}, {pos: [0.3, 0.3, 0], radius: 0.03}], detail: [{type: stripes, amplitude: 0.003, scale: 0.03, flow: {tube: true}}]}
`,
	"deforms": `
deform:
  - {type: twist, axis: y, angleDeg: 60}
  - {type: taper, axis: y, factor: 0.6}
groups:
  - {name: g, k: 0.02, deform: [{type: bend, axis: y, dir: x, angleDeg: 40}, {type: wave, axis: y, dir: z, amplitude: 0.01, frequency: 4}]}
primitives:
  - {shape: box, size: [0.3, 0.8, 0.2], round: 0.02}
  - {shape: box, group: g, pos: [0, 0, 0.15], size: [0.1, 0.7, 0.1], round: 0.02}
`,
	"seams": `
smoothness: 0.03
primitives:
  - {name: a, shape: box, size: [0.3, 0.3, 0.3], round: 0.02}
  - {name: b, shape: sphere, pos: [0.15, 0.1, 0], radius: 0.12}
  - {shape: capsule, a: [0, 0.1, 0], b: [0.3, 0.3, 0], radius: 0.05, sharpWith: [a]}
`,
	"shells": `
smoothness: 0.02
mirror: x
groups:
  - {name: cloth, surface: separate, k: 0, detail: [{type: fbm, amplitude: 0.002, scale: 0.04, layer: normal}]}
  - {name: horn, surface: separate, blend: true, k: 0.03}
primitives:
  - {shape: sphere, radius: 0.2, detail: [{type: fbm, amplitude: 0.002, scale: 0.05}]}
  - {shape: ellipsoid, group: cloth, pos: [0, 0.05, 0], radii: [0.23, 0.2, 0.22]}
  - {shape: capsule, group: horn, a: [0.1, 0.15, 0], b: [0.2, 0.4, 0], radius: 0.05, radiusB: 0.01}
`,
}

func searchField(t *testing.T, body string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := sceneparams.ParseSculpt("search.sculpt.yaml", []byte("version: 1\nresolution: 64"+body))
	if len(ds) > 0 {
		t.Fatalf("ParseSculpt: %v", ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("CompileSculpt: %v", err)
	}
	return f.WithNormalLayers()
}

// plainSearch is the search as its documentation tells it, sampling the whole field at every step and halving.
func plainSearch(f *sceneclothedit2.SculptField, eps, step float64, p0, dir [3]float64, cage float64) ([3]float64, bool) {
	sdf := func(p [3]float64) float64 { return f.SDF(p[0], p[1], p[2]) }
	at := func(t float64) [3]float64 { return [3]float64{p0[0] + t*dir[0], p0[1] + t*dir[1], p0[2] + t*dir[2]} }
	f0 := sdf(p0)
	if f0 == 0 {
		return p0, true
	}
	prev := [2]float64{f0, f0}
	for k := 1; k <= int(math.Ceil(cage/step)); k++ {
		for side, sign := range [2]float64{1, -1} {
			t := sign * min(float64(k)*step, cage)
			v := sdf(at(t))
			if (v < 0) != (prev[side] < 0) || v == 0 {
				lo, hi := sign*min(float64(k-1)*step, cage), t
				for range scenesculpt.SculptNormalBisections {
					if mid := (lo + hi) / 2; (sdf(at(mid)) < 0) == (prev[side] < 0) {
						lo = mid
					} else {
						hi = mid
					}
				}
				return at((lo + hi) / 2), true
			}
			prev[side] = v
		}
	}
	p := p0
	for range 3 {
		var g [3]float64
		for c := range 3 {
			a, z := p, p
			a[c] += eps
			z[c] -= eps
			g[c] = (sdf(a) - sdf(z)) / (2 * eps)
		}
		g2 := scenecore3.Dot3(g, g)
		if g2 < 1e-24 {
			break
		}
		p = scenecore3.Sub3(p, scenesculpt.Scale3(g, sdf(p)/g2))
	}
	return p, false
}

// nearSurface is n random points within three voxels of surface bs, with a search direction up to about 60 degrees off the field's gradient at each.
func nearSurface(rng *rand.Rand, bs *bakeSurface, n int, fn func(p, dir [3]float64)) {
	f := bs.F
	size := [3]float64{float64(f.Nx) * f.InternalVoxel, float64(f.Ny) * f.InternalVoxel, float64(f.Nz) * f.InternalVoxel}
	s := &Sampler{S: bs}
	for tries := 0; n > 0 && tries < 400000; tries++ {
		var p, tilt [3]float64
		for c := range 3 {
			p[c], tilt[c] = f.MinB[c]+size[c]*rng.Float64(), 1.8*(rng.Float64()-0.5)
		}
		if math.Abs(s.Sdf(p)) > 3*f.InternalVoxel {
			continue
		}
		n--
		fn(p, scenesculpt.Unit3(scenecore3.Vec3Add(scenesculpt.Unit3(s.Grad(p)), tilt)))
	}
}

// TestSearchMatchesPlain checks that the search, which leaves out the samples others already decide, returns the plain search's point bit for bit on every kind of field, from points off the surface and from points on it.
func TestSearchMatchesPlain(t *testing.T) {
	for name, body := range searchSculpts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := NewNormalBaker(searchField(t, body), math3d.Mat4Identity(), math3d.Mat4Identity())
			rng := rand.New(rand.NewPCG(1, 2))
			for tag, bs := range b.surf {
				s := &Sampler{}
				s.On(b, int32(tag))
				check := func(p, dir [3]float64) [3]float64 {
					cage := (0.3 + 4*rng.Float64()) * bs.F.InternalVoxel
					got, found := b.Search(s, p, dir, cage)
					want, wantFound := plainSearch(bs.F, bs.Eps, bs.step, p, dir, cage)
					if got != want || found != wantFound {
						t.Fatalf("surface %d: from %v along %v within %v: got %v, %v, want %v, %v", tag, p, dir, cage, got, found, want, wantFound)
					}
					return got
				}
				nearSurface(rng, bs, 1500, func(p, dir [3]float64) {
					hit := check(p, dir)
					// From the surface itself the field starts at or next to 0.
					check(hit, dir)
				})
			}
		})
	}
}

// TestSlopeInBounds checks that no field changes faster between nearby points than SlopeIn says of the brick they lie in, and that it has a bound for the common shapes and details.
func TestSlopeInBounds(t *testing.T) {
	for name, body := range searchSculpts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := NewNormalBaker(searchField(t, body), math3d.Mat4Identity(), math3d.Mat4Identity())
			rng := rand.New(rand.NewPCG(3, 4))
			bounded := 0
			for tag, bs := range b.surf {
				s := &Sampler{S: bs}
				nearSurface(rng, bs, 4000, func(p, _ [3]float64) {
					q := p
					for c := range 3 {
						q[c] += (rng.Float64() - 0.5) * bs.F.InternalVoxel / 4
					}
					l := s.slope(p, q)
					if math.IsInf(l, 1) {
						return
					}
					bounded++
					if d, dist := math.Abs(s.Sdf(p)-s.Sdf(q)), scenesculpt.Dist3(p, q); d > l*dist+1e-12 {
						t.Fatalf("surface %d: the field changes by %v per metre between %v and %v, more than %v", tag, d/dist, p, q, l)
					}
				})
			}
			t.Logf("%d of %d bounded", bounded, 4000*len(b.surf))
			if (name == "rigid shapes" || name == "deforms" || name == "shells") && bounded < 3000*len(b.surf) {
				t.Errorf("only %d of %d points have a bound", bounded, 4000*len(b.surf))
			}
		})
	}
}

// TestLosingDistances checks that giving up on a tube's sub-segments, or on a primitive in the weights' fold, once they are certain to lose changes no distance and no weight.
func TestLosingDistances(t *testing.T) {
	for name, body := range searchSculpts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := searchField(t, body)
			rng := rand.New(rand.NewPCG(5, 6))
			got, want := make([]float64, f.Primitives()), make([]float64, f.Primitives())
			mirrored := make([]bool, f.Primitives())
			for range 4000 {
				var p [3]float64
				for c, n := range [3]int{f.Nx, f.Ny, f.Nz} {
					p[c] = f.MinB[c] + float64(n)*f.InternalVoxel*rng.Float64()
				}
				for i := range f.Prims {
					cp := &f.Prims[i]
					d := scenesculpt.EvalPrim(cp, p[0], p[1], p[2])
					if cp.Tube != nil && cp.Tube.Gather == nil {
						plain := math.Inf(1)
						for j := range cp.Tube.Segs {
							plain = min(plain, cp.Tube.Segs[j].Dist(p[0], p[1], p[2]))
						}
						if d != plain {
							t.Fatalf("primitive %d at %v: %v, want its nearest sub-segment's %v", i, p, d, plain)
						}
					}
					lose := d + 0.1*(rng.Float64()-0.5)
					if v := scenesculpt.EvalPrimSegs(cp, nil, lose, p[0], p[1], p[2]); v != d && (d < lose || v < lose) {
						t.Fatalf("primitive %d at %v: %v under %v, want %v", i, p, v, lose, d)
					}
				}
				// Asking which side of the mirror is nearer takes every distance exactly.
				for _, minK := range [2]float64{0, 0.05} {
					for _, weights := range [2]bool{false, true} {
						f.Blend(p[0], p[1], p[2], minK, got, nil, weights)
						f.Blend(p[0], p[1], p[2], minK, want, mirrored, weights)
						if !slices.Equal(got, want) {
							t.Fatalf("weights at %v over %v: %v, want %v", p, minK, got, want)
						}
					}
				}
			}
		})
	}
}
