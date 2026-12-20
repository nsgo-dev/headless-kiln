// Package danmaku authors, previews and checks the bullet patterns of shoot 'em ups and survivor-likes for kiln bullets, in NSGo Game's own pattern format (pkg/bullets), as BulletML, the Danmakufu script previewer and the BulletPro editor do for theirs. It generates pattern files from presets, steps them with NSGo Game's own bullets.Field and bullets.Emitter, measures how dodgeable they are for a player hitbox, and draws previews, a clearance heatmap and bullet sprites.
package danmaku

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/bullets"
)

// Presets.
const (
	PresetRing   = "ring"
	PresetSpiral = "spiral"
	PresetAimed  = "aimed"
	PresetFlower = "flower"
	PresetWave   = "wave"
	PresetSpray  = "spray"
)

// Presets returns the preset names in the order kiln bullets lists them.
func Presets() []string {
	return []string{PresetRing, PresetSpiral, PresetAimed, PresetFlower, PresetWave, PresetSpray}
}

// Bullet sprite frames Kiln draws.
const (
	FrameOrb    = "orb"
	FrameNeedle = "needle"
	FrameStar   = "star"
)

// Frames returns the bullet sprite frame names Kiln draws.
func Frames() []string { return []string{FrameOrb, FrameNeedle, FrameStar} }

// BurstGap is the time between the shots of one aimed volley.
const BurstGap = 80 * time.Millisecond

// MaxPatterns bounds how many patterns one preset writes: a flower writes a ring per sample of its petal and a wave a ring per phase of its sweep.
const MaxPatterns = 256

// Params are a preset's settings. DefaultParams gives each preset's; Generate reads only the fields PresetFields lists for the preset, plus Name, Duration, Radius and Frame.
type Params struct {
	// Name names the pattern, or the stem the patterns of a multi-pattern preset are numbered from.
	Name string
	// Count is the bullets a shot fires: a ring's bullets, an aimed fan's or a spray's, or a flower's bullets a bloom.
	Count int
	// Arms is a spiral's arms, a flower's petals or a wave's streams.
	Arms int
	// Speed is the bullets' speed in points a second; a flower's petal tips fly at Speed.
	Speed float64
	// Rate is shots (or volleys) a second.
	Rate float64
	// Spin turns each shot by this many degrees more than the one before.
	Spin float64
	// Spread is an aimed fan's or a spray's arc, or a wave's sweep from side to side, in degrees.
	Spread float64
	// Angle is the direction of the first bullet in degrees clockwise from +X (90 is down the screen); for aimed and spray, a turn away from the player.
	Angle float64
	// Burst is the shots of one aimed volley, BurstGap apart.
	Burst int
	// Period is the time a wave takes to sweep there and back.
	Period time.Duration
	// Duration is how long the pattern fires.
	Duration time.Duration
	// Radius is each bullet's hit radius in points.
	Radius float64
	// Frame is the atlas frame bullets draw with: FrameOrb, FrameNeedle or FrameStar, or any name a game's atlas has.
	Frame string
}

// DefaultParams returns the preset's settings, or false for an unknown preset.
func DefaultParams(preset string) (Params, bool) {
	p := Params{Name: preset, Duration: 4 * time.Second}
	switch preset {
	case PresetRing:
		p.Count, p.Speed, p.Rate, p.Spin, p.Angle, p.Radius, p.Frame = 24, 120, 2, 7.5, 90, 4, FrameOrb
	case PresetSpiral:
		p.Arms, p.Speed, p.Rate, p.Spin, p.Angle, p.Radius, p.Frame = 3, 140, 15, 11, 90, 3, FrameOrb
	case PresetAimed:
		p.Count, p.Spread, p.Speed, p.Rate, p.Burst, p.Radius, p.Frame = 5, 40, 170, 1.5, 3, 3, FrameNeedle
	case PresetFlower:
		p.Arms, p.Count, p.Speed, p.Rate, p.Spin, p.Angle, p.Radius, p.Frame = 6, 48, 110, 1, 15, 90, 4, FrameOrb
	case PresetWave:
		p.Arms, p.Spread, p.Speed, p.Rate, p.Angle, p.Period, p.Radius, p.Frame = 5, 40, 150, 20, 90, 1200*time.Millisecond, 3, FrameStar
	case PresetSpray:
		p.Count, p.Spread, p.Speed, p.Rate, p.Radius, p.Frame = 3, 70, 150, 12, 3, FrameOrb
	default:
		return Params{}, false
	}
	return p, true
}

// PresetFields returns the Params fields a preset reads besides Name, Duration, Radius and Frame, by their kiln bullets flag names.
func PresetFields(preset string) []string {
	switch preset {
	case PresetRing:
		return []string{"count", "speed", "rate", "spin", "angle"}
	case PresetSpiral:
		return []string{"arms", "speed", "rate", "spin", "angle"}
	case PresetAimed:
		return []string{"count", "spread", "speed", "rate", "spin", "angle", "burst"}
	case PresetFlower:
		return []string{"arms", "count", "speed", "rate", "spin", "angle"}
	case PresetWave:
		return []string{"arms", "spread", "speed", "rate", "angle", "period"}
	case PresetSpray:
		return []string{"count", "spread", "speed", "rate", "angle"}
	}
	return nil
}

// Generate writes the preset as a pattern file that bullets.Parse accepts. Patterns NSGo Game's three kinds cannot express in one pattern are written as several: a flower as one ring per sample of a petal, each at the speed of the rose curve there, and a wave as one ring per phase of its sweep, each firing every period: https://github.com/nsgo-dev/nsgo-game/issues/4150
func Generate(preset string, p Params) (*bullets.File, error) {
	if !slices.Contains(Presets(), preset) {
		return nil, fmt.Errorf("unknown preset %q (want %s)", preset, strings.Join(Presets(), ", "))
	}
	if err := p.validate(preset); err != nil {
		return nil, err
	}
	interval := time.Duration(math.Round(float64(time.Second) / p.Rate))
	shots := max(1, int(math.Ceil(p.Duration.Seconds()*p.Rate-1e-9)))
	base := bullets.Pattern{
		Frame:    p.Frame,
		Speed:    float32(p.Speed),
		Angle:    float32(p.Angle),
		Spin:     float32(p.Spin),
		Shots:    shots,
		Interval: interval,
		Radius:   float32(p.Radius),
	}
	if p.Frame == FrameNeedle {
		base.FaceHeading = true
	}
	var pats []bullets.Pattern
	switch preset {
	case PresetRing:
		b := base
		b.Name, b.Kind, b.Count = p.Name, bullets.Ring, p.Count
		pats = append(pats, b)
	case PresetSpiral:
		b := base
		b.Name, b.Kind, b.Count = p.Name, bullets.Spiral, p.Arms
		pats = append(pats, b)
	case PresetAimed:
		for j := range p.Burst {
			b := base
			b.Name, b.Kind, b.Count, b.Delay = numbered(p.Name, j, p.Burst), bullets.Aimed, p.Count, time.Duration(j)*BurstGap
			if p.Count > 1 {
				b.Spread = float32(p.Spread)
			}
			pats = append(pats, b)
		}
	case PresetFlower:
		m := (p.Count + p.Arms - 1) / p.Arms
		for j := range m {
			rel := float64(j) * 360 / float64(p.Arms*m)
			b := base
			b.Name, b.Kind, b.Count = numbered(p.Name, j, m), bullets.Ring, p.Arms
			b.Angle = float32(p.Angle + rel)
			b.Speed = float32(p.Speed * RoseSpeed(p.Arms, rel))
			pats = append(pats, b)
		}
	case PresetWave:
		phases := max(2, int(math.Round(p.Period.Seconds()*p.Rate)))
		for j := range min(phases, shots) {
			b := base
			b.Name, b.Kind, b.Count = numbered(p.Name, j, phases), bullets.Ring, p.Arms
			b.Angle = float32(p.Angle + p.Spread/2*math.Sin(2*math.Pi*float64(j)/float64(phases)))
			b.Spin = 0
			b.Delay = time.Duration(j) * interval
			b.Interval = time.Duration(phases) * interval
			b.Shots = (shots - j + phases - 1) / phases
			pats = append(pats, b)
		}
	case PresetSpray:
		b := base
		b.Name, b.Kind, b.Count, b.Spread = p.Name, bullets.Aimed, p.Count, float32(p.Spread)
		b.Spin = 0
		b.AngleJitter = float32(p.Spread / 2 / float64(p.Count))
		b.SpeedJitter = float32(p.Speed * 0.3)
		pats = append(pats, b)
	}
	if len(pats) > MaxPatterns {
		return nil, fmt.Errorf("%s writes %d patterns, over the %d a preset may", preset, len(pats), MaxPatterns)
	}
	f := &bullets.File{Version: bullets.FormatVersion, Patterns: pats}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return f, nil
}

// RoseSpeed is the share of a flower's speed a bullet fired rel degrees from a petal's tip flies at: the rose curve |cos(petals/2 x rel)|, kept above 0.4 so the petals stay joined at the centre.
func RoseSpeed(petals int, rel float64) float64 {
	return 0.4 + 0.6*math.Abs(math.Cos(float64(petals)/2*rel*math.Pi/180))
}

// numbered returns the j-th of n names from stem: stem itself when n is 1, else stem-1, stem-2 and on.
func numbered(stem string, j, n int) string {
	if n == 1 {
		return stem
	}
	return fmt.Sprintf("%s-%d", stem, j+1)
}

func (p Params) validate(preset string) error {
	if p.Name == "" {
		return fmt.Errorf("name must not be empty")
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	for _, v := range []struct {
		name  string
		value float64
	}{{"speed", p.Speed}, {"rate", p.Rate}, {"spin", p.Spin}, {"spread", p.Spread}, {"angle", p.Angle}, {"radius", p.Radius}} {
		if !finite(v.value) {
			return fmt.Errorf("%s must be finite, got %v", v.name, v.value)
		}
	}
	if p.Speed <= 0 {
		return fmt.Errorf("speed must be above 0, got %g", p.Speed)
	}
	if p.Rate <= 0 || p.Rate > 1000 {
		return fmt.Errorf("rate must be above 0 and at most 1000 shots a second, got %g", p.Rate)
	}
	if p.Duration <= 0 {
		return fmt.Errorf("duration must be above 0, got %v", p.Duration)
	}
	if p.Radius < 0 {
		return fmt.Errorf("radius must not be negative, got %g", p.Radius)
	}
	uses := PresetFields(preset)
	if slices.Contains(uses, "count") && (p.Count < 1 || p.Count > bullets.MaxCount) {
		return fmt.Errorf("count must be 1..%d, got %d", bullets.MaxCount, p.Count)
	}
	if slices.Contains(uses, "arms") && (p.Arms < 1 || p.Arms > bullets.MaxCount) {
		return fmt.Errorf("arms must be 1..%d, got %d", bullets.MaxCount, p.Arms)
	}
	if slices.Contains(uses, "spread") && (p.Spread < 0 || p.Spread > 360) {
		return fmt.Errorf("spread must be 0..360 degrees, got %g", p.Spread)
	}
	switch preset {
	case PresetSpiral:
		if p.Spin == 0 {
			return fmt.Errorf("a spiral needs a spin other than 0")
		}
	case PresetAimed:
		if p.Burst < 1 || p.Burst > MaxPatterns {
			return fmt.Errorf("burst must be 1..%d, got %d", MaxPatterns, p.Burst)
		}
		if p.Count > 1 && p.Spread == 0 {
			return fmt.Errorf("an aimed fan of %d bullets needs a spread above 0", p.Count)
		}
		if gap := time.Duration(p.Burst-1) * BurstGap; gap >= time.Duration(math.Round(float64(time.Second)/p.Rate)) {
			return fmt.Errorf("a burst of %d shots %v apart lasts longer than the %g volleys a second leave it", p.Burst, BurstGap, p.Rate)
		}
	case PresetSpray:
		if p.Spread == 0 {
			return fmt.Errorf("a spray needs a spread above 0")
		}
	case PresetWave:
		if p.Period <= 0 {
			return fmt.Errorf("period must be above 0, got %v", p.Period)
		}
	}
	return nil
}
