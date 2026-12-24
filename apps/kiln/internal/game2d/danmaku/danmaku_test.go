package danmaku

import (
	"bytes"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/bullets"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func generate(t *testing.T, preset string, edit func(*Params)) *bullets.File {
	t.Helper()
	p, ok := DefaultParams(preset)
	if !ok {
		t.Fatalf("no preset %q", preset)
	}
	if edit != nil {
		edit(&p)
	}
	f, err := Generate(preset, p)
	if err != nil {
		t.Fatalf("%s: %v", preset, err)
	}
	return f
}

func TestPresetsRoundTripThroughParse(t *testing.T) {
	for _, preset := range Presets() {
		f := generate(t, preset, nil)
		data, err := bullets.Encode(f)
		if err != nil {
			t.Fatalf("%s: encode: %v", preset, err)
		}
		back, err := bullets.Parse(data)
		if err != nil {
			t.Fatalf("%s: bullets.Parse refuses the preset: %v\n%s", preset, err, data)
		}
		if !reflect.DeepEqual(back, f) {
			t.Errorf("%s: parsed file differs from the generated one:\n%+v\n%+v", preset, back, f)
		}
		again, err := bullets.Encode(back)
		if err != nil || !bytes.Equal(again, data) {
			t.Errorf("%s: encoding the parsed file gives other bytes (%v)", preset, err)
		}
	}
}

func TestPresetShapes(t *testing.T) {
	// A flower is one ring with a speed curve and a wave one ring with a sweep, which bullets.Pattern has since NSGo Game 4150.
	flower := generate(t, PresetFlower, nil)
	if len(flower.Patterns) != 1 {
		t.Fatalf("a flower should be one ring, got %d patterns", len(flower.Patterns))
	}
	fl := flower.Patterns[0]
	if fl.Kind != bullets.Ring || fl.Count != 48 || fl.Speed != 110 || len(fl.SpeedCurve) != 8 || fl.SpeedCurve[0] != 1 || fl.SpeedCurve[4] >= 1 {
		t.Errorf("flower %+v: 48 bullets with the petal tip the fastest", fl)
	}
	if want := RoseSpeed(6, 30); math.Abs(float64(fl.SpeedCurve[4])-want) > 1e-6 || math.Abs(want-0.4) > 1e-6 {
		t.Errorf("between petals a flower bullet flies at %v of its speed, want %v (0.4)", fl.SpeedCurve[4], want)
	}
	wave := generate(t, PresetWave, nil)
	if len(wave.Patterns) != 1 {
		t.Fatalf("a wave should be one ring, got %d patterns", len(wave.Patterns))
	}
	if w := wave.Patterns[0]; w.Shots != 80 || w.Interval != 50*time.Millisecond || w.SweepPeriod != 1200*time.Millisecond || w.Sweep == 0 || w.Spin != 0 {
		t.Errorf("a 4 s wave at 20 shots a second sweeping every 1.2 s: %+v", w)
	}
	// A quarter of the way through its sweep, the sixth shot, the wave points at its angle plus half its spread.
	if w := wave.Patterns[0]; math.Abs(float64(w.Angle+w.Sweep)-110) > 1e-4 {
		t.Errorf("a quarter of the way through its sweep the wave points at %v degrees, want 110", w.Angle+w.Sweep)
	}
	aimed := generate(t, PresetAimed, nil)
	if len(aimed.Patterns) != 3 || aimed.Patterns[2].Delay != 2*BurstGap || !aimed.Patterns[0].FaceHeading || aimed.Patterns[0].Spread != 40 {
		t.Errorf("aimed burst %+v", aimed.Patterns)
	}
	spray := generate(t, PresetSpray, nil)
	if p := spray.Patterns[0]; p.Kind != bullets.Aimed || p.AngleJitter == 0 || p.SpeedJitter == 0 {
		t.Errorf("spray %+v should jitter its angle and speed", p)
	}
}

func TestGenerateRefuses(t *testing.T) {
	for _, c := range []struct {
		preset string
		edit   func(*Params)
	}{
		{"cross", nil},
		{PresetRing, func(p *Params) { p.Count = 0 }},
		{PresetRing, func(p *Params) { p.Rate = 0 }},
		{PresetRing, func(p *Params) { p.Speed = math.Inf(1) }},
		{PresetSpiral, func(p *Params) { p.Spin = 0 }},
		{PresetAimed, func(p *Params) { p.Spread = 0 }},
		{PresetAimed, func(p *Params) { p.Rate = 20 }},
		{PresetWave, func(p *Params) { p.Period = 0 }},
		{PresetSpray, func(p *Params) { p.Spread = 400 }},
		{PresetFlower, func(p *Params) { p.Duration = 0 }},
	} {
		p, _ := DefaultParams(c.preset)
		if p.Name == "" {
			p, _ = DefaultParams(PresetRing)
		}
		if c.edit != nil {
			c.edit(&p)
		}
		if _, err := Generate(c.preset, p); err == nil {
			t.Errorf("%s %+v: no error", c.preset, p)
		}
	}
}

// checkAnalytic requires every bullet of run at step i to sit where a bullet fired straight from the emitter at its shot's time, in the pattern's direction for that shot and bullet, would be.
func checkAnalytic(t *testing.T, run *Run, p bullets.Pattern, i int) {
	t.Helper()
	ts := run.Times[i]
	s := run.Setup
	var want [][2]float64
	for k := 0; k < p.Shots; k++ {
		at := (p.Delay + time.Duration(k)*p.Interval).Seconds()
		if at >= ts {
			break
		}
		for j := range p.Count {
			a := (float64(p.Angle) + float64(k)*float64(p.Spin) + float64(j)*360/float64(p.Count)) * math.Pi / 180
			d := float64(p.Speed) * (ts - at)
			want = append(want, [2]float64{s.EmitterX + d*math.Cos(a), s.EmitterY + d*math.Sin(a)})
		}
	}
	got := run.Steps[i]
	if len(got) != len(want) {
		t.Fatalf("%s at %g s: %d bullets, want %d", p.Name, ts, len(got), len(want))
	}
	for _, b := range got {
		best := math.Inf(1)
		for _, w := range want {
			best = min(best, math.Hypot(float64(b.X)-w[0], float64(b.Y)-w[1]))
		}
		if best > 0.02 {
			t.Errorf("%s at %g s: bullet at %g,%g is %g points from every analytic position", p.Name, ts, b.X, b.Y, best)
		}
	}
}

func TestSimulationMatchesAnalyticRingAndSpiral(t *testing.T) {
	setup := Setup{W: 600, H: 600, EmitterX: 300, EmitterY: 300, PlayerX: 300, PlayerY: 500, FPS: 60, Duration: 2 * time.Second, Seed: 1}
	ring := generate(t, PresetRing, func(p *Params) { p.Count, p.Speed, p.Rate, p.Spin, p.Duration = 8, 100, 2, 10, 2*time.Second })
	spiral := generate(t, PresetSpiral, func(p *Params) { p.Duration = 2 * time.Second })
	for _, f := range []*bullets.File{ring, spiral} {
		run, err := Simulate(f, setup)
		if err != nil {
			t.Fatal(err)
		}
		if len(run.Steps) != 120 {
			t.Fatalf("2 s at 60 fps: %d steps", len(run.Steps))
		}
		for _, i := range []int{0, 29, 59, 61, 90, 119} {
			checkAnalytic(t, run, f.Patterns[0], i)
		}
	}
}

func TestDenseRingUndodgeableSparseNot(t *testing.T) {
	setup := Setup{W: 200, H: 200, EmitterX: 100, EmitterY: 100, PlayerX: 100, PlayerY: 170, FPS: 60, Duration: 2 * time.Second, Seed: 1}
	qa := QAOptions{Hitbox: 3, PlayerSpeed: 150, Near: 6, Cell: 0.5}
	// 64 bullets 3 points apart in rings 3 points apart leave no gap of 5 points (hitbox plus bullet radius) once they reach the player 70 points out.
	dense := generate(t, PresetRing, func(p *Params) {
		p.Count, p.Speed, p.Rate, p.Spin, p.Radius, p.Duration = 64, 60, 20, 0, 2, 2*time.Second
	})
	run, err := Simulate(dense, setup)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Analyze(run, qa)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Windows) != 1 || rep.Windows[0].Kind != NoSafeSpot || rep.Windows[0].LastFrame != 120 || rep.Windows[0].MinGap >= 3 {
		t.Fatalf("dense ring windows %+v, want one no-safe-spot window to the end", rep.Windows)
	}
	if s := rep.Windows[0].Start; s < (70-6-5)/60.0 || s > (70+6)/60.0 {
		t.Errorf("the window starts at %g s, not as the rings reach the player's disc", s)
	}
	sparse := generate(t, PresetRing, func(p *Params) {
		p.Count, p.Speed, p.Rate, p.Spin, p.Radius, p.Duration = 8, 60, 1, 0, 2, 2*time.Second
	})
	if run, err = Simulate(sparse, setup); err != nil {
		t.Fatal(err)
	}
	if rep, err = Analyze(run, qa); err != nil {
		t.Fatal(err)
	}
	if len(rep.Windows) != 0 || rep.MinGap < 3 {
		t.Errorf("sparse ring windows %+v, min gap %g", rep.Windows, rep.MinGap)
	}
}

func TestOutOfReach(t *testing.T) {
	// A wall of bullets filling the area's height, whose one gap jumps from the left end to the right end in one step.
	wall := func(from, to float32) []Bullet {
		var bs []Bullet
		for x := from; x <= to; x += 2 {
			bs = append(bs, Bullet{X: x, Y: 6, Radius: 10})
		}
		return bs
	}
	run := &Run{
		Setup:    Setup{W: 100, H: 12, PlayerX: 50, PlayerY: 6, FPS: 60},
		Patterns: []bullets.Pattern{{Name: "wall"}},
		Dt:       1.0 / 60,
		Times:    []float64{1.0 / 60, 2.0 / 60, 3.0 / 60},
		Steps:    [][]Bullet{wall(30, 100), wall(0, 70), wall(0, 70)},
	}
	rep, err := Analyze(run, QAOptions{Hitbox: 2, PlayerSpeed: 150, Cell: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Windows) != 1 || rep.Windows[0].Kind != OutOfReach || rep.Windows[0].FirstFrame != 2 || rep.Windows[0].LastFrame != 2 {
		t.Fatalf("windows %+v, want frame 2 out of reach", rep.Windows)
	}
	// The safe spots are x 2..18 and then x 82..98: 64 points in a sixtieth of a second.
	if v := rep.Windows[0].RequiredSpeed; v < 60*60 || v > 60*68 {
		t.Errorf("required speed %g, want about 60 x 64 points a second", v)
	}
	if rep, err = Analyze(run, QAOptions{Hitbox: 2, Cell: 1}); err != nil || len(rep.Windows) != 0 {
		t.Errorf("without a player speed only missing safe spots count: %+v %v", rep.Windows, err)
	}
	if rep, err = Analyze(run, QAOptions{Hitbox: 2, PlayerSpeed: 6000, Cell: 1}); err != nil || len(rep.Windows) != 0 {
		t.Errorf("a fast enough player reaches the gap: %+v %v", rep.Windows, err)
	}
}

func TestBudgetPeak(t *testing.T) {
	setup := Setup{W: 2000, H: 2000, EmitterX: 1000, EmitterY: 1000, PlayerX: 1000, PlayerY: 1800, FPS: 60, Duration: time.Second, Seed: 1}
	ring := generate(t, PresetRing, func(p *Params) { p.Count, p.Rate, p.Duration = 24, 2, time.Second })
	run, err := Simulate(ring, setup)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Analyze(run, QAOptions{Hitbox: 3, PlayerSpeed: 150, Cell: 8, Budget: 30})
	if err != nil {
		t.Fatal(err)
	}
	if rep.PeakCount != 48 || rep.PeakFrame != 31 || rep.PeakPattern != 0 {
		t.Errorf("peak %d at frame %d, want the second ring's 48 bullets from frame 31", rep.PeakCount, rep.PeakFrame)
	}
	if d := rep.Samples[0].Density; math.Abs(d-24.0/(2000*2000)*1e4) > 1e-12 {
		t.Errorf("density %g", d)
	}
}

func TestDeterministic(t *testing.T) {
	setup := Setup{W: 384, H: 448, EmitterX: 192, EmitterY: 112, PlayerX: 192, PlayerY: 380, FPS: 60, Duration: 2 * time.Second, Seed: 7}
	spray := generate(t, PresetSpray, func(p *Params) { p.Duration = 2 * time.Second })
	measure := func(seed uint64) (*Run, *Report) {
		s := setup
		s.Seed = seed
		run, err := Simulate(spray, s)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := Analyze(run, QAOptions{Hitbox: 3, PlayerSpeed: 150, Cell: 2})
		if err != nil {
			t.Fatal(err)
		}
		return run, rep
	}
	r1, q1 := measure(7)
	r2, q2 := measure(7)
	if !reflect.DeepEqual(r1, r2) || !reflect.DeepEqual(q1, q2) {
		t.Error("two runs with the same seed differ")
	}
	r3, _ := measure(8)
	if reflect.DeepEqual(r1.Steps, r3.Steps) {
		t.Error("another seed sprays the same bullets")
	}
}

func TestSpritesFadeAtBorder(t *testing.T) {
	for _, f := range append(Frames(), "custom") {
		img, err := DrawSprite(f, SpriteSize(4))
		if err != nil {
			t.Fatal(err)
		}
		n := img.Rect.Dx()
		if n != 16 {
			t.Fatalf("%s: a radius-4 bullet's sprite is %d pixels, want 16", f, n)
		}
		for i := range n {
			for _, p := range [][2]int{{i, 0}, {i, n - 1}, {0, i}, {n - 1, i}} {
				if a := img.NRGBAAt(p[0], p[1]).A; a != 0 {
					t.Fatalf("%s: border pixel %v has alpha %d", f, p, a)
				}
			}
		}
		if c := img.NRGBAAt(n/2, n/2); c.A < 200 || max(c.R, c.G, c.B) < 200 {
			t.Errorf("%s: centre %v should be a bright, opaque core", f, c)
		}
	}
	if s := SpriteSize(9.2); s != 40 {
		t.Errorf("SpriteSize(9.2) = %d, want 40", s)
	}
}

func TestGoldenFrameAndHeatmap(t *testing.T) {
	setup := Setup{W: 64, H: 36, EmitterX: 32, EmitterY: 10, PlayerX: 32, PlayerY: 30, FPS: 60, Duration: 600 * time.Millisecond, Seed: 1}
	f := generate(t, PresetRing, func(p *Params) { p.Count, p.Speed, p.Rate, p.Radius, p.Duration = 16, 40, 5, 1.5, 600*time.Millisecond })
	run, err := Simulate(f, setup)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCanvas(run, 1)
	if err != nil {
		t.Fatal(err)
	}
	for i := range run.Steps {
		c.Advance(i)
	}
	tol := gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "ring-frame.png"), c.Frame(len(run.Steps)-1, 2), tol)
	qa := QAOptions{Hitbox: 2, PlayerSpeed: 150, Cell: 1}
	g, err := NewGrid(setup, qa)
	if err != nil {
		t.Fatal(err)
	}
	img, err := Heatmap(run, g, len(run.Steps)-1, qa, 1)
	if err != nil {
		t.Fatal(err)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "ring-heatmap.png"), img, tol)
}
