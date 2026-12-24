package scenelighting

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Built-in daylight cycle biome names.
const (
	DaylightBiomeTemperate = "temperate"
	DaylightBiomeDesert    = "desert"
	DaylightBiomeArctic    = "arctic"
	DaylightBiomeTropical  = "tropical"
	DaylightBiomeAlien     = "alien"
)

// Default daylight cycle parameters.
const (
	DefaultDaylightLatDeg     = 35.0
	DefaultDaylightDayOfYear  = 172 // Northern summer solstice (June 21)
	DefaultDaylightSteps      = 24
	MaxDaylightSteps          = 1440
	DefaultDaylightLightRange = 45.0
)

// DaylightPhase names the solar time-of-day lighting phase.
type DaylightPhase string

const (
	PhaseNight      DaylightPhase = "night"
	PhaseDawn       DaylightPhase = "dawn"
	PhaseMorning    DaylightPhase = "morning"
	PhaseNoon       DaylightPhase = "noon"
	PhaseAfternoon  DaylightPhase = "afternoon"
	PhaseGoldenHour DaylightPhase = "golden-hour"
	PhaseDusk       DaylightPhase = "dusk"
)

// DaylightBiomeInfo describes a built-in day/night cycle biome profile.
type DaylightBiomeInfo struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

// DaylightOptions configures solar ephemeris and 24-hour curve generation.
type DaylightOptions struct {
	// LatitudeDeg is the geographic latitude in degrees [-90, 90].
	LatitudeDeg float64
	// DayOfYear is the ordinal day of the year in [1, 365] (172 = summer solstice).
	DayOfYear int
	// Biome selects the atmospheric palette and scattering profile.
	Biome string
	// Steps is the number of evenly spaced keyframes across [0, 24) hours (default 24).
	Steps int
	// SingleHour, when non-nil, evaluates a single keyframe at the specified hour in [0, 24].
	SingleHour *float64
}

// DefaultDaylightOptions returns mid-latitude summer solstice temperate defaults.
func DefaultDaylightOptions() DaylightOptions {
	return DaylightOptions{
		LatitudeDeg: DefaultDaylightLatDeg,
		DayOfYear:   DefaultDaylightDayOfYear,
		Biome:       DaylightBiomeTemperate,
		Steps:       DefaultDaylightSteps,
	}
}

// DaylightKeyframe holds physically calibrated sun, moon, sky, fog and exposure values for one hour.
type DaylightKeyframe struct {
	Hour             float64       `json:"hour"`
	Phase            DaylightPhase `json:"phase"`
	SunElevationDeg  float64       `json:"sunElevationDeg"`
	SunAzimuthDeg    float64       `json:"sunAzimuthDeg"`
	SunDir           [3]float64    `json:"sunDir"`
	SunKelvin        float64       `json:"sunKelvin"`
	SunColorHex      string        `json:"sunColorHex"`
	SunIntensity     float64       `json:"sunIntensity"`
	MoonDir          [3]float64    `json:"moonDir"`
	MoonIntensity    float64       `json:"moonIntensity"`
	MoonColorHex     string        `json:"moonColorHex"`
	SkyZenithHex     string        `json:"skyZenithHex"`
	SkyHorizonHex    string        `json:"skyHorizonHex"`
	GroundBounceHex  string        `json:"groundBounceHex"`
	AmbientIntensity float64       `json:"ambientIntensity"`
	FogColorHex      string        `json:"fogColorHex"`
	FogDensity       float64       `json:"fogDensity"`
	ExposureEV       float64       `json:"exposureEV"`
	StarVisibility   float64       `json:"starVisibility"`
}

// DaylightCycle is the full generated solar ephemeris and atmosphere keyframe curve.
type DaylightCycle struct {
	LatitudeDeg float64            `json:"latitudeDeg"`
	DayOfYear   int                `json:"dayOfYear"`
	Declination float64            `json:"solarDeclinationDeg"`
	Biome       string             `json:"biome"`
	Steps       int                `json:"steps"`
	Keyframes   []DaylightKeyframe `json:"keyframes"`
}

// DaylightSceneReport summarizes stamping one DaylightKeyframe onto a SceneDoc.
type DaylightSceneReport struct {
	Hour            float64       `json:"hour"`
	Phase           DaylightPhase `json:"phase"`
	Biome           string        `json:"biome,omitempty"`
	LightsReplaced  int           `json:"lightsReplaced"`
	LightsAdded     []string      `json:"lightsAdded"`
	TargetLayer     string        `json:"targetLayer"`
	Exposure        float32       `json:"exposure"`
	ExposureEV      float64       `json:"exposureEV"`
	VersionUpgraded bool          `json:"versionUpgraded,omitempty"`
}

type skyStopColors struct {
	zenith  string
	horizon string
	ground  string
	fog     string
}

type daylightBiomeProfile struct {
	info              DaylightBiomeInfo
	sunMinKelvin      float64
	sunMaxKelvin      float64
	sunTintHex        string  // optional artistic tint blended onto Kelvin color (used by alien)
	sunTintWeight     float64 // 0..1 blend weight for sunTintHex
	sunPeakIntensity  float64
	moonPeakIntensity float64
	moonColorHex      string
	ambientDay        float64
	ambientNight      float64
	fogDay            float64
	fogTwilight       float64
	fogNight          float64
	starClarity       float64 // 0..1 atmospheric clarity multiplier for stars
	evDayPeak         float64
	evNightBase       float64
	night, twilight   skyStopColors
	golden, day       skyStopColors
}

var daylightBiomes = []daylightBiomeProfile{
	{
		info: DaylightBiomeInfo{
			Name:    DaylightBiomeTemperate,
			Summary: "Balanced mid-latitude Rayleigh blue sky, warm coral golden hour, silver moonlight and light mist",
		},
		sunMinKelvin:      2200,
		sunMaxKelvin:      5650,
		sunPeakIntensity:  3.8,
		moonPeakIntensity: 0.36,
		moonColorHex:      "#b8ccee",
		ambientDay:        0.38,
		ambientNight:      0.08,
		fogDay:            0.006,
		fogTwilight:       0.018,
		fogNight:          0.014,
		starClarity:       0.95,
		evDayPeak:         14.4,
		evNightBase:       0.8,
		night: skyStopColors{
			zenith:  "#070c1a",
			horizon: "#121c30",
			ground:  "#090d14",
			fog:     "#101828",
		},
		twilight: skyStopColors{
			zenith:  "#1e2b58",
			horizon: "#d86b48",
			ground:  "#2b2024",
			fog:     "#965a52",
		},
		golden: skyStopColors{
			zenith:  "#2c5498",
			horizon: "#f2a460",
			ground:  "#5e4c3a",
			fog:     "#d89b6a",
		},
		day: skyStopColors{
			zenith:  "#2b64b5",
			horizon: "#b8d6f0",
			ground:  "#5c6452",
			fog:     "#b2cce4",
		},
	},
	{
		info: DaylightBiomeInfo{
			Name:    DaylightBiomeDesert,
			Summary: "Arid high-contrast cobalt zenith, dusty sand horizon, fiery amber sunset and crystal-clear starlight",
		},
		sunMinKelvin:      2100,
		sunMaxKelvin:      5500,
		sunPeakIntensity:  4.6,
		moonPeakIntensity: 0.42,
		moonColorHex:      "#c8d6ea",
		ambientDay:        0.44,
		ambientNight:      0.07,
		fogDay:            0.008,
		fogTwilight:       0.015,
		fogNight:          0.009,
		starClarity:       1.0,
		evDayPeak:         15.2,
		evNightBase:       0.6,
		night: skyStopColors{
			zenith:  "#060812",
			horizon: "#141626",
			ground:  "#120e0c",
			fog:     "#121320",
		},
		twilight: skyStopColors{
			zenith:  "#242854",
			horizon: "#e86e38",
			ground:  "#4a2d20",
			fog:     "#be623c",
		},
		golden: skyStopColors{
			zenith:  "#265296",
			horizon: "#f5b870",
			ground:  "#987048",
			fog:     "#e0aa6c",
		},
		day: skyStopColors{
			zenith:  "#1f549e",
			horizon: "#e8cca0",
			ground:  "#b58952",
			fog:     "#dfc498",
		},
	},
	{
		info: DaylightBiomeInfo{
			Name:    DaylightBiomeArctic,
			Summary: "Crisp cool polar sunlight, frosty steel-blue sky, rose-violet twilight and pale blue snow bounce",
		},
		sunMinKelvin:      2600,
		sunMaxKelvin:      6400,
		sunPeakIntensity:  3.0,
		moonPeakIntensity: 0.46,
		moonColorHex:      "#cce0f8",
		ambientDay:        0.52,
		ambientNight:      0.11,
		fogDay:            0.012,
		fogTwilight:       0.024,
		fogNight:          0.018,
		starClarity:       0.98,
		evDayPeak:         14.8,
		evNightBase:       1.1,
		night: skyStopColors{
			zenith:  "#060f20",
			horizon: "#14263e",
			ground:  "#101a28",
			fog:     "#122236",
		},
		twilight: skyStopColors{
			zenith:  "#25345e",
			horizon: "#c77da8",
			ground:  "#484c66",
			fog:     "#8e6c8e",
		},
		golden: skyStopColors{
			zenith:  "#4670a6",
			horizon: "#e8bca6",
			ground:  "#8e9ab0",
			fog:     "#c8b4b8",
		},
		day: skyStopColors{
			zenith:  "#5a89bd",
			horizon: "#d6e6f5",
			ground:  "#c0d0e0",
			fog:     "#d0e0ee",
		},
	},
	{
		info: DaylightBiomeInfo{
			Name:    DaylightBiomeTropical,
			Summary: "Vivid cerulean zenith, humid turquoise horizon haze, rich magenta-gold dusk and dense morning mist",
		},
		sunMinKelvin:      2200,
		sunMaxKelvin:      5800,
		sunPeakIntensity:  4.2,
		moonPeakIntensity: 0.34,
		moonColorHex:      "#a8c4e8",
		ambientDay:        0.46,
		ambientNight:      0.09,
		fogDay:            0.012,
		fogTwilight:       0.030,
		fogNight:          0.022,
		starClarity:       0.88,
		evDayPeak:         14.6,
		evNightBase:       0.9,
		night: skyStopColors{
			zenith:  "#060d1c",
			horizon: "#102436",
			ground:  "#0a1410",
			fog:     "#0e2030",
		},
		twilight: skyStopColors{
			zenith:  "#242258",
			horizon: "#f27852",
			ground:  "#2c2420",
			fog:     "#b86258",
		},
		golden: skyStopColors{
			zenith:  "#1e60a8",
			horizon: "#f5b064",
			ground:  "#4e5c34",
			fog:     "#d6a874",
		},
		day: skyStopColors{
			zenith:  "#1a6ec4",
			horizon: "#a4dce6",
			ground:  "#3e6238",
			fog:     "#9ad0da",
		},
	},
	{
		info: DaylightBiomeInfo{
			Name:    DaylightBiomeAlien,
			Summary: "Exotic exoplanet atmosphere with teal-violet zenith, amber-emerald horizon, rose dusk and turquoise moonlight",
		},
		sunMinKelvin:      2000,
		sunMaxKelvin:      6800,
		sunTintHex:        "#c8f8e0",
		sunTintWeight:     0.22,
		sunPeakIntensity:  3.5,
		moonPeakIntensity: 0.50,
		moonColorHex:      "#8ce8d0",
		ambientDay:        0.40,
		ambientNight:      0.12,
		fogDay:            0.016,
		fogTwilight:       0.036,
		fogNight:          0.026,
		starClarity:       0.92,
		evDayPeak:         13.8,
		evNightBase:       1.4,
		night: skyStopColors{
			zenith:  "#140928",
			horizon: "#1c2e3e",
			ground:  "#101420",
			fog:     "#1a2236",
		},
		twilight: skyStopColors{
			zenith:  "#381a58",
			horizon: "#d85888",
			ground:  "#2e1e36",
			fog:     "#944872",
		},
		golden: skyStopColors{
			zenith:  "#2e3d6e",
			horizon: "#e6a868",
			ground:  "#485240",
			fog:     "#b88c72",
		},
		day: skyStopColors{
			zenith:  "#2a4a6e",
			horizon: "#7dd4b8",
			ground:  "#465a4c",
			fog:     "#76c2ae",
		},
	},
}

// DaylightBiomes returns metadata for all built-in daylight cycle biomes in canonical order.
func DaylightBiomes() []DaylightBiomeInfo {
	out := make([]DaylightBiomeInfo, len(daylightBiomes))
	for i, b := range daylightBiomes {
		out[i] = b.info
	}
	return out
}

// DaylightBiomeNames returns the canonical names of all built-in daylight cycle biomes.
func DaylightBiomeNames() []string {
	names := make([]string, len(daylightBiomes))
	for i, b := range daylightBiomes {
		names[i] = b.info.Name
	}
	return names
}

// LookupDaylightBiome looks up a built-in daylight cycle biome by name (case-insensitive).
func LookupDaylightBiome(name string) (DaylightBiomeInfo, error) {
	prof, err := lookupDaylightBiomeProfile(name)
	if err != nil {
		return DaylightBiomeInfo{}, err
	}
	return prof.info, nil
}

func lookupDaylightBiomeProfile(name string) (daylightBiomeProfile, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" {
		norm = DaylightBiomeTemperate
	}
	for _, b := range daylightBiomes {
		if b.info.Name == norm {
			return b, nil
		}
	}
	return daylightBiomeProfile{}, fmt.Errorf("unknown daylight biome %q (want one of: %s)", name, strings.Join(DaylightBiomeNames(), ", "))
}

// GenerateDaylightCycle computes a deterministic solar ephemeris and atmospheric keyframe curve
// across [0, 24) hours (or at opts.SingleHour when set).
func GenerateDaylightCycle(opts DaylightOptions) (DaylightCycle, error) {
	if err := validateDaylightOptions(opts); err != nil {
		return DaylightCycle{}, err
	}
	prof, err := lookupDaylightBiomeProfile(opts.Biome)
	if err != nil {
		return DaylightCycle{}, err
	}

	day := opts.DayOfYear
	if day == 0 {
		day = DefaultDaylightDayOfYear
	}
	steps := opts.Steps
	if steps == 0 {
		steps = DefaultDaylightSteps
	}

	declDeg := solarDeclinationDeg(day)

	var hours []float64
	if opts.SingleHour != nil {
		hours = []float64{*opts.SingleHour}
		steps = 1
	} else {
		hours = make([]float64, steps)
		for i := 0; i < steps; i++ {
			hours[i] = float64(i) * 24.0 / float64(steps)
		}
	}

	keyframes := make([]DaylightKeyframe, len(hours))
	for i, h := range hours {
		keyframes[i] = evaluateDaylightKeyframe(h, opts.LatitudeDeg, declDeg, prof)
	}

	return DaylightCycle{
		LatitudeDeg: roundRig4(opts.LatitudeDeg),
		DayOfYear:   day,
		Declination: roundRig4(declDeg),
		Biome:       prof.info.Name,
		Steps:       len(keyframes),
		Keyframes:   keyframes,
	}, nil
}

func validateDaylightOptions(opts DaylightOptions) error {
	if math.IsNaN(opts.LatitudeDeg) || math.IsInf(opts.LatitudeDeg, 0) || opts.LatitudeDeg < -90 || opts.LatitudeDeg > 90 {
		return fmt.Errorf("latitude must be finite and between -90 and 90 degrees, got %v", opts.LatitudeDeg)
	}
	if opts.DayOfYear < 0 || opts.DayOfYear > 365 {
		return fmt.Errorf("day-of-year must be between 1 and 365, got %d", opts.DayOfYear)
	}
	if opts.Steps < 0 || opts.Steps > MaxDaylightSteps {
		return fmt.Errorf("steps must be between 1 and %d, got %d", MaxDaylightSteps, opts.Steps)
	}
	if opts.SingleHour != nil {
		h := *opts.SingleHour
		if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || h > 24 {
			return fmt.Errorf("hour must be finite and between 0 and 24, got %v", h)
		}
	}
	return nil
}

// solarDeclinationDeg computes the solar declination in degrees for ordinal day N in [1, 365]
// using Cooper's sinusoidal obliquity approximation (23.44° axial tilt, vernal equinox at day 81).
func solarDeclinationDeg(dayOfYear int) float64 {
	return 23.44 * math.Sin(2.0*math.Pi*float64(dayOfYear-81)/365.0)
}

// evaluateDaylightKeyframe computes solar/lunar ephemeris, Kelvin temperature, sky gradient,
// fog, exposure EV100 and star visibility for a single local solar hour.
func evaluateDaylightKeyframe(hour, latDeg, declDeg float64, prof daylightBiomeProfile) DaylightKeyframe {
	latRad := latDeg * math.Pi / 180.0
	declRad := declDeg * math.Pi / 180.0
	hourAngleRad := (hour - 12.0) * 15.0 * math.Pi / 180.0

	sinLat, cosLat := math.Sin(latRad), math.Cos(latRad)
	sinDecl, cosDecl := math.Sin(declRad), math.Cos(declRad)
	sinH, cosH := math.Sin(hourAngleRad), math.Cos(hourAngleRad)

	// Exact East-North-Up unit vector pointing from observer toward the sun.
	east := -cosDecl * sinH
	north := sinDecl*cosLat - cosDecl*sinLat*cosH
	up := clampFloat64(sinLat*sinDecl+cosLat*cosDecl*cosH, -1.0, 1.0)

	elevRad := math.Asin(up)
	elevDeg := elevRad * 180.0 / math.Pi

	azRad := math.Atan2(east, north)
	azDeg := math.Mod(azRad*180.0/math.Pi+360.0, 360.0)
	if azDeg >= 360.0 {
		azDeg = 0
	}

	// World-space direction toward the sun (+X East, +Y Up, -Z North, +Z South).
	sunDir := daylightNormalizeVec3([3]float64{east, up, -north})

	// Opposite lunar trajectory with 5.14 deg lunar orbital inclination offset.
	moonDeclRad := (-declDeg*0.7 + 5.14) * math.Pi / 180.0
	moonHourAngleRad := hourAngleRad + math.Pi
	sinMDecl, cosMDecl := math.Sin(moonDeclRad), math.Cos(moonDeclRad)
	sinMH, cosMH := math.Sin(moonHourAngleRad), math.Cos(moonHourAngleRad)
	moonEast := -cosMDecl * sinMH
	moonNorth := sinMDecl*cosLat - cosMDecl*sinLat*cosMH
	moonUp := clampFloat64(sinLat*sinMDecl+cosLat*cosMDecl*cosMH, -1.0, 1.0)
	moonDir := daylightNormalizeVec3([3]float64{moonEast, moonUp, -moonNorth})

	phase := classifyDaylightPhase(hour, elevDeg)

	sunKelvin, sunLin := daylightSunColor(elevDeg, prof)
	sunColorHex := LinearRGBToHex(sunLin)

	// Sun intensity smoothly ramps above horizon (-2°..+4°) and scales with solar altitude.
	horizonRamp := daylightSmoothstep(-2.0, 4.0, elevDeg)
	altGain := 0.0
	if elevDeg > -2.0 {
		altSin := math.Sin(clampFloat64(elevDeg, 0.5, 90.0) * math.Pi / 180.0)
		altGain = math.Pow(altSin, 0.42)
	}
	sunIntensity := prof.sunPeakIntensity * horizonRamp * altGain

	// Moon activates smoothly as the sun dips below the horizon (+6° -> -6°).
	nightMask := daylightSmoothstep(6.0, -6.0, elevDeg)
	moonAltScale := 0.0
	if moonUp > daylightMoonThresholdUp {
		moonAltScale = 0.25 + 0.75*daylightSmoothstep(daylightMoonThresholdUp, 0.45, moonUp)
	}
	moonIntensity := prof.moonPeakIntensity * nightMask * moonAltScale

	// Sky, ground bounce, and fog colors interpolated in linear RGB across 4 elevation stops.
	skyZenithHex, skyHorizonHex, groundBounceHex, fogColorHex := evaluateAtmosphereColors(elevDeg, prof)

	// Ambient intensity blends smoothly between night floor and bright daytime sky dome.
	dayMask := daylightSmoothstep(-8.0, 32.0, elevDeg)
	ambientIntensity := prof.ambientNight + (prof.ambientDay-prof.ambientNight)*dayMask

	// Fog density peaks around twilight/dawn mist and settles lower at dry midday.
	twilightPeak := math.Exp(-math.Pow((elevDeg-1.0)/10.0, 2.0))
	baseFog := prof.fogNight + (prof.fogDay-prof.fogNight)*dayMask
	fogDensity := baseFog + (prof.fogTwilight-baseFog)*twilightPeak
	if fogDensity < 0 {
		fogDensity = 0
	}

	// Exposure EV100 transitions smoothly from moonlit night to bright sunny midday.
	evBlend := daylightSmoothstep(-10.0, 45.0, elevDeg)
	exposureEV := prof.evNightBase + (prof.evDayPeak-prof.evNightBase)*math.Pow(evBlend, 0.78)

	// Star visibility ramps smoothly from 0 at horizon to full clarity at astronomical twilight (-12°).
	starVisibility := daylightSmoothstep(0.0, -12.0, elevDeg) * prof.starClarity

	return DaylightKeyframe{
		Hour:             roundRig4(hour),
		Phase:            phase,
		SunElevationDeg:  roundRig4(elevDeg),
		SunAzimuthDeg:    roundRig4(azDeg),
		SunDir:           [3]float64{roundRig4(sunDir[0]), roundRig4(sunDir[1]), roundRig4(sunDir[2])},
		SunKelvin:        roundRig4(sunKelvin),
		SunColorHex:      sunColorHex,
		SunIntensity:     roundRig4(sunIntensity),
		MoonDir:          [3]float64{roundRig4(moonDir[0]), roundRig4(moonDir[1]), roundRig4(moonDir[2])},
		MoonIntensity:    roundRig4(moonIntensity),
		MoonColorHex:     prof.moonColorHex,
		SkyZenithHex:     skyZenithHex,
		SkyHorizonHex:    skyHorizonHex,
		GroundBounceHex:  groundBounceHex,
		AmbientIntensity: roundRig4(ambientIntensity),
		FogColorHex:      fogColorHex,
		FogDensity:       roundRig4(fogDensity),
		ExposureEV:       roundRig4(exposureEV),
		StarVisibility:   roundRig4(starVisibility),
	}
}

func classifyDaylightPhase(hour, elevDeg float64) DaylightPhase {
	if elevDeg < -6.0 {
		return PhaseNight
	}
	if hour < 12.0 {
		if elevDeg < 8.0 {
			return PhaseDawn
		}
		if hour >= 11.0 {
			return PhaseNoon
		}
		return PhaseMorning
	}
	// Afternoon / evening / dusk (hour >= 12.0).
	if hour <= 13.0 && elevDeg >= 1.0 {
		return PhaseNoon
	}
	if elevDeg < 1.0 {
		return PhaseDusk
	}
	if elevDeg <= 22.0 {
		return PhaseGoldenHour
	}
	return PhaseAfternoon
}

// daylightSunColor returns the sun's correlated color temperature (Kelvin), which warms near the horizon via Rayleigh air mass, and its linear RGB colour.
func daylightSunColor(elevDeg float64, prof daylightBiomeProfile) (float64, [3]float64) {
	elevFactor := clampFloat64(elevDeg/60.0, 0.0, 1.0)
	kelvinT := math.Pow(elevFactor, 0.55)
	sunKelvin := prof.sunMinKelvin + (prof.sunMaxKelvin-prof.sunMinKelvin)*kelvinT
	sunLin := KelvinToLinearRGB(sunKelvin)
	if prof.sunTintWeight > 0 && prof.sunTintHex != "" {
		sunLin = daylightLerpLinearRGB(sunLin, HexToLinearRGB(prof.sunTintHex), prof.sunTintWeight*elevFactor)
	}
	return sunKelvin, sunLin
}

func evaluateAtmosphereColors(elevDeg float64, prof daylightBiomeProfile) (zenith, horizon, ground, fog string) {
	a, b, t, blend := daylightAtmosphereStops(elevDeg, prof)
	if !blend {
		return a.zenith, a.horizon, a.ground, a.fog
	}
	return daylightBlendHexLinear(a.zenith, b.zenith, t),
		daylightBlendHexLinear(a.horizon, b.horizon, t),
		daylightBlendHexLinear(a.ground, b.ground, t),
		daylightBlendHexLinear(a.fog, b.fog, t)
}

// daylightAtmosphereStops returns the two sky stops bracketing elevDeg and the blend between them; blend is false when elevDeg is past the first or last stop, which then applies alone.
func daylightAtmosphereStops(elevDeg float64, prof daylightBiomeProfile) (a, b skyStopColors, t float64, blend bool) {
	switch {
	case elevDeg <= -10.0:
		return prof.night, prof.night, 0, false
	case elevDeg < -2.0:
		return prof.night, prof.twilight, daylightSmoothstep(-10.0, -2.0, elevDeg), true
	case elevDeg < 10.0:
		return prof.twilight, prof.golden, daylightSmoothstep(-2.0, 10.0, elevDeg), true
	case elevDeg < 45.0:
		return prof.golden, prof.day, daylightSmoothstep(10.0, 45.0, elevDeg), true
	default:
		return prof.day, prof.day, 0, false
	}
}

// StampDaylightScene stamps a DaylightKeyframe's sun, moon, sky, fog and exposure onto doc in place,
// preserving existing geometry, cameras, hierarchies and practical local lights.
func StampDaylightScene(doc *sceneformat.SceneDoc, kf DaylightKeyframe) (DaylightSceneReport, error) {
	if doc == nil {
		return DaylightSceneReport{}, fmt.Errorf("scene document is nil")
	}

	report := DaylightSceneReport{
		Hour:       kf.Hour,
		Phase:      kf.Phase,
		ExposureEV: kf.ExposureEV,
	}

	if doc.Version < sceneformat.CurrentVersion {
		doc.Version = sceneformat.CurrentVersion
		report.VersionUpgraded = true
	}

	env := doc.Environment
	if env == nil {
		env = &sceneformat.EnvironmentDoc{}
		doc.Environment = env
	}

	env.Sky = &sceneformat.SkyDoc{
		Kind:    sceneformat.SkyGradient,
		Zenith:  kf.SkyZenithHex,
		Horizon: kf.SkyHorizonHex,
		Ground:  kf.GroundBounceHex,
	}

	// Blend zenith and horizon for hemisphere ambient tint.
	env.AmbientColor = daylightBlendHexLinear(kf.SkyZenithHex, kf.SkyHorizonHex, daylightAmbientHorizonWeight)
	ambInt := roundFloat32(kf.AmbientIntensity)
	env.AmbientIntensity = &ambInt
	iblInt := roundFloat32(clampFloat64(kf.AmbientIntensity*1.45, 0.10, 0.95))
	env.IBLIntensity = &iblInt

	if kf.FogDensity > 0 {
		maxOp := float32(0.85)
		env.Fog = &sceneformat.FogDoc{
			Mode:       sceneformat.FogExp,
			Color:      kf.FogColorHex,
			Density:    roundFloat32(kf.FogDensity),
			MaxOpacity: &maxOp,
		}
	} else {
		env.Fog = &sceneformat.FogDoc{Mode: sceneformat.FogOff}
	}

	expMult := roundFloat32(daylightExposureMultiplier(kf.ExposureEV))
	env.Tonemapping = sceneformat.TonemapACES
	env.Exposure = &expMult
	report.Exposure = expMult

	if len(doc.Layers) == 0 {
		doc.Layers = []sceneformat.LayerDoc{{Name: "main"}}
	}

	// Replace standalone directional lights and any previously injected daylight_* lights.
	targetLayerIdx := 0
	foundLightLayer := false
	for li := range doc.Layers {
		kept := make([]sceneformat.ObjectDoc, 0, len(doc.Layers[li].Objects))
		for _, obj := range doc.Layers[li].Objects {
			if isReplaceableDaylightLight(obj) {
				if !foundLightLayer {
					targetLayerIdx = li
					foundLightLayer = true
				}
				report.LightsReplaced++
				continue
			}
			kept = append(kept, obj)
		}
		doc.Layers[li].Objects = kept
	}

	usedIDs := map[string]bool{}
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		usedIDs[o.ID] = true
	})

	newLights := make([]sceneformat.ObjectDoc, 0, 2)
	const lightDist = 12.0

	if kf.SunIntensity > 0 {
		id := uniqueMoodID("daylight_sun", usedIDs)
		usedIDs[id] = true
		intensity := roundFloat32(kf.SunIntensity)
		pos, rot := directionalTransformFromSourceDir(kf.SunDir, lightDist)
		lightDoc := &sceneformat.LightDoc{
			Kind:      sceneformat.LightDirectional,
			Color:     kf.SunColorHex,
			Intensity: &intensity,
			Shadows:   true,
			Shadow: sceneformat.ShadowSettings{
				MaxDistance: DefaultDaylightLightRange,
				Softness:    1.2,
			},
		}
		newLights = append(newLights, sceneformat.ObjectDoc{
			ID:    id,
			X:     pos[0],
			Y:     pos[1],
			PosZ:  pos[2],
			RotX:  rot[0],
			RotY:  rot[1],
			RotZ:  rot[2],
			Light: lightDoc,
		})
		report.LightsAdded = append(report.LightsAdded, id)
	}

	if kf.MoonIntensity > 0 {
		id := uniqueMoodID("daylight_moon", usedIDs)
		usedIDs[id] = true
		intensity := roundFloat32(kf.MoonIntensity)
		pos, rot := directionalTransformFromSourceDir(kf.MoonDir, lightDist)
		castShadows := kf.SunIntensity <= 0.05
		lightDoc := &sceneformat.LightDoc{
			Kind:      sceneformat.LightDirectional,
			Color:     kf.MoonColorHex,
			Intensity: &intensity,
			Shadows:   castShadows,
		}
		if castShadows {
			lightDoc.Shadow = sceneformat.ShadowSettings{
				MaxDistance: DefaultDaylightLightRange,
				Softness:    1.8,
			}
		}
		newLights = append(newLights, sceneformat.ObjectDoc{
			ID:    id,
			X:     pos[0],
			Y:     pos[1],
			PosZ:  pos[2],
			RotX:  rot[0],
			RotY:  rot[1],
			RotZ:  rot[2],
			Light: lightDoc,
		})
		report.LightsAdded = append(report.LightsAdded, id)
	}

	objs := doc.Layers[targetLayerIdx].Objects
	insertAt := 0
	for insertAt < len(objs) && objs[insertAt].Camera != nil && objs[insertAt].Mesh == "" && objs[insertAt].Model == "" {
		insertAt++
	}
	merged := make([]sceneformat.ObjectDoc, 0, len(objs)+len(newLights))
	merged = append(merged, objs[:insertAt]...)
	merged = append(merged, newLights...)
	merged = append(merged, objs[insertAt:]...)
	doc.Layers[targetLayerIdx].Objects = merged
	report.TargetLayer = doc.Layers[targetLayerIdx].Name

	if err := sceneformat.Validate(doc); err != nil {
		return DaylightSceneReport{}, fmt.Errorf("validate daylight scene: %w", err)
	}
	return report, nil
}

// daylightMoonThresholdUp is the height of the moon, as the up component of its direction, above which its light is on, at a quarter of its strength.
const daylightMoonThresholdUp = -0.05

// daylightAmbientHorizonWeight is how far the hemisphere ambient tint sits from the sky's zenith colour toward its horizon colour.
const daylightAmbientHorizonWeight = 0.55

// daylightExposureMultiplier maps physical EV100 (~0.5..15.5) into a calibrated ACES linear exposure multiplier (~0.74..1.12).
func daylightExposureMultiplier(ev float64) float64 {
	evNorm := clampFloat64((ev-0.5)/15.0, 0.0, 1.0)
	return 0.74 + 0.38*evNorm
}

// directionalTransformFromSourceDir returns an object position at dir*dist and Euler rotation
// aiming the directional light's forward axis (0, 0, -1) along -dir (from source toward origin).
func directionalTransformFromSourceDir(dir [3]float64, dist float64) ([3]float32, [3]float32) {
	d := daylightNormalizeVec3(dir)
	travel := [3]float64{-d[0], -d[1], -d[2]}
	horiz := math.Hypot(travel[0], travel[2])
	pitch := math.Atan2(travel[1], horiz)
	yaw := math.Atan2(-travel[0], -travel[2])
	pos := [3]float32{
		roundSignedFloat32(d[0] * dist),
		roundSignedFloat32(d[1] * dist),
		roundSignedFloat32(d[2] * dist),
	}
	rot := [3]float32{
		roundSignedFloat32(pitch),
		roundSignedFloat32(yaw),
		0,
	}
	return pos, rot
}

func isReplaceableDaylightLight(obj sceneformat.ObjectDoc) bool {
	if obj.Light == nil {
		return false
	}
	if len(obj.Children) > 0 || obj.Mesh != "" || obj.Model != "" || obj.Camera != nil || obj.CSG != nil || obj.GridMap != "" || obj.Terrain != "" {
		return false
	}
	if strings.HasPrefix(obj.ID, "daylight_") {
		return true
	}
	return obj.Light.Kind == sceneformat.LightDirectional
}

func daylightSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := clampFloat64((x-edge0)/(edge1-edge0), 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

func daylightNormalizeVec3(v [3]float64) [3]float64 {
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}
}

func daylightLerpLinearRGB(a, b [3]float64, t float64) [3]float64 {
	t = clampFloat64(t, 0.0, 1.0)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func daylightBlendHexLinear(hexA, hexB string, t float64) string {
	return LinearRGBToHex(daylightLerpLinearRGB(HexToLinearRGB(hexA), HexToLinearRGB(hexB), t))
}
