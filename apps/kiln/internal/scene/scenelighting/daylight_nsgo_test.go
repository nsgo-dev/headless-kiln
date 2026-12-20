package scenelighting

import (
	"bytes"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametime"
)

func TestDaylightGradientRoundTripsThroughNSGoGame(t *testing.T) {
	dn, report, err := GenerateDaylightGradient(DefaultDaylightOptions())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("stops=%d tolerance=%+v maxError=%+v", report.Stops, report.Tolerance, report.MaxError)
	if err := gametime.ValidateDayNight(dn); err != nil {
		t.Fatalf("ValidateDayNight: %v", err)
	}
	data, err := gametime.EncodeDayNight(dn)
	if err != nil {
		t.Fatalf("EncodeDayNight: %v", err)
	}
	parsed, err := gametime.ParseDayNight(data)
	if err != nil {
		t.Fatalf("ParseDayNight: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(parsed, dn) {
		t.Fatalf("parsed gradient differs from the generated one:\n%s", data)
	}
	again, err := gametime.EncodeDayNight(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, data) {
		t.Fatalf("re-encoding the parsed gradient changed its bytes")
	}
	if report.Stops != len(dn.Stops) {
		t.Errorf("report.Stops = %d, gradient has %d", report.Stops, len(dn.Stops))
	}
}

func TestDaylightGradientMatchesKilnCurves(t *testing.T) {
	cases := []DaylightOptions{
		DefaultDaylightOptions(),
		{LatitudeDeg: 35, DayOfYear: 355, Biome: DaylightBiomeTemperate},
		{LatitudeDeg: 0, DayOfYear: 80, Biome: DaylightBiomeTropical},
		{LatitudeDeg: 25, DayOfYear: 200, Biome: DaylightBiomeDesert},
		{LatitudeDeg: 70, DayOfYear: 172, Biome: DaylightBiomeArctic},
		{LatitudeDeg: 70, DayOfYear: 355, Biome: DaylightBiomeArctic},
		{LatitudeDeg: -40, DayOfYear: 172, Biome: DaylightBiomeAlien},
	}
	for _, opts := range cases {
		dn, report, err := GenerateDaylightGradient(opts)
		if err != nil {
			t.Fatal(err)
		}
		data, err := gametime.EncodeDayNight(dn)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := gametime.ParseDayNight(data)
		if err != nil {
			t.Fatal(err)
		}
		tol := report.Tolerance
		// Sample off the fit grid, every 7 minutes, with NSGo Game's own sampler.
		for m := 0; m < 24*60; m += 7 {
			h := float64(m) / 60
			want, err := DaylightGradientTargetAt(opts, h)
			if err != nil {
				t.Fatal(err)
			}
			e := DaylightGradientErrorOf(parsed.Sample(h), want)
			if e.SunDirectionDeg > tol.SunDirectionDeg || e.SunColor > tol.SunColor || e.Ambient > tol.Ambient || e.AmbientAlpha > tol.AmbientAlpha || e.Intensity > tol.Intensity || e.AmbientIntensity > tol.AmbientIntensity {
				t.Fatalf("%+v at %.3fh: error %+v over tolerance %+v", opts, h, e, tol)
			}
		}
		m := report.MaxError
		if m.SunDirectionDeg > tol.SunDirectionDeg || m.SunColor > tol.SunColor || m.Ambient > tol.Ambient || m.AmbientAlpha > tol.AmbientAlpha || m.Intensity > tol.Intensity || m.AmbientIntensity > tol.AmbientIntensity {
			t.Errorf("%+v: reported max error %+v over tolerance %+v", opts, m, tol)
		}
		t.Logf("%+v: stops=%d maxError=%+v", opts, report.Stops, m)
	}
}

func TestDaylightGradientStopsGatherAtSunriseAndSunset(t *testing.T) {
	opts := DefaultDaylightOptions()
	dn, _, err := GenerateDaylightGradient(opts)
	if err != nil {
		t.Fatal(err)
	}
	// Find sunrise and sunset from Kiln's own curve.
	cycle, err := GenerateDaylightCycle(DaylightOptions{LatitudeDeg: opts.LatitudeDeg, DayOfYear: opts.DayOfYear, Biome: opts.Biome, Steps: 1440})
	if err != nil {
		t.Fatal(err)
	}
	var rise, set float64
	for i := 1; i < len(cycle.Keyframes); i++ {
		a, b := cycle.Keyframes[i-1], cycle.Keyframes[i]
		if a.SunElevationDeg < 0 && b.SunElevationDeg >= 0 {
			rise = b.Hour
		}
		if a.SunElevationDeg >= 0 && b.SunElevationDeg < 0 {
			set = b.Hour
		}
	}
	count := func(from, to float64) int {
		n := 0
		for _, s := range dn.Stops {
			if s.Hour >= from && s.Hour < to {
				n++
			}
		}
		return n
	}
	sunrise, sunset := count(rise-1, rise+1), count(set-1, set+1)
	noon, night := count(11, 13), count(0, 1)+count(23, 24)
	if sunrise <= noon || sunset <= noon || sunrise <= night || sunset <= night {
		t.Errorf("stops per two hours: sunrise %d, sunset %d, noon %d, night %d; want sunrise and sunset densest", sunrise, sunset, noon, night)
	}
	if len(dn.Stops) > 120 {
		t.Errorf("%d stops, want a sparse gradient", len(dn.Stops))
	}
}

func TestDaylightGradientIsDeterministic(t *testing.T) {
	encode := func() []byte {
		dn, _, err := GenerateDaylightGradient(DefaultDaylightOptions())
		if err != nil {
			t.Fatal(err)
		}
		data, err := gametime.EncodeDayNight(dn)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if a, b := encode(), encode(); !bytes.Equal(a, b) {
		t.Fatalf("two runs wrote different gradients")
	}
}

func TestDaylightGradientSunBelowHorizonAtMidnight(t *testing.T) {
	dn, _, err := GenerateDaylightGradient(DefaultDaylightOptions())
	if err != nil {
		t.Fatal(err)
	}
	midnight, noon := dn.Sample(0), dn.Sample(12)
	// sunDirection is the rays' travel direction: rays travelling up come from a sun below the horizon.
	if midnight.SunDirection.Y <= 0 {
		t.Errorf("midnight sunDirection %+v travels down, want the sun below the horizon", midnight.SunDirection)
	}
	if midnight.Intensity != 0 {
		t.Errorf("midnight intensity = %v, want 0", midnight.Intensity)
	}
	if noon.SunDirection.Y >= -0.5 {
		t.Errorf("noon sunDirection %+v, want rays travelling steeply down", noon.SunDirection)
	}
	if noon.Intensity <= 1 {
		t.Errorf("noon intensity = %v, want full sun", noon.Intensity)
	}
	// Morning sun is in the east (+X), so its rays travel west.
	if s := dn.Sample(8); s.SunDirection.X >= 0 {
		t.Errorf("8h sunDirection %+v, want rays travelling west (-X) from an eastern sun", s.SunDirection)
	}
	// At 35 degrees north the noon sun stands south (+Z), so its rays travel north (-Z).
	if noon.SunDirection.Z >= 0 {
		t.Errorf("noon sunDirection %+v, want rays travelling north (-Z)", noon.SunDirection)
	}
	if _, _, _, alpha := midnight.Ambient.Components(); alpha < 0.5 {
		t.Errorf("midnight ambient alpha %v, want a dark 2D overlay", alpha)
	}
	if _, _, _, alpha := noon.Ambient.Components(); alpha != 0 {
		t.Errorf("noon ambient alpha %v, want no 2D overlay", alpha)
	}
	if math.IsNaN(float64(noon.AmbientIntensity)) || noon.AmbientIntensity <= midnight.AmbientIntensity {
		t.Errorf("ambient intensity noon %v, midnight %v", noon.AmbientIntensity, midnight.AmbientIntensity)
	}
}
