// Package smokensgo hands kiln smokesim's simulations to NSGo Game: a scene whose smokeDomain object runs the same gas live on NSGo Game's fluid3d domain, and a fogVolume fitted to the simulated density as a static haze for distant or low-end views (kiln smokesim -engine nsgo). It reports every kiln setting the scene cannot carry.
package smokensgo

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/fluid3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokesim"
)

// Object ids and groups of the scene: a game shows LiveGroup (the domain and its emitters) or FogGroup (the fitted fog, written hidden).
const (
	DomainID  = "smoke"
	SourceID  = "smoke_emitter"
	FogID     = "smoke_fog"
	LiveGroup = "kiln-smoke-live"
	FogGroup  = "kiln-smoke-fog"
)

// maxCalibrationRuns bounds the runs of the domain that calibrate its source rate; calibrated is the mass ratio within which they stop early.
const (
	maxCalibrationRuns = 3
	calibrated         = 0.02
)

// buoyancyAccel is kiln smokesim's scale of Blender's buoyancy coefficients to fluid3d's accelerations in m/s².
const buoyancyAccel = 9.81

// Look is how kiln smokesim shades the gas, carried over to the domain and the fog: Absorption is the extinction per metre of one unit of density (the domain's density), SmokeColor the sRGB albedo as #rrggbb, and Light the direction toward kiln's light, which the scene leaves to the game's own.
type Look struct {
	Absorption     float64
	SmokeColor     string
	FlameIntensity float64
	SelfShadow     bool
	Light          [3]float64
}

// Options is what kiln smokesim simulated and how it shaded it. Sim is the simulation as kiln ran it, DT set to 1/(FPS·Substeps). Masses are the sums of the cell densities of kiln's output frames, which the domain's source rates are calibrated to, and Glow, for a fire, their FlameGlow, which its intensity is calibrated to. Fog, when set, is the density the fog volume is fitted to, FogFrame naming it in the report.
type Options struct {
	Name                          string
	Sim                           smokesim.Options
	FPS, Substeps, Frames, Warmup int
	Loop                          bool
	Look                          Look
	Masses, Glow                  []float64
	Fog                           *Grid
	FogFrame                      string
}

// Unmapped is a kiln setting the scene carries only approximately (Mapping "approximated") or not at all ("dropped").
type Unmapped struct {
	Flag    string `json:"flag"`
	Value   string `json:"value"`
	Mapping string `json:"mapping"`
	Note    string `json:"note"`
}

// Report describes the scene Build wrote. Resolution is the domain's longest-axis cell count, giving Grid, the same cells as kiln's. Rates are each source's smoke density per second, calibrated over CalibrationRuns runs of the domain until its smoke summed over the output frames is MassRatio times kiln's. TemperatureScale multiplies kiln's temperatures, so a fire's flame-max-temp is the top of NSGo Game's emission ramp, temperature 1, and FireIntensity is the fire's intensity, calibrated so its glow summed over the output frames is kiln's.
type Report struct {
	Scene            string     `json:"scene,omitempty"`
	Domain           string     `json:"domain"`
	Sources          []string   `json:"sources"`
	Resolution       int        `json:"resolution"`
	Grid             [3]int     `json:"grid"`
	StepRate         float64    `json:"stepRate"`
	Rates            []float64  `json:"rates"`
	MassRatio        float64    `json:"massRatio"`
	CalibrationRuns  int        `json:"calibrationRuns"`
	TemperatureScale float64    `json:"temperatureScale"`
	FireIntensity    float64    `json:"fireIntensity,omitempty"`
	Fog              *FogReport `json:"fog,omitempty"`
	Unmapped         []Unmapped `json:"unmapped"`
}

// FogReport is the fitted fog: FogFit in metres with its density as an extinction per metre, from frame Frame.
type FogReport struct {
	Object string `json:"object"`
	Frame  string `json:"frame"`
	Color  string `json:"color"`
	FogFit
}

// Build maps o to a version 4 NSGo Game scene: emitter objects, then the domain object naming them, since scenemodel resolves a domain's sources among the objects built before it and silently drops later ones (nsgo-game v0.7.0 pkg/scenemodel/build.go:1226, smoke_domains.go:108), then, with o.Fog, the hidden fitted fog. It runs the scene's domain on scenemodel to calibrate its source rates, so the scene it returns is one NSGo Game builds and steps. https://github.com/nsgo-dev/nsgo-game/issues/4173
func Build(o Options) (*sceneformat.SceneDoc, *Report, error) {
	s := o.Sim
	if err := s.Validate(); err != nil {
		return nil, nil, err
	}
	if o.FPS < 1 || o.Substeps < 1 || o.Frames < 1 || len(o.Masses) != o.Frames {
		return nil, nil, errors.New("smokensgo: need fps, substeps and frames >= 1 and a mass per frame")
	}
	if len(s.Emitters) == 0 {
		return nil, nil, errors.New("smokensgo: the simulation has no emitter")
	}
	dims := smokesim.GridDims(s)
	dx := max(s.Domain[0], s.Domain[1], s.Domain[2]) / float64(s.Res)
	size := [3]float64{float64(dims[0]) * dx, float64(dims[1]) * dx, float64(dims[2]) * dx}
	rep := &Report{Domain: DomainID, Resolution: s.Res, Grid: dims, StepRate: float64(o.FPS * o.Substeps), TemperatureScale: 1}
	fire := s.Flow != smokesim.FlowSmoke && s.Burn > 0
	top := max(s.MaxTemp, s.IgnitionTemp)
	if fire && top > 0 {
		rep.TemperatureScale = 1 / top
	}
	ts := rep.TemperatureScale

	var objs []sceneformat.ObjectDoc
	base := make([]float64, len(s.Emitters))
	for i, e := range s.Emitters {
		id := SourceID
		if len(s.Emitters) > 1 {
			id += "_" + strconv.Itoa(i+1)
		}
		rep.Sources = append(rep.Sources, id)
		center, scale, _ := emitterBox(e, dx)
		obj := sceneformat.ObjectDoc{ID: id, Groups: []string{LiveGroup}, X: f32(center[0]), Y: f32(center[1]), PosZ: f32(center[2]), ScaleX: f32p(scale[0]), ScaleY: f32p(scale[1]), ScaleZ: f32p(scale[2])}
		objs = append(objs, obj)
		if s.Flow != smokesim.FlowFire {
			base[i] = e.Density
		}
		if fire {
			base[i] += e.FuelAmount * s.FlameSmoke
		}
	}
	domain := &sceneformat.SmokeDomainDoc{
		Resolution: s.Res, StepRate: f32(rep.StepRate), Seed: uint64(s.Seed), Boundary: sceneformat.SmokeBoundary(s.Boundary),
		Buoyancy: f32(s.BuoyancyDensity * buoyancyAccel), HeatBuoyancy: f32(s.BuoyancyHeat * buoyancyAccel / ts),
		Vorticity: f32(s.Vorticity), Dissipation: f32(s.Dissipation), Density: f32p(o.Look.Absorption), Color: o.Look.SmokeColor,
	}
	if fire {
		life := 0.0
		for _, e := range s.Emitters {
			life = max(life, e.FuelAmount/s.Burn)
		}
		if life > 0 {
			// smokeDomain passes no fuel or reaction speed to fluid3d (nsgo-game v0.7.0 pkg/scenemodel/smoke_domains.go:72), so fire is heat alone. Kiln's fuel burns out flame-rate/burn seconds after leaving the emitter; cooling brings the flame core's heat down to the ignition heat in that time. https://github.com/nsgo-dev/nsgo-game/issues/4173
			if s.IgnitionTemp > 0 {
				domain.Cooling = f32(math.Log(top/s.IgnitionTemp) / life)
			} else {
				domain.Cooling = f32(1 / life)
			}
		}
		domain.Fire = &sceneformat.SmokeFireDoc{Ignition: f32(max(s.IgnitionTemp, 0) * ts), Intensity: f32p(o.Look.FlameIntensity), EmissionRamp: emissionRamp()}
	}
	for i, e := range s.Emitters {
		temp := e.Temperature
		if fire && e.FuelAmount > 0 {
			temp = max(temp, top)
		}
		_, _, shape := emitterBox(e, dx)
		domain.Sources = append(domain.Sources, sceneformat.SmokeSourceDoc{
			Object: rep.Sources[i], Shape: shape, Temperature: f32(temp * ts),
			Velocity: [3]float32{f32(e.Velocity[0]), f32(e.Velocity[1]), f32(e.Velocity[2])}, End: f32(e.Burst),
		})
	}
	objs = append(objs, sceneformat.ObjectDoc{
		ID: DomainID, Groups: []string{LiveGroup}, X: 0, Y: f32(size[1] / 2), PosZ: 0,
		ScaleX: f32p(size[0]), ScaleY: f32p(size[1]), ScaleZ: f32p(size[2]), SmokeDomain: domain,
	})
	name := o.Name
	if name == "" {
		name = "smoke"
	}
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: name, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: objs}}}
	if err := calibrate(doc, o, base, rep); err != nil {
		return nil, nil, err
	}
	if o.Fog != nil {
		fit, err := FitFog(*o.Fog)
		if err != nil {
			return nil, nil, err
		}
		hidden := false
		fit.Density *= o.Look.Absorption
		fit = roundFit(fit)
		color := o.Look.SmokeColor
		if color == "" {
			color = "#ffffff"
		}
		doc.Layers[0].Objects = append(doc.Layers[0].Objects, sceneformat.ObjectDoc{
			ID: FogID, Groups: []string{FogGroup}, Visible: &hidden, X: f32(fit.Center[0]), Y: f32(fit.Center[1]), PosZ: f32(fit.Center[2]),
			ScaleX: f32p(fit.Size[0]), ScaleY: f32p(fit.Size[1]), ScaleZ: f32p(fit.Size[2]),
			FogVolume: &sceneformat.FogVolumeDoc{Shape: fit.Shape, Density: f32p(fit.Density), Color: color, HeightFalloff: f32(fit.HeightFalloff), EdgeFade: f32(fit.EdgeFade)},
		})
		rep.Fog = &FogReport{Object: FogID, Frame: o.FogFrame, Color: color, FogFit: fit}
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("smokensgo: %w", err)
	}
	rep.Unmapped = unmapped(o, dx, fire, domain)
	return doc, rep, nil
}

// emitterBox places emitter e as a fluid3d source: a sphere's diameter or a box's extent, a plane as a box two cells thick so a cell centre always falls inside, and a mesh as the box around it.
func emitterBox(e smokesim.Emitter, dx float64) (center, scale [3]float64, shape sceneformat.SmokeSourceShape) {
	center, shape = e.Center, sceneformat.SmokeSourceBox
	switch e.Shape {
	case smokesim.ShapeSphere:
		return center, [3]float64{e.Size[0], e.Size[0], e.Size[0]}, sceneformat.SmokeSourceSphere
	case smokesim.ShapePlane:
		return center, [3]float64{e.Size[0], 2 * dx, e.Size[2]}, shape
	case smokesim.ShapeMesh:
		if e.Mesh == nil || len(e.Mesh.Verts) == 0 {
			return center, e.Size, shape
		}
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range e.Mesh.Verts {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], v[a]), max(hi[a], v[a])
			}
		}
		longest := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
		k := 1.0
		if longest > 0 {
			k = max(e.Size[0], e.Size[1], e.Size[2]) / longest
		}
		for a := range 3 {
			scale[a] = max((hi[a]-lo[a])*k, dx)
		}
		return center, scale, shape
	}
	return center, e.Size, shape
}

// calibrate sets each source's rate to its base times a factor that makes the domain's smoke, summed over kiln's output frames, match kiln's: fluid3d sources add density at a rate, where kiln's emitters hold it at a value, and smokeSource has no field for fluid3d's EmitReplace (scenemodel always adds, nsgo-game v0.7.0 pkg/scenemodel/smoke_domains.go:244), so the factor is found by running the domain and scaling by the mass ratio. A fire's intensity is then scaled so its glow, summed the same way, matches kiln's: the emitter blends heat in where kiln's burn sets it, so less of the domain glows. https://github.com/nsgo-dev/nsgo-game/issues/4173
func calibrate(doc *sceneformat.SceneDoc, o Options, base []float64, rep *Report) error {
	domain := doc.Layers[0].Objects[len(doc.Layers[0].Objects)-1].SmokeDomain
	want, wantGlow := sum(o.Masses), sum(o.Glow)
	anyBase := false
	for _, b := range base {
		anyBase = anyBase || b > 0
	}
	set := func(factor float64) {
		rep.Rates = rep.Rates[:0]
		for i := range domain.Sources {
			r := sig6(base[i] * factor)
			domain.Sources[i].Rate = float32(r)
			rep.Rates = append(rep.Rates, r)
		}
	}
	var glow []float64
	run := func() error {
		mass, g, err := Run(doc, o.FPS, o.Substeps, o.Warmup, o.Frames)
		rep.CalibrationRuns++
		if err == nil {
			rep.MassRatio, glow = math.Round(sum(mass)/want*1e4)/1e4, g
		}
		return err
	}
	if !(want > 0) || !anyBase {
		set(0)
		rep.MassRatio = 0
	} else {
		// A first guess that fills an emitter cell to kiln's density in one step.
		factor := rep.StepRate
		for {
			set(factor)
			if err := run(); err != nil {
				return err
			}
			if !(rep.MassRatio > 0) || math.Abs(rep.MassRatio-1) < calibrated || rep.CalibrationRuns == maxCalibrationRuns {
				break
			}
			factor /= rep.MassRatio
		}
	}
	if domain.Fire == nil || !(wantGlow > 0) {
		return nil
	}
	if glow == nil {
		if err := run(); err != nil {
			return err
		}
	}
	if got := sum(glow); got > 0 {
		domain.Fire.Intensity = f32p(float64(*domain.Fire.Intensity) * wantGlow / got)
	}
	rep.FireIntensity = sig6(float64(*domain.Fire.Intensity))
	return nil
}

func sum(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s
}

// Run builds doc on scenemodel and steps its first smoke domain as NSGo Game plays it, returning at each of kiln's output frames the sum of its cell densities and of the luminance of its fire's emission per metre at intensity 1 (FlameGlow's measure): frame i is (warmup + i + 1)·substeps steps in at fps·substeps steps per second.
func Run(doc *sceneformat.SceneDoc, fps, substeps, warmup, frames int) (mass, glow []float64, err error) {
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("smokensgo: %w", err)
	}
	if len(built.SmokeDomains) == 0 {
		return nil, nil, errors.New("smokensgo: the scene built no smoke domain")
	}
	sd := built.SmokeDomains[0]
	fire := sd.Doc.Fire
	var ramp [][3]float64
	if fire != nil {
		for _, c := range fire.EffectiveEmissionRamp() {
			ramp = append(ramp, linearColor(c))
		}
	}
	mass = make([]float64, frames)
	glow = make([]float64, frames)
	for i := range frames {
		sd.SeekTime(StepTime((warmup+i+1)*substeps, fps*substeps))
		for _, d := range sd.Sim().Density() {
			mass[i] += float64(d)
		}
		if fire == nil {
			continue
		}
		for _, t := range sd.Sim().Temperature() {
			glow[i] += luminance(rampEmission(ramp, float64(fire.Ignition), float64(t)))
		}
	}
	return mass, glow, nil
}

// rampEmission is render3d's FogVolumeFire emission at intensity 1 (fog_volume_density.go): ramp spread evenly from ignition to 1, or to ignition + 0.25 when that is higher.
func rampEmission(ramp [][3]float64, ignition, temp float64) [3]float64 {
	if len(ramp) < 2 || temp <= ignition {
		return [3]float64{}
	}
	u := min(max((temp-ignition)/max(1-ignition, 0.25), 0), 1) * float64(len(ramp)-1)
	i := min(int(u), len(ramp)-2)
	f := u - float64(i)
	var c [3]float64
	for k := range 3 {
		c[k] = ramp[i][k] + (ramp[i+1][k]-ramp[i][k])*f
	}
	return c
}

// FlameGlow is the luminance of kiln smokesim's flame glow per metre at a flame intensity of 1, summed over flame's cells: what a fire's intensity is calibrated to.
func FlameGlow(flame []float64) float64 {
	g := 0.0
	for _, f := range flame {
		if f > 0 {
			bb := smokesim.Blackbody(f)
			g += luminance([3]float64{bb[0] * f, bb[1] * f, bb[2] * f})
		}
	}
	return g
}

func luminance(c [3]float64) float64 { return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] }

// StepTime is the time SmokeDomain.SeekTime takes to reach step steps at rate steps per second.
func StepTime(steps, rate int) time.Duration {
	return time.Duration(math.Round(float64(steps) / float64(rate) * float64(time.Second)))
}

// emissionRamp samples kiln's flame colour at eight even steps of the flame, each scaled by the flame as kiln's glow is, as sRGB stops. NSGo Game spreads the ramp from the ignition heat to a fixed 1 (nsgo-game v0.7.0 pkg/render3d/fog_volume_density.go:70), so Build scales temperatures to make kiln's flame-max-temp that 1.
func emissionRamp() []string {
	n := sceneformat.MaxSmokeEmissionStops
	out := make([]string, n)
	for i := range n {
		t := float64(i) / float64(n-1)
		bb := smokesim.Blackbody(t)
		out[i] = hexColor([3]float64{bb[0] * t, bb[1] * t, bb[2] * t})
	}
	return out
}

// unmapped lists the settings the scene carries approximately or not at all.
func unmapped(o Options, dx float64, fire bool, domain *sceneformat.SmokeDomainDoc) []Unmapped {
	s := o.Sim
	var out []Unmapped
	add := func(flag, value, mapping, note string) {
		out = append(out, Unmapped{Flag: flag, Value: value, Mapping: mapping, Note: note})
	}
	g := func(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }
	add("-density", g(s.Emitters[0].Density), "approximated", "NSGo Game sources add density at a rate where kiln's emitters hold it at a value, so the rate is calibrated by running the domain until its smoke over the output frames matches kiln's (massRatio)")
	if s.PressureIters != fluid3d.DefaultPressureIterations {
		add("-pressure-iters", strconv.Itoa(s.PressureIters), "dropped", fmt.Sprintf("smokeDomain has no pressure iteration count; scenemodel runs fluid3d's default %d", fluid3d.DefaultPressureIterations))
	}
	if s.Turbulence > 0 {
		add("-turbulence", g(s.Turbulence), "dropped", "smokeDomain has no emitter noise; NSGo Game perturbs sources by its own seeded curl noise, scaled by vorticity")
	}
	if s.Seed != 0 {
		add("-seed", strconv.FormatInt(s.Seed, 10), "approximated", "the domain's seed drives NSGo Game's curl noise, not kiln's turbulence noise")
	}
	for _, e := range s.Emitters {
		if e.Velocity != [3]float64{} {
			add("-emitter-vel", fmt.Sprintf("%s,%s,%s", g(e.Velocity[0]), g(e.Velocity[1]), g(e.Velocity[2])), "approximated", "NSGo Game sources blend the velocity toward theirs at 10 per second where kiln's set it")
		}
		switch e.Shape {
		case smokesim.ShapePlane:
			add("-emitter", e.Shape, "approximated", fmt.Sprintf("a plane emits from a box source two cells (%s m) thick", g(2*dx)))
		case smokesim.ShapeMesh:
			add("-emitter", "mesh", "approximated", "smokeDomain sources are spheres or boxes, so a mesh emits from the box around it")
		}
	}
	if fire {
		add("-flame-rate, -burn", g(s.Emitters[0].FuelAmount)+", "+g(s.Burn), "approximated", fmt.Sprintf("smokeDomain has no fuel, so fire is temperature alone: the flame burns out by cooling at %s per second, the heat of its core falling to the ignition heat in flame-rate/burn seconds", g(float64(domain.Cooling))))
		add("-flame-smoke", g(s.FlameSmoke), "approximated", "smoke given off by burning is emitted by the source and calibrated with its rate")
		add("-flame-intensity", g(o.Look.FlameIntensity), "approximated", fmt.Sprintf("the source blends heat in where kiln's burn sets it, so less of the domain glows; the fire's intensity is %s, calibrated so its glow over the output frames matches kiln's", g(float64(*domain.Fire.Intensity))))
		if s.IgnitionTemp < 0 {
			add("-flame-ignition", g(s.IgnitionTemp), "approximated", "NSGo Game's ignition is at least 0")
		}
		if span := 1 - float64(domain.Fire.Ignition); span < 0.25 {
			add("-flame-ignition", g(s.IgnitionTemp), "approximated", "NSGo Game spreads the emission ramp over at least 0.25 above the ignition heat, so a flame-ignition above 0.75 of flame-max-temp glows over a wider range")
		}
	} else if s.Flow != smokesim.FlowSmoke {
		add("-type", s.Flow, "dropped", "with -burn 0 no fuel burns, so there is no flame")
	}
	if o.Warmup > 0 {
		add("-warmup", strconv.Itoa(o.Warmup), "dropped", fmt.Sprintf("the domain starts at rest at time 0; seek it to %s s for the sheet's first frame", g(float64(o.Warmup)/float64(o.FPS))))
	}
	if o.Loop {
		add("-loop", "true", "dropped", "the live domain runs on and does not loop")
	}
	if !o.Look.SelfShadow {
		add("-self-shadow", "false", "dropped", "NSGo Game always shadows the smoke by its own density")
	}
	add("-light", fmt.Sprintf("%s,%s,%s", g(o.Look.Light[0]), g(o.Look.Light[1]), g(o.Look.Light[2])), "dropped", "the scene's first directional light lights the domain; the scene adds none")
	return out
}

// roundFit rounds a fit to the precision the scene stores.
func roundFit(f FogFit) FogFit {
	for a := range 3 {
		f.Center[a], f.Size[a] = sig6(f.Center[a]), sig6(f.Size[a])
	}
	f.Density, f.HeightFalloff, f.EdgeFade, f.Error = sig6(f.Density), sig6(f.HeightFalloff), sig6(f.EdgeFade), sig6(f.Error)
	for i := range f.ShapeErrors {
		f.ShapeErrors[i].Error = sig6(f.ShapeErrors[i].Error)
	}
	return f
}

func sig6(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	return r
}

func f32(v float64) float32 { return float32(sig6(v)) }

func f32p(v float64) *float32 { x := f32(v); return &x }

// hexColor is linear RGB in [0, 1] as an sRGB #rrggbb.
func hexColor(c [3]float64) string {
	var b [3]uint8
	for i, v := range c {
		v = min(max(v, 0), 1)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		b[i] = uint8(math.Round(v * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2])
}

// linearColor is an sRGB #rrggbb as linear RGB, white when it does not parse.
func linearColor(hex string) [3]float64 {
	v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil || len(hex) != 7 {
		return [3]float64{1, 1, 1}
	}
	var c [3]float64
	for i := range 3 {
		x := float64(v>>(16-8*i)&0xff) / 255
		if x <= 0.04045 {
			c[i] = x / 12.92
		} else {
			c[i] = math.Pow((x+0.055)/1.055, 2.4)
		}
	}
	return c
}
