package scenelighting

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gametime"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Grid of the day-night gradient fit: stops sit on multiples of DaylightGradientFitStepHours, or of the finer DaylightGradientCheckStepHours within a tenth of an hour of sunrise and sunset, and the reported error is measured on the DaylightGradientCheckStepHours grid.
const (
	DaylightGradientFitStepHours   = 0.005
	DaylightGradientCheckStepHours = 0.001
)

// Tolerances the day-night gradient is fitted to. Colours are per sRGB channel in [0, 1], within which the stops' own 8-bit rounding takes up to 1/255. Intensities and exposure are fractions of the cycle's peak.
const (
	daylightGradientDirTolDeg       = 1.0
	daylightGradientSunColorTol     = 0.01
	daylightGradientAmbientTol      = 0.01
	daylightGradientAlphaTol        = 0.01
	daylightGradientIntensityFrac   = 0.01
	daylightGradientSeedEveryHours  = 6.0
	daylightGradientMinIntensityTol = 1e-3
	// daylightGradientFogDensityTol holds exponential fog density, which the stops round to 1e-4, to 2e-4, about 1% of the biomes' peak densities and a multiple of the report's rounding.
	daylightGradientFogDensityTol = 2e-4
)

// daylightGradientFitMargin is the share of each tolerance the fit holds the grid to, leaving the rest for the curve between grid points.
const daylightGradientFitMargin = 0.9

// DaylightGradientError holds one figure per day-night gradient channel: the sun's and moon's ray angles in degrees, the largest sRGB channel difference of each colour and the absolute differences of the rest.
type DaylightGradientError struct {
	SunDirectionDeg  float64 `json:"sunDirectionDeg"`
	SunColor         float64 `json:"sunColor"`
	Ambient          float64 `json:"ambient"`
	AmbientAlpha     float64 `json:"ambientAlpha"`
	Intensity        float64 `json:"intensity"`
	AmbientIntensity float64 `json:"ambientIntensity"`
	FogColor         float64 `json:"fogColor"`
	FogDensity       float64 `json:"fogDensity"`
	SkyZenith        float64 `json:"skyZenith"`
	SkyHorizon       float64 `json:"skyHorizon"`
	Exposure         float64 `json:"exposure"`
	MoonDirectionDeg float64 `json:"moonDirectionDeg"`
	MoonIntensity    float64 `json:"moonIntensity"`
}

// DaylightGradientReport describes how closely an NSGo Game day-night gradient reproduces Kiln's daylight curves when sampled by gametime.DayNight.Sample.
type DaylightGradientReport struct {
	Stops          int                   `json:"stops"`
	CheckStepHours float64               `json:"checkStepHours"`
	Tolerance      DaylightGradientError `json:"tolerance"`
	MaxError       DaylightGradientError `json:"maxError"`
}

// DaylightGradientTarget is Kiln's daylight curve at one hour in the terms of an NSGo Game day-night stop, holding what StampDaylightScene writes into a snapshot at that hour: Ambient, SunColor, FogColor, SkyZenith and SkyHorizon are sRGB in [0, 1], AmbientAlpha is the 2D darkness, SunDirection and MoonDirection are the unit travel directions of the sun's and moon's rays, and Exposure is the snapshot's tone-mapping exposure multiplier.
type DaylightGradientTarget struct {
	Hour             float64
	Ambient          [3]float64
	AmbientAlpha     float64
	AmbientHex       string
	SunColor         [3]float64
	SunColorHex      string
	SunDirection     [3]float64
	Intensity        float64
	AmbientIntensity float64
	FogColor         [3]float64
	FogColorHex      string
	FogDensity       float64
	SkyZenith        [3]float64
	SkyZenithHex     string
	SkyHorizon       [3]float64
	SkyHorizonHex    string
	Exposure         float64
	MoonDirection    [3]float64
	MoonIntensity    float64
}

// DaylightGradientTargetAt evaluates Kiln's daylight curve at hour as an NSGo Game day-night target.
func DaylightGradientTargetAt(opts DaylightOptions, hour float64) (DaylightGradientTarget, error) {
	if err := validateDaylightOptions(opts); err != nil {
		return DaylightGradientTarget{}, err
	}
	prof, err := lookupDaylightBiomeProfile(opts.Biome)
	if err != nil {
		return DaylightGradientTarget{}, err
	}
	return daylightGradientTarget(hour, opts.LatitudeDeg, solarDeclinationDeg(daylightDay(opts)), prof), nil
}

func daylightDay(opts DaylightOptions) int {
	if opts.DayOfYear == 0 {
		return DefaultDaylightDayOfYear
	}
	return opts.DayOfYear
}

func daylightGradientTarget(hour, latDeg, declDeg float64, prof daylightBiomeProfile) DaylightGradientTarget {
	kf := evaluateDaylightKeyframe(hour, latDeg, declDeg, prof)

	// Colours come from the curves before Kiln rounds them to 8-bit hex, so the fit is not measured against that rounding.
	_, sunLin := daylightSunColor(kf.SunElevationDeg, prof)
	sa, sb, st, _ := daylightAtmosphereStops(kf.SunElevationDeg, prof)
	zenith := daylightLerpLinearRGB(HexToLinearRGB(sa.zenith), HexToLinearRGB(sb.zenith), st)
	horizon := daylightLerpLinearRGB(HexToLinearRGB(sa.horizon), HexToLinearRGB(sb.horizon), st)
	fog := daylightLerpLinearRGB(HexToLinearRGB(sa.fog), HexToLinearRGB(sb.fog), st)
	ambientLin := daylightLerpLinearRGB(zenith, horizon, daylightAmbientHorizonWeight)
	// The 2D overlay darkens by how far the ambient fill sits below the biome's daytime level, so a clear day draws no overlay.
	alpha := clampFloat64(1-kf.AmbientIntensity/prof.ambientDay, 0, 1)
	alphaByte := clampByte(math.Round(alpha * 255))

	// Kiln's SunDir and MoonDir point from the observer toward the sun and moon in NSGo Game's world axes (+X east, +Y up, -Z north); NSGo Game's directions are the way the rays travel, the opposite.
	dir := daylightNormalizeVec3([3]float64{-kf.SunDir[0], -kf.SunDir[1], -kf.SunDir[2]})
	moon := daylightNormalizeVec3([3]float64{-kf.MoonDir[0], -kf.MoonDir[1], -kf.MoonDir[2]})

	srgb := func(c [3]float64) [3]float64 {
		return [3]float64{LinearToSRGB(c[0]), LinearToSRGB(c[1]), LinearToSRGB(c[2])}
	}
	return DaylightGradientTarget{
		Hour:             hour,
		Ambient:          srgb(ambientLin),
		AmbientAlpha:     alpha,
		AmbientHex:       fmt.Sprintf("%s%02x", LinearRGBToHex(ambientLin), alphaByte),
		SunColor:         srgb(sunLin),
		SunColorHex:      LinearRGBToHex(sunLin),
		SunDirection:     dir,
		Intensity:        kf.SunIntensity,
		AmbientIntensity: kf.AmbientIntensity,
		FogColor:         srgb(fog),
		FogColorHex:      LinearRGBToHex(fog),
		FogDensity:       kf.FogDensity,
		SkyZenith:        srgb(zenith),
		SkyZenithHex:     LinearRGBToHex(zenith),
		SkyHorizon:       srgb(horizon),
		SkyHorizonHex:    LinearRGBToHex(horizon),
		Exposure:         daylightExposureMultiplier(kf.ExposureEV),
		MoonDirection:    moon,
		MoonIntensity:    kf.MoonIntensity,
	}
}

func (t DaylightGradientTarget) stop() gametime.DayNightStop {
	dir := func(d [3]float64) [3]float32 {
		return [3]float32{float32(roundRig4(d[0])), float32(roundRig4(d[1])), float32(roundRig4(d[2]))}
	}
	fogDensity, exposure, moonIntensity := roundFloat32(t.FogDensity), roundFloat32(t.Exposure), roundFloat32(t.MoonIntensity)
	moonDir := dir(t.MoonDirection)
	return gametime.DayNightStop{
		Hour:             t.Hour,
		Ambient:          t.AmbientHex,
		SunColor:         t.SunColorHex,
		SunDirection:     dir(t.SunDirection),
		Intensity:        roundFloat32(t.Intensity),
		AmbientIntensity: roundFloat32(t.AmbientIntensity),
		FogColor:         t.FogColorHex,
		FogDensity:       &fogDensity,
		SkyZenith:        t.SkyZenithHex,
		SkyHorizon:       t.SkyHorizonHex,
		Exposure:         &exposure,
		MoonDirection:    &moonDir,
		MoonIntensity:    &moonIntensity,
	}
}

// DaylightGradientErrorOf measures how far an NSGo Game sample is from Kiln's target.
func DaylightGradientErrorOf(s gametime.DayNightSample, t DaylightGradientTarget) DaylightGradientError {
	angle := func(v math3d.Vec3, want [3]float64) float64 {
		dot := clampFloat64(float64(v.X)*want[0]+float64(v.Y)*want[1]+float64(v.Z)*want[2], -1, 1)
		return math.Acos(dot) * 180 / math.Pi
	}
	// linear is the largest sRGB channel difference of the linear colour c from want.
	linear := func(c math3d.Vec3, want [3]float64) float64 {
		return max(math.Abs(LinearToSRGB(float64(c.X))-want[0]), math.Abs(LinearToSRGB(float64(c.Y))-want[1]), math.Abs(LinearToSRGB(float64(c.Z))-want[2]))
	}
	r, g, b, a := s.Ambient.Components()
	return DaylightGradientError{
		SunDirectionDeg:  angle(s.SunDirection, t.SunDirection),
		SunColor:         linear(s.SunColor, t.SunColor),
		Ambient:          max(math.Abs(r-t.Ambient[0]), math.Abs(g-t.Ambient[1]), math.Abs(b-t.Ambient[2])),
		AmbientAlpha:     math.Abs(a - t.AmbientAlpha),
		Intensity:        math.Abs(float64(s.Intensity) - t.Intensity),
		AmbientIntensity: math.Abs(float64(s.AmbientIntensity) - t.AmbientIntensity),
		FogColor:         linear(s.FogColor, t.FogColor),
		FogDensity:       math.Abs(float64(s.FogDensity) - t.FogDensity),
		SkyZenith:        linear(s.SkyZenith, t.SkyZenith),
		SkyHorizon:       linear(s.SkyHorizon, t.SkyHorizon),
		Exposure:         math.Abs(float64(s.Exposure) - t.Exposure),
		MoonDirectionDeg: angle(s.MoonDirection, t.MoonDirection),
		MoonIntensity:    math.Abs(float64(s.MoonIntensity) - t.MoonIntensity),
	}
}

// fields lists e's figures in declaration order, for the comparisons every figure takes alike.
func (e *DaylightGradientError) fields() []*float64 {
	return []*float64{&e.SunDirectionDeg, &e.SunColor, &e.Ambient, &e.AmbientAlpha, &e.Intensity, &e.AmbientIntensity, &e.FogColor, &e.FogDensity, &e.SkyZenith, &e.SkyHorizon, &e.Exposure, &e.MoonDirectionDeg, &e.MoonIntensity}
}

// ratio is the largest channel error over its tolerance; a value above 1 breaks the tolerance.
func (e DaylightGradientError) ratio(tol DaylightGradientError) float64 {
	r := 0.0
	tf := tol.fields()
	for i, v := range e.fields() {
		r = max(r, *v / *tf[i])
	}
	return r
}

// Within reports whether every figure of e is within its tolerance in tol.
func (e DaylightGradientError) Within(tol DaylightGradientError) bool { return e.ratio(tol) <= 1 }

// GenerateDaylightGradient fits an NSGo Game day-night gradient (gametime.DayNight, schema daynight.v1) to Kiln's daylight curves. Stops are added from the fit grid where NSGo Game's own interpolation strays furthest from the curve, so they gather around sunrise and sunset and thin out at noon and night. The report gives the tolerances and the largest error measured on the DaylightGradientCheckStepHours grid. opts.Steps and opts.SingleHour do not apply.
func GenerateDaylightGradient(opts DaylightOptions) (*gametime.DayNight, DaylightGradientReport, error) {
	opts.SingleHour = nil
	opts.Steps = 0
	if err := validateDaylightOptions(opts); err != nil {
		return nil, DaylightGradientReport{}, err
	}
	prof, err := lookupDaylightBiomeProfile(opts.Biome)
	if err != nil {
		return nil, DaylightGradientReport{}, err
	}
	declDeg := solarDeclinationDeg(daylightDay(opts))

	// The fit runs over a uniform grid plus sunrise and sunset, where the sun's colour curve has a kink no grid point would land on. Both are forced stops, as is every sixth hour, which keeps the sun's direction between neighbouring stops well short of opposite.
	steps := int(math.Round(24 / DaylightGradientFitStepHours))
	seedEvery := int(math.Round(daylightGradientSeedEveryHours / DaylightGradientFitStepHours))
	var hours []float64
	seeds := map[float64]bool{}
	for i := range steps {
		h := float64(i) / float64(steps) * 24
		hours = append(hours, h)
		if i%seedEvery == 0 {
			seeds[h] = true
		}
	}
	// The sun's colour climbs steepest just past the kink, so the grid there is as fine as the check grid for a tenth of an hour either side.
	for _, rise := range daylightHorizonHours(opts.LatitudeDeg, declDeg) {
		seeds[rise] = true
		hours = append(hours, rise)
		for k := -100; k <= 100; k++ {
			if h := roundRig4(rise + float64(k)*DaylightGradientCheckStepHours); h >= 0 && h < 24 {
				hours = append(hours, h)
			}
		}
	}
	// The moon's intensity steps from 0 to a quarter of its strength as it rises past its threshold (evaluateDaylightKeyframe), which no interpolation follows, so a stop either side of each crossing keeps the step within a few milliseconds.
	for _, c := range daylightMoonThresholdHours(opts.LatitudeDeg, declDeg) {
		for _, h := range []float64{c - daylightMoonStepHours, c + daylightMoonStepHours} {
			h = math.Mod(h+24, 24)
			seeds[h] = true
			hours = append(hours, h)
		}
	}
	slices.Sort(hours)
	hours = slices.Compact(hours)

	n := len(hours)
	targets := make([]DaylightGradientTarget, n)
	stops := make([]gametime.DayNightStop, n)
	keep := make([]bool, n)
	var peak DaylightGradientTarget
	for i, h := range hours {
		targets[i] = daylightGradientTarget(h, opts.LatitudeDeg, declDeg, prof)
		stops[i] = targets[i].stop()
		keep[i] = seeds[h]
		t := targets[i]
		peak.Intensity, peak.AmbientIntensity = max(peak.Intensity, t.Intensity), max(peak.AmbientIntensity, t.AmbientIntensity)
		peak.Exposure, peak.MoonIntensity = max(peak.Exposure, t.Exposure), max(peak.MoonIntensity, t.MoonIntensity)
	}
	frac := func(p, floor float64) float64 { return max(p*daylightGradientIntensityFrac, floor) }
	tol := DaylightGradientError{
		SunDirectionDeg:  daylightGradientDirTolDeg,
		SunColor:         daylightGradientSunColorTol,
		Ambient:          daylightGradientAmbientTol,
		AmbientAlpha:     daylightGradientAlphaTol,
		Intensity:        frac(peak.Intensity, daylightGradientMinIntensityTol),
		AmbientIntensity: frac(peak.AmbientIntensity, daylightGradientMinIntensityTol),
		FogColor:         daylightGradientSunColorTol,
		FogDensity:       daylightGradientFogDensityTol,
		SkyZenith:        daylightGradientSunColorTol,
		SkyHorizon:       daylightGradientSunColorTol,
		Exposure:         frac(peak.Exposure, daylightGradientMinIntensityTol),
		MoonDirectionDeg: daylightGradientDirTolDeg,
		MoonIntensity:    frac(peak.MoonIntensity, daylightGradientMinIntensityTol),
	}

	// Index n is midnight of the next day, the same stop as index 0.
	var split func(a, b int)
	split = func(a, b int) {
		if b-a < 2 {
			return
		}
		seg := &gametime.DayNight{Version: gametime.DayNightFormatVersion, Stops: []gametime.DayNightStop{stops[a], stops[b%n]}}
		if b == n {
			seg.Stops = []gametime.DayNightStop{stops[0], stops[a]}
		}
		worst, worstAt := daylightGradientFitMargin, -1
		for k := a + 1; k < b; k++ {
			if r := DaylightGradientErrorOf(seg.Sample(targets[k].Hour), targets[k]).ratio(tol); r > worst {
				worst, worstAt = r, k
			}
		}
		if worstAt < 0 {
			return
		}
		keep[worstAt] = true
		split(a, worstAt)
		split(worstAt, b)
	}
	prev := 0
	for i := 1; i <= n; i++ {
		if i == n || keep[i] {
			split(prev, i)
			prev = i
		}
	}

	dn := &gametime.DayNight{Version: gametime.DayNightFormatVersion, HoursPerDay: 24}
	for i, k := range keep {
		if k {
			dn.Stops = append(dn.Stops, stops[i])
		}
	}
	// The moon's colour is the biome's all day, so one stop keys it for the whole cycle.
	dn.Stops[0].MoonColor = prof.moonColorHex
	if err := gametime.ValidateDayNight(dn); err != nil {
		return nil, DaylightGradientReport{}, fmt.Errorf("daylight gradient: %w", err)
	}

	report := DaylightGradientReport{Stops: len(dn.Stops), CheckStepHours: DaylightGradientCheckStepHours, Tolerance: tol}
	checks := int(math.Round(24 / DaylightGradientCheckStepHours))
	for i := range checks {
		h := float64(i) / float64(checks) * 24
		e := DaylightGradientErrorOf(dn.Sample(h), daylightGradientTarget(h, opts.LatitudeDeg, declDeg, prof))
		mf := report.MaxError.fields()
		for k, v := range e.fields() {
			*mf[k] = max(*mf[k], *v)
		}
	}
	report.Tolerance = roundGradientError(report.Tolerance)
	report.MaxError = roundGradientError(report.MaxError)
	return dn, report, nil
}

// daylightHorizonHours returns the hours, rounded to 1e-4, at which the sun's centre crosses the horizon, or none on a polar day or night.
func daylightHorizonHours(latDeg, declDeg float64) []float64 {
	latRad, declRad := latDeg*math.Pi/180, declDeg*math.Pi/180
	cosH := -math.Tan(latRad) * math.Tan(declRad)
	if math.IsNaN(cosH) || cosH <= -1 || cosH >= 1 {
		return nil
	}
	half := math.Acos(cosH) * 180 / math.Pi / 15
	return []float64{roundRig4(12 - half), roundRig4(12 + half)}
}

// daylightMoonStepHours is how far either side of the moon's threshold crossing its two stops sit.
const daylightMoonStepHours = 1e-6

// daylightMoonThresholdHours returns the hours at which the moon, on evaluateDaylightKeyframe's track, rises or sets past the height where its light switches on, or none when it stays on one side all day.
func daylightMoonThresholdHours(latDeg, declDeg float64) []float64 {
	latRad, moonDeclRad := latDeg*math.Pi/180, (-declDeg*0.7+5.14)*math.Pi/180
	// moonUp = sin(lat)sin(decl) - cos(lat)cos(decl)cos(H), the moon's hour angle being the sun's H plus 180 degrees.
	cosH := (math.Sin(latRad)*math.Sin(moonDeclRad) - daylightMoonThresholdUp) / (math.Cos(latRad) * math.Cos(moonDeclRad))
	if math.IsNaN(cosH) || cosH <= -1 || cosH >= 1 {
		return nil
	}
	half := math.Acos(cosH) * 180 / math.Pi / 15
	return []float64{12 - half, 12 + half}
}

func roundGradientError(e DaylightGradientError) DaylightGradientError {
	for _, v := range e.fields() {
		*v = roundRig4(*v)
	}
	return e
}
