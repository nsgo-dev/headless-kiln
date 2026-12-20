package danmaku

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/bullets"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
)

// MaxSteps bounds a simulation's fixed steps.
const MaxSteps = 60 * 120

// MaxLive bounds the bullets a simulation's field holds at once, as bullets.Field.Limit does in a game.
const MaxLive = 20000

// Setup is where and how long a simulation runs: a play area from (0, 0) to (W, H) in points, y down, an emitter, a player its aimed patterns aim at, and fixed steps of 1/FPS seconds.
type Setup struct {
	W, H               float64
	EmitterX, EmitterY float64
	PlayerX, PlayerY   float64
	FPS                int
	Duration           time.Duration
	// Seed seeds the emitter of the file's first pattern; the i-th pattern's emitter is seeded with Seed+i.
	Seed uint64
}

// Bullet is a live bullet at the end of a step.
type Bullet struct {
	X, Y, Radius, Heading float32
	// Pattern is the index in the file of the pattern that fired it.
	Pattern int
}

// Run is a stepped simulation: Steps[i] holds the live bullets at Times[i], the end of step i+1.
type Run struct {
	Setup    Setup
	Patterns []bullets.Pattern
	Times    []float64
	Steps    [][]Bullet
	// Dt is one step in seconds.
	Dt float64
}

// Simulate steps every pattern of f with NSGo Game's own bullet runtime, one bullets.Emitter per pattern firing into one bullets.Field bounded by the play area: each fixed step updates the field and then the emitters, as the package documents. The field's atlas holds every frame the patterns name, without an image, since nothing is drawn.
func Simulate(f *bullets.File, s Setup) (*Run, error) {
	if f == nil || len(f.Patterns) == 0 {
		return nil, fmt.Errorf("the pattern file has no patterns")
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if !(s.W > 0 && s.H > 0) || math.IsInf(s.W, 0) || math.IsInf(s.H, 0) {
		return nil, fmt.Errorf("the play area must be above 0 in both directions, got %gx%g", s.W, s.H)
	}
	if s.FPS < 1 || s.FPS > 1000 {
		return nil, fmt.Errorf("fps must be 1..1000, got %d", s.FPS)
	}
	dt := time.Second / time.Duration(s.FPS)
	n := int(math.Round(float64(s.Duration) / float64(dt)))
	if n < 1 {
		return nil, fmt.Errorf("the duration %v is shorter than one step of %v", s.Duration, dt)
	}
	if n > MaxSteps {
		return nil, fmt.Errorf("%v at %d fps is %d steps, over the %d a simulation may take", s.Duration, s.FPS, n, MaxSteps)
	}
	atlas := &sprite.Atlas{Frames: map[string]sprite.Frame{}}
	for _, p := range f.Patterns {
		if p.Frame != "" {
			atlas.Frames[p.Frame] = sprite.Frame{Name: p.Frame, W: 16, H: 16, Width: 16, Height: 16}
		}
	}
	field := bullets.NewField(atlas, 1024)
	field.Bounds = math2d.Rect{W: float32(s.W), H: float32(s.H)}
	field.Limit = MaxLive
	index := make(map[string]int, len(f.Patterns))
	emitters := make([]*bullets.Emitter, len(f.Patterns))
	for i := range f.Patterns {
		p := &f.Patterns[i]
		e, err := bullets.NewEmitter(field, p, s.Seed+uint64(i))
		if err != nil {
			return nil, err
		}
		e.X, e.Y = float32(s.EmitterX), float32(s.EmitterY)
		e.TargetX, e.TargetY = float32(s.PlayerX), float32(s.PlayerY)
		emitters[i] = e
		index[p.Name] = i
	}
	run := &Run{Setup: s, Patterns: append([]bullets.Pattern(nil), f.Patterns...), Dt: dt.Seconds(), Times: make([]float64, n), Steps: make([][]Bullet, n)}
	var elapsed time.Duration
	for i := range n {
		field.Update(dt)
		for _, e := range emitters {
			e.Update(dt)
		}
		elapsed += dt
		live := field.Bullets()
		step := make([]Bullet, len(live))
		for j, b := range live {
			step[j] = Bullet{X: b.X, Y: b.Y, Radius: b.Radius, Heading: b.Heading, Pattern: index[b.Pattern]}
		}
		run.Times[i], run.Steps[i] = elapsed.Seconds(), step
	}
	return run, nil
}

// StepAt returns the index of the step whose time is nearest t seconds.
func (r *Run) StepAt(t float64) int {
	i := int(math.Round(t/r.Dt)) - 1
	return min(max(i, 0), len(r.Steps)-1)
}
