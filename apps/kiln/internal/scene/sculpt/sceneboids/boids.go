package sceneboids

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Boid rule names, after the rules the Blender manual lists for a boid brain.
const (
	BoidRuleGoal           = "goal"
	BoidRuleAvoid          = "avoid"
	BoidRuleAvoidCollision = "avoid_collision"
	BoidRuleSeparate       = "separate"
	BoidRuleFlock          = "flock"
	BoidRuleFollowLeader   = "follow_leader"
	BoidRuleAverageSpeed   = "average_speed"
)

// Boid rule evaluation modes, after the manual's Rule Evaluation choices: average, random and fuzzy.
const (
	BoidEvalFuzzy   = "fuzzy"
	BoidEvalRandom  = "random"
	BoidEvalAverage = "average"
)

// BoidRules lists every rule SimulateBoids knows.
var BoidRules = []string{BoidRuleSeparate, BoidRuleFlock, BoidRuleGoal, BoidRuleAvoid, BoidRuleAvoidCollision, BoidRuleFollowLeader, BoidRuleAverageSpeed}

// BoidEvals lists the rule evaluation modes.
var BoidEvals = []string{BoidEvalFuzzy, BoidEvalRandom, BoidEvalAverage}

// Blender's boid defaults where Kiln has the same setting; the rest are chosen for game-scale flocks in metres.
const (
	DefaultBoidCount          = 24
	DefaultBoidFrames         = 120
	DefaultBoidFPS            = 24.0
	DefaultBoidSubsteps       = 2
	DefaultBoidMaxSpeed       = 10.0
	DefaultBoidMinSpeed       = 0.0
	DefaultBoidMaxAcc         = 0.5
	DefaultBoidMaxAngVel      = 0.5
	DefaultBoidBanking        = 1.0
	DefaultBoidPitch          = 1.0
	DefaultBoidFuzziness      = 0.5
	DefaultBoidSeparation     = 1.0
	DefaultBoidFlockRadius    = 4.0
	DefaultBoidLookAhead      = 1.0
	DefaultBoidAvoidRadius    = 6.0
	DefaultBoidAverageSpeed   = 0.5
	DefaultBoidWander         = 0.1
	DefaultBoidLeaderDistance = 1.5
)

const boidGravity = 9.81

// BoidRuleWeight is one rule of a boid brain with its weight: the share of its steering applied in fuzzy and random modes, its share of the mean in average mode, and its chance of being picked in random mode.
type BoidRuleWeight struct {
	Rule   string  `json:"rule"`
	Weight float64 `json:"weight"`
}

// BoidOptions configures SimulateBoids. Speeds are metres per second; MinSpeed, MaxAcc and MaxAngVel are relative, as in Blender: MinSpeed and MaxAcc (per second) to MaxSpeed, MaxAngVel to 180 degrees per second.
type BoidOptions struct {
	Count    int
	Frames   int
	FPS      float64
	Substeps int
	Seed     int64

	Rules     []BoidRuleWeight
	Eval      string
	Fuzziness float64

	MaxSpeed  float64
	MinSpeed  float64
	MaxAcc    float64
	MaxAngVel float64
	Banking   float64
	Pitch     float64
	// Height is the clearance kept above the world's surface below a boid; it applies only with a world.
	Height float64

	// Separation is the personal space radius of the separate rule.
	Separation float64
	// FlockRadius is the neighbourhood of the flock rule.
	FlockRadius float64
	// LookAhead is how many seconds ahead avoid_collision looks for the world and other boids.
	LookAhead float64
	// AvoidRadius is how near a predator has to be before the avoid rule flees it.
	AvoidRadius float64
	// AverageSpeed is the average_speed rule's speed relative to MaxSpeed; Wander its random heading change and Level how strongly it levels the flight.
	AverageSpeed float64
	Wander       float64
	Level        float64
	// LeaderDistance is how far behind the boid ahead a follow_leader boid keeps.
	LeaderDistance float64

	SpawnCenter [3]float64
	SpawnSize   [3]float64
	// Goal is the goal rule's target: one point, or a path the target travels along at constant speed over the clip.
	Goal [][3]float64
	// Predators are the points the avoid rule flees.
	Predators [][3]float64
	// BodyRadius is a boid's collision radius against the world and other boids.
	BodyRadius float64
	// Forward is the agent model's forward axis: +z (glTF's convention), -z, +x or -x.
	Forward string
	// Fields accelerate every boid after its brain steers, as on a 1 kg point, with the speed still capped at MaxSpeed.
	Fields []scenesculpt.ForceField
}

// BoidResult holds one sample per boid per frame.
type BoidResult struct {
	Times []float64
	Pos   [][][3]float64
	Vel   [][][3]float64
	Rot   [][][4]float64
	Stats BoidStats
}

// BoidStats summarizes a SimulateBoids run.
type BoidStats struct {
	Count         int     `json:"count"`
	Frames        int     `json:"frames"`
	FPS           float64 `json:"fps"`
	Steps         int     `json:"steps"`
	Eval          string  `json:"eval"`
	WorldTris     int     `json:"worldTris"`
	MinSeparation float64 `json:"minSeparation"`
	// MinSeparationSettled is the minimum after the first second, once the spawn has spread out.
	MinSeparationSettled float64 `json:"minSeparationSettled"`
	MeanSpeed            float64 `json:"meanSpeed"`
	MaxSpeed             float64 `json:"maxSpeed"`
	// WorldCollisions counts the steps a boid's move was stopped at the world's surface.
	WorldCollisions int `json:"worldCollisions"`
	// BoidOverlaps counts boid pairs per frame closer than two body radii.
	BoidOverlaps int `json:"boidOverlaps"`
	// RuleDecisions counts, per rule, the boid steps it decided (fuzzy and random) or took part in (average).
	RuleDecisions map[string]int `json:"ruleDecisions"`
	StartCentroid [3]float64     `json:"startCentroid"`
	EndCentroid   [3]float64     `json:"endCentroid"`
}

type boidWorld struct {
	gc *groundCollider
}

// nearest returns the nearest surface the ray o + t·d meets for t in (0, tmax], with its unit normal facing the ray's origin.
func (w *boidWorld) Nearest(o, d [3]float64, tmax float64) (float64, [3]float64, bool) {
	if w == nil || w.gc == nil {
		return 0, [3]float64{}, false
	}
	best, bestTri := math.Inf(1), int32(-1)
	w.gc.bvh.Walk(o, d, 0, tmax, func(ti int32) bool {
		if t, ok := scenecore6.RayTri(o, d, &w.gc.bvh.Tris[ti]); ok && t > 0 && t <= tmax && (t < best || t == best && ti < bestTri) {
			best, bestTri = t, ti
		}
		return true
	})
	if bestTri < 0 {
		return 0, [3]float64{}, false
	}
	n := w.gc.triNormals[bestTri]
	if scenecore3.Dot3(n, d) > 0 {
		n = scenesculpt.Scale3(n, -1)
	}
	return best, n, true
}

type boidGrid struct {
	cell  float64
	cells map[[3]int32][]int
}

func newBoidGrid(cell float64, pos [][3]float64) *boidGrid {
	g := &boidGrid{cell: cell, cells: make(map[[3]int32][]int, len(pos))}
	for i, p := range pos {
		k := g.Key(p)
		g.cells[k] = append(g.cells[k], i)
	}
	return g
}

func (g *boidGrid) Key(p [3]float64) [3]int32 {
	return [3]int32{int32(math.Floor(p[0] / g.cell)), int32(math.Floor(p[1] / g.cell)), int32(math.Floor(p[2] / g.cell))}
}

// near calls fn, in ascending index order, with every boid other than self in the 27 cells around p.
func (g *boidGrid) Near(p [3]float64, self int, buf []int, fn func(j int)) []int {
	k := g.Key(p)
	buf = buf[:0]
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				buf = append(buf, g.cells[[3]int32{k[0] + dx, k[1] + dy, k[2] + dz}]...)
			}
		}
	}
	slices.Sort(buf)
	for _, j := range buf {
		if j != self {
			fn(j)
		}
	}
	return buf
}

type boidSim struct {
	opts      BoidOptions
	world     *boidWorld
	rng       *rand.Rand
	pos, vel  [][3]float64
	latAcc    [][3]float64
	grid      *boidGrid
	buf       []int
	duration  float64
	pathLen   []float64
	decisions map[string]int
}

// SimulateBoids bakes Blender-style boid particle physics: every step each boid's brain evaluates its ordered rules from the previous state (fuzzy, random or average, as the manual's Rule Evaluation describes), and its body turns toward the wanted velocity no faster than MaxAngVel and changes speed no faster than MaxAcc. A world, when given, is avoided by look-ahead raycasts and stops any move that would cross its surface, and Height is kept above its surface below each boid. Boids fly only: there are no ground or land states.
func SimulateBoids(world *sceneclothedit1.Scene, opts BoidOptions) (*BoidResult, error) {
	if err := ValidateBoidOptions(&opts); err != nil {
		return nil, err
	}
	sim := &boidSim{opts: opts, rng: rand.New(rand.NewPCG(uint64(opts.Seed), 0x626f696473)), decisions: map[string]int{}}
	stats := BoidStats{Count: opts.Count, Frames: opts.Frames, FPS: opts.FPS, Eval: opts.Eval, RuleDecisions: sim.decisions}
	if world != nil {
		if world.Built == nil {
			return nil, errors.New("scene: boids world has no built scene")
		}
		gc, err := buildGroundCollider(world)
		if err != nil {
			return nil, fmt.Errorf("scene: boids world: %w", err)
		}
		sim.world = &boidWorld{gc: gc}
		stats.WorldTris = len(gc.bvh.Tris)
	}
	sim.duration = float64(opts.Frames-1) / opts.FPS
	if len(opts.Goal) > 1 {
		sim.pathLen = make([]float64, len(opts.Goal))
		for i := 1; i < len(opts.Goal); i++ {
			sim.pathLen[i] = sim.pathLen[i-1] + scenesculpt.Norm3(scenecore3.Sub3(opts.Goal[i], opts.Goal[i-1]))
		}
	}
	sim.spawn()

	res := &BoidResult{
		Times: make([]float64, opts.Frames),
		Pos:   make([][][3]float64, opts.Count),
		Vel:   make([][][3]float64, opts.Count),
		Rot:   make([][][4]float64, opts.Count),
	}
	for i := range opts.Count {
		res.Pos[i] = make([][3]float64, opts.Frames)
		res.Vel[i] = make([][3]float64, opts.Frames)
		res.Rot[i] = make([][4]float64, opts.Frames)
	}
	dt := 1 / (opts.FPS * float64(opts.Substeps))
	settledFrom := int(math.Ceil(opts.FPS))
	stats.MinSeparation, stats.MinSeparationSettled = math.Inf(1), math.Inf(1)
	var speedSum float64
	for f := range opts.Frames {
		if f > 0 {
			for range opts.Substeps {
				sim.Step(float64(f-1)/opts.FPS, dt, &stats)
				stats.Steps++
			}
		}
		res.Times[f] = float64(f) / opts.FPS
		for i := range opts.Count {
			res.Pos[i][f] = sim.pos[i]
			res.Vel[i][f] = sim.vel[i]
			q := sim.orientation(i)
			if f > 0 {
				if p := res.Rot[i][f-1]; p[0]*q[0]+p[1]*q[1]+p[2]*q[2]+p[3]*q[3] < 0 {
					q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
				}
			}
			res.Rot[i][f] = q
			s := scenesculpt.Norm3(sim.vel[i])
			speedSum += s
			stats.MaxSpeed = math.Max(stats.MaxSpeed, s)
		}
		minSep, overlaps := sim.separation()
		stats.BoidOverlaps += overlaps
		stats.MinSeparation = math.Min(stats.MinSeparation, minSep)
		if f >= settledFrom || opts.Frames <= settledFrom && f == opts.Frames-1 {
			stats.MinSeparationSettled = math.Min(stats.MinSeparationSettled, minSep)
		}
	}
	stats.MeanSpeed = scenescatter.Round6(speedSum / float64(opts.Count*opts.Frames))
	stats.MaxSpeed = scenescatter.Round6(stats.MaxSpeed)
	if math.IsInf(stats.MinSeparation, 1) {
		stats.MinSeparation, stats.MinSeparationSettled = 0, 0
	}
	stats.MinSeparation, stats.MinSeparationSettled = scenescatter.Round6(stats.MinSeparation), scenescatter.Round6(stats.MinSeparationSettled)
	for f, dst := range []*[3]float64{&stats.StartCentroid, &stats.EndCentroid} {
		frame := f * (opts.Frames - 1)
		for i := range opts.Count {
			*dst = scenecore1.Add3(*dst, res.Pos[i][frame])
		}
		*dst = [3]float64{scenescatter.Round6(dst[0] / float64(opts.Count)), scenescatter.Round6(dst[1] / float64(opts.Count)), scenescatter.Round6(dst[2] / float64(opts.Count))}
	}
	res.Stats = stats
	return res, nil
}

// ValidateBoidOptions checks o as SimulateBoids does, filling in the default forward axis.
func ValidateBoidOptions(o *BoidOptions) error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.Count < 1:
		return fmt.Errorf("scene: boids count must be >= 1, got %d", o.Count)
	case o.Frames < 1:
		return fmt.Errorf("scene: boids frames must be >= 1, got %d", o.Frames)
	case !finite(o.FPS) || o.FPS <= 0:
		return fmt.Errorf("scene: boids fps must be > 0, got %v", o.FPS)
	case o.Substeps < 1:
		return fmt.Errorf("scene: boids substeps must be >= 1, got %d", o.Substeps)
	case !finite(o.MaxSpeed) || o.MaxSpeed <= 0:
		return fmt.Errorf("scene: boids max speed must be > 0, got %v", o.MaxSpeed)
	case !finite(o.MinSpeed) || o.MinSpeed < 0 || o.MinSpeed > 1:
		return fmt.Errorf("scene: boids min speed must be in [0, 1] of max speed, got %v", o.MinSpeed)
	case !finite(o.MaxAcc) || o.MaxAcc <= 0:
		return fmt.Errorf("scene: boids max acceleration must be > 0, got %v", o.MaxAcc)
	case !finite(o.MaxAngVel) || o.MaxAngVel <= 0:
		return fmt.Errorf("scene: boids max angular velocity must be > 0, got %v", o.MaxAngVel)
	case !finite(o.Banking) || o.Banking < 0:
		return fmt.Errorf("scene: boids banking must be >= 0, got %v", o.Banking)
	case !finite(o.Pitch) || o.Pitch < 0 || o.Pitch > 1:
		return fmt.Errorf("scene: boids pitch must be in [0, 1], got %v", o.Pitch)
	case !finite(o.Height) || o.Height < 0:
		return fmt.Errorf("scene: boids height must be >= 0, got %v", o.Height)
	case !finite(o.Fuzziness) || o.Fuzziness < 0:
		return fmt.Errorf("scene: boids fuzziness must be >= 0, got %v", o.Fuzziness)
	}
	for name, v := range map[string]float64{"separation": o.Separation, "flock radius": o.FlockRadius, "look-ahead": o.LookAhead, "avoid radius": o.AvoidRadius, "leader distance": o.LeaderDistance, "body radius": o.BodyRadius, "average speed": o.AverageSpeed, "wander": o.Wander} {
		if !finite(v) || v < 0 {
			return fmt.Errorf("scene: boids %s must be finite and >= 0, got %v", name, v)
		}
	}
	if !finite(o.Level) || o.Level < 0 || o.Level > 1 {
		return fmt.Errorf("scene: boids level must be in [0, 1], got %v", o.Level)
	}
	for a := range 3 {
		if !finite(o.SpawnCenter[a]) || !finite(o.SpawnSize[a]) || o.SpawnSize[a] < 0 {
			return fmt.Errorf("scene: boids spawn box must be finite with sizes >= 0, got center %v size %v", o.SpawnCenter, o.SpawnSize)
		}
	}
	if !slices.Contains(BoidEvals, o.Eval) {
		return fmt.Errorf("scene: boids eval must be one of %s, got %q", strings.Join(BoidEvals, ", "), o.Eval)
	}
	if len(o.Rules) == 0 {
		return errors.New("scene: boids need at least one rule")
	}
	seen := map[string]bool{}
	var total float64
	for _, r := range o.Rules {
		if !slices.Contains(BoidRules, r.Rule) {
			return fmt.Errorf("scene: unknown boid rule %q (want %s)", r.Rule, strings.Join(BoidRules, ", "))
		}
		if seen[r.Rule] {
			return fmt.Errorf("scene: boid rule %q is listed twice", r.Rule)
		}
		seen[r.Rule] = true
		if !finite(r.Weight) || r.Weight < 0 {
			return fmt.Errorf("scene: boid rule %q weight must be finite and >= 0, got %v", r.Rule, r.Weight)
		}
		total += r.Weight
	}
	if total <= 0 {
		return errors.New("scene: boid rule weights must have a positive sum")
	}
	if seen[BoidRuleGoal] && len(o.Goal) == 0 {
		return errors.New("scene: the goal rule needs a goal point or path")
	}
	if seen[BoidRuleAvoid] && len(o.Predators) == 0 {
		return errors.New("scene: the avoid rule needs at least one predator")
	}
	for _, pts := range [][][3]float64{o.Goal, o.Predators} {
		for _, p := range pts {
			if !finite(p[0]) || !finite(p[1]) || !finite(p[2]) {
				return fmt.Errorf("scene: boids points must be finite, got %v", p)
			}
		}
	}
	if err := scenesculpt.ValidateForceFields(o.Fields); err != nil {
		return fmt.Errorf("scene: boids %w", err)
	}
	switch o.Forward {
	case "":
		o.Forward = "+z"
	case "+z", "-z", "+x", "-x":
	default:
		return fmt.Errorf("scene: boids forward axis must be +z, -z, +x or -x, got %q", o.Forward)
	}
	return nil
}

func (s *boidSim) uniform(lo, hi float64) float64 { return lo + (hi-lo)*s.rng.Float64() }

// randUnit returns a uniformly distributed unit vector.
func (s *boidSim) randUnit() [3]float64 {
	for {
		v := [3]float64{s.uniform(-1, 1), s.uniform(-1, 1), s.uniform(-1, 1)}
		if l := scenesculpt.Norm3(v); l > 1e-6 && l <= 1 {
			return scenesculpt.Scale3(v, 1/l)
		}
	}
}

func (s *boidSim) spawn() {
	o := s.opts
	s.pos = make([][3]float64, o.Count)
	s.vel = make([][3]float64, o.Count)
	s.latAcc = make([][3]float64, o.Count)
	minGap := 0.5 * math.Max(o.Separation, 2*o.BodyRadius)
	speed := math.Max(0.5, o.MinSpeed) * o.MaxSpeed
	for i := range o.Count {
		var p [3]float64
		for try := range 30 {
			for a := range 3 {
				p[a] = o.SpawnCenter[a] + o.SpawnSize[a]*(s.rng.Float64()-0.5)
			}
			clear := true
			for j := range i {
				if scenesculpt.Norm3(scenecore3.Sub3(p, s.pos[j])) < minGap {
					clear = false
					break
				}
			}
			if clear || try == 29 {
				break
			}
		}
		s.pos[i] = s.keepHeight(p, &s.vel[i])
		yaw := s.uniform(0, 2*math.Pi)
		s.vel[i] = [3]float64{math.Sin(yaw) * speed, 0, math.Cos(yaw) * speed}
	}
}

// goalAt returns where the goal is at time t: the point, or the point that far along the path.
func (s *boidSim) goalAt(t float64) [3]float64 {
	g := s.opts.Goal
	if len(g) == 1 || s.duration <= 0 {
		return g[0]
	}
	want := s.pathLen[len(g)-1] * math.Min(1, math.Max(0, t/s.duration))
	for i := 1; i < len(g); i++ {
		if want <= s.pathLen[i] || i == len(g)-1 {
			seg := s.pathLen[i] - s.pathLen[i-1]
			if seg <= 0 {
				return g[i]
			}
			u := (want - s.pathLen[i-1]) / seg
			return scenecore1.Add3(g[i-1], scenesculpt.Scale3(scenecore3.Sub3(g[i], g[i-1]), u))
		}
	}
	return g[len(g)-1]
}

func boidDir(v [3]float64) ([3]float64, float64) {
	l := scenesculpt.Norm3(v)
	if l < 1e-9 {
		return [3]float64{0, 0, 1}, 0
	}
	return scenesculpt.Scale3(v, 1/l), l
}

// rule returns the velocity boid i wants by one rule, and whether the rule applies.
func (s *boidSim) rule(name string, i int, t float64) ([3]float64, bool) {
	o := s.opts
	p, v := s.pos[i], s.vel[i]
	dir, speed := boidDir(v)
	switch name {
	case BoidRuleSeparate:
		var push [3]float64
		if o.Separation <= 0 {
			return v, false
		}
		s.buf = s.grid.Near(p, i, s.buf, func(j int) {
			d := scenecore3.Sub3(p, s.pos[j])
			if l := scenesculpt.Norm3(d); l < o.Separation && l > 1e-9 {
				push = scenecore1.Add3(push, scenesculpt.Scale3(d, (o.Separation-l)/(o.Separation*l)))
			}
		})
		if scenesculpt.Norm3(push) == 0 {
			return v, false
		}
		// Straight away from the crowding at full speed.
		pd, _ := boidDir(push)
		return scenesculpt.Scale3(pd, o.MaxSpeed), true

	case BoidRuleFlock:
		var c, av [3]float64
		n := 0
		s.buf = s.grid.Near(p, i, s.buf, func(j int) {
			if scenesculpt.Norm3(scenecore3.Sub3(s.pos[j], p)) < o.FlockRadius {
				c, av = scenecore1.Add3(c, s.pos[j]), scenecore1.Add3(av, s.vel[j])
				n++
			}
		})
		if n == 0 {
			return v, false
		}
		c, av = scenesculpt.Scale3(c, 1/float64(n)), scenesculpt.Scale3(av, 1/float64(n))
		return scenecore1.Add3(av, scenecore3.Sub3(c, p)), true

	case BoidRuleGoal:
		d := scenecore3.Sub3(s.goalAt(t), p)
		l := scenesculpt.Norm3(d)
		if l < 1e-6 {
			return v, false
		}
		arrive := math.Max(1, 2*o.Separation)
		return scenesculpt.Scale3(d, o.MaxSpeed*math.Min(1, l/arrive)/l), true

	case BoidRuleAvoid:
		var flee [3]float64
		for _, q := range o.Predators {
			d := scenecore3.Sub3(p, q)
			if l := scenesculpt.Norm3(d); l < o.AvoidRadius && l > 1e-9 {
				flee = scenecore1.Add3(flee, scenesculpt.Scale3(d, (o.AvoidRadius-l)/(o.AvoidRadius*l)))
			}
		}
		if scenesculpt.Norm3(flee) == 0 {
			return v, false
		}
		fd, _ := boidDir(flee)
		return scenesculpt.Scale3(fd, o.MaxSpeed), true

	case BoidRuleAvoidCollision:
		reach := speed*o.LookAhead + o.BodyRadius
		if th, n, hit := s.world.Nearest(p, dir, reach); hit && reach > 0 {
			urgency := 1 - th/reach
			tangent := scenecore3.Sub3(dir, scenesculpt.Scale3(n, scenecore3.Dot3(dir, n)))
			if scenesculpt.Norm3(tangent) < 1e-6 {
				tangent = scenecore3.Cross3(n, [3]float64{0, 1, 0})
				if scenesculpt.Norm3(tangent) < 1e-6 {
					tangent = scenecore3.Cross3(n, [3]float64{1, 0, 0})
				}
			}
			td, _ := boidDir(tangent)
			wd, _ := boidDir(scenecore1.Add3(td, scenesculpt.Scale3(n, 2*urgency)))
			return scenesculpt.Scale3(wd, math.Max(speed*(1-0.5*urgency), o.MinSpeed*o.MaxSpeed)), true
		}
		// Steer away from the boid this one would pass nearest within the look-ahead.
		bestT, found := math.Inf(1), [3]float64{}
		s.buf = s.grid.Near(p, i, s.buf, func(j int) {
			r, u := scenecore3.Sub3(s.pos[j], p), scenecore3.Sub3(s.vel[j], v)
			uu := scenecore3.Dot3(u, u)
			if uu < 1e-12 {
				return
			}
			tca := -scenecore3.Dot3(r, u) / uu
			if tca <= 0 || tca > o.LookAhead || tca >= bestT {
				return
			}
			if miss := scenecore1.Add3(r, scenesculpt.Scale3(u, tca)); scenesculpt.Norm3(miss) < 2*o.BodyRadius {
				bestT, found = tca, miss
			}
		})
		if math.IsInf(bestT, 1) {
			return v, false
		}
		away, l := boidDir(scenesculpt.Scale3(found, -1))
		if l < 1e-9 {
			away = scenecore3.Cross3(dir, [3]float64{0, 1, 0})
			away, _ = boidDir(away)
		}
		wd, _ := boidDir(scenecore1.Add3(dir, scenesculpt.Scale3(away, 1-bestT/o.LookAhead)))
		return scenesculpt.Scale3(wd, speed), true

	case BoidRuleFollowLeader:
		if i == 0 {
			return v, false
		}
		lp, lv := s.pos[i-1], s.vel[i-1]
		ld, _ := boidDir(lv)
		target := scenecore3.Sub3(lp, scenesculpt.Scale3(ld, o.LeaderDistance))
		return scenecore1.Add3(lv, scenecore3.Sub3(target, p)), true

	case BoidRuleAverageSpeed:
		wd := scenecore1.Add3(dir, scenesculpt.Scale3(s.randUnit(), o.Wander))
		wd[1] *= 1 - o.Level
		wd, _ = boidDir(wd)
		return scenesculpt.Scale3(wd, o.AverageSpeed*o.MaxSpeed), true
	}
	return v, false
}

// brain returns the velocity boid i wants at time t from its rules, read in their listed order, and counts the rules that decided it. Following the manual's Rule Evaluation: average takes the weighted mean of the velocities the applicable rules want; random picks one applicable rule with probability proportional to its weight; fuzzy takes the first rule whose weighted steering (the change of velocity it asks for, relative to MaxSpeed) exceeds Fuzziness, and when none does, blends the applicable rules by weight as average does. In random and fuzzy modes a rule's weight is the share of its steering applied. A boid no rule applies to keeps its velocity.
func (s *boidSim) brain(i int, t float64) [3]float64 {
	o := s.opts
	v := s.vel[i]
	type want struct {
		name string
		w    float64
		vel  [3]float64
	}
	var applicable []want
	for _, r := range o.Rules {
		if r.Weight <= 0 {
			continue
		}
		if wv, ok := s.rule(r.Rule, i, t); ok {
			applicable = append(applicable, want{r.Rule, r.Weight, wv})
		}
	}
	if len(applicable) == 0 {
		return v
	}
	steer := func(a want) [3]float64 {
		return scenecore1.Add3(v, scenesculpt.Scale3(scenecore3.Sub3(a.vel, v), a.w))
	}
	blend := func() [3]float64 {
		var sum [3]float64
		var total float64
		for _, a := range applicable {
			sum = scenecore1.Add3(sum, scenesculpt.Scale3(a.vel, a.w))
			total += a.w
			s.decisions[a.name]++
		}
		return scenesculpt.Scale3(sum, 1/total)
	}
	switch o.Eval {
	case BoidEvalAverage:
		return blend()
	case BoidEvalRandom:
		var total float64
		for _, a := range applicable {
			total += a.w
		}
		pick := s.rng.Float64() * total
		chosen := applicable[len(applicable)-1]
		for _, a := range applicable {
			if pick < a.w {
				chosen = a
				break
			}
			pick -= a.w
		}
		s.decisions[chosen.name]++
		return steer(chosen)
	}
	for _, a := range applicable {
		if a.w*scenesculpt.Norm3(scenecore3.Sub3(a.vel, v)) > o.Fuzziness*o.MaxSpeed {
			s.decisions[a.name]++
			return steer(a)
		}
	}
	return blend()
}

// turn rotates the unit vector from toward the unit vector to by at most maxAngle radians.
func boidTurn(from, to [3]float64, maxAngle float64) [3]float64 {
	c := math.Max(-1, math.Min(1, scenecore3.Dot3(from, to)))
	ang := math.Acos(c)
	if ang <= maxAngle {
		return to
	}
	axis := scenecore3.Cross3(from, to)
	if scenesculpt.Norm3(axis) < 1e-9 {
		if axis = scenecore3.Cross3(from, [3]float64{0, 1, 0}); scenesculpt.Norm3(axis) < 1e-9 {
			axis = scenecore3.Cross3(from, [3]float64{1, 0, 0})
		}
	}
	axis, _ = boidDir(axis)
	out, _ := boidDir(scenescatter.QuatRotateVec(scenescatter.QuatFromAxisAngle(axis, maxAngle), from))
	return out
}

func (s *boidSim) Step(t, dt float64, stats *BoidStats) {
	o := s.opts
	s.grid = newBoidGrid(math.Max(math.Max(o.FlockRadius, o.Separation), math.Max(4*o.BodyRadius, 1e-3)), s.pos)
	wanted := make([][3]float64, o.Count)
	for i := range o.Count {
		wanted[i] = s.brain(i, t)
	}
	maxSpeed, minSpeed := o.MaxSpeed, o.MinSpeed*o.MaxSpeed
	for i := range o.Count {
		old := s.vel[i]
		oldDir, oldSpeed := boidDir(old)
		wDir, wSpeed := boidDir(wanted[i])
		if wSpeed < 1e-9 {
			wDir = oldDir
		}
		if oldSpeed < 1e-9 {
			oldDir = wDir
		}
		newDir := boidTurn(oldDir, wDir, o.MaxAngVel*math.Pi*dt)
		maxDelta := o.MaxAcc * maxSpeed * dt
		speed := math.Min(wSpeed, maxSpeed)
		if speed < oldSpeed {
			speed = math.Max(speed, oldSpeed-maxDelta)
		} else {
			speed = math.Min(speed, oldSpeed+maxDelta)
		}
		speed = math.Min(math.Max(speed, minSpeed), maxSpeed)
		nv := scenesculpt.Scale3(newDir, speed)
		if len(o.Fields) > 0 {
			nv = scenecore1.Add3(nv, scenesculpt.Scale3(scenesculpt.ForceFieldsAt(o.Fields, s.pos[i], old, t), dt))
			if l := scenesculpt.Norm3(nv); l > maxSpeed {
				nv = scenesculpt.Scale3(nv, maxSpeed/l)
			}
		}

		// Banking follows the sideways acceleration, smoothed so step-to-step noise does not roll the boid.
		acc := scenesculpt.Scale3(scenecore3.Sub3(nv, old), 1/dt)
		lat := scenecore3.Sub3(acc, scenesculpt.Scale3(newDir, scenecore3.Dot3(acc, newDir)))
		s.latAcc[i] = scenecore1.Add3(scenesculpt.Scale3(s.latAcc[i], 0.8), scenesculpt.Scale3(lat, 0.2))

		p := s.pos[i]
		np := scenecore1.Add3(p, scenesculpt.Scale3(nv, dt))
		if s.world != nil {
			move := scenecore3.Sub3(np, p)
			md, ml := boidDir(move)
			if ml > 0 {
				if th, n, hit := s.world.Nearest(p, md, ml+o.BodyRadius); hit {
					np = scenecore1.Add3(scenecore1.Add3(p, scenesculpt.Scale3(md, math.Max(0, th-o.BodyRadius))), scenesculpt.Scale3(n, 1e-3))
					if vn := scenecore3.Dot3(nv, n); vn < 0 {
						nv = scenecore3.Sub3(nv, scenesculpt.Scale3(n, vn))
					}
					stats.WorldCollisions++
				}
			}
			np = s.keepHeight(np, &nv)
		}
		s.pos[i], s.vel[i] = np, nv
	}
}

// keepHeight lifts p to Height above the world's surface below it, and stops v from sinking there.
func (s *boidSim) keepHeight(p [3]float64, v *[3]float64) [3]float64 {
	if s.world == nil {
		return p
	}
	lift := s.opts.Height + s.opts.BodyRadius + 1e-3
	o := scenecore1.Add3(p, [3]float64{0, lift, 0})
	th, _, hit := s.world.Nearest(o, [3]float64{0, -1, 0}, lift+s.opts.Height+s.opts.BodyRadius)
	if !hit {
		return p
	}
	floor := o[1] - th + s.opts.Height
	if p[1] < floor {
		p[1] = floor
		if v[1] < 0 {
			v[1] = 0
		}
	}
	return p
}

// orientation turns the agent's forward axis along boid i's flight, pitched by Pitch toward its climb and banked by Banking into its turn.
func (s *boidSim) orientation(i int) [4]float64 {
	o := s.opts
	v := s.vel[i]
	flat := [3]float64{v[0], 0, v[2]}
	fwd := scenecore1.Add3(flat, scenesculpt.Scale3(scenecore3.Sub3(v, flat), o.Pitch))
	f, l := boidDir(fwd)
	if l < 1e-9 {
		if f, l = boidDir(flat); l < 1e-9 {
			f = [3]float64{0, 0, 1}
		}
	}
	up := scenecore1.Add3([3]float64{0, 1, 0}, scenesculpt.Scale3(s.latAcc[i], o.Banking/boidGravity))
	x := scenecore3.Cross3(up, f)
	if scenesculpt.Norm3(x) < 1e-9 {
		x = scenecore3.Cross3([3]float64{0, 0, 1}, f)
		if scenesculpt.Norm3(x) < 1e-9 {
			x = [3]float64{1, 0, 0}
		}
	}
	x, _ = boidDir(x)
	y := scenecore3.Cross3(f, x)
	q := boidQuatFromBasis(x, y, f)
	var yaw float64
	switch o.Forward {
	case "-z":
		yaw = math.Pi
	case "+x":
		yaw = -math.Pi / 2
	case "-x":
		yaw = math.Pi / 2
	}
	if yaw != 0 {
		q = scenecore3.QuatMul(q, scenescatter.QuatFromAxisAngle([3]float64{0, 1, 0}, yaw))
	}
	return scenescatter.QuatNormalize(q)
}

// boidQuatFromBasis returns the rotation taking the local axes to the orthonormal columns x, y, z.
func boidQuatFromBasis(x, y, z [3]float64) [4]float64 {
	m00, m01, m02 := x[0], y[0], z[0]
	m10, m11, m12 := x[1], y[1], z[1]
	m20, m21, m22 := x[2], y[2], z[2]
	tr := m00 + m11 + m22
	var q [4]float64
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = [4]float64{(m21 - m12) / s, (m02 - m20) / s, (m10 - m01) / s, s / 4}
	case m00 > m11 && m00 > m22:
		s := 2 * math.Sqrt(1+m00-m11-m22)
		q = [4]float64{s / 4, (m01 + m10) / s, (m02 + m20) / s, (m21 - m12) / s}
	case m11 > m22:
		s := 2 * math.Sqrt(1+m11-m00-m22)
		q = [4]float64{(m01 + m10) / s, s / 4, (m12 + m21) / s, (m02 - m20) / s}
	default:
		s := 2 * math.Sqrt(1+m22-m00-m11)
		q = [4]float64{(m02 + m20) / s, (m12 + m21) / s, s / 4, (m10 - m01) / s}
	}
	return scenescatter.QuatNormalize(q)
}

// separation returns the nearest distance between any two boids now and how many pairs are closer than two body radii.
func (s *boidSim) separation() (float64, int) {
	n := len(s.pos)
	if n < 2 {
		return math.Inf(1), 0
	}
	cell := math.Max(math.Max(s.opts.FlockRadius, s.opts.Separation), math.Max(4*s.opts.BodyRadius, 1e-3))
	g := newBoidGrid(cell, s.pos)
	best, overlaps := math.Inf(1), 0
	for i := range n {
		s.buf = g.Near(s.pos[i], i, s.buf, func(j int) {
			if j < i {
				return
			}
			d := scenesculpt.Norm3(scenecore3.Sub3(s.pos[i], s.pos[j]))
			best = math.Min(best, d)
			if d < 2*s.opts.BodyRadius {
				overlaps++
			}
		})
	}
	if math.IsInf(best, 1) {
		for i := range n {
			for j := i + 1; j < n; j++ {
				best = math.Min(best, scenesculpt.Norm3(scenecore3.Sub3(s.pos[i], s.pos[j])))
			}
		}
	}
	return best, overlaps
}
