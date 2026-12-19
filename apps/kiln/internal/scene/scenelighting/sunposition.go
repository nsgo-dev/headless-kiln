package scenelighting

import (
	"fmt"
	"math"
	"time"
)

// SolarPosition is where the sun stands for an observer at one instant, as Blender's Sun Position add-on places it from a date, a clock time and a location.
type SolarPosition struct {
	// ElevationDeg is the apparent elevation above the horizon in degrees, corrected for atmospheric refraction.
	ElevationDeg float64 `json:"elevationDeg"`
	// AzimuthDeg is the compass bearing in degrees, clockwise from north (90 is east).
	AzimuthDeg float64 `json:"azimuthDeg"`
	// DeclinationDeg is the sun's declination in degrees.
	DeclinationDeg float64 `json:"declinationDeg"`
	// EquationOfTimeMin is how far apparent solar time runs ahead of mean solar time, in minutes.
	EquationOfTimeMin float64 `json:"equationOfTimeMin"`
}

// SunPosition returns the sun's position at t for an observer at latitude latDeg (north positive) and longitude lonDeg (east positive), using NOAA's solar calculator equations (after Meeus, Astronomical Algorithms), which are accurate to about a minute of arc for years 1800-2100. t's location only fixes the instant; the observer's place comes from latDeg and lonDeg.
func SunPosition(t time.Time, latDeg, lonDeg float64) (SolarPosition, error) {
	if math.IsNaN(latDeg) || math.IsInf(latDeg, 0) || latDeg < -90 || latDeg > 90 {
		return SolarPosition{}, fmt.Errorf("latitude must be between -90 and 90 degrees, got %v", latDeg)
	}
	if math.IsNaN(lonDeg) || math.IsInf(lonDeg, 0) || lonDeg < -180 || lonDeg > 180 {
		return SolarPosition{}, fmt.Errorf("longitude must be between -180 and 180 degrees, got %v", lonDeg)
	}
	const rad = math.Pi / 180
	u := t.UTC()
	// Julian day from the Unix epoch (JD 2440587.5); the calendar is proleptic Gregorian, as time.Time is.
	jd := float64(u.Unix())/86400 + float64(u.Nanosecond())/86400e9 + 2440587.5
	jc := (jd - 2451545) / 36525

	l0 := math.Mod(280.46646+jc*(36000.76983+jc*0.0003032), 360)
	m := 357.52911 + jc*(35999.05029-0.0001537*jc)
	e := 0.016708634 - jc*(0.000042037+0.0000001267*jc)
	c := math.Sin(m*rad)*(1.914602-jc*(0.004817+0.000014*jc)) + math.Sin(2*m*rad)*(0.019993-0.000101*jc) + math.Sin(3*m*rad)*0.000289
	omega := 125.04 - 1934.136*jc
	lambda := l0 + c - 0.00569 - 0.00478*math.Sin(omega*rad)
	eps0 := 23 + (26+(21.448-jc*(46.815+jc*(0.00059-jc*0.001813)))/60)/60
	eps := eps0 + 0.00256*math.Cos(omega*rad)
	decl := math.Asin(math.Sin(eps*rad) * math.Sin(lambda*rad))

	y := math.Tan(eps * rad / 2)
	y *= y
	eot := 4 / rad * (y*math.Sin(2*l0*rad) - 2*e*math.Sin(m*rad) + 4*e*y*math.Sin(m*rad)*math.Cos(2*l0*rad) - 0.5*y*y*math.Sin(4*l0*rad) - 1.25*e*e*math.Sin(2*m*rad))

	utcMin := float64(u.Hour()*60+u.Minute()) + (float64(u.Second())+float64(u.Nanosecond())/1e9)/60
	trueSolarMin := math.Mod(utcMin+eot+4*lonDeg, 1440)
	if trueSolarMin < 0 {
		trueSolarMin += 1440
	}
	hourAngle := (trueSolarMin/4 - 180) * rad

	// East-North-Up vector toward the sun, the same frame daylight uses, so the azimuth stays defined at the poles and the zenith.
	lat := latDeg * rad
	east := -math.Cos(decl) * math.Sin(hourAngle)
	north := math.Sin(decl)*math.Cos(lat) - math.Cos(decl)*math.Sin(lat)*math.Cos(hourAngle)
	up := clampFloat64(math.Sin(lat)*math.Sin(decl)+math.Cos(lat)*math.Cos(decl)*math.Cos(hourAngle), -1, 1)

	elev := math.Asin(up) / rad
	az := math.Mod(math.Atan2(east, north)/rad+360, 360)
	if math.Abs(east) < 1e-12 && math.Abs(north) < 1e-12 {
		az = 0
	}
	return SolarPosition{
		ElevationDeg:      elev + solarRefractionDeg(elev),
		AzimuthDeg:        az,
		DeclinationDeg:    decl / rad,
		EquationOfTimeMin: eot,
	}, nil
}

// solarRefractionDeg is NOAA's approximation of how much the atmosphere lifts the sun at true elevation elevDeg, in degrees.
func solarRefractionDeg(elevDeg float64) float64 {
	if elevDeg > 85 {
		return 0
	}
	te := math.Tan(elevDeg * math.Pi / 180)
	var arcsec float64
	switch {
	case elevDeg > 5:
		arcsec = 58.1/te - 0.07/(te*te*te) + 0.000086/math.Pow(te, 5)
	case elevDeg > -0.575:
		arcsec = 1735 + elevDeg*(-518.2+elevDeg*(103.4+elevDeg*(-12.79+elevDeg*0.711)))
	default:
		arcsec = -20.772 / te
	}
	return arcsec / 3600
}
