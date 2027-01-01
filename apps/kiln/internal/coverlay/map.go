// Package coverlay lays rows over a surface seen as a map: lines over it from its lower end to its upper one, side by side or round it. The covers of sculpt and cad files both place their pieces on it.
package coverlay

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// Meridian is one line over a surface from its lower end to its top, with the length along it.
type Meridian struct {
	P   [][3]float64
	Cum []float64
}

// Length is how long the line is.
func (m *Meridian) Length() float64 { return m.Cum[len(m.Cum)-1] }

// At is the point at fraction w of the meridian's length, run on straight before its start.
func (m *Meridian) At(w float64) [3]float64 {
	s := w * m.Length()
	if s <= 0 {
		// The first steps may round the rim's corner, so the line before the start follows the first twentieth.
		k := 1
		for k < len(m.Cum)-1 && m.Cum[k] < m.Length()/20 {
			k++
		}
		return scenecore1.Add3(m.P[0], scale(unit(scenecore3.Sub3(m.P[k], m.P[0])), s))
	}
	return AlongLine(m.P, m.Cum, s)
}

// AlongLine is the point at length s along the polyline p, whose lengths are cum.
func AlongLine(p [][3]float64, cum []float64, s float64) [3]float64 {
	k, _ := slices.BinarySearch(cum, s)
	k = min(max(k, 1), len(cum)-1)
	u := 0.0
	if d := cum[k] - cum[k-1]; d > 0 {
		u = min(max((s-cum[k-1])/d, 0), 1)
	}
	return Lerp(p[k-1], p[k], u)
}

// Lerp is the point at t from a to b.
func Lerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func unit(a [3]float64) [3]float64 {
	l := math.Sqrt(scenecore3.Dot3(a, a))
	if l == 0 {
		return a
	}
	return scale(a, 1/l)
}

func dist(a, b [3]float64) float64 {
	d := scenecore3.Sub3(a, b)
	return math.Sqrt(scenecore3.Dot3(d, d))
}

// Map is a surface by where across it a meridian lies and the fraction of the way up that, and the mean length of that way. The meridians of a closed one stand at equal azimuths from 0 to a turn; those of an Open one side by side from 0 to 1.
type Map struct {
	Ms   []Meridian
	Mean float64
	Open bool
}

// At is the surface at azimuth phi, or the place phi across an open map, and fraction w. Beyond the top of a closed map the way goes on down the other side.
func (cm *Map) At(phi, w float64) [3]float64 {
	if cm.Open {
		f := min(max(phi, 0), 1) * float64(len(cm.Ms)-1)
		i := min(int(f), len(cm.Ms)-2)
		return Lerp(cm.Ms[i].At(w), cm.Ms[i+1].At(w), f-float64(i))
	}
	if w > 1 {
		phi, w = phi+math.Pi, 2-w
	}
	f := phi / (2 * math.Pi)
	f = (f - math.Floor(f)) * float64(len(cm.Ms))
	i := int(f)
	return Lerp(cm.Ms[i%len(cm.Ms)].At(w), cm.Ms[(i+1)%len(cm.Ms)].At(w), f-float64(i))
}

// Ring is the line of a row: the azimuth of each of its samples and the length to it.
type Ring struct {
	Az, Cum []float64
	Closed  bool
}

// Ring is the line at fraction w, at most 1, across the azimuths from a to b, in two steps a meridian.
func (cm *Map) Ring(a, b, w float64, closed bool) Ring {
	n := 2 * len(cm.Ms)
	w = math.Min(w, 1)
	r := Ring{make([]float64, n+1), make([]float64, n+1), closed}
	var last [3]float64
	for k := range n + 1 {
		r.Az[k] = a + (b-a)*float64(k)/float64(n)
		p := cm.At(r.Az[k], w)
		if k > 0 {
			r.Cum[k] = r.Cum[k-1] + dist(p, last)
		}
		last = p
	}
	return r
}

// Length is how long the row is.
func (r *Ring) Length() float64 { return r.Cum[len(r.Cum)-1] }

// Azimuth is the azimuth at length s along the ring, going round when it closes and run on at its ends when not.
func (r *Ring) Azimuth(s float64) float64 {
	n := len(r.Cum) - 1
	total := r.Length()
	if !(total > 0) {
		return r.Az[0]
	}
	turn := 0.0
	if r.Closed {
		k := math.Floor(s / total)
		s -= k * total
		turn = k * 2 * math.Pi
	}
	k, _ := slices.BinarySearch(r.Cum, s)
	k = min(max(k, 1), n)
	d := r.Cum[k] - r.Cum[k-1]
	if d <= 0 {
		return r.Az[k] + turn
	}
	return r.Az[k-1] + (r.Az[k]-r.Az[k-1])*(s-r.Cum[k-1])/d + turn
}
