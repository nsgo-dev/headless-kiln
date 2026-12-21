package scenevfx

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// Defaults and limits of BakeEmitter.
const (
	DefaultParticleBakeFPS      = 30
	DefaultParticleBakeSubsteps = 4
	MaxParticleBakeFrames       = 1200
	MaxParticleBakeSubsteps     = 32
	MaxParticleBakeSpawns       = 1_000_000
	// MaxParticleBakeSamples bounds recorded frames times the particles that can be alive at once, min(maxParticles, scheduled spawns), so a bake and its VAT stay within memory.
	MaxParticleBakeSamples = 4_000_000
)

// Why a baked particle stopped: it outlived its lifetime, it touched a collider with kill-on-hit set, or the bake ended with it alive.
const (
	ParticleEndAge   = "age"
	ParticleEndHit   = "hit"
	ParticleEndAlive = "alive"
)

// ParticleBakeSphere is a static sphere collider.
type ParticleBakeSphere struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

// ParticleBakeOptions configures BakeEmitter. Duration is the baked span in seconds; 0 bakes the definition's duration, plus its longest lifetime when it does not loop so every particle finishes. FPS is the number of recorded frames a second and Substeps the integration steps between them (0 picks the defaults). Ground, when set, is the height of a collider plane facing +Y; Spheres and Triangles (world space, such as a loaded GLB's) are static colliders. Bounce is the share of the normal speed a particle keeps off a collider and Friction its Coulomb friction coefficient, so a contact slows a particle along the collider by at most Friction times the change in its speed into it, which makes a sliding particle decelerate at Friction times the normal acceleration whatever the step, both in [0, 1]; KillOnHit removes a particle the moment it touches any collider.
type ParticleBakeOptions struct {
	Duration  float64
	FPS       int
	Substeps  int
	Ground    *float64
	Spheres   []ParticleBakeSphere
	Triangles [][3][3]float64
	Bounce    float64
	Friction  float64
	KillOnHit bool
}

// ParticleBakeFrame is every live particle at one recorded frame, in spawn order.
type ParticleBakeFrame struct {
	Time       float64
	IDs        []int
	Positions  [][3]float64
	Velocities [][3]float64
	Sizes      []float64
	Ages       []float64
	Colors     [][4]float64
}

// ParticleRecord is one spawned particle's life: when it spawned, the lifetime it drew, when and why it ended, and how many collider contacts it had.
type ParticleRecord struct {
	ID       int     `json:"id"`
	Spawn    float64 `json:"spawn"`
	Lifetime float64 `json:"lifetime"`
	End      float64 `json:"end"`
	Cause    string  `json:"cause"`
	Hits     int     `json:"hits"`
}

// ParticleBakeStats counts what a bake spawned and how it ended. Scheduled spawns are either Spawned or Dropped (skipped while maxParticles were alive), and every spawned particle either DiedOfAge, was KilledOnHit or is AliveAtEnd. Contacts counts collider contacts over all steps, and Bounds hold every recorded particle position.
type ParticleBakeStats struct {
	Frames       int           `json:"frames"`
	FPS          int           `json:"fps"`
	Substeps     int           `json:"substeps"`
	Duration     float64       `json:"duration"`
	Scheduled    int           `json:"scheduled"`
	Spawned      int           `json:"spawned"`
	Dropped      int           `json:"dropped"`
	DiedOfAge    int           `json:"diedOfAge"`
	KilledOnHit  int           `json:"killedOnHit"`
	AliveAtEnd   int           `json:"aliveAtEnd"`
	PeakAlive    int           `json:"peakAlive"`
	Contacts     int           `json:"contacts"`
	MaxPerFrame  int           `json:"maxPerFrame"`
	Colliders    int           `json:"colliders"`
	ColliderTris int           `json:"colliderTriangles,omitempty"`
	Bounds       EmitterBounds `json:"bounds"`
}

// ParticleBake is a time-stepped simulation of one emitter definition.
type ParticleBake struct {
	Definition EmitterDefinition
	Options    ParticleBakeOptions
	Frames     []ParticleBakeFrame
	Records    []ParticleRecord
	Stats      ParticleBakeStats
}

type bakeParticle struct {
	rec   int
	pos   [3]float64
	vel   [3]float64
	age   float64
	life  float64
	size  float64
	phase float64
}

type bakeSpawn struct {
	id int
	t  float64
}

// BakeEmitter simulates def over time at fixed steps: its burst at t = 0 and its rate (for the whole bake when it loops, for its duration when it does not), each particle drawing its lifetime, start point, cone direction, speed and size from a generator seeded by the definition's seed and the particle's id, moved by gravity, drag, turbulence and swirl, and colliding with the ground plane, spheres and triangles of opts. A spawn while maxParticles are alive is dropped. The same definition and options give the same bake on one architecture.
func BakeEmitter(def EmitterDefinition, opts ParticleBakeOptions) (*ParticleBake, error) {
	if err := validateBakeDefinition(def); err != nil {
		return nil, err
	}
	if opts.FPS == 0 {
		opts.FPS = DefaultParticleBakeFPS
	}
	if opts.Substeps == 0 {
		opts.Substeps = DefaultParticleBakeSubsteps
	}
	if opts.FPS < 1 || opts.FPS > 240 {
		return nil, fmt.Errorf("scene: particle bake fps must be in 1..240, got %d", opts.FPS)
	}
	if opts.Substeps < 1 || opts.Substeps > MaxParticleBakeSubsteps {
		return nil, fmt.Errorf("scene: particle bake substeps must be in 1..%d, got %d", MaxParticleBakeSubsteps, opts.Substeps)
	}
	duration := opts.Duration
	if duration == 0 {
		duration = def.Duration
		if !def.Looping {
			duration += def.Lifetime[1]
		}
	}
	if !isFiniteF64(duration) || duration <= 0 {
		return nil, fmt.Errorf("scene: particle bake duration must be finite and > 0, got %v", duration)
	}
	// Count frames in float first: a huge duration would overflow int, differently on each GOARCH.
	frames := math.Round(duration*float64(opts.FPS)) + 1
	if frames > MaxParticleBakeFrames {
		return nil, fmt.Errorf("scene: particle bake of %gs at %d fps is %g frames, more than %d", duration, opts.FPS, frames, MaxParticleBakeFrames)
	}
	frameCount := int(frames)
	if !isFiniteF64(opts.Bounce) || opts.Bounce < 0 || opts.Bounce > 1 {
		return nil, fmt.Errorf("scene: particle bake bounce must be in [0, 1], got %v", opts.Bounce)
	}
	if !isFiniteF64(opts.Friction) || opts.Friction < 0 || opts.Friction > 1 {
		return nil, fmt.Errorf("scene: particle bake friction must be in [0, 1], got %v", opts.Friction)
	}
	if opts.Ground != nil && !isFiniteF64(*opts.Ground) {
		return nil, fmt.Errorf("scene: particle bake ground height must be finite, got %v", *opts.Ground)
	}
	for i, s := range opts.Spheres {
		if !isFiniteF64(s.Radius) || s.Radius <= 0 || !finite3(s.Center) {
			return nil, fmt.Errorf("scene: particle bake sphere %d needs a finite centre and a radius > 0", i)
		}
	}
	mesh, err := newBakeMeshCollider(opts.Triangles)
	if err != nil {
		return nil, err
	}

	end := float64(frameCount-1) / float64(opts.FPS)
	spawns, err := bakeSpawnSchedule(def, end)
	if err != nil {
		return nil, err
	}
	if alive := min(def.Emission.MaxParticles, len(spawns)); alive > MaxParticleBakeSamples/frameCount {
		return nil, fmt.Errorf("scene: particle bake of %d frames with up to %d particles alive could record %d samples, more than %d; lower emission.maxParticles, -duration or -fps", frameCount, alive, frameCount*alive, MaxParticleBakeSamples)
	}

	b := &ParticleBake{Definition: def, Options: opts}
	b.Stats = ParticleBakeStats{Frames: frameCount, FPS: opts.FPS, Substeps: opts.Substeps, Duration: scenescatter.Round6(end), Scheduled: len(spawns), Colliders: len(opts.Spheres), ColliderTris: len(opts.Triangles)}
	if opts.Ground != nil {
		b.Stats.Colliders++
	}
	if mesh != nil {
		b.Stats.Colliders++
	}

	steps := (frameCount - 1) * opts.Substeps
	dt := 1.0 / float64(opts.FPS*opts.Substeps)
	var live []bakeParticle
	next := 0
	spawnUpTo := func(t float64) {
		for next < len(spawns) && spawns[next].t <= t {
			s := spawns[next]
			next++
			if len(live) >= def.Emission.MaxParticles {
				b.Stats.Dropped++
				continue
			}
			p := b.spawnParticle(s)
			if h := t - s.t; h > 0 {
				if !b.advance(&p, h, mesh) {
					continue
				}
			}
			live = append(live, p)
		}
		b.Stats.PeakAlive = max(b.Stats.PeakAlive, len(live))
	}

	spawnUpTo(0)
	b.recordFrame(live, 0)
	for step := 1; step <= steps; step++ {
		t := float64(step) * dt
		kept := live[:0]
		for i := range live {
			if b.advance(&live[i], dt, mesh) {
				kept = append(kept, live[i])
			}
		}
		live = kept
		spawnUpTo(t)
		if step%opts.Substeps == 0 {
			b.recordFrame(live, float64(step/opts.Substeps)/float64(opts.FPS))
		}
	}
	for _, p := range live {
		r := &b.Records[p.rec]
		r.Cause, r.End = ParticleEndAlive, scenescatter.Round6(end)
		b.Stats.AliveAtEnd++
	}
	b.Stats.Bounds = b.frameBounds()
	return b, nil
}

func validateBakeDefinition(def EmitterDefinition) error {
	e := def.Emission
	switch {
	case e.MaxParticles <= 0:
		return errors.New("scene: particle bake needs emission.maxParticles > 0")
	case e.Burst < 0 || !isFiniteF64(e.Rate) || e.Rate < 0:
		return errors.New("scene: particle bake needs emission.burst >= 0 and a finite emission.rate >= 0")
	case e.Burst > MaxParticleBakeSpawns:
		return fmt.Errorf("scene: particle bake burst of %d is more than %d spawns", e.Burst, MaxParticleBakeSpawns)
	case e.Burst == 0 && e.Rate == 0:
		return errors.New("scene: particle bake needs a burst or a rate")
	case !isFiniteF64(def.Lifetime[0]) || !isFiniteF64(def.Lifetime[1]) || def.Lifetime[0] <= 0 || def.Lifetime[1] < def.Lifetime[0]:
		return fmt.Errorf("scene: particle bake needs 0 < lifetime[0] <= lifetime[1], got %v", def.Lifetime)
	case !isFiniteF64(def.Duration) || def.Duration < 0:
		return fmt.Errorf("scene: particle bake needs a finite duration >= 0, got %v", def.Duration)
	case !finite3(def.Physics.Gravity) || !isFiniteF64(def.Physics.Drag) || !isFiniteF64(def.Physics.Turbulence) || !isFiniteF64(def.Physics.Swirl):
		return errors.New("scene: particle bake needs finite physics")
	}
	switch def.Shape.Type {
	case EmitterShapePoint, EmitterShapeCone, EmitterShapeSphere, EmitterShapeRing, EmitterShapeBox:
	default:
		return fmt.Errorf("scene: particle bake: unsupported emitter shape %q", def.Shape.Type)
	}
	return nil
}

// bakeSpawnSchedule lists every spawn up to end in time order: the burst at t = 0 with ids 0..burst-1, then rate spawn k at k/rate, jittered by up to 30% of the interval as the snapshot simulation jitters it, with id burst+k.
func bakeSpawnSchedule(def EmitterDefinition, end float64) ([]bakeSpawn, error) {
	var out []bakeSpawn
	for i := range def.Emission.Burst {
		out = append(out, bakeSpawn{id: i, t: 0})
	}
	if def.Emission.Rate > 0 {
		emitEnd := end
		if !def.Looping {
			emitEnd = math.Min(end, def.Duration)
		}
		interval := 1.0 / def.Emission.Rate
		n := int(math.Floor(emitEnd/interval)) + 1
		if n+len(out) > MaxParticleBakeSpawns {
			return nil, fmt.Errorf("scene: particle bake would schedule %d spawns, more than %d", n+len(out), MaxParticleBakeSpawns)
		}
		for k := range n {
			jr := newEmitterRNG(uint64(def.Seed) ^ uint64(k+1)*0x517cc1b727220a95)
			t := float64(k)*interval + (jr.Float64()-0.5)*0.6*interval
			t = math.Max(0, t)
			if t > emitEnd {
				continue
			}
			out = append(out, bakeSpawn{id: def.Emission.Burst + k, t: t})
		}
	}
	return out, nil
}

// spawnParticle draws a particle's lifetime, start point, direction, speed, size and turbulence phase in the snapshot simulation's order and records it.
func (b *ParticleBake) spawnParticle(s bakeSpawn) bakeParticle {
	def := b.Definition
	rng := newEmitterRNG(uint64(def.Seed) ^ uint64(s.id+1)*0x9e3779b97f4a7c15)
	life := rng.rangeF64(def.Lifetime[0], def.Lifetime[1])
	pos, dir := sampleEmitterShape(def.Shape, def.SpreadDeg, rng)
	spd := rng.rangeF64(def.InitialSpeed[0], def.InitialSpeed[1])
	size := rng.rangeF64(def.InitialSize[0], def.InitialSize[1])
	_ = rng.rangeF64(0, 2*math.Pi) // roll, drawn to keep the snapshot's order
	phase := rng.rangeF64(0, 2*math.Pi)
	if g := b.Options.Ground; g != nil && pos[1] < *g {
		pos[1] = *g
	}
	b.Records = append(b.Records, ParticleRecord{ID: s.id, Spawn: s.t, Lifetime: life})
	b.Stats.Spawned++
	return bakeParticle{rec: len(b.Records) - 1, pos: pos, vel: scaleVec3F64(dir, spd), life: life, size: size, phase: phase}
}

// advance steps p by h seconds, or to the end of its life when that comes first, and reports whether it is still alive.
func (b *ParticleBake) advance(p *bakeParticle, h float64, mesh *bakeMeshCollider) bool {
	dying := false
	if p.age+h >= p.life {
		h = p.life - p.age
		dying = true
	}
	if h > 0 {
		acc := bakeAccel(p.pos, p.vel, b.Definition.Physics, p.phase)
		for k := range 3 {
			p.vel[k] += acc[k] * h
		}
		from := p.pos
		for k := range 3 {
			p.pos[k] += p.vel[k] * h
		}
		p.age += h
		if b.collide(p, from, h, mesh) && b.Options.KillOnHit {
			r := &b.Records[p.rec]
			r.Cause, r.End = ParticleEndHit, r.Spawn+p.age
			b.Stats.KilledOnHit++
			return false
		}
	}
	if dying {
		r := &b.Records[p.rec]
		r.Cause, r.End = ParticleEndAge, r.Spawn+r.Lifetime
		b.Stats.DiedOfAge++
		return false
	}
	return true
}

// bakeMaxContacts bounds the sphere and mesh contacts resolved in one step; a step still hitting after that many stops at its last contact.
const bakeMaxContacts = 4

// collide resolves p's step of h seconds from from against the spheres and the mesh, then the ground last so no particle ends a step below it, and reports whether it touched any. A sphere or mesh contact reflects the velocity at the first collider the step meets and spends the rest of the step from there, so a particle slides along a slope or round a sphere instead of stopping at each contact.
func (b *ParticleBake) collide(p *bakeParticle, from [3]float64, h float64, mesh *bakeMeshCollider) bool {
	o := &b.Options
	hit := false
	start, pos := from, p.pos
	for i := range bakeMaxContacts {
		t, pt, n, ok := b.firstContact(start, pos, mesh)
		if !ok {
			break
		}
		hit = true
		p.vel = bakeReflect(p.vel, n, o.Bounce, o.Friction)
		start = addVec3F64(pt, scaleVec3F64(n, bakeSurfaceOffset))
		pos = start
		if i < bakeMaxContacts-1 {
			h *= 1 - t
			pos = addVec3F64(start, scaleVec3F64(p.vel, h))
		}
	}
	p.pos = pos
	if o.Ground != nil && p.pos[1] < *o.Ground {
		p.pos[1] = *o.Ground
		p.vel = bakeReflect(p.vel, [3]float64{0, 1, 0}, o.Bounce, o.Friction)
		hit = true
	}
	if hit {
		b.Records[p.rec].Hits++
		b.Stats.Contacts++
	}
	return hit
}

// firstContact is the earliest sphere or mesh contact of the segment from p0 to p1: the fraction of the segment before it, the contact point and the outward normal there.
func (b *ParticleBake) firstContact(p0, p1 [3]float64, mesh *bakeMeshCollider) (float64, [3]float64, [3]float64, bool) {
	best, found := math.Inf(1), false
	var bestPt, bestN [3]float64
	for _, s := range b.Options.Spheres {
		if t, pt, n, ok := sphereHit(p0, p1, s); ok && t < best {
			best, bestPt, bestN, found = t, pt, n, true
		}
	}
	if mesh != nil {
		if t, pt, n, ok := mesh.firstHit(p0, p1); ok && t < best {
			best, bestPt, bestN, found = t, pt, n, true
		}
	}
	return best, bestPt, bestN, found
}

// bakeSurfaceOffset lifts a particle off the sphere or triangle it hit so its next segment starts outside it.
const bakeSurfaceOffset = 1e-5

// sphereHit resolves a step from p0 to p1 against sphere s: a step that starts outside and enters or crosses the sphere stops where it first meets the surface, so a fast particle cannot pass through in one step, and a step that ends inside is pushed out radially at its end. It returns the fraction of the step before the contact, the contact point on the surface and the outward normal there.
func sphereHit(p0, p1 [3]float64, s ParticleBakeSphere) (float64, [3]float64, [3]float64, bool) {
	surface := func(p [3]float64) ([3]float64, [3]float64) {
		d := subVec3F64(p, s.Center)
		n := [3]float64{0, 1, 0}
		if dist := lenVec3F64(d); dist > 1e-12 {
			n = scaleVec3F64(d, 1/dist)
		}
		return addVec3F64(s.Center, scaleVec3F64(n, s.Radius)), n
	}
	r2 := s.Radius * s.Radius
	f := subVec3F64(p0, s.Center)
	c := f[0]*f[0] + f[1]*f[1] + f[2]*f[2] - r2
	if c > 0 {
		d := subVec3F64(p1, p0)
		a := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
		bh := f[0]*d[0] + f[1]*d[1] + f[2]*d[2]
		if disc := bh*bh - a*c; a > 0 && bh < 0 && disc >= 0 {
			if t := (-bh - math.Sqrt(disc)) / a; t <= 1 {
				t = max(t, 0)
				pt, n := surface(addVec3F64(p0, scaleVec3F64(d, t)))
				return t, pt, n, true
			}
		}
	}
	e := subVec3F64(p1, s.Center)
	if e[0]*e[0]+e[1]*e[1]+e[2]*e[2] >= r2 {
		return 0, [3]float64{}, [3]float64{}, false
	}
	pt, n := surface(p1)
	return 1, pt, n, true
}

// bakeReflect keeps bounce of v's speed into the surface with normal n, turned outward, and slows its speed along the surface by Coulomb friction: at most friction times the change in its normal speed, so the slowing scales with how hard the contact pushes rather than with how many steps it lasts.
func bakeReflect(v, n [3]float64, bounce, friction float64) [3]float64 {
	vn := v[0]*n[0] + v[1]*n[1] + v[2]*n[2]
	if vn >= 0 {
		return v
	}
	normal := scaleVec3F64(n, vn)
	tangent := subVec3F64(v, normal)
	keep := 0.0
	if tl := lenVec3F64(tangent); tl > 0 {
		keep = max(0, 1-friction*(1+bounce)*-vn/tl)
	}
	return subVec3F64(scaleVec3F64(tangent, keep), scaleVec3F64(normal, bounce))
}

// bakeAccel is the snapshot integrator's acceleration: gravity, linear drag, curl turbulence and swirl about Y.
func bakeAccel(pos, vel [3]float64, phys EmitterPhysicsSpec, phase float64) [3]float64 {
	acc := phys.Gravity
	if phys.Drag > 0 {
		for k := range 3 {
			acc[k] -= phys.Drag * vel[k]
		}
	}
	if phys.Turbulence > 0 {
		freq := phys.TurbulenceFreq
		if freq <= 0 {
			freq = 1.0
		}
		px := pos[0]*freq + phase
		py := pos[1]*freq + phase*1.31
		pz := pos[2]*freq + phase*0.73
		cx := (math.Cos(py) - math.Sin(pz)) + 0.45*(math.Cos(2*py+0.7)-math.Sin(2*pz-0.4))
		cy := (math.Cos(pz) - math.Sin(px)) + 0.45*(math.Cos(2*pz-0.5)-math.Sin(2*px+0.9))
		cz := (math.Cos(px) - math.Sin(py)) + 0.45*(math.Cos(2*px+0.3)-math.Sin(2*py-0.8))
		acc[0] += cx * phys.Turbulence * 0.5
		acc[1] += cy * phys.Turbulence * 0.5
		acc[2] += cz * phys.Turbulence * 0.5
	}
	if phys.Swirl != 0 {
		if r := math.Hypot(pos[0], pos[2]); r > 1e-4 {
			tx, tz := -pos[2]/r, pos[0]/r
			rx, rz := pos[0]/r, pos[2]/r
			acc[0] += tx*phys.Swirl - rx*(0.25*math.Abs(phys.Swirl))
			acc[2] += tz*phys.Swirl - rz*(0.25*math.Abs(phys.Swirl))
		}
	}
	return acc
}

func (b *ParticleBake) recordFrame(live []bakeParticle, t float64) {
	def := b.Definition
	f := ParticleBakeFrame{Time: t}
	for _, p := range live {
		norm := 0.0
		if p.life > 1e-9 {
			norm = emitterClamp01(p.age / p.life)
		}
		f.IDs = append(f.IDs, b.Records[p.rec].ID)
		f.Positions = append(f.Positions, p.pos)
		f.Velocities = append(f.Velocities, p.vel)
		f.Sizes = append(f.Sizes, p.size*EvaluateSizeOverLife(def.SizeOverLife, norm))
		f.Ages = append(f.Ages, p.age)
		f.Colors = append(f.Colors, EvaluateColorOverLife(def.ColorOverLife, norm))
	}
	b.Stats.MaxPerFrame = max(b.Stats.MaxPerFrame, len(live))
	b.Frames = append(b.Frames, f)
}

func (b *ParticleBake) frameBounds() EmitterBounds {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	seen := false
	for _, f := range b.Frames {
		for _, p := range f.Positions {
			seen = true
			for k := range 3 {
				lo[k] = math.Min(lo[k], p[k])
				hi[k] = math.Max(hi[k], p[k])
			}
		}
	}
	if !seen {
		o := b.Definition.Shape.Offset
		return EmitterBounds{Min: o, Max: o}
	}
	for k := range 3 {
		lo[k], hi[k] = scenescatter.Round6(lo[k]), scenescatter.Round6(hi[k])
	}
	return EmitterBounds{Min: lo, Max: hi}
}

func finite3(v [3]float64) bool {
	return isFiniteF64(v[0]) && isFiniteF64(v[1]) && isFiniteF64(v[2])
}
