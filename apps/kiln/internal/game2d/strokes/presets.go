package strokes

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// Presets are the built-in starting points kiln strokes -preset writes.
var Presets = []string{"slash", "impact", "speedlines"}

// Preset builds the named preset at seed, a strokes file to edit: a sword slash arc, a radial impact burst or looping speed lines.
func Preset(name string, seed int64) (*Doc, error) {
	rng := rand.New(rand.NewPCG(uint64(seed), 0x6b696c6e))
	switch name {
	case "slash":
		return slashPreset(rng), nil
	case "impact":
		return impactPreset(rng), nil
	case "speedlines":
		return speedPreset(rng), nil
	}
	return nil, fmt.Errorf("unknown preset %q (want one of %v)", name, Presets)
}

func f64(v float64) *float64 { return &v }
func intp(v int) *int        { return &v }

func r3(v float64) float64 { return math.Round(v*1000) / 1000 }

func arc(cx, cy, r, from, to float64, n int, pressure func(u float64) float64, strength func(u float64) float64) []Point {
	pts := make([]Point, n)
	for k := range n {
		u := float64(k) / float64(n-1)
		a := (from + (to-from)*u) * math.Pi / 180
		pts[k] = Point{X: r3(cx + r*math.Cos(a)), Y: r3(cy + r*math.Sin(a)), Pressure: r3(pressure(u)), Strength: r3(strength(u))}
	}
	return pts
}

func slashPreset(rng *rand.Rand) *Doc {
	const W, H = 256, 256
	cx, cy, R := W*0.5, H*0.64, W*0.38
	// The blade's head (end of the stroke) is widest; the tail thins and fades.
	pressure := func(u float64) float64 { return math.Max(0.05, math.Sin(math.Pi*math.Pow(u, 1.609))) }
	strength := func(u float64) float64 { return 0.35 + 0.65*u }
	jit := rng.Float64()*10 - 5
	a0, a1 := 195+jit, 335+jit
	key := func(rad, thick float64, col string, rot float64) []Keyframe {
		return []Keyframe{
			{Frame: 1, Strokes: []Stroke{{Thickness: thick, Color: col, Points: arc(cx, cy, rad, a0, a1, 17, pressure, strength)}}},
			{Frame: 10, Strokes: []Stroke{{Thickness: thick * 0.7, Color: col, Points: arc(cx, cy, rad, a0+rot, a1+rot, 17, pressure, strength)}}},
		}
	}
	reveal := []Modifier{
		{Type: ModBuild, Transition: "grow", Delay: -1, Length: 3, StartFrame: 1},
		{Type: ModBuild, Transition: "shrink", Delay: 2, Length: 8, StartFrame: 1},
	}
	var streaks []Stroke
	for k := range 3 {
		rad := R * (0.78 + 0.12*float64(k) + rng.Float64()*0.03)
		off := rng.Float64() * 25
		streaks = append(streaks, Stroke{Thickness: 3, Color: "#ffd27a", Points: arc(cx, cy, rad, a0+20+off, a1-5, 9, func(u float64) float64 { return math.Max(0.1, math.Sin(math.Pi*u)) }, strength)})
	}
	return &Doc{
		Version: 1, Width: W, Height: H, FPS: 24, Start: 1, End: 10,
		Layers: []Layer{
			{Name: "glow", Blend: BlendAdd, Opacity: f64(0.85), Interpolate: true, Easing: "ease-out",
				Modifiers: append(slices.Clone(reveal), Modifier{Type: ModNoise, Amplitude: 2, Scale: f64(40), Step: intp(2), Seed: rng.Int64N(1 << 20)}),
				Frames:    key(R, W*0.17, "#ff9a2e", 18)},
			{Name: "core", Interpolate: true, Easing: "ease-out", Modifiers: slices.Clone(reveal), Frames: key(R, W*0.085, "#fff6d8", 18)},
			{Name: "streaks", Modifiers: []Modifier{
				{Type: ModBuild, Transition: "grow", Delay: 1, Length: 4},
				{Type: ModBuild, Transition: "shrink", Delay: 4, Length: 5},
			}, Frames: []Keyframe{{Frame: 1, Strokes: streaks}}},
		},
	}
}

func star(cx, cy, outer, inner float64, spikes int, rng *rand.Rand) []Point {
	var pts []Point
	for k := range 2 * spikes {
		r := inner
		if k%2 == 0 {
			r = outer * (0.75 + 0.25*rng.Float64())
		}
		a := float64(k)*math.Pi/float64(spikes) - math.Pi/2
		pts = append(pts, Point{X: r3(cx + r*math.Cos(a)), Y: r3(cy + r*math.Sin(a)), Pressure: 1, Strength: 1})
	}
	return pts
}

func impactPreset(rng *rand.Rand) *Doc {
	const W, H = 256, 256
	cx, cy := W*0.5, H*0.5
	const spikes = 12
	angles := make([]float64, spikes)
	for k := range angles {
		angles[k] = (float64(k) + rng.Float64()*0.6 - 0.3) * 2 * math.Pi / spikes
	}
	ray := func(r0, r1, p float64) []Stroke {
		var ss []Stroke
		for _, a := range angles {
			c, s := math.Cos(a), math.Sin(a)
			var pts []Point
			for k, u := range []float64{0, 0.35, 1} {
				r := r0 + (r1-r0)*u
				pr := []float64{0.1, 1, 0.05}[k] * p
				pts = append(pts, Point{X: r3(cx + r*c), Y: r3(cy + r*s), Pressure: r3(pr), Strength: 1})
			}
			ss = append(ss, Stroke{Thickness: 12, Color: "#ffcf4a", Points: pts})
		}
		return ss
	}
	ring := func(r, p float64) []Stroke {
		return []Stroke{{Thickness: 14, Color: "#ffffff", Cyclic: true, Points: arc(cx, cy, r, 0, 345, 24, func(float64) float64 { return p }, func(float64) float64 { return 1 })}}
	}
	return &Doc{
		Version: 1, Width: W, Height: H, FPS: 24, Start: 1, End: 10,
		Layers: []Layer{
			{Name: "flash", Frames: []Keyframe{
				{Frame: 1, Strokes: []Stroke{{Material: MaterialFill, Fill: "#ffffff", Cyclic: true, Points: star(cx, cy, W*0.3, W*0.11, 10, rng)}}},
				{Frame: 2, Strokes: []Stroke{{Material: MaterialBoth, Color: "#ff8a1f", Thickness: 4, Fill: "#ffe36b", Cyclic: true, Points: star(cx, cy, W*0.4, W*0.13, 10, rng)}}},
				{Frame: 4},
			}},
			{Name: "spikes", Interpolate: true, Easing: "ease-out",
				Modifiers: []Modifier{{Type: ModNoise, Amplitude: 1.5, Step: intp(2), Seed: rng.Int64N(1 << 20)}},
				Frames:    []Keyframe{{Frame: 1, Strokes: ray(W*0.08, W*0.22, 1)}, {Frame: 5, Strokes: ray(W*0.28, W*0.47, 0.8)}, {Frame: 10, Strokes: ray(W*0.44, W*0.5, 0.05)}}},
			{Name: "ring", Blend: BlendAdd, Interpolate: true, Easing: "ease-out",
				Modifiers: []Modifier{{Type: ModSubdivide, Level: 2, Mode: "smooth"}, {Type: ModTint, Color: "#7fd0ff", Factor: f64(0.6)}},
				Frames:    []Keyframe{{Frame: 1, Strokes: ring(W*0.08, 1)}, {Frame: 8, Strokes: ring(W*0.45, 0.05)}, {Frame: 9}}},
		},
	}
}

func speedPreset(rng *rand.Rand) *Doc {
	const W, H = 256, 128
	lines := func(n int, thick float64, col string) []Stroke {
		var ss []Stroke
		for range n {
			y := r3(H * (0.08 + 0.84*rng.Float64()))
			l := W * (0.3 + 0.4*rng.Float64())
			x0 := -W*0.1 + rng.Float64()*(W*1.1-l)
			var pts []Point
			for k, u := range []float64{0, 0.2, 0.75, 1} {
				pts = append(pts, Point{X: r3(x0 + l*u), Y: y, Pressure: []float64{0.05, 1, 0.8, 0.05}[k], Strength: r3([]float64{0.2, 1, 1, 0.6}[k])})
			}
			ss = append(ss, Stroke{Thickness: r3(thick * (0.6 + 0.8*rng.Float64())), Color: col, Points: pts})
		}
		return ss
	}
	var ink, accent []Keyframe
	for _, f := range []int{1, 3, 5, 7} {
		ink = append(ink, Keyframe{Frame: f, Strokes: lines(14, 4, "#ffffff")})
		accent = append(accent, Keyframe{Frame: f, Strokes: lines(3, 9, "#9fd8ff")})
	}
	loop := Modifier{Type: ModTime, Mode: "loop"}
	return &Doc{
		Version: 1, Width: W, Height: H, FPS: 12, Start: 1, End: 8, Loop: true,
		Layers: []Layer{
			{Name: "accent", Blend: BlendAdd, Opacity: f64(0.8), Modifiers: []Modifier{loop, {Type: ModNoise, Amplitude: 1, Step: intp(2), Seed: rng.Int64N(1 << 20)}}, Frames: accent},
			{Name: "ink", Modifiers: []Modifier{loop, {Type: ModSubdivide, Level: 2}, {Type: ModNoise, Amplitude: 0.8, Scale: f64(24), Step: intp(2), Seed: rng.Int64N(1 << 20)}}, Frames: ink},
		},
	}
}
