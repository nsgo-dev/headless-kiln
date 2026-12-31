package scenelodshell

import "math"

// Axis is the straight line the rings of a turned shell stand around, from the middle of its first ring to that of its last.
type Axis struct {
	From, To Vec
	// Radius is that of its widest ring.
	Radius float64
}

// Axis returns the line r's rings stand around, or false when they are not circles about one line.
func (r *Rings) Axis() (Axis, bool) {
	if !r.nearly {
		return Axis{}, false
	}
	last := len(r.pos) - 1
	x := Axis{From: mean(r.pos[0]), To: mean(r.pos[last]), Radius: r.widest}
	dir := unit(sub(x.To, x.From))
	if dir == (Vec{}) {
		return Axis{}, false
	}
	for k, ring := range r.pos {
		if r.pole[k] {
			continue
		}
		c, a, b, _ := harmonic(ring)
		la, lb := length(a), length(b)
		if math.Abs(la-lb) > 0.02*max(la, lb) || math.Abs(dot(a, b)) > 0.02*la*lb || max(math.Abs(dot(a, dir)), math.Abs(dot(b, dir))) > 0.02*r.widest {
			return Axis{}, false
		}
		if d := sub(c, x.From); length(sub(d, scale(dir, dot(d, dir)))) > 0.02*r.widest {
			return Axis{}, false
		}
	}
	return x, true
}

// Nested reports whether x and o stand around one line, side by side along it for some of the way and about as wide, as a hoop does around a barrel: drawn with other sides than the barrel, its corners would come out through the hoop.
func (x Axis) Nested(o Axis) bool {
	d, e := sub(x.To, x.From), sub(o.To, o.From)
	dir := unit(d)
	if math.Abs(dot(dir, unit(e))) < 0.999 || min(x.Radius, o.Radius) < 0.6*max(x.Radius, o.Radius) {
		return false
	}
	f := sub(o.From, x.From)
	if length(sub(f, scale(dir, dot(f, dir)))) > 0.03*max(x.Radius, o.Radius) {
		return false
	}
	a, b := dot(f, dir), dot(sub(o.To, x.From), dir)
	return min(max(a, b), length(d)) > max(min(a, b), 0)
}

// toward returns the column, and place between two, that lies in direction dir from the line r stands around.
func (r *Rings) toward(dir Vec) float64 {
	k := 0
	if r.pole[0] {
		k = 1
	}
	_, a, b, _ := harmonic(r.pos[k])
	t := math.Atan2(dot(dir, b)/dot(b, b), dot(dir, a)/dot(a, a)) / (2 * math.Pi) * float64(r.n)
	if t < 0 {
		t += float64(r.n)
	}
	return t
}

// Front returns the direction a side of r faces when it is redrawn on its own: up, or forward for one that stands upright.
func (r *Rings) Front() Vec {
	k := 0
	if r.pole[0] {
		k = 1
	}
	if n := ringNormal(r.pos[k]); math.Abs(n[1]) > 0.7 {
		return Vec{0, 0, 1}
	}
	return Vec{0, 1, 0}
}

// Columns returns how many columns r's rings have.
func (r *Rings) Columns() int { return r.n }

// Round reports whether the rings of r are about as wide every way, rather than an outline such as a gear's.
func (r *Rings) Round() bool {
	r.prepare()
	return r.nearly
}

// Girth returns how thick a rod r is, or 0 when it is none.
func (r *Rings) Girth() float64 {
	if r.closed || r.tall < 4*r.widest {
		return 0
	}
	return 2 * r.widest
}
