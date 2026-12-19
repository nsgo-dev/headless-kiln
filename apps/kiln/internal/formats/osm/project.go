package osm

import (
	"fmt"
	"math"
)

// WGS 84, the datum OSM coordinates are in.
const (
	wgs84A  = 6378137.0
	wgs84F  = 1 / 298.257223563
	wgs84E2 = wgs84F * (2 - wgs84F)
)

// Projection maps latitude and longitude onto the plane tangent to the WGS 84 ellipsoid at an origin, in metres: X east, Z south (so -Z is north) and Y up, as glTF and NSGo Game scenes are. It is the local east-north-up frame with the up component dropped, so the ground stays flat: distances measured on the plane come out short of those on the ground by about 1.5 mm at 5 km from the origin and 12 mm at 10 km, but the true ground falls below the plane by the square of the distance over twice the Earth's radius (8 cm at 1 km, 2 m at 5 km), which the flat scene leaves out, and the error grows quickly past that.
type Projection struct {
	Lat, Lon                       float64 // origin, degrees
	sinLat, cosLat, sinLon, cosLon float64
	origin                         [3]float64
}

// NewProjection returns the projection around lat, lon.
func NewProjection(lat, lon float64) (*Projection, error) {
	if math.IsNaN(lat) || math.IsNaN(lon) || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return nil, fmt.Errorf("osm: origin %v,%v is not a latitude in [-90, 90] and a longitude in [-180, 180]", lat, lon)
	}
	p := &Projection{Lat: lat, Lon: lon}
	p.sinLat, p.cosLat = math.Sincos(lat * math.Pi / 180)
	p.sinLon, p.cosLon = math.Sincos(lon * math.Pi / 180)
	p.origin = ecef(lat, lon)
	return p, nil
}

// ecef is the Earth-centred position of lat, lon on the ellipsoid.
func ecef(lat, lon float64) [3]float64 {
	sLat, cLat := math.Sincos(lat * math.Pi / 180)
	sLon, cLon := math.Sincos(lon * math.Pi / 180)
	n := wgs84A / math.Sqrt(1-wgs84E2*sLat*sLat)
	return [3]float64{n * cLat * cLon, n * cLat * sLon, n * (1 - wgs84E2) * sLat}
}

// enu returns the east, north and up offsets of lat, lon from the origin.
func (p *Projection) enu(lat, lon float64) (e, n, u float64) {
	q := ecef(lat, lon)
	dx, dy, dz := q[0]-p.origin[0], q[1]-p.origin[1], q[2]-p.origin[2]
	e = -p.sinLon*dx + p.cosLon*dy
	n = -p.sinLat*p.cosLon*dx - p.sinLat*p.sinLon*dy + p.cosLat*dz
	u = p.cosLat*p.cosLon*dx + p.cosLat*p.sinLon*dy + p.sinLat*dz
	return e, n, u
}

// Project returns the scene position of lat, lon: x east and z south of the origin, in metres.
func (p *Projection) Project(lat, lon float64) (x, z float64) {
	e, n, _ := p.enu(lat, lon)
	return e, -n
}

// Drop returns how far below the tangent plane the ellipsoid lies at lat, lon, in metres: what Project leaves out.
func (p *Projection) Drop(lat, lon float64) float64 {
	_, _, u := p.enu(lat, lon)
	return -u
}

// Unproject returns the latitude and longitude Project maps to x, z, by Newton steps from the spherical estimate.
func (p *Projection) Unproject(x, z float64) (lat, lon float64) {
	// Radii of curvature in the meridian and the prime vertical at the origin.
	w := math.Sqrt(1 - wgs84E2*p.sinLat*p.sinLat)
	rn := wgs84A / w
	rm := wgs84A * (1 - wgs84E2) / (w * w * w)
	cos := math.Max(p.cosLat, 1e-9)
	east, north := x, -z
	lat, lon = p.Lat, p.Lon
	for range 8 {
		e, n, _ := p.enu(lat, lon)
		de, dn := east-e, north-n
		lat += dn / rm * 180 / math.Pi
		lon += de / (rn * cos) * 180 / math.Pi
		if math.Abs(de) < 1e-9 && math.Abs(dn) < 1e-9 {
			break
		}
	}
	return lat, lon
}
