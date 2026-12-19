package particleexport

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// UnityAxes is Unity's frame: glTFast and UnityGLTF import glTF with X mirrored, so the effects mirror X to stay beside the models.
const UnityAxes = "Unity: left-handed, Y up, metres; glTF X mirrored (glTFast, UnityGLTF)"

//go:embed unity.cs
var unityScript string

// unityShape is the Shape module: type cone, sphere, hemisphere or box, the direction its local +Z turns to, and the box's size along the world axes, which the script turns into the shape's frame.
type unityShape struct {
	Type            string     `json:"type"`
	Radius          float64    `json:"radius"`
	RadiusThickness float64    `json:"radiusThickness"`
	Angle           float64    `json:"angle"`
	RandomDirection float64    `json:"randomDirection"`
	Position        [3]float64 `json:"position"`
	Direction       [3]float64 `json:"direction"`
	Size            [3]float64 `json:"size"`
}

// unityCurve is a MinMaxCurve of a multiplier and an AnimationCurve, its keys flat time, value, in and out tangent quadruples, since JsonUtility reads no nested arrays.
type unityCurve struct {
	Multiplier float64   `json:"multiplier"`
	Keys       []float64 `json:"keys"`
}

type unityFlipbook struct {
	Columns     int     `json:"columns"`
	Rows        int     `json:"rows"`
	FPS         float64 `json:"fps"`
	StartFrame  float64 `json:"startFrame"`
	RandomStart bool    `json:"randomStart"`
}

// unityEffect is one ParticleSystem's settings in Unity's units: angles in degrees for the shape, radians for rotations, as the scripting API takes them.
type unityEffect struct {
	Name         string     `json:"name"`
	Duration     float64    `json:"duration"`
	Loop         bool       `json:"loop"`
	PlayOnAwake  bool       `json:"playOnAwake"`
	MaxParticles int        `json:"maxParticles"`
	Lifetime     [2]float64 `json:"lifetime"`
	Speed        [2]float64 `json:"speed"`
	Size         [2]float64 `json:"size"`
	// Aspect is a billboard's height over its width, set through startSize3D.
	Aspect        float64        `json:"aspect"`
	Rotation      [2]float64     `json:"rotation"`
	RotationSpeed [2]float64     `json:"rotationSpeed"`
	Rate          float64        `json:"rate"`
	Burst         int            `json:"burst"`
	Space         string         `json:"space"`
	Shape         unityShape     `json:"shape"`
	Gravity       [3]float64     `json:"gravity"`
	Drag          float64        `json:"drag"`
	Noise         [3]float64     `json:"noise"`
	Orbital       float64        `json:"orbital"`
	SizeCurve     unityCurve     `json:"sizeCurve"`
	ColorKeys     []float64      `json:"colorKeys"`
	AlphaKeys     []float64      `json:"alphaKeys"`
	RenderMode    string         `json:"renderMode"`
	LengthScale   float64        `json:"lengthScale"`
	Blend         string         `json:"blend"`
	Intensity     float64        `json:"intensity"`
	Texture       string         `json:"texture"`
	Flipbook      *unityFlipbook `json:"flipbook,omitempty"`
}

type unityDoc struct {
	Name    string        `json:"name"`
	Axes    string        `json:"axes"`
	Effects []unityEffect `json:"effects"`
}

// UnityPrefab is the file name of the prefab the Unity script builds for e, beside the script.
func UnityPrefab(e *Effect) string { return safeName(e.Name) + ".prefab" }

// UnityFiles writes the effects for Unity as <stem>.particles.unity.json, their ParticleSystem settings in Unity's frame, and <stem>.particles.unity.cs, the editor script (Tools > Kiln > Build Particles > <stem>) that builds each as a prefab and a material beside it. Module and property names follow the Unity scripting API of ParticleSystem and its modules. A burst beside a rate is a child system that fires once, as Godot's is. It returns the files and the notes on what Unity approximates or drops.
func UnityFiles(effects []*Effect, stem string) ([]File, []string, error) {
	doc := unityDoc{Name: stem, Axes: UnityAxes, Effects: []unityEffect{}}
	var notes []string
	for _, e := range effects {
		ue, n := e.unity()
		doc.Effects = append(doc.Effects, ue)
		notes = append(notes, n...)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, nil, err
	}
	jsonName := stem + ".particles.unity.json"
	script := strings.NewReplacer("__NAME__", stem, "__JSON__", jsonName, "__CLASS__", "Particles_"+safeName(stem)).Replace(unityScript)
	return []File{{Name: jsonName, Data: buf.Bytes()}, {Name: stem + ".particles.unity.cs", Data: []byte(script)}}, notes, nil
}

func mirror(v [3]float64) [3]float64 { return [3]float64{round6(-v[0]), round6(v[1]), round6(v[2])} }

func (e *Effect) unity() (unityEffect, []string) {
	c := e.Config
	notes := append(append([]string(nil), e.Notes...), e.droppedNotes("Unity")...)
	note := func(format string, a ...any) { notes = append(notes, e.Name+": "+fmt.Sprintf(format, a...)) }

	llo, lhi := e.lifetime()
	vlo, vhi := e.speed()
	slo, shi := e.size()
	sizes, peak := e.sizeStops()
	ue := unityEffect{
		Name:         safeName(e.Name),
		Duration:     round6(e.duration()),
		Loop:         e.Looping,
		PlayOnAwake:  !e.Stopped,
		MaxParticles: e.maxParticles(),
		Lifetime:     [2]float64{round6(llo), round6(lhi)},
		Speed:        [2]float64{round6(vlo), round6(vhi)},
		Size:         [2]float64{round6(slo * peak), round6(shi * peak)},
		Aspect:       1,
		// Unity rolls a billboard the opposite way round, since its X is mirrored.
		Rotation:      [2]float64{round6(-float64(c.InitialRotationMax)), round6(-float64(c.InitialRotationMin))},
		RotationSpeed: [2]float64{round6(-float64(c.RotationSpeedMax)), round6(-float64(c.RotationSpeedMin))},
		Rate:          round6(float64(c.Rate)),
		Burst:         e.Burst,
		Space:         "world",
		Gravity:       mirror(vec(c.Gravity)),
		Drag:          round6(float64(c.Drag)),
		RenderMode:    "billboard",
		LengthScale:   1,
		Blend:         c.Blend.String(),
		Intensity:     1,
		Texture:       e.Texture,
	}
	if c.Space == particles.SpaceLocal {
		ue.Space = "local"
	}
	if c.Rate <= 0 && e.Burst <= 0 {
		note("the effect has no rate and no burst, so it emits nothing until game code emits")
	}
	if e.Texture == "" {
		note("no particle texture: the quads draw as solid squares; set the material's base map")
	}

	ue.Shape, notes = e.unityShape(notes)

	switch c.Billboard {
	case particles.BillboardStretched:
		ue.RenderMode = "stretch"
		ue.LengthScale = round6(e.stretch())
		note("Unity stretches quads to a fixed length of %s widths, the length at the mean speed, where Kiln lengthens each by its own speed", fnum(e.stretch()))
	case particles.BillboardCylindrical:
		ue.RenderMode = "vertical"
		note("cylindrical billboards become Unity's vertical billboards, which stand on Y rather than on the emitter's axis")
	}
	if a := e.aspect(); c.Billboard != particles.BillboardStretched && a != 1 {
		ue.Aspect = round6(a)
		note("Unity draws the %s-tall billboards through startSize3D, which picks the width and height at random apart, so the aspect varies between particles", fnum(a))
	}

	// Kiln's drag slows each particle in proportion to its speed, as Limit Velocity over Lifetime's drag does when it is not scaled by size or speed.
	if c.Drag > 0 {
		note("the drag of %s/s becomes Limit Velocity over Lifetime's drag", fnum(float64(c.Drag)))
	}
	if len(c.Damping) > 0 {
		note("the damping curve, a fixed deceleration, is not carried to Unity, which has only drag")
	}
	if len(c.RadialAccel) > 0 {
		note("the radial acceleration is not carried to Unity, whose radial velocity is a speed, not an acceleration")
	}
	if ta, _ := curveMean(c.TangentialAccel); ta != 0 {
		// The swirl's angular speed: the tangential speed drag holds it to, or reached over half a lifetime, over the emitter's radius.
		axis := e.direction()
		swirl := -ta * math.Copysign(1, axis[1])
		if math.Abs(axis[1]) < 0.99 {
			note("Unity's orbital velocity turns about the system's Y, not the emission axis")
		}
		v := swirl * 0.5 * (llo + lhi) / 2
		if c.Drag > 0 {
			v = swirl / float64(c.Drag)
		}
		r := e.Shape.Radius
		if e.Shape.Kind == "ring" {
			r = 0.5 * (e.Shape.Radius + e.Shape.InnerRadius)
		}
		if r <= 0 {
			r = 1
		}
		ue.Orbital = round6(v / r)
		note("the swirl's tangential acceleration of %s m/s² becomes an orbital velocity of %s rad/s about Y, from the speed it reaches at a radius of %s m; tune it by eye", fnum(math.Abs(ta)), fnum(ue.Orbital), fnum(r))
	}
	if t := c.Turbulence; t.Strength > 0 {
		scale := float64(t.Scale)
		if scale <= 0 {
			scale = 1
		}
		ue.Noise = [3]float64{round6(0.1 * float64(t.Strength)), round6(scale), round6(float64(t.Speed))}
		note("Unity's noise module moves particles by a different noise, its strength set to %s from %s m/s²; tune it by eye", fnum(ue.Noise[0]), fnum(float64(t.Strength)))
	}

	ts := make([]float64, len(sizes))
	vs := make([]float64, len(sizes))
	for i, s := range sizes {
		ts[i], vs[i] = clamp01(float64(s.T)), float64(s.Value)
	}
	in, out := slopes(ts, vs)
	ue.SizeCurve.Multiplier = 1
	for i := range ts {
		ue.SizeCurve.Keys = append(ue.SizeCurve.Keys, round6(ts[i]), round6(vs[i]), round6(in[i]), round6(out[i]))
	}

	stops, sampled := e.colorStops()
	if sampled {
		note("the colour and alpha curves are multiplied at their stops into one gradient, which interpolates linearly between them")
	}
	if len(stops) > 8 {
		note("Unity gradients hold 8 keys; the colour over life keeps its first 7 stops and its last")
		stops = append(stops[:7:7], stops[len(stops)-1])
	}
	for _, s := range stops {
		ue.ColorKeys = append(ue.ColorKeys, round6(s.T), round6(s.RGBA[0]), round6(s.RGBA[1]), round6(s.RGBA[2]))
		ue.AlphaKeys = append(ue.AlphaKeys, round6(s.T), round6(s.RGBA[3]))
	}
	if e.Emissive > 1 {
		if c.Blend == particles.BlendAdditive {
			ue.Intensity = round6(e.Emissive)
			note("the emissive strength %s is the URP material's HDR base colour; the built-in pipeline's legacy additive shader leaves it out", fnum(e.Emissive))
		} else {
			note("the emissive strength %s is not carried to alpha-blended particles", fnum(e.Emissive))
		}
	}
	if fb := c.Flipbook; fb.Active() {
		ue.Flipbook = &unityFlipbook{Columns: max(fb.Columns, 1), Rows: max(fb.Rows, 1), FPS: round6(float64(fb.FPS)), StartFrame: round6(float64(fb.Offset)), RandomStart: fb.RandomStart}
		if !fb.Loop && fb.FPS > 0 {
			note("Unity's texture sheet animation at a frame rate loops the sheet; NSGo Game holds the last frame")
		}
	}
	return ue, notes
}

// unityShape maps the emission shape onto the Shape module, whose cone, sphere and box emit along their local +Z.
func (e *Effect) unityShape(notes []string) (unityShape, []string) {
	note := func(format string, a ...any) { notes = append(notes, e.Name+": "+fmt.Sprintf(format, a...)) }
	s := e.Shape
	dir := mirror(e.direction())
	spreadDeg := math.Min(180, degrees(float64(e.Config.Spread)))
	us := unityShape{Position: mirror(vec(e.Config.Position)), Direction: dir, Size: [3]float64{1, 1, 1}, RadiusThickness: 1}
	cone := func(radius, thickness float64) {
		us.Type = "cone"
		us.Radius = round6(math.Max(radius, 0.0001))
		us.RadiusThickness = round6(thickness)
		angle := spreadDeg + degrees(s.Angle)
		if angle > 90 {
			note("Unity's cone opens at most 90 degrees; the spread of %s degrees is clamped", fnum(angle))
			angle = 90
		}
		us.Angle = round6(angle)
		if angle > 0 {
			note("Unity's cone fans directions by where on the base a particle starts, where Kiln picks them at random within the spread")
		}
	}
	// randomDirection blends a box's or sphere's axis direction toward random ones, Unity's nearest stand-in for a spread.
	randomDir := func() {
		if spreadDeg > 0 {
			us.RandomDirection = round6(spreadDeg / 180)
			note("the spread of %s degrees becomes the shape's random direction amount of %s", fnum(spreadDeg), fnum(us.RandomDirection))
		}
	}
	switch s.Kind {
	case "point":
		if spreadDeg >= 179.9 {
			us.Type, us.Radius = "sphere", 0.0001
		} else {
			cone(0, 1)
		}
	case "cone":
		cone(s.Radius, 1)
	case "ring":
		thickness := 0.0
		if s.Radius > 0 {
			thickness = (s.Radius - s.InnerRadius) / s.Radius
		}
		cone(s.Radius, thickness)
		note("the ring becomes the outer band of a cone's base; Unity spreads its radius linearly, not by area")
	case "sphere", "hemisphere":
		us.Type, us.Radius = s.Kind, round6(s.Radius)
		if spreadDeg < 179.9 {
			randomDir()
			note("Unity's sphere emits outward from its centre, not along the emission direction")
		}
	case "box":
		us.Type = "box"
		// Width runs across the emission direction, height along it: for a vertical direction those are X and Y, depth Z.
		us.Size = [3]float64{round6(s.Width), round6(s.Height), round6(s.Depth)}
		randomDir()
	default:
		cone(0, 1)
		note("the %s emission shape is not carried to Unity; particles start at the emitter's origin", s.Kind)
	}
	return us, notes
}
