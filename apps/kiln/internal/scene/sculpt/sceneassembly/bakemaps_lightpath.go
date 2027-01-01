package sceneassembly

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/lightpath"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// bakeLightSamples and bakeLightBounces are the defaults of BakeMapsOptions.LightSamples and LightBounces.
	bakeLightSamples = 64
	bakeLightBounces = 3
	// bakePathPasses is how often a path may enter, leave or be reflected inside a transmissive solid, which LightBounces does not count: a clear object takes two crossings to see through.
	bakePathPasses = 16
	// bakePathSkips is how many cut-out, blended or clear surfaces one ray looks through before it counts as blocked.
	bakePathSkips = 64
	// bakePathClamp bounds the light one sample may bring back after its second surface, so a few lucky paths do not leave bright dots.
	bakePathClamp = 10
	// bakeSoftRoughness is the least roughness a path finds after a matte surface. Highlights that sharp light only a few lucky paths, and a texel cannot tell them from softer ones (Kaplanyan and Dachsbacher, "Path Space Regularization for Holistic and Robust Light Transport", Eurographics 2013).
	bakeSoftRoughness = 0.55
)

// BakePassOptions configures BakePasses.
type BakePassOptions struct {
	// Size is the width and height of the atlas in texels.
	Size int
	// Glossy and Transmission choose the passes to bake.
	Glossy, Transmission bool
	// Samples is the paths per texel, and Bounces the surfaces that pass light on to the one a path starts at.
	Samples, Bounces int
	// Margin is how many texels the charts grow by.
	Margin int
	Seed   uint64
	Device string
}

// BakePass is the linear light one pass bakes onto an atlas, row by row from the top.
type BakePass struct {
	Name   string
	Texels []math3d.Vec3
}

// BakePasses bakes the light that the surfaces of scene reflect glossily and pass through onto the atlas of low, which holds the same surfaces with the atlas's UVs. Only lights with bake: static and mixed take part, mixed ones with what other surfaces reflect of them, as in the lightmaps of kiln bake.
func BakePasses(scene, low *scenemodel.Built, opts BakePassOptions) ([]BakePass, rendercore.DeviceInfo, []diag.Diagnostic, error) {
	res, err := BakeMaps(scene, low, BakeMapsOptions{
		Size:            opts.Size,
		Maps:            BakeMapSet{Glossy: opts.Glossy, Transmission: opts.Transmission},
		LightSamples:    opts.Samples,
		LightBounces:    opts.Bounces,
		LightBouncesSet: true,
		Margin:          opts.Margin,
		MarginSet:       true,
		Seed:            opts.Seed,
		Device:          opts.Device,
		passes:          true,
	})
	return res.passes, res.Device, passDiagnostics(scene), err
}

// passDiagnostics reports what the light passes leave out of scene.
func passDiagnostics(scene *scenemodel.Built) []diag.Diagnostic {
	var out []diag.Diagnostic
	seen := map[string]bool{}
	left := func(object, what, fix string) {
		if key := object + "\x00" + what; !seen[key] {
			seen[key] = true
			out = append(out, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeBakeInputIgnored,
				Stage:    diag.StageBake,
				Object:   object,
				Message:  "the light passes leave out " + what,
				Fix:      fix,
			})
		}
	}
	for _, d := range scene.Drawables {
		for pi := range d.Parts {
			m := &d.Parts[pi].Material
			if m.Clearcoat > 0 {
				left(d.Object, "the material's clearcoat", "lower the material's roughness if the coat is what should mirror")
			}
			if m.Shader != nil {
				left(d.Object, "the material's custom shader, and read its PBR inputs only", "set the PBR inputs to what the shader draws")
			}
		}
	}
	for _, l := range scene.Lights {
		if l.Projector != nil && (l.Doc.Bake == "static" || l.Doc.Bake == "mixed") {
			left(l.Object, "the image the light projects, and shine it evenly", "stand geometry in front of the light to shape it")
		}
	}
	return out
}

// bakePaths traces the light paths of the glossy and transmission maps.
type bakePaths struct {
	lights   []lightpath.Light
	sky      lightpath.Sky
	samples  int
	bounces  int
	seed     uint64
	eps, far float64
	// clear is set when a ray may pass through a surface of the scene.
	clear bool
}

// newBakePaths reads the lights and the sky of high: those kiln bake bakes for its passes, and otherwise every visible light, or the studio rig of the combined map when there is none.
func newBakePaths(high *scenemodel.Built, bvh *BakeBVH, opts *BakeMapsOptions, eps, diagLen float64) *bakePaths {
	g := &bakePaths{samples: opts.LightSamples, bounces: opts.LightBounces, seed: opts.Seed, eps: eps, far: max(4*diagLen, 10)}
	g.sky = lightpath.NewSky(&high.Environment)
	for _, l := range high.Lights {
		if l == nil || l.Node == nil || !scenecore4.NodeChainVisible(l.Node) || opts.passes && l.Doc.Bake != "static" && l.Doc.Bake != "mixed" {
			continue
		}
		if light, ok := lightpath.NewLight(l); ok {
			light.Indirect = opts.passes && l.Doc.Bake == "mixed"
			g.lights = append(g.lights, light)
		}
	}
	if !opts.passes {
		if len(g.lights) == 0 {
			rig := buildBakeLightingRig(nil, diagLen)
			g.sky.Ambient = rig.ambientColor
			for _, l := range rig.lights {
				g.lights = append(g.lights, lightpath.Sun(scenesculpt.Scale3(l.dirToLight, -1), scenesculpt.Scale3(l.color, l.intensity)))
			}
		} else if !high.Environment.Present {
			g.sky.Ambient = buildBakeLightingRig(high, diagLen).ambientColor
		}
	}
	g.clear = slices.ContainsFunc(bvh.mats, func(m bakeMaterial) bool { return m.hasAlpha() || m.transmission > 0 && m.thin })
	return g
}

// lightPath is one path of a texel on its way.
type lightPath struct {
	rand      lightpath.Rand
	orig, dir [3]float64
	// seen is how far along the ray the path has come, past the surfaces it looked through.
	seen  float64
	share [3]float64 // of the light met next that reaches the texel
	pdf   float64    // density the last surface picked dir with
	pick  float64    // chance that surface aimed at any one light instead
	decay [3]float64 // per metre of the solid the path is in
	// bounces, passes and skips count towards the limits.
	bounces, passes, skips int
	live, matte            bool // matte once the path has left a matte surface
	light                  [3]float64
}

// add brings light c to the texel.
func (p *lightPath) add(c [3]float64) {
	top := max(c[0], c[1], c[2])
	if !(top > 0) || math.IsInf(top, 0) {
		return
	}
	if p.bounces+p.passes > 0 && top > bakePathClamp {
		c = scenesculpt.Scale3(c, bakePathClamp/top)
	}
	for k := range 3 {
		p.light[k] += c[k]
	}
}

// pathShadow is light on its way from a light to a path's surface, unless something stands between them.
type pathShadow struct {
	orig, dir  [3]float64
	seen, dist float64
	light      [3]float64
	path       int
	skips      int
}

// pathScratch is what the texels one tracer bakes reuse.
type pathScratch struct {
	paths   []lightPath
	shadows []pathShadow
	live    []int
}

// pathPoint is a surface point a path scatters at.
type pathPoint struct {
	lightpath.Surface
	pos, flat [3]float64 // flat is the geometric normal on the viewer's side
	mat       *bakeMaterial
	rough     float64
}

// from returns where a ray leaving pt along dir starts.
func (pt *pathPoint) from(dir [3]float64, eps float64) [3]float64 {
	if scenecore3.Dot3(dir, pt.flat) < 0 {
		eps = -eps
	}
	return add3(pt.pos, scenesculpt.Scale3(pt.flat, eps))
}

// agrees reports whether dir leaves pt on the same side of the flat face as of the shaded one.
func (pt *pathPoint) agrees(dir [3]float64) bool {
	return (scenecore3.Dot3(dir, pt.flat) > 0) == (scenecore3.Dot3(dir, pt.Normal) > 0)
}

func add3(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mul3(a, b [3]float64) [3]float64 { return [3]float64{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }

// balance weighs a sample drawn with density a against the same one drawn with density b (Veach and Guibas's power heuristic, SIGGRAPH 1995).
func balance(a, b float64) float64 {
	r := b / a
	return 1 / (1 + r*r)
}

// newPathPoint prepares the surface tri shows at pos to a viewer along the unit vector v, scattering into lobes.
func newPathPoint(b *BakeBVH, tri *BakeTri, hs *bakeHitSample, pos, v [3]float64, lobes lightpath.Lobes) pathPoint {
	mat := &b.mats[tri.matIdx]
	pt := pathPoint{pos: pos, flat: tri.Fn, mat: mat, rough: hs.rough}
	inside := scenecore3.Dot3(v, tri.Fn) < 0
	if inside {
		pt.flat = scenesculpt.Scale3(tri.Fn, -1)
	}
	n := hs.normal
	if scenecore3.Dot3(n, pt.flat) < 0 {
		n = scenesculpt.Scale3(n, -1)
	}
	if scenecore3.Dot3(n, v) < 1e-3 {
		n = pt.flat
	}
	pt.Surface = lightpath.NewSurface(n, v, hs.base, hs.rough, hs.metal, hs.transmit, mat.ior, mat.thin, inside && hs.transmit > 0, lobes)
	return pt
}

// cover is how much of a surface with alpha a material draws.
func (m *bakeMaterial) cover(alpha float64) float64 {
	switch {
	case m.alphaHash || m.alphaMode == render3d.AlphaBlend:
		return alpha
	case m.alphaMode == render3d.AlphaMask && alpha < m.alphaCutoff:
		return 0
	}
	return 1
}

// shadeHit returns what b shows where a ray met it.
func (b *BakeBVH) shadeHit(hit scenecore1.BakeHit) (*BakeTri, bakeHitSample) {
	tri := &b.Tris[hit.TriIdx]
	w0 := 1 - hit.U - hit.V
	var n [3]float64
	for k := range 3 {
		n[k] = w0*tri.n0[k] + hit.U*tri.n1[k] + hit.V*tri.n2[k]
	}
	n = scenesculpt.Unit3(n)
	if scenecore3.Dot3(n, n) < 1e-12 {
		n = tri.Fn
	}
	return tri, b.shade(tri, w0, hit.U, hit.V, n)
}

// light returns the light the surface point hit of b, shaded as hs, sends along the unit vector v by the one lobe: what its lights, the sky and the other surfaces bring it. key names the texel's own random numbers.
func (g *bakePaths) light(tr *bakeTracer, b *BakeBVH, hit scenecore1.BakeHit, hs *bakeHitSample, v [3]float64, lobe lightpath.Lobes, key uint64) [3]float64 {
	tri := &b.Tris[hit.TriIdx]
	if scenecore3.Dot3(v, tri.Fn) < 0 {
		v = tri.Fn
	}
	pt := newPathPoint(b, tri, hs, hit.Pos, v, lobe)
	if pt.Dark() {
		return [3]float64{}
	}
	sc := &tr.path
	n := g.samples
	if cap(sc.paths) < n {
		sc.paths = make([]lightPath, n)
	}
	sc.paths = sc.paths[:n]
	sc.shadows = sc.shadows[:0]
	for i := range sc.paths {
		sc.paths[i] = lightPath{rand: lightpath.Seed(g.seed, key, uint64(lobe), uint64(i)), share: [3]float64{1, 1, 1}, pick: 1}
	}
	// spread turns the sample numbers into points spread evenly over the unit square, shifted for each texel and use.
	inv := 1 / float64(n)
	spread := func(use, i int) [2]float64 {
		r := lightpath.Seed(g.seed, key, uint64(lobe), uint64(n+use))
		_, a := math.Modf(float64(i)*inv + r.Float())
		_, b := math.Modf(radicalInverseBase2(uint32(i)) + r.Float())
		return [2]float64{a, b}
	}
	for li := range g.lights {
		l := &g.lights[li]
		switch {
		case l.Indirect:
		case l.Sized():
			for i := range sc.paths {
				g.aim(sc, i, &pt, l, 1, spread(li, i))
			}
			// One light at a time, so the shadow rays of a scene full of lamps stay a batch the GPU takes.
			g.arrive(tr, b)
		default:
			// Every sample of a light without a size is the same.
			sc.paths[0].share = [3]float64{float64(n), float64(n), float64(n)}
			g.aim(sc, 0, &pt, l, 1, [2]float64{})
			sc.paths[0].share = [3]float64{1, 1, 1}
		}
	}
	for i := range sc.paths {
		u := spread(len(g.lights), i)
		g.scatter(&sc.paths[i], &pt, [3]float64{0, u[0], u[1]})
	}
	g.arrive(tr, b)
	for g.step(tr, b) {
		g.arrive(tr, b)
	}
	var sum [3]float64
	for i := range sc.paths {
		sum = add3(sum, sc.paths[i].light)
	}
	return scenesculpt.Scale3(sum, inv)
}

// aim sends light from a point of l picked by u towards pt, where path i has come.
func (g *bakePaths) aim(sc *pathScratch, i int, pt *pathPoint, l *lightpath.Light, pick float64, u [2]float64) {
	p := &sc.paths[i]
	dir, dist, light, pdf, ok := l.Sample(pt.pos, u)
	if !ok || !pt.agrees(dir) {
		return
	}
	f, own := pt.Eval(dir)
	w := 1 / pick
	if pdf > 0 {
		w *= balance(pdf*pick, own)
	}
	light = scenesculpt.Scale3(mul3(mul3(p.share, f), light), w)
	if !(max(light[0], light[1], light[2]) > 0) {
		return
	}
	sc.shadows = append(sc.shadows, pathShadow{orig: pt.from(dir, g.eps), dir: dir, seen: g.eps, dist: min(dist, g.far) - g.eps, light: light, path: i})
}

// scatter sends path p on from pt in the direction u picks, or ends it.
func (g *bakePaths) scatter(p *lightPath, pt *pathPoint, u [3]float64) {
	dir, weight, pdf, lobe, ok := pt.Sample(u)
	p.live = ok && pt.agrees(dir)
	if !p.live {
		return
	}
	p.share = mul3(p.share, weight)
	p.matte = p.matte || lobe == lightpath.Diffuse || pt.rough >= bakeSoftRoughness
	p.orig, p.dir, p.seen, p.pdf = pt.from(dir, g.eps), dir, g.eps, pdf
	if lobe == lightpath.Transmission {
		p.passes++
		if !pt.Thin {
			p.decay = [3]float64{}
			if !pt.Inside {
				p.decay = pt.mat.decay
			}
		}
	} else if pt.Inside {
		p.passes++
	}
}

// arrive brings in the light nothing stands in the way of.
func (g *bakePaths) arrive(tr *bakeTracer, b *BakeBVH) {
	sc := &tr.path
	for len(sc.shadows) > 0 {
		rays := tr.rays(len(sc.shadows))
		for i := range sc.shadows {
			s := &sc.shadows[i]
			rays[i] = bakeRay{orig: s.orig, dir: s.dir, tMin: s.seen, tMax: max(s.dist, s.seen), any: !g.clear}
		}
		tr.trace(b, rays)
		left := sc.shadows[:0]
		for i := range rays {
			s := sc.shadows[i]
			if !rays[i].ok {
				sc.paths[s.path].add(s.light)
				continue
			}
			if !g.clear || s.skips >= bakePathSkips {
				continue
			}
			tri, hs := b.shadeHit(rays[i].hit)
			pt := newPathPoint(b, tri, &hs, rays[i].hit.Pos, scenesculpt.Scale3(s.dir, -1), lightpath.AllLobes)
			c := pt.mat.cover(hs.alpha)
			through := [3]float64{1 - c, 1 - c, 1 - c}
			if see, ok := pt.See(); ok {
				through = add3(through, scenesculpt.Scale3(see, c))
			}
			if s.light = mul3(s.light, through); max(s.light[0], s.light[1], s.light[2]) > 0 {
				s.seen = rays[i].hit.T + g.eps
				s.skips++
				left = append(left, s)
			}
		}
		sc.shadows = left
	}
}

// step takes every live path to the next surface it scatters at, and reports whether any is left.
func (g *bakePaths) step(tr *bakeTracer, b *BakeBVH) bool {
	sc := &tr.path
	sc.live = sc.live[:0]
	for i := range sc.paths {
		if sc.paths[i].live {
			sc.live = append(sc.live, i)
		}
	}
	if len(sc.live) == 0 {
		return false
	}
	rays := tr.rays(len(sc.live))
	for k, i := range sc.live {
		p := &sc.paths[i]
		rays[k] = bakeRay{orig: p.orig, dir: p.dir, tMin: p.seen, tMax: g.far}
	}
	tr.trace(b, rays)
	for k, i := range sc.live {
		g.meet(sc, i, b, &rays[k])
	}
	return true
}

// meet takes path i along its traced ray: past the lights it sees to the surface it ends at, where it scatters, or out of the scene.
func (g *bakePaths) meet(sc *pathScratch, i int, b *BakeBVH, r *bakeRay) {
	p := &sc.paths[i]
	end := math.Inf(1)
	if r.ok {
		end = r.hit.T
	}
	first := p.bounces+p.passes == 0
	for li := range g.lights {
		l := &g.lights[li]
		if !l.Sized() || first && l.Indirect {
			continue
		}
		if light, pdf, t := l.Hit(p.orig, p.dir, end); pdf > 0 && t >= p.seen {
			p.add(scenesculpt.Scale3(mul3(mul3(p.share, light), fade(p.decay, min(t, g.far)-p.seen)), balance(p.pdf, pdf*p.pick)))
		}
	}
	if !r.ok {
		p.add(mul3(p.share, g.sky.Radiance(p.dir)))
		p.live = false
		return
	}
	p.share = mul3(p.share, fade(p.decay, end-p.seen))
	tri, hs := b.shadeHit(r.hit)
	mat := &b.mats[tri.matIdx]
	// skip looks through the surface at the share of its light the path carries on with.
	skip := func(share [3]float64) {
		p.share = mul3(p.share, share)
		p.seen = end + g.eps
		p.skips++
		p.live = p.skips < bakePathSkips
	}
	if c := mat.cover(hs.alpha); c < 1 && p.rand.Float() >= c {
		skip([3]float64{1, 1, 1})
		return
	}
	v := scenesculpt.Scale3(p.dir, -1)
	if hs.emissive != ([3]float64{}) && (mat.doubleSided || scenecore3.Dot3(v, tri.Fn) > 0) {
		p.add(mul3(p.share, hs.emissive))
	}
	if p.matte && (hs.transmit == 0 || !mat.thin) {
		hs.rough = max(hs.rough, bakeSoftRoughness)
	}
	lobes := lightpath.AllLobes
	inside := hs.transmit > 0 && !mat.thin && scenecore3.Dot3(v, tri.Fn) < 0
	if p.bounces >= g.bounces {
		lobes = lightpath.Transmission
		if inside {
			lobes |= lightpath.Specular
		}
	}
	if p.passes >= bakePathPasses {
		lobes = 0
	}
	pt := newPathPoint(b, tri, &hs, r.hit.Pos, v, lobes)
	if see, ok := pt.See(); ok {
		q := min(max((see[0]+see[1]+see[2])/3, 0.05), 0.95)
		if p.rand.Float() < q {
			skip(scenesculpt.Scale3(see, 1/q))
			return
		}
		p.share = scenesculpt.Scale3(p.share, 1/(1-q))
		pt = newPathPoint(b, tri, &hs, r.hit.Pos, v, lobes&^lightpath.Transmission)
	}
	if pt.Dark() {
		p.live = false
		return
	}
	if n := len(g.lights); n > 0 {
		p.pick = 1 / float64(n)
		l := &g.lights[min(int(p.rand.Float()*float64(n)), n-1)]
		g.aim(sc, i, &pt, l, p.pick, [2]float64{p.rand.Float(), p.rand.Float()})
	}
	passes := p.passes
	g.scatter(p, &pt, [3]float64{p.rand.Float(), p.rand.Float(), p.rand.Float()})
	if p.passes == passes {
		p.bounces++
	}
}

// fade is the share of light left after d metres of a solid that takes decay of it per metre.
func fade(decay [3]float64, d float64) [3]float64 {
	if decay == ([3]float64{}) {
		return [3]float64{1, 1, 1}
	}
	return [3]float64{math.Exp(-decay[0] * d), math.Exp(-decay[1] * d), math.Exp(-decay[2] * d)}
}

// atlasFaceNormal returns the unit normal of triangle t of m placed by world, zero for one without area.
func atlasFaceNormal(m *render3d.Mesh, t scenesculpt.AtlasTri, world math3d.Mat4) [3]float64 {
	a, b, c := world.TransformPoint(m.Positions[t.Idx[0]]), world.TransformPoint(m.Positions[t.Idx[1]]), world.TransformPoint(m.Positions[t.Idx[2]])
	u, v := b.Sub(a), c.Sub(a)
	return scenesculpt.Unit3(scenecore3.Cross3([3]float64{float64(u.X), float64(u.Y), float64(u.Z)}, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}))
}

// setTransmission reads how part p's material lets light through.
func (m *bakeMaterial) setTransmission(mat *scenemodel.Material) {
	m.transmission = scenesculpt.ClampF64(float64(mat.Transmission), 0, 1)
	m.ior = float64(mat.EffectiveIOR())
	m.thin = mat.Volume.ThicknessFactor <= 0
	if d := float64(mat.Volume.AttenuationDistance); !m.thin && d > 0 && !math.IsInf(d, 0) {
		for k, c := range [3]float32{mat.Volume.AttenuationColor.X, mat.Volume.AttenuationColor.Y, mat.Volume.AttenuationColor.Z} {
			m.decay[k] = -math.Log(scenesculpt.ClampF64(float64(c), 1e-4, 1)) / d
		}
	}
}
