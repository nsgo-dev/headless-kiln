package scenelighting

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gametime"
)

// Grid of the day-night gradient fit: stops sit on multiples of DaylightGradientFitStepHours, or of the finer DaylightGradientCheckStepHours within a tenth of an hour of sunrise and sunset, and the reported error is measured on the DaylightGradientCheckStepHours grid.
const (
	DaylightGradientFitStepHours   = 0.005
	DaylightGradientCheckStepHours = 0.001
)

// Tolerances the day-night gradient is fitted to. Colours are per sRGB channel in [0, 1], within which the stops' own 8-bit rounding takes up to 1/255. Intensities are fractions of the cycle's peak.
const (
	daylightGradientDirTolDeg       = 1.0
	daylightGradientSunColorTol     = 0.01
	daylightGradientAmbientTol      = 0.01
	daylightGradientAlphaTol        = 0.01
	daylightGradientIntensityFrac   = 0.01
	daylightGradientSeedEveryHours  = 6.0
	daylightGradientMinIntensityTol = 1e-3
)

// daylightGradientFitMargin is the share of each tolerance the fit holds the grid to, leaving the rest for the curve between grid points.
const daylightGradientFitMargin = 0.9

// DaylightGradientError holds one figure per day-night gradient channel: the sun ray angle in degrees, the largest sRGB channel difference and the absolute intensity differences.
type DaylightGradientError struct {
	SunDirectionDeg  float64 `json:"sunDirectionDeg"`
	SunColor         float64 `json:"sunColor"`
	Ambient          float64 `json:"ambient"`
	AmbientAlpha     float64 `json:"ambientAlpha"`
	Intensity        float64 `json:"intensity"`
	AmbientIntensity float64 `json:"ambientIntensity"`
}

// DaylightGradientReport describes how closely an NSGo Game day-night gradient reproduces Kiln's daylight curves when sampled by gametime.DayNight.Sample.
type DaylightGradientReport struct {
	Stops          int                   `json:"stops"`
	CheckStepHours float64               `json:"checkStepHours"`
	Tolerance      DaylightGradientError `json:"tolerance"`
	MaxError       DaylightGradientError `json:"maxError"`
}

// DaylightGradientTarget is Kiln's daylight curve at one hour in the terms of an NSGo Game day-night stop: Ambient and SunColor are sRGB in [0, 1], AmbientAlpha is the 2D darkness, SunDirection is the unit travel direction of the sun's rays, and both intensities carry the exposure multiplier Kiln's scene snapshots set. NSGo Game's stop now also keys exposure, fog, sky and moon (pkg/gametime/daynight.go:36-61), which this fit does not emit yet: https://github.com/nsgo-dev/nsgo-game/issues/4160.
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
	exposure := daylightExposureMultiplier(kf.ExposureEV)

	// Colours come from the curves before Kiln rounds them to 8-bit hex, so the fit is not measured against that rounding.
	_, sunLin := daylightSunColor(kf.SunElevationDeg, prof)
	sa, sb, st, _ := daylightAtmosphereStops(kf.SunElevationDeg, prof)
	zenith := daylightLerpLinearRGB(HexToLinearRGB(sa.zenith), HexToLinearRGB(sb.zenith), st)
	horizon := daylightLerpLinearRGB(HexToLinearRGB(sa.horizon), HexToLinearRGB(sb.horizon), st)
	ambientLin := daylightLerpLinearRGB(zenith, horizon, daylightAmbientHorizonWeight)
	// The 2D overlay darkens by how far the ambient fill sits below the biome's daytime level, so a clear day draws no overlay.
	alpha := clampFloat64(1-kf.AmbientIntensity/prof.ambientDay, 0, 1)
	alphaByte := clampByte(math.Round(alpha * 255))

	// Kiln's SunDir points from the observer toward the sun in NSGo Game's world axes (+X east, +Y up, -Z north); NSGo Game's sunDirection is the way the rays travel, the opposite.
	dir := daylightNormalizeVec3([3]float64{-kf.SunDir[0], -kf.SunDir[1], -kf.SunDir[2]})

	return DaylightGradientTarget{
		Hour:             hour,
		Ambient:          [3]float64{LinearToSRGB(ambientLin[0]), LinearToSRGB(ambientLin[1]), LinearToSRGB(ambientLin[2])},
		AmbientAlpha:     alpha,
		AmbientHex:       fmt.Sprintf("%s%02x", LinearRGBToHex(ambientLin), alphaByte),
		SunColor:         [3]float64{LinearToSRGB(sunLin[0]), LinearToSRGB(sunLin[1]), LinearToSRGB(sunLin[2])},
		SunColorHex:      LinearRGBToHex(sunLin),
		SunDirection:     dir,
		Intensity:        kf.SunIntensity * exposure,
		AmbientIntensity: kf.AmbientIntensity * exposure,
	}
}

func (t DaylightGradientTarget) stop() gametime.DayNightStop {
	return gametime.DayNightStop{
		Hour:             t.Hour,
		Ambient:          t.AmbientHex,
		SunColor:         t.SunColorHex,
		SunDirection:     [3]float32{float32(roundRig4(t.SunDirection[0])), float32(roundRig4(t.SunDirection[1])), float32(roundRig4(t.SunDirection[2]))},
		Intensity:        roundFloat32(t.Intensity),
		AmbientIntensity: roundFloat32(t.AmbientIntensity),
	}
}

// DaylightGradientErrorOf measures how far an NSGo Game sample is from Kiln's target.
func DaylightGradientErrorOf(s gametime.DayNightSample, t DaylightGradientTarget) DaylightGradientError {
	sd := [3]float64{float64(s.SunDirection.X), float64(s.SunDirection.Y), float64(s.SunDirection.Z)}
	dot := clampFloat64(sd[0]*t.SunDirection[0]+sd[1]*t.SunDirection[1]+sd[2]*t.SunDirection[2], -1, 1)
	sc := [3]float64{float64(s.SunColor.X), float64(s.SunColor.Y), float64(s.SunColor.Z)}
	r, g, b, a := s.Ambient.Components()
	amb := [3]float64{r, g, b}
	var sunColor, ambient float64
	for i := range 3 {
		sunColor = math.Max(sunColor, math.Abs(LinearToSRGB(sc[i])-t.SunColor[i]))
		ambient = math.Max(ambient, math.Abs(amb[i]-t.Ambient[i]))
	}
	return DaylightGradientError{
		SunDirectionDeg:  math.Acos(dot) * 180 / math.Pi,
		SunColor:         sunColor,
		Ambient:          ambient,
		AmbientAlpha:     math.Abs(a - t.AmbientAlpha),
		Intensity:        math.Abs(float64(s.Intensity) - t.Intensity),
		AmbientIntensity: math.Abs(float64(s.AmbientIntensity) - t.AmbientIntensity),
	}
}

// ratio is the largest channel error over its tolerance; a value above 1 breaks the tolerance.
func (e DaylightGradientError) ratio(tol DaylightGradientError) float64 {
	return max(e.SunDirectionDeg/tol.SunDirectionDeg, e.SunColor/tol.SunColor, e.Ambient/tol.Ambient, e.AmbientAlpha/tol.AmbientAlpha, e.Intensity/tol.Intensity, e.AmbientIntensity/tol.AmbientIntensity)
}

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
	slices.Sort(hours)
	hours = slices.Compact(hours)

	n := len(hours)
	targets := make([]DaylightGradientTarget, n)
	stops := make([]gametime.DayNightStop, n)
	keep := make([]bool, n)
	peakSun, peakAmbient := 0.0, 0.0
	for i, h := range hours {
		targets[i] = daylightGradientTarget(h, opts.LatitudeDeg, declDeg, prof)
		stops[i] = targets[i].stop()
		keep[i] = seeds[h]
		peakSun = math.Max(peakSun, targets[i].Intensity)
		peakAmbient = math.Max(peakAmbient, targets[i].AmbientIntensity)
	}
	tol := DaylightGradientError{
		SunDirectionDeg:  daylightGradientDirTolDeg,
		SunColor:         daylightGradientSunColorTol,
		Ambient:          daylightGradientAmbientTol,
		AmbientAlpha:     daylightGradientAlphaTol,
		Intensity:        math.Max(peakSun*daylightGradientIntensityFrac, daylightGradientMinIntensityTol),
		AmbientIntensity: math.Max(peakAmbient*daylightGradientIntensityFrac, daylightGradientMinIntensityTol),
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
	if err := gametime.ValidateDayNight(dn); err != nil {
		return nil, DaylightGradientReport{}, fmt.Errorf("daylight gradient: %w", err)
	}

	report := DaylightGradientReport{Stops: len(dn.Stops), CheckStepHours: DaylightGradientCheckStepHours, Tolerance: tol}
	checks := int(math.Round(24 / DaylightGradientCheckStepHours))
	for i := range checks {
		h := float64(i) / float64(checks) * 24
		e := DaylightGradientErrorOf(dn.Sample(h), daylightGradientTarget(h, opts.LatitudeDeg, declDeg, prof))
		m := &report.MaxError
		m.SunDirectionDeg = math.Max(m.SunDirectionDeg, e.SunDirectionDeg)
		m.SunColor = math.Max(m.SunColor, e.SunColor)
		m.Ambient = math.Max(m.Ambient, e.Ambient)
		m.AmbientAlpha = math.Max(m.AmbientAlpha, e.AmbientAlpha)
		m.Intensity = math.Max(m.Intensity, e.Intensity)
		m.AmbientIntensity = math.Max(m.AmbientIntensity, e.AmbientIntensity)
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

func roundGradientError(e DaylightGradientError) DaylightGradientError {
	return DaylightGradientError{
		SunDirectionDeg:  roundRig4(e.SunDirectionDeg),
		SunColor:         roundRig4(e.SunColor),
		Ambient:          roundRig4(e.Ambient),
		AmbientAlpha:     roundRig4(e.AmbientAlpha),
		Intensity:        roundRig4(e.Intensity),
		AmbientIntensity: roundRig4(e.AmbientIntensity),
	}
}
