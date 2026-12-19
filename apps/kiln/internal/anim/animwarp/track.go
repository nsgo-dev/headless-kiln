package animwarp

import (
	"math"
	"sort"
)

// Transform is a root's placement on the ground: its position and its yaw in radians about +y, counterclockwise seen from above, 0 facing +z.
type Transform struct {
	Pos [3]float64
	Yaw float64
}

// Step is root motion over one span in the root's frame at the span's start, as Delta is, with the turn in radians.
type Step struct {
	Translation [3]float64
	Yaw         float64
}

// Apply advances t by s: the translation turns with t's yaw, then the yaw adds.
func (t Transform) Apply(s Step) Transform {
	d := rotY(s.Translation, t.Yaw)
	return Transform{Pos: [3]float64{t.Pos[0] + d[0], t.Pos[1] + d[1], t.Pos[2] + d[2]}, Yaw: t.Yaw + s.Yaw}
}

// StepTo is the step that takes t to u.
func (t Transform) StepTo(u Transform) Step {
	return Step{Translation: rotY(sub(u.Pos, t.Pos), -t.Yaw), Yaw: u.Yaw - t.Yaw}
}

// Track is a clip's authored root trajectory: the root's position and unwrapped yaw at increasing Times, linear between samples. Yaw is measured from the root's heading at the first sample, so the track starts facing +z.
type Track struct {
	Times []float64
	Pos   [][3]float64
	Yaw   []float64
}

// At is the root's placement at time t, clamped to the track.
func (tr *Track) At(t float64) Transform {
	n := len(tr.Times)
	if n == 0 {
		return Transform{}
	}
	if t <= tr.Times[0] {
		return Transform{Pos: tr.Pos[0], Yaw: tr.Yaw[0]}
	}
	if t >= tr.Times[n-1] {
		return Transform{Pos: tr.Pos[n-1], Yaw: tr.Yaw[n-1]}
	}
	k := sort.SearchFloat64s(tr.Times, t)
	if tr.Times[k] == t {
		return Transform{Pos: tr.Pos[k], Yaw: tr.Yaw[k]}
	}
	a, b := k-1, k
	u := (t - tr.Times[a]) / (tr.Times[b] - tr.Times[a])
	var p [3]float64
	for i := range p {
		p[i] = tr.Pos[a][i] + u*(tr.Pos[b][i]-tr.Pos[a][i])
	}
	return Transform{Pos: p, Yaw: tr.Yaw[a] + u*(tr.Yaw[b]-tr.Yaw[a])}
}

// Delta is the authored root motion from a to b.
func (tr *Track) Delta(a, b float64) Step { return tr.At(a).StepTo(tr.At(b)) }

// points returns the track's placements at a, b and every sample between them.
func (tr *Track) points(a, b float64) []Transform {
	out := []Transform{tr.At(a)}
	for k, t := range tr.Times {
		if t > a && t < b {
			out = append(out, Transform{Pos: tr.Pos[k], Yaw: tr.Yaw[k]})
		}
	}
	return append(out, tr.At(b))
}

// PathLength is the distance the root travels from a to b, along the ground (glTF x and z) when ground is set and up and down when height is.
func (tr *Track) PathLength(a, b float64, ground, height bool) float64 {
	if b <= a {
		return 0
	}
	pts := tr.points(a, b)
	total := 0.0
	for i := 1; i < len(pts); i++ {
		d := sub(pts[i].Pos, pts[i-1].Pos)
		var sq float64
		if ground {
			sq += d[0]*d[0] + d[2]*d[2]
		}
		if height {
			sq += d[1] * d[1]
		}
		total += math.Sqrt(sq)
	}
	return total
}

// TurnLength is the total turn, in radians and either way, from a to b.
func (tr *Track) TurnLength(a, b float64) float64 {
	if b <= a {
		return 0
	}
	pts := tr.points(a, b)
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += math.Abs(pts[i].Yaw - pts[i-1].Yaw)
	}
	return total
}

// rotY turns v by angle radians about +y: +z turns toward +x.
func rotY(v [3]float64, angle float64) [3]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	return [3]float64{v[0]*c + v[2]*s, v[1], -v[0]*s + v[2]*c}
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// wrapPi wraps an angle into (-pi, pi].
func wrapPi(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a <= 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

func deg(rad float64) float64 { return rad * 180 / math.Pi }
