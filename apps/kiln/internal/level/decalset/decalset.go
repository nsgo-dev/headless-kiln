// Package decalset dresses a level with projected decals by rules, as level artists place Unreal DecalActors, Unity URP DecalProjectors and Godot Decal nodes for grime, cracks, puddles, leaks and impact marks; it is the engine of kiln decals.
package decalset

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
)

// The rules, in the order Plan places them.
const (
	RuleGrime   = "grime"
	RuleCracks  = "cracks"
	RulePuddles = "puddles"
	RuleLeaks   = "leaks"
	RuleImpacts = "impacts"
)

// Rules are the rules that sample the level, which -rules picks from; impacts come only from Options.Impacts.
var Rules = []string{RuleGrime, RuleCracks, RulePuddles, RuleLeaks}

// ImpactTypes are the marks an impact point can leave.
var ImpactTypes = []string{"scorch", "blood", "bullet-hole"}

// The surface classes of a triangle, by its normal's Y.
const (
	SurfaceFloor   = "floor"
	SurfaceWall    = "wall"
	SurfaceCeiling = "ceiling"
	SurfaceSlope   = "slope"
)

// Range is a closed interval of metres.
type Range [2]float64

// Box is an axis-aligned box decals keep out of.
type Box struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// Options are kiln decals' rules and limits.
type Options struct {
	// Rules are the sampling rules to run.
	Rules []string
	// Density multiplies every rule's decals per square metre of the surface it accepts; Densities sets a rule's own.
	Density   float64
	Densities map[string]float64
	// Sizes overrides a rule's decal width range in metres.
	Sizes map[string]Range
	// Max caps each rule's decals.
	Max  int
	Seed uint64
	// KeepOut are boxes no sampled decal reaches into; impacts ignore them.
	KeepOut []Box
	// Impacts are points that each get an ImpactType mark on the surface nearest them, within ImpactReach.
	Impacts     [][3]float64
	ImpactType  string
	ImpactReach float64
	// BaseHeight is how high above the floor below it a wall point counts as the wall's base, for grime.
	BaseHeight float64
	// MaxSlope is the steepest floor in degrees a puddle lies on.
	MaxSlope float64
	// Overhang is how far above a floor or along a wall an overhang may be for a leak under it.
	Overhang float64
	// Layers is the render layer mask of the receivers, 0 for every layer.
	Layers int
}

// DefaultOptions are kiln decals' defaults.
func DefaultOptions() Options {
	return Options{Rules: slices.Clone(Rules), Density: 1, Max: 64, Seed: 1, ImpactType: "scorch", ImpactReach: 2, BaseHeight: 0.6, MaxSlope: 6, Overhang: 2.5}
}

// ruleSpec is a rule's defaults: decals per square metre of accepted surface, width range, height as a share of width, and projection depth.
type ruleSpec struct {
	density float64
	size    Range
	aspect  Range
	depth   float64
}

var specs = map[string]ruleSpec{
	RuleGrime:   {density: 0.5, size: Range{0.8, 1.6}, aspect: Range{0.4, 0.6}, depth: 0.4},
	RuleCracks:  {density: 0.08, size: Range{0.4, 0.9}, aspect: Range{0.8, 1.2}, depth: 0.3},
	RulePuddles: {density: 0.06, size: Range{0.7, 1.5}, aspect: Range{0.6, 0.9}, depth: 0.3},
	RuleLeaks:   {density: 0.6, size: Range{0.3, 0.6}, aspect: Range{0.8, 1.2}, depth: 0.3},
	RuleImpacts: {size: Range{0.6, 1.0}, aspect: Range{0.9, 1.1}, depth: 0.5},
}

// Validate checks o's values.
func (o *Options) Validate() error {
	if len(o.Rules) == 0 && len(o.Impacts) == 0 {
		return errors.New("no rules and no impacts: nothing to place")
	}
	for _, r := range o.Rules {
		if !slices.Contains(Rules, r) {
			return fmt.Errorf("unknown rule %q (want %s)", r, strings.Join(Rules, ", "))
		}
	}
	if !(o.Density >= 0) || math.IsInf(o.Density, 0) {
		return fmt.Errorf("density must be finite and non-negative, got %v", o.Density)
	}
	for r, d := range o.Densities {
		if _, ok := specs[r]; !ok || r == RuleImpacts {
			return fmt.Errorf("unknown rule %q in densities", r)
		}
		if !(d >= 0) || math.IsInf(d, 0) {
			return fmt.Errorf("%s density must be finite and non-negative, got %v", r, d)
		}
	}
	for r, s := range o.Sizes {
		if _, ok := specs[r]; !ok {
			return fmt.Errorf("unknown rule %q in sizes", r)
		}
		if !(s[0] > 0) || !(s[1] >= s[0]) || math.IsInf(s[1], 0) {
			return fmt.Errorf("%s size must be 0 < min <= max, got %v:%v", r, s[0], s[1])
		}
	}
	if o.Max < 1 || o.Max > 10000 {
		return fmt.Errorf("max must be in [1, 10000], got %d", o.Max)
	}
	if !slices.Contains(ImpactTypes, o.ImpactType) {
		return fmt.Errorf("unknown impact type %q (want %s)", o.ImpactType, strings.Join(ImpactTypes, ", "))
	}
	for _, b := range o.KeepOut {
		for a := range 3 {
			if !(b.Max[a] >= b.Min[a]) {
				return fmt.Errorf("keep-out box %v..%v has a max below its min", b.Min, b.Max)
			}
		}
	}
	for name, v := range map[string]float64{"impact reach": o.ImpactReach, "base height": o.BaseHeight, "overhang": o.Overhang} {
		if !(v > 0) || math.IsInf(v, 0) {
			return fmt.Errorf("%s must be positive, got %v", name, v)
		}
	}
	if !(o.MaxSlope >= 0 && o.MaxSlope < 60) {
		return fmt.Errorf("max slope must be in [0, 60) degrees, got %v", o.MaxSlope)
	}
	if o.Layers < 0 || int64(o.Layers) > math.MaxUint32 {
		return fmt.Errorf("layers must be a 32-bit mask, got %d", o.Layers)
	}
	return nil
}

// Decal is one projected decal: a box centred on its target surface at Position, projecting along -Normal, with Right and Up spanning its texture and Size its width, height and depth in metres.
type Decal struct {
	ID       string     `json:"id"`
	Rule     string     `json:"rule"`
	Texture  string     `json:"texture"`
	Position [3]float64 `json:"position"`
	Normal   [3]float64 `json:"normal"`
	Up       [3]float64 `json:"up"`
	Right    [3]float64 `json:"right"`
	Size     [3]float64 `json:"size"`
	Surface  string     `json:"surface"`
	// Target is the index of the triangle the decal lands on, and TargetObject the scene object it belongs to.
	Target       int    `json:"target"`
	TargetObject string `json:"targetObject,omitempty"`
	// Occlusion is the share of hemisphere rays from the decal's centre that meet geometry nearby, high in concave corners.
	Occlusion float64 `json:"occlusion"`
}

// RuleCount is what one rule found and placed: the area of surface it accepts, the decals that area asks for at its density and the decals placed.
type RuleCount struct {
	Rule   string  `json:"rule"`
	Area   float64 `json:"area"`
	Wanted int     `json:"wanted"`
	Placed int     `json:"placed"`
	// Corners counts grime decals in concave corners.
	Corners int `json:"corners,omitempty"`
	// KeptOut counts candidates a keep-out box rejected.
	KeptOut int `json:"keptOut,omitempty"`
}

// Result is a plan: the decals in rule order, and the count of each rule run.
type Result struct {
	Triangles int         `json:"triangles"`
	Decals    []Decal     `json:"decals"`
	Counts    []RuleCount `json:"counts"`
	Layers    int         `json:"layers,omitempty"`
}

// Level is a level's world-space triangles and, optionally, the scene object each belongs to.
type Level struct {
	Tris    [][3][3]float64
	Objects []string
}

// surface holds a level's triangles with what the rules ask of them.
type surface struct {
	lvl     Level
	bvh     *scenecore7.SurfaceBVH
	normals [][3]float64
	areas   []float64
	class   []string
}

func newSurface(lvl Level) *surface {
	s := &surface{lvl: lvl, bvh: scenecore8.NewSurfaceBVH(lvl.Tris)}
	s.normals = make([][3]float64, len(lvl.Tris))
	s.areas = make([]float64, len(lvl.Tris))
	s.class = make([]string, len(lvl.Tris))
	for i, t := range lvl.Tris {
		c := cross(sub(t[1], t[0]), sub(t[2], t[0]))
		l := length(c)
		s.areas[i] = l / 2
		if l > 0 {
			s.normals[i] = scale(c, 1/l)
		}
		s.class[i] = classify(s.normals[i])
	}
	return s
}

func classify(n [3]float64) string {
	switch {
	case n[1] >= 0.7:
		return SurfaceFloor
	case n[1] <= -0.5:
		return SurfaceCeiling
	case math.Abs(n[1]) <= 0.3:
		return SurfaceWall
	}
	return SurfaceSlope
}

// hit is the nearest triangle the ray o + t·d meets for t in (tmin, tmax].
func (s *surface) hit(o, d [3]float64, tmin, tmax float64) (int, float64) {
	best, bt := -1, tmax
	s.bvh.Walk(o, d, tmin, tmax, func(ti int32) bool {
		if t, ok := scenecore6.RayTri(o, d, &s.bvh.Tris[ti]); ok && t > tmin && (t < bt || (t == bt && int(ti) < best)) {
			best, bt = int(ti), t
		}
		return true
	})
	return best, bt
}

// floorBelow is the height above the nearest floor straight under p, a point on a wall facing n, within reach. The floor must reach floorDepth out from the wall at that height, so the top of a pipe or a trim is not one.
func (s *surface) floorBelow(p, n [3]float64, reach float64) (float64, bool) {
	o := add(p, scale(n, 0.05))
	ti, t := s.hit(o, [3]float64{0, -1, 0}, 1e-6, reach)
	if ti < 0 || s.class[ti] != SurfaceFloor {
		return 0, false
	}
	y := o[1] - t
	far := add(p, scale(n, floorDepth))
	far[1] = y + 0.05
	if fi, ft := s.hit(far, [3]float64{0, -1, 0}, 0, 0.1); fi < 0 || s.class[fi] != SurfaceFloor || math.Abs(ft-0.05) > 0.03 {
		return 0, false
	}
	return p[1] - y, true
}

// floorDepth is how far out from a wall a surface under it must reach to be its floor.
const floorDepth = 0.5

// occlusion is the share of 16 cosine-weighted hemisphere rays from p within reach that meet geometry, by the vertex AO kiln vcolor bakes.
func (s *surface) occlusion(p, n [3]float64, reach float64) float64 {
	ao := scenevetclinic.ComputeVertexAO(s.bvh, [][3]float64{p}, [][3]float64{n}, nil, 16, 0.01, reach, 0)
	return 1 - ao[0]
}

// landing checks that a decal box centred at c facing n meets the level at c: a ray from its front face back along -n first reaches, at c, a triangle facing within 60 degrees of n; it returns that triangle.
func (s *surface) landing(c, n [3]float64, depth float64) (int, bool) {
	o := add(c, scale(n, depth/2))
	ti, t := s.hit(o, scale(n, -1), 0, depth)
	// The first surface the projection meets must be the one under the centre: anything in front of it, such as a ramp over a puddle, would take the decal too.
	if ti < 0 || dot(s.normals[ti], n) < 0.5 || math.Abs(t-depth/2) > 1e-3 {
		return -1, false
	}
	return ti, true
}

// sampler draws area-weighted points on the triangles of the classes it was made for.
type sampler struct {
	tris []int
	cdf  []float64
	area float64
}

func (s *surface) sampler(classes ...string) *sampler {
	sm := &sampler{}
	for i, c := range s.class {
		if slices.Contains(classes, c) && s.areas[i] > 1e-9 {
			sm.area += s.areas[i]
			sm.tris = append(sm.tris, i)
			sm.cdf = append(sm.cdf, sm.area)
		}
	}
	return sm
}

func (sm *sampler) draw(s *surface, rng *rand.Rand) (int, [3]float64) {
	k, _ := slices.BinarySearch(sm.cdf, rng.Float64()*sm.area)
	k = min(k, len(sm.tris)-1)
	ti := sm.tris[k]
	u, v := rng.Float64(), rng.Float64()
	if u+v > 1 {
		u, v = 1-u, 1-v
	}
	t := s.lvl.Tris[ti]
	return ti, add(t[0], add(scale(sub(t[1], t[0]), u), scale(sub(t[2], t[0]), v)))
}

// candidate is a decal a rule proposes before spacing and keep-outs.
type candidate struct {
	pos, normal, up [3]float64
	w, h            float64
	surface         string
	texture         string
	occlusion       float64
	corner          bool
	// chance is the likelihood the candidate is kept once it is valid, which weights where a rule's decals gather.
	chance float64
}

// planner places one rule's decals, keeping them apart and out of the keep-out boxes.
type planner struct {
	s      *surface
	o      Options
	rng    *rand.Rand
	placed []Decal
	count  RuleCount
}

func (p *planner) size(rule string) (float64, float64) {
	sp := specs[rule]
	r := sp.size
	if s, ok := p.o.Sizes[rule]; ok {
		r = s
	}
	w := r[0] + p.rng.Float64()*(r[1]-r[0])
	return w, w * (sp.aspect[0] + p.rng.Float64()*(sp.aspect[1]-sp.aspect[0]))
}

func (p *planner) density(rule string) float64 {
	if d, ok := p.o.Densities[rule]; ok {
		return d
	}
	return specs[rule].density * p.o.Density
}

func (p *planner) keptOut(c [3]float64, r float64) bool {
	for _, b := range p.o.KeepOut {
		var d2 float64
		for a := range 3 {
			if e := max(b.Min[a]-c[a], 0, c[a]-b.Max[a]); e > 0 {
				d2 += e * e
			}
		}
		if d2 <= r*r {
			return true
		}
	}
	return false
}

// accept adds c when it lands, stays clear of the rule's other decals and, unless exempt, of the keep-outs.
func (p *planner) accept(rule string, c candidate, exempt bool) bool {
	r := math.Hypot(c.w, c.h) / 2
	if !exempt && p.keptOut(c.pos, r) {
		p.count.KeptOut++
		return false
	}
	for _, d := range p.placed {
		if d.Rule != rule {
			continue
		}
		if dist(d.Position, c.pos) < 0.45*(max(d.Size[0], d.Size[1])+max(c.w, c.h)) {
			return false
		}
	}
	depth := specs[rule].depth
	ti, ok := p.s.landing(c.pos, c.normal, depth)
	if !ok {
		return false
	}
	right := normalize(cross(c.up, c.normal))
	d := Decal{Rule: rule, Texture: c.texture, Position: round6(c.pos), Normal: round6(c.normal), Up: round6(c.up), Right: round6(right), Size: [3]float64{r6(c.w), r6(c.h), depth}, Surface: c.surface, Target: ti, Occlusion: r6(c.occlusion)}
	if ti < len(p.s.lvl.Objects) {
		d.TargetObject = p.s.lvl.Objects[ti]
	}
	if c.corner {
		p.count.Corners++
	}
	p.placed = append(p.placed, d)
	p.count.Placed++
	return true
}

// probes is how many fixed samples estimate the area a rule accepts.
const probes = 600

// run estimates the share of the sampler's area that test accepts from probes samples, asks for density decals per square metre of it, and draws until they are placed or the attempts run out.
func (p *planner) run(rule string, sm *sampler, test func(ti int, pt [3]float64) (candidate, bool)) {
	p.count = RuleCount{Rule: rule}
	if sm.area == 0 {
		return
	}
	rng := p.rng
	p.rng = rand.New(rand.NewPCG(p.o.Seed, hashRule(rule)^0x5bd1e995))
	ok := 0
	for range probes {
		ti, pt := sm.draw(p.s, p.rng)
		if _, good := test(ti, pt); good {
			ok++
		}
	}
	p.rng = rng
	p.count.Area = r6(sm.area * float64(ok) / probes)
	p.count.Wanted = min(p.o.Max, int(math.Round(p.count.Area*p.density(rule))))
	if p.count.Wanted == 0 {
		return
	}
	for attempt := 0; attempt < 40*p.count.Wanted && p.count.Placed < p.count.Wanted; attempt++ {
		ti, pt := sm.draw(p.s, p.rng)
		c, good := test(ti, pt)
		if good && p.rng.Float64() < c.chance {
			p.accept(rule, c, false)
		}
	}
}

func hashRule(rule string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(rule); i++ {
		h = (h ^ uint64(rule[i])) * 1099511628211
	}
	return h
}

// Plan places the decals o's rules ask for on lvl. The same level and options give the same plan.
func Plan(lvl Level, o Options) (*Result, []diag.Diagnostic, error) {
	if err := o.Validate(); err != nil {
		return nil, nil, err
	}
	if len(lvl.Tris) == 0 {
		return nil, nil, errors.New("decals: the level has no triangles")
	}
	s := newSurface(lvl)
	res := &Result{Triangles: len(lvl.Tris), Decals: []Decal{}, Counts: []RuleCount{}, Layers: o.Layers}
	var ds []diag.Diagnostic
	p := &planner{s: s, o: o}
	cosSlope := math.Cos(o.MaxSlope * math.Pi / 180)
	walls, floors := s.sampler(SurfaceWall), s.sampler(SurfaceFloor)
	for _, rule := range Rules {
		if !slices.Contains(o.Rules, rule) {
			continue
		}
		p.rng = rand.New(rand.NewPCG(o.Seed, hashRule(rule)))
		switch rule {
		case RuleGrime:
			p.run(rule, walls, func(ti int, pt [3]float64) (candidate, bool) { return p.grime(ti, pt) })
		case RuleCracks:
			p.run(rule, walls, func(ti int, pt [3]float64) (candidate, bool) { return p.crack(ti, pt) })
		case RulePuddles:
			p.run(rule, floors, func(ti int, pt [3]float64) (candidate, bool) { return p.puddle(ti, pt, cosSlope) })
		case RuleLeaks:
			both := s.sampler(SurfaceWall, SurfaceFloor)
			p.run(rule, both, func(ti int, pt [3]float64) (candidate, bool) { return p.leak(ti, pt) })
		}
		if p.count.Wanted == 0 {
			ds = append(ds, diag.Diagnostic{Severity: diag.Info, Stage: diag.StageInspect, Code: diag.CodeDecalRuleEmpty, Field: "rules." + rule,
				Message: fmt.Sprintf("rule %s found %.3g square metres of surface for it and places no decals", rule, p.count.Area),
				Fix:     "a higher -density, or a level with the surfaces the rule looks for"})
		}
		res.Counts = append(res.Counts, p.count)
	}
	if len(o.Impacts) > 0 {
		p.rng = rand.New(rand.NewPCG(o.Seed, hashRule(RuleImpacts)))
		p.count = RuleCount{Rule: RuleImpacts, Wanted: len(o.Impacts)}
		for i, q := range o.Impacts {
			c, ok := p.impact(q)
			if !ok || !p.accept(RuleImpacts, c, true) {
				ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, Code: diag.CodeDecalImpactNoSurface, Field: fmt.Sprintf("impacts.%d", i),
					Message: fmt.Sprintf("impact %d at %g,%g,%g has no surface within %g m, or its mark would overlap an earlier one", i, q[0], q[1], q[2], o.ImpactReach),
					Fix:     "move the point onto a wall or floor, or raise -impact-reach"})
			}
		}
		res.Counts = append(res.Counts, p.count)
	}
	res.Decals = p.placed
	ids := map[string]int{}
	for i := range res.Decals {
		d := &res.Decals[i]
		ids[d.Rule]++
		d.ID = fmt.Sprintf("decal_%s_%02d", d.Rule, ids[d.Rule])
	}
	return res, ds, nil
}

// wallUp is world up flattened into the plane of a wall facing n.
func wallUp(n [3]float64) [3]float64 {
	u := sub([3]float64{0, 1, 0}, scale(n, n[1]))
	if length(u) < 1e-6 {
		return tangent(n)
	}
	return normalize(u)
}

// tangent is a unit vector across n.
func tangent(n [3]float64) [3]float64 {
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	return normalize(sub(ref, scale(n, dot(ref, n))))
}

// spun turns a tangent of n by a random angle about n.
func spun(n [3]float64, rng *rand.Rand) [3]float64 {
	t := tangent(n)
	a := rng.Float64() * 2 * math.Pi
	return normalize(add(scale(t, math.Cos(a)), scale(cross(n, t), math.Sin(a))))
}

// variants is how many textures each kind has; a decal picks one.
const variants = 3

func (p *planner) texture(kind string) string {
	return fmt.Sprintf("%s_%d", kind, 1+p.rng.IntN(variants))
}

// grime sits on a wall's base, its bottom on the floor, and is likelier where the base is a concave corner.
func (p *planner) grime(ti int, pt [3]float64) (candidate, bool) {
	n := p.s.normals[ti]
	h, ok := p.s.floorBelow(pt, n, p.o.BaseHeight)
	if !ok {
		return candidate{}, false
	}
	w, ht := p.size(RuleGrime)
	ht = min(ht, p.o.BaseHeight*1.5)
	floorY := pt[1] - h
	c := pt
	c[1] = floorY + ht/2
	occ := p.s.occlusion(add(c, [3]float64{0, -ht/2 + 0.05, 0}), n, 0.75)
	// Most of a wall's base is a corner with the floor; a second wall raises occlusion further, and with it the chance.
	return candidate{pos: c, normal: n, up: wallUp(n), w: w, h: ht, surface: SurfaceWall, texture: p.texture("grime"), occlusion: occ, corner: occ >= cornerOcclusion, chance: 0.25 + occ}, true
}

// cornerOcclusion is the occlusion above which a wall base counts as a concave corner where two walls meet the floor.
const cornerOcclusion = 0.5

// crack lands on a wall between knee and ceiling height above its floor.
func (p *planner) crack(ti int, pt [3]float64) (candidate, bool) {
	n := p.s.normals[ti]
	h, ok := p.s.floorBelow(pt, n, 6)
	if !ok || h < 0.4 || h > 2.6 {
		return candidate{}, false
	}
	w, ht := p.size(RuleCracks)
	return candidate{pos: pt, normal: n, up: spun(n, p.rng), w: w, h: ht, surface: SurfaceWall, texture: p.texture("crack"), chance: 1}, true
}

// puddle lies on a near-flat floor whose ring around it is as high or higher, so water would gather there, and which carries its whole footprint.
func (p *planner) puddle(ti int, pt [3]float64, cosSlope float64) (candidate, bool) {
	n := p.s.normals[ti]
	if n[1] < cosSlope {
		return candidate{}, false
	}
	w, ht := p.size(RulePuddles)
	up := spun(n, p.rng)
	right := cross(up, n)
	var ring float64
	for k := range 8 {
		a := float64(k) * math.Pi / 4
		off := add(scale(right, math.Cos(a)*w*0.45), scale(up, math.Sin(a)*ht*0.45))
		q := add(pt, off)
		o := add(q, [3]float64{0, 0.3, 0})
		hi, t := p.s.hit(o, [3]float64{0, -1, 0}, 0, 0.6)
		if hi < 0 || p.s.class[hi] != SurfaceFloor || p.s.normals[hi][1] < cosSlope {
			return candidate{}, false
		}
		y := o[1] - t
		if math.Abs(y-pt[1]) > 0.05 {
			return candidate{}, false
		}
		ring += y
	}
	// A point lower than its ring is likelier to hold water; one on a bump holds none.
	low := ring/8 - pt[1]
	if low < -0.005 {
		return candidate{}, false
	}
	return candidate{pos: pt, normal: n, up: up, w: w, h: ht, surface: SurfaceFloor, texture: p.texture("puddle"), chance: 0.35 + low*40}, true
}

// leak is a drip stain on a floor under an overhang within Overhang, or a streak down a wall from an overhang above it.
func (p *planner) leak(ti int, pt [3]float64) (candidate, bool) {
	n := p.s.normals[ti]
	if p.s.class[ti] == SurfaceFloor {
		o := add(pt, [3]float64{0, 0.02, 0})
		hi, _ := p.s.hit(o, [3]float64{0, 1, 0}, 0, p.o.Overhang)
		if hi < 0 || p.s.class[hi] != SurfaceCeiling {
			return candidate{}, false
		}
		w, ht := p.size(RuleLeaks)
		return candidate{pos: pt, normal: n, up: spun(n, p.rng), w: w, h: ht, surface: SurfaceFloor, texture: p.texture("drip"), chance: 1}, true
	}
	o := add(pt, scale(n, 0.1))
	hi, t := p.s.hit(o, [3]float64{0, 1, 0}, 0, min(p.o.Overhang, 1.5))
	if hi < 0 || p.s.class[hi] != SurfaceCeiling {
		return candidate{}, false
	}
	top := o[1] + t
	floor, ok := p.s.floorBelow(pt, n, 6)
	if !ok {
		return candidate{}, false
	}
	w, _ := p.size(RuleLeaks)
	room := top - (pt[1] - floor)
	ht := min(room, 0.6+p.rng.Float64()*0.8)
	if ht < 0.2 {
		return candidate{}, false
	}
	c := pt
	c[1] = top - ht/2
	return candidate{pos: c, normal: n, up: wallUp(n), w: w, h: ht, surface: SurfaceWall, texture: p.texture("streak"), chance: 1}, true
}

// impact lands an ImpactType mark on the surface nearest q, facing q.
func (p *planner) impact(q [3]float64) (candidate, bool) {
	ti, d := p.s.bvh.ClosestWithin(q, nil, p.o.ImpactReach)
	if ti < 0 {
		return candidate{}, false
	}
	t := p.s.lvl.Tris[ti]
	c, _, _ := scenecore4.ClosestPointOnTri(q, t[0], t[1], t[2])
	n := p.s.normals[ti]
	if d > 1e-6 && dot(n, sub(q, c)) < 0 {
		n = scale(n, -1)
	}
	w, ht := p.size(RuleImpacts)
	up := spun(n, p.rng)
	if p.s.class[ti] == SurfaceWall && p.o.ImpactType == "blood" {
		up = wallUp(n)
	}
	kind := p.o.ImpactType
	return candidate{pos: c, normal: n, up: up, w: w, h: ht, surface: classify(n), texture: p.texture(kind), occlusion: 0}, true
}

// Textures lists the textures the plan's decals use, sorted.
func (r *Result) Textures() []string {
	var out []string
	for _, d := range r.Decals {
		if !slices.Contains(out, d.Texture) {
			out = append(out, d.Texture)
		}
	}
	slices.SortFunc(out, cmp.Compare)
	return out
}

func add(a, b [3]float64) [3]float64           { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64           { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b [3]float64) float64              { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64  { return math.Sqrt(dot(a, a)) }
func dist(a, b [3]float64) float64 { return length(sub(a, b)) }
func normalize(a [3]float64) [3]float64 {
	if l := length(a); l > 0 {
		return scale(a, 1/l)
	}
	return a
}

func r6(v float64) float64 {
	v = math.Round(v*1e6) / 1e6
	if v == 0 {
		return 0
	}
	return v
}

func round6(a [3]float64) [3]float64 { return [3]float64{r6(a[0]), r6(a[1]), r6(a[2])} }
