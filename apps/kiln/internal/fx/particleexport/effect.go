// Package particleexport writes a 3D particle emitter as each engine's own particle system: a Godot 4 scene of GPUParticles3D with a ParticleProcessMaterial, a Unity editor script that builds a ParticleSystem prefab, and NSGo Game's particles3d definition. It reads one engine-neutral Effect, an NSGo Game emitter configuration with the few things that format has no field for, and names every mapping an engine only approximates or drops in the notes it returns.
package particleexport

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// Engines are the engines Files writes for, in order.
var Engines = []string{"godot", "unity", "nsgo"}

// File is one output file, named relative to the directory the effect's files share.
type File struct {
	Name string
	Data []byte
}

// Effect is one particle emitter as the engine writers read it. Config holds everything NSGo Game's emitter has a field for, in Kiln's axes (right-handed, Y up, metres), its Position the emission's offset from the effect's origin; the other fields hold what it has none for.
type Effect struct {
	// Name names the effect's node, prefab and files.
	Name   string
	Config particles.Emitter3DConfig
	// Shape is Config.Shape's kind and size, which particles.Shape3D keeps unexported, plus the inner radius of a ring, which it has none of.
	Shape Shape
	// Burst is how many particles the effect emits at once when it starts, beside its rate.
	Burst int
	// Duration is one cycle in seconds, and Looping whether the effect repeats it; a duration of 0 means the longest lifetime.
	Duration float64
	Looping  bool
	// Stopped leaves the effect off until game code starts it, as a scene emitter without autostart is.
	Stopped bool
	// Emissive multiplies the colour of additive particles, so they glow past white under bloom; 0 and 1 leave it.
	Emissive float64
	// Aspect is a camera-facing quad's height over its width; 0 and 1 draw squares. Velocity-stretched quads take their length from Config.StretchFactor instead.
	Aspect float64
	// Bounds is the box the particles stay in, around the emission origin (Config.Position), for the engines' culling bounds; nil leaves the engines' defaults.
	Bounds *Bounds
	// Texture names the particle texture's file beside the effect's files, "" for untextured quads.
	Texture string
	// Notes name what the source dropped on its way into the Effect; every engine's notes start with them.
	Notes []string
}

// Shape is the emission volume: Kind is point, sphere, hemisphere, box, cone, ring, points or mesh, the sizes in metres and Angle in radians.
type Shape struct {
	Kind        string
	Radius      float64
	InnerRadius float64
	Angle       float64
	// Width, Height and Depth are the box's full sizes across, along and in front of the emission direction.
	Width, Height, Depth float64
}

// Bounds is an axis-aligned box.
type Bounds struct {
	Min, Max [3]float64
}

// FromConfig is the Effect of an NSGo Game emitter configuration, read from a scene's particles3d file: continuous and looping, with no burst. It errors when the configuration does not encode, as NSGo Game would refuse to save it.
func FromConfig(name string, cfg particles.Emitter3DConfig) (*Effect, error) {
	s, err := ShapeOf(cfg)
	if err != nil {
		return nil, err
	}
	// NSGo Game's ring emits on its circumference alone.
	if s.Kind == "ring" {
		s.InnerRadius = s.Radius
	}
	return &Effect{Name: name, Config: cfg, Shape: s, Looping: true}, nil
}

// ShapeOf reads cfg.Shape's kind and size through NSGo Game's own encoding, since particles.Shape3D has no accessors for them (https://github.com/nsgo-dev/nsgo-game/issues/4114).
func ShapeOf(cfg particles.Emitter3DConfig) (Shape, error) {
	data, err := particles.MarshalConfig3DJSON(cfg)
	if err != nil {
		return Shape{}, fmt.Errorf("particleexport: %w", err)
	}
	var doc struct {
		Shape *struct {
			Kind   string  `json:"kind"`
			Radius float64 `json:"radius"`
			Angle  float64 `json:"angle"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
			Depth  float64 `json:"depth"`
		} `json:"shape"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Shape{}, fmt.Errorf("particleexport: read the emitter shape: %w", err)
	}
	if doc.Shape == nil {
		return Shape{Kind: "point"}, nil
	}
	d := doc.Shape
	kind := d.Kind
	if kind == "" {
		kind = "point"
	}
	return Shape{Kind: kind, Radius: f32(d.Radius), Angle: f32(d.Angle), Width: f32(d.Width), Height: f32(d.Height), Depth: f32(d.Depth)}, nil
}

// Files returns e's files for engine: Godot <stem>.particles.tscn, Unity <stem>.particles.unity.json and the editor script <stem>.particles.unity.cs, NSGo Game <stem>.particles3d.yaml, and the notes on what that engine's files approximate or leave out.
func Files(e *Effect, stem, engine string) ([]File, []string, error) {
	switch engine {
	case "godot":
		data, notes := Godot(e)
		return []File{{Name: stem + ".particles.tscn", Data: data}}, notes, nil
	case "unity":
		return UnityFiles([]*Effect{e}, stem)
	case "nsgo":
		data, notes, err := NSGo(e)
		if err != nil {
			return nil, nil, err
		}
		return []File{{Name: stem + ".particles3d.yaml", Data: data}}, notes, nil
	}
	return nil, nil, fmt.Errorf("particleexport: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
}

// direction is the emission axis in the effect's frame: Config.Direction (+Y when zero) turned by Config.Rotation, as Emitter3D turns spawn velocities.
func (e *Effect) direction() [3]float64 {
	d := e.Config.Direction
	if d.LenSq() < 1e-12 {
		d = math3d.Vec3{Y: 1}
	}
	q := e.Config.Rotation
	if q != (math3d.Quat{}) {
		d = q.RotateVec3(d)
	}
	return unit([3]float64{float64(d.X), float64(d.Y), float64(d.Z)})
}

// lifetime is the shortest and longest lifetime in seconds, both 1 when unset as Emitter3D defaults them.
func (e *Effect) lifetime() (float64, float64) {
	lo, hi := e.Config.LifetimeMin.Seconds(), e.Config.LifetimeMax.Seconds()
	if lo <= 0 && hi <= 0 {
		return 1, 1
	}
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

// size is the base quad size range, both 1 when unset as Emitter3D defaults them.
func (e *Effect) size() (float64, float64) {
	lo, hi := float64(e.Config.SizeMin), float64(e.Config.SizeMax)
	if lo <= 0 && hi <= 0 {
		return 1, 1
	}
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

func (e *Effect) speed() (float64, float64) {
	lo, hi := float64(e.Config.SpeedMin), float64(e.Config.SpeedMax)
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

func (e *Effect) duration() float64 {
	if e.Duration > 0 {
		return e.Duration
	}
	_, hi := e.lifetime()
	return hi
}

func (e *Effect) maxParticles() int {
	if e.Config.MaxParticles > 0 {
		return e.Config.MaxParticles
	}
	return 256
}

// stretch is the length over the width of a velocity-stretched quad at the mean speed and size, as Emitter3D sizes it (size + speed * StretchFactor), and 1 for other quads.
func (e *Effect) stretch() float64 {
	if e.Config.Billboard != particles.BillboardStretched {
		return 1
	}
	sf := float64(e.Config.StretchFactor)
	if sf <= 0 {
		sf = 0.05
	}
	slo, shi := e.size()
	vlo, vhi := e.speed()
	return 1 + 0.5*(vlo+vhi)*sf/(0.5*(slo+shi))
}

// aspect is a camera-facing quad's height over its width.
func (e *Effect) aspect() float64 {
	if e.Config.Billboard == particles.BillboardStretched {
		return e.stretch()
	}
	if e.Aspect > 0 {
		return e.Aspect
	}
	return 1
}

// colorStop is one RGBA stop in sRGB [0, 1] at normalized age T.
type colorStop struct {
	T    float64
	RGBA [4]float64
}

// colorStops is the colour over life, ColorCurve (or Color) with AlphaCurve multiplied in at the stops of both, and whether the product had to be sampled (both curves set), which interpolates linearly between the stops rather than multiplying two lines.
func (e *Effect) colorStops() ([]colorStop, bool) {
	c := e.Config
	base := c.Color
	if base == 0 {
		base = 0xffffffff
	}
	at := func(t float32) [4]float64 {
		col := base
		if len(c.ColorCurve) > 0 {
			col = c.ColorCurve.At(t)
		}
		v := [4]float64{float64(col>>24&0xff) / 255, float64(col>>16&0xff) / 255, float64(col>>8&0xff) / 255, float64(col&0xff) / 255}
		if len(c.AlphaCurve) > 0 {
			v[3] *= clamp01(float64(c.AlphaCurve.At(t)))
		}
		return v
	}
	var ts []float32
	for _, s := range c.ColorCurve {
		ts = append(ts, s.T)
	}
	for _, s := range c.AlphaCurve {
		ts = append(ts, s.T)
	}
	if len(ts) == 0 {
		ts = []float32{0}
	}
	ts = sortedUnique(ts)
	out := make([]colorStop, len(ts))
	for i, t := range ts {
		out[i] = colorStop{T: clamp01(float64(t)), RGBA: at(t)}
	}
	return out, len(c.ColorCurve) > 1 && len(c.AlphaCurve) > 1
}

// sizeStops is SizeCurve normalized to a peak of 1, and the peak, which the engines put into the start size; an empty curve is a constant 1.
func (e *Effect) sizeStops() ([]particles.FloatStop, float64) {
	c := e.Config.SizeCurve
	if len(c) == 0 {
		return []particles.FloatStop{{T: 0, Value: 1}, {T: 1, Value: 1}}, 1
	}
	peak := 0.0
	for _, s := range c {
		peak = math.Max(peak, float64(s.Value))
	}
	if peak <= 0 {
		peak = 1
	}
	out := make([]particles.FloatStop, len(c))
	for i, s := range c {
		out[i] = particles.FloatStop{T: s.T, Value: float32(math.Max(0, float64(s.Value)) / peak)}
	}
	return out, peak
}

// curveMean is a curve's mean value over normalized age, and whether it is constant.
func curveMean(c particles.FloatCurve) (float64, bool) {
	if len(c) == 0 {
		return 0, true
	}
	const n = 64
	sum := 0.0
	first := c.At(0)
	constant := true
	for i := range n + 1 {
		v := c.At(float32(i) / n)
		if v != first {
			constant = false
		}
		sum += float64(v)
	}
	return sum / (n + 1), constant
}

// slopes are the linear tangents of a piecewise-linear curve at each stop: the slope into it and out of it.
func slopes(ts, vs []float64) (in, out []float64) {
	in = make([]float64, len(ts))
	out = make([]float64, len(ts))
	for i := range ts {
		if i > 0 && ts[i] > ts[i-1] {
			in[i] = (vs[i] - vs[i-1]) / (ts[i] - ts[i-1])
		}
		if i+1 < len(ts) && ts[i+1] > ts[i] {
			out[i] = (vs[i+1] - vs[i]) / (ts[i+1] - ts[i])
		}
	}
	return in, out
}

func sortedUnique(ts []float32) []float32 {
	out := append([]float32(nil), ts...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	k := 0
	for i, t := range out {
		if i == 0 || t != out[k-1] {
			out[k] = t
			k++
		}
	}
	return out[:k]
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func unit(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func vec(v math3d.Vec3) [3]float64 {
	return [3]float64{f32(float64(v.X)), f32(float64(v.Y)), f32(float64(v.Z))}
}

// f32 is a float32 value as the shortest decimal that reads back as it, so 0.1 stays 0.1.
func f32(v float64) float64 {
	d, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', -1, 32), 64)
	return d
}

// round6 rounds to six decimals, so the files do not carry float noise.
func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func fnum(v float64) string { return strconv.FormatFloat(round6(v), 'g', -1, 64) }

func degrees(rad float64) float64 { return rad * 180 / math.Pi }

// safeName is s with every character outside [A-Za-z0-9_] replaced by _, for node, class and menu names.
func safeName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "particles"
	}
	return string(b)
}

// droppedNotes are the notes every engine shares on the parts of Config none of these writers carry.
func (e *Effect) droppedNotes(engine string) []string {
	c := e.Config
	var notes []string
	add := func(cond bool, what string) {
		if cond {
			notes = append(notes, fmt.Sprintf("%s: %s %s not carried to %s", e.Name, what, isAre(what), engine))
		}
	}
	add(len(c.Colliders) > 0, "the colliders")
	add(len(c.Attractors) > 0, "the attractors")
	add(c.Trail != nil, "the trail")
	add(len(c.SubEmitters) > 0, "the sub-emitters")
	add(len(c.OrbitVelocity) > 0, "the orbit velocity")
	add(len(c.RotationCurve) > 0, "the rotation curve")
	add(c.AngularVelocityMin != (math3d.Vec3{}) || c.AngularVelocityMax != (math3d.Vec3{}) || c.AlignToVelocity, "mesh particles' 3D spin and velocity alignment")
	for _, dp := range c.DrawPasses {
		if dp.Kind != particles.DrawPass3DQuad {
			notes = append(notes, fmt.Sprintf("%s: the %s draw pass is not carried to %s; it draws quads", e.Name, dp.Kind, engine))
		}
	}
	return notes
}

func isAre(what string) string {
	if strings.HasSuffix(what, "s") || strings.Contains(what, " and ") {
		return "are"
	}
	return "is"
}
