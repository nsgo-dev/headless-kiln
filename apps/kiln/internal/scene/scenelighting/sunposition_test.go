package scenelighting

import (
	"math"
	"testing"
	"time"
)

func mustSun(t *testing.T, at string, lat, lon float64) SolarPosition {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	p, err := SunPosition(tm, lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestSunPositionDeclination checks the declination at the 2024 equinox and solstices, whose instants are published to the minute.
func TestSunPositionDeclination(t *testing.T) {
	for _, tc := range []struct {
		at   string
		want float64
	}{
		{"2024-03-20T03:06:00Z", 0},
		{"2024-06-20T20:51:00Z", 23.44},
		{"2024-12-21T09:20:00Z", -23.44},
	} {
		if got := mustSun(t, tc.at, 0, 0).DeclinationDeg; math.Abs(got-tc.want) > 0.02 {
			t.Errorf("declination at %s = %.4f, want %.2f", tc.at, got, tc.want)
		}
	}
}

// TestSunPositionEquationOfTime checks the equation of time near its yearly extremes, about +16.4 minutes on 3 November and -14.2 on 11 February.
func TestSunPositionEquationOfTime(t *testing.T) {
	if got := mustSun(t, "2025-11-03T12:00:00Z", 0, 0).EquationOfTimeMin; math.Abs(got-16.4) > 0.2 {
		t.Errorf("equation of time on 3 November = %.2f min, want about 16.4", got)
	}
	if got := mustSun(t, "2025-02-11T12:00:00Z", 0, 0).EquationOfTimeMin; math.Abs(got+14.2) > 0.2 {
		t.Errorf("equation of time on 11 February = %.2f min, want about -14.2", got)
	}
}

// TestSunPositionSolarNoon finds the highest sun at Greenwich on the 2024 June solstice: it must culminate due south at 90 - latitude + declination, a couple of minutes after 12:00 UTC.
func TestSunPositionSolarNoon(t *testing.T) {
	const lat = 51.4769
	start, _ := time.Parse(time.RFC3339, "2024-06-21T11:00:00Z")
	var best SolarPosition
	var bestAt time.Time
	for m := 0; m <= 120; m++ {
		at := start.Add(time.Duration(m) * time.Minute)
		p, err := SunPosition(at, lat, 0)
		if err != nil {
			t.Fatal(err)
		}
		if p.ElevationDeg > best.ElevationDeg {
			best, bestAt = p, at
		}
	}
	if got := bestAt.Format("15:04"); got < "12:00" || got > "12:04" {
		t.Errorf("solar noon at %s UTC, want 12:00-12:04", got)
	}
	if want := 90 - lat + best.DeclinationDeg; math.Abs(best.ElevationDeg-want) > 0.05 {
		t.Errorf("noon elevation %.3f, want %.3f", best.ElevationDeg, want)
	}
	if math.Abs(best.AzimuthDeg-180) > 1 {
		t.Errorf("noon azimuth %.2f, want due south", best.AzimuthDeg)
	}
}

// TestSunPositionBearings checks the sun rises in the east, sets in the west, culminates north in the southern hemisphere, and that only the instant matters, not the offset it is written with.
func TestSunPositionBearings(t *testing.T) {
	morning := mustSun(t, "2026-06-21T08:00:00+09:00", 35.68, 139.69)
	evening := mustSun(t, "2026-06-21T17:00:00+09:00", 35.68, 139.69)
	if morning.AzimuthDeg < 45 || morning.AzimuthDeg > 135 || morning.ElevationDeg <= 0 {
		t.Errorf("Tokyo morning sun = %+v, want above the eastern horizon", morning)
	}
	if evening.AzimuthDeg < 225 || evening.AzimuthDeg > 315 || evening.ElevationDeg <= 0 {
		t.Errorf("Tokyo evening sun = %+v, want above the western horizon", evening)
	}
	night := mustSun(t, "2026-06-21T23:00:00+09:00", 35.68, 139.69)
	if night.ElevationDeg > -20 {
		t.Errorf("Tokyo 23:00 sun elevation = %.2f, want well below the horizon", night.ElevationDeg)
	}
	sydney := mustSun(t, "2026-06-21T12:00:00+10:00", -33.87, 151.21)
	if sydney.AzimuthDeg > 10 && sydney.AzimuthDeg < 350 {
		t.Errorf("Sydney noon azimuth = %.2f, want about north", sydney.AzimuthDeg)
	}
	if utc := mustSun(t, "2026-06-20T23:00:00Z", 35.68, 139.69); utc != morning {
		t.Errorf("same instant in UTC = %+v, want %+v", utc, morning)
	}
	if pole := mustSun(t, "2026-06-21T12:00:00Z", 90, 0); math.Abs(pole.ElevationDeg-pole.DeclinationDeg) > 0.05 {
		t.Errorf("north pole elevation %.3f, want the declination %.3f", pole.ElevationDeg, pole.DeclinationDeg)
	}
}

func TestSunPositionRejectsBadLocation(t *testing.T) {
	now := time.Unix(0, 0)
	for _, ll := range [][2]float64{{91, 0}, {-91, 0}, {0, 181}, {0, -181}, {math.NaN(), 0}, {0, math.Inf(1)}} {
		if _, err := SunPosition(now, ll[0], ll[1]); err == nil {
			t.Errorf("SunPosition(%v) succeeded, want an error", ll)
		}
	}
}
