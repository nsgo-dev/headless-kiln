package gsplat

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Stats summarizes a cloud.
type Stats struct {
	Splats   int `json:"splats"`
	SHDegree int `json:"shDegree"`
	// Min and Max bound the splat centres; Median is their per-axis median, a centre floaters barely move.
	Min    [3]float64 `json:"min"`
	Max    [3]float64 `json:"max"`
	Median [3]float64 `json:"median"`
	// OpacityMean and OpacityMedian are over all splats.
	OpacityMean   float64 `json:"opacityMean"`
	OpacityMedian float64 `json:"opacityMedian"`
	// ScaleMedian and ScaleP99 are the median and 99th percentile of each splat's largest standard deviation, in the file's units.
	ScaleMedian float64 `json:"scaleMedian"`
	ScaleP99    float64 `json:"scaleP99"`
}

// Stats measures c.
func (c *Cloud) Stats() Stats {
	st := Stats{Splats: len(c.Splats), SHDegree: c.Degree()}
	n := len(c.Splats)
	if n == 0 {
		return st
	}
	vals := make([]float64, n)
	for k := range 3 {
		st.Min[k], st.Max[k] = math.Inf(1), math.Inf(-1)
		for i, s := range c.Splats {
			v := float64(s.Pos[k])
			vals[i] = v
			st.Min[k], st.Max[k] = min(st.Min[k], v), max(st.Max[k], v)
		}
		st.Median[k] = quantile(vals, 0.5)
	}
	sum := 0.0
	for i, s := range c.Splats {
		vals[i] = float64(s.Opacity)
		sum += vals[i]
	}
	st.OpacityMean = sum / float64(n)
	st.OpacityMedian = quantile(vals, 0.5)
	for i, s := range c.Splats {
		vals[i] = float64(maxScale(s))
	}
	st.ScaleMedian = quantile(vals, 0.5)
	st.ScaleP99 = quantile(vals, 0.99)
	return st
}

// quantile sorts vals in place and returns its q quantile, the nearest rank below.
func quantile(vals []float64, q float64) float64 {
	slices.Sort(vals)
	return vals[int(q*float64(len(vals)-1))]
}

func maxScale(s Splat) float32 { return max(s.Scale[0], s.Scale[1], s.Scale[2]) }

// Ups are the axes Orient turns to +Y.
var Ups = []string{"y", "-y", "z", "-z", "x", "-x"}

// upRotation is the quarter or half turn taking axis up to +Y, as a matrix and a quaternion: about X for the Y and Z axes, about Z for X.
func upRotation(up string) ([3][3]float64, [4]float64, error) {
	h := math.Sqrt(0.5)
	switch up {
	case "y":
		return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, [4]float64{1, 0, 0, 0}, nil
	case "-y":
		return [3][3]float64{{1, 0, 0}, {0, -1, 0}, {0, 0, -1}}, [4]float64{0, 1, 0, 0}, nil
	case "z":
		return [3][3]float64{{1, 0, 0}, {0, 0, 1}, {0, -1, 0}}, [4]float64{h, -h, 0, 0}, nil
	case "-z":
		return [3][3]float64{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}}, [4]float64{h, h, 0, 0}, nil
	case "x":
		return [3][3]float64{{0, -1, 0}, {1, 0, 0}, {0, 0, 1}}, [4]float64{h, 0, 0, h}, nil
	case "-x":
		return [3][3]float64{{0, 1, 0}, {-1, 0, 0}, {0, 0, 1}}, [4]float64{h, 0, 0, -h}, nil
	}
	return [3][3]float64{}, [4]float64{}, fmt.Errorf("gsplat: up axis must be one of y, -y, z, -z, x or -x, got %q", up)
}

// Orient turns the cloud so that its axis up points along +Y, as glTF and kiln's scenes stand: positions, splat rotations and the higher spherical harmonics, so view-dependent colour turns with it.
func (c *Cloud) Orient(up string) error {
	m, r, err := upRotation(up)
	if err != nil {
		return err
	}
	if up == "y" {
		return nil
	}
	shm := shRotations(m)
	for i := range c.Splats {
		s := &c.Splats[i]
		p := [3]float64{float64(s.Pos[0]), float64(s.Pos[1]), float64(s.Pos[2])}
		for k := range 3 {
			s.Pos[k] = float32(m[k][0]*p[0] + m[k][1]*p[1] + m[k][2]*p[2])
		}
		s.Rot = unitQuat(quatMul(r, [4]float64{float64(s.Rot[0]), float64(s.Rot[1]), float64(s.Rot[2]), float64(s.Rot[3])}))
		if c.RestPerChannel > 0 {
			rotateRest(c.rest(i), c.RestPerChannel, shm)
		}
	}
	return nil
}

func quatMul(a, b [4]float64) [4]float64 {
	return [4]float64{
		a[0]*b[0] - a[1]*b[1] - a[2]*b[2] - a[3]*b[3],
		a[0]*b[1] + a[1]*b[0] + a[2]*b[3] - a[3]*b[2],
		a[0]*b[2] - a[1]*b[3] + a[2]*b[0] + a[3]*b[1],
		a[0]*b[3] + a[1]*b[2] - a[2]*b[1] + a[3]*b[0],
	}
}

// Crop keeps the splats whose centres lie within lo..hi and returns how many it removed.
func (c *Cloud) Crop(lo, hi [3]float64) int {
	return c.keep(func(i int) bool {
		p := c.Splats[i].Pos
		for k := range 3 {
			if float64(p[k]) < lo[k] || float64(p[k]) > hi[k] {
				return false
			}
		}
		return true
	})
}

// DropTransparent removes the splats of opacity below minOpacity and returns how many.
func (c *Cloud) DropTransparent(minOpacity float64) int {
	return c.keep(func(i int) bool { return float64(c.Splats[i].Opacity) >= minOpacity })
}

// DropLarge removes the splats whose largest standard deviation is more than factor times the median one, the stretched floaters training leaves in empty space, and returns how many.
func (c *Cloud) DropLarge(factor float64) int {
	if len(c.Splats) == 0 {
		return 0
	}
	vals := make([]float64, len(c.Splats))
	for i, s := range c.Splats {
		vals[i] = float64(maxScale(s))
	}
	limit := factor * quantile(vals, 0.5)
	return c.keep(func(i int) bool { return float64(maxScale(c.Splats[i])) <= limit })
}

// OutlierNeighbours is how many nearest neighbours DropIsolated averages the distance to.
const OutlierNeighbours = 8

// DropIsolated removes the splats far from their neighbours, as PCL's statistical outlier removal does: those whose mean distance to their OutlierNeighbours nearest splats is more than std standard deviations above the mean of that distance over the cloud. It returns how many it removed.
func (c *Cloud) DropIsolated(std float64) int {
	n := len(c.Splats)
	if n <= OutlierNeighbours {
		return 0
	}
	d := meanNeighbourDistance(c.Splats, OutlierNeighbours)
	mean, sqs := 0.0, 0.0
	for _, v := range d {
		mean += v
	}
	mean /= float64(n)
	for _, v := range d {
		sqs += (v - mean) * (v - mean)
	}
	limit := mean + std*math.Sqrt(sqs/float64(n))
	return c.keep(func(i int) bool { return d[i] <= limit })
}

// maxRing bounds how many cells out the neighbour search looks; a splat with fewer than k neighbours within it counts the missing ones at that distance, far enough to mark it isolated.
const maxRing = 16

// meanNeighbourDistance returns each splat's mean distance to its k nearest other splats, searched on a uniform grid sized so that a cell holds about k splats of the cloud's central 98%.
func meanNeighbourDistance(splats []Splat, k int) []float64 {
	n := len(splats)
	var lo, hi [3]float64
	vals := make([]float64, n)
	for a := range 3 {
		for i, s := range splats {
			vals[i] = float64(s.Pos[a])
		}
		lo[a], hi[a] = quantile(vals, 0.01), quantile(vals, 0.99)
	}
	vol := 1.0
	ext := 0.0
	for a := range 3 {
		vol *= max(hi[a]-lo[a], 1e-9)
		ext = max(ext, hi[a]-lo[a])
	}
	h := math.Cbrt(vol * float64(k) / float64(n))
	if h <= 0 || math.IsNaN(h) {
		h = max(ext, 1e-6) / 64
	}
	type key [3]int32
	cellOf := func(p [3]float32) key {
		var c key
		for a := range 3 {
			c[a] = int32(math.Floor(float64(p[a]) / h))
		}
		return c
	}
	order := make([]int32, n)
	keys := make([]key, n)
	for i, s := range splats {
		order[i] = int32(i)
		keys[i] = cellOf(s.Pos)
	}
	slices.SortFunc(order, func(a, b int32) int {
		ka, kb := keys[a], keys[b]
		for x := range 3 {
			if c := cmp.Compare(ka[x], kb[x]); c != 0 {
				return c
			}
		}
		return cmp.Compare(a, b)
	})
	cells := map[key][2]int32{}
	for i := 0; i < n; {
		j := i
		for j < n && keys[order[j]] == keys[order[i]] {
			j++
		}
		cells[keys[order[i]]] = [2]int32{int32(i), int32(j)}
		i = j
	}
	out := make([]float64, n)
	best := make([]float64, 0, k)
	for i, s := range splats {
		best = best[:0]
		c := keys[i]
		visit := func(dx, dy, dz int32) {
			span, ok := cells[key{c[0] + dx, c[1] + dy, c[2] + dz}]
			if !ok {
				return
			}
			for _, j := range order[span[0]:span[1]] {
				if int(j) == i {
					continue
				}
				q := splats[j].Pos
				d := math.Sqrt(sq(float64(q[0]-s.Pos[0])) + sq(float64(q[1]-s.Pos[1])) + sq(float64(q[2]-s.Pos[2])))
				if len(best) < k {
					best = append(best, d)
					slices.Sort(best)
				} else if d < best[k-1] {
					best[k-1] = d
					slices.Sort(best)
				}
			}
		}
		for r := int32(0); r <= maxRing; r++ {
			for dz := -r; dz <= r; dz++ {
				for dy := -r; dy <= r; dy++ {
					if dz == -r || dz == r || dy == -r || dy == r {
						for dx := -r; dx <= r; dx++ {
							visit(dx, dy, dz)
						}
					} else {
						visit(-r, dy, dz)
						visit(r, dy, dz)
					}
				}
			}
			// Every splat in ring r+1 or beyond is at least r·h away.
			if len(best) == k && best[k-1] <= float64(r)*h {
				break
			}
		}
		sum := 0.0
		for _, d := range best {
			sum += d
		}
		sum += float64(k-len(best)) * float64(maxRing) * h
		out[i] = sum / float64(k)
	}
	return out
}

func sq(x float64) float64 { return x * x }

// Decimate keeps the target splats of greatest Importance, the earlier splat first among equals, in their original order, and returns how many it removed.
func (c *Cloud) Decimate(target int) (int, error) {
	if target < 1 {
		return 0, errors.New("gsplat: the decimation target must be at least 1 splat")
	}
	n := len(c.Splats)
	if target >= n {
		return 0, nil
	}
	order := make([]int, n)
	imp := make([]float64, n)
	for i, s := range c.Splats {
		order[i] = i
		imp[i] = s.Importance()
	}
	slices.SortFunc(order, func(a, b int) int {
		if c := cmp.Compare(imp[b], imp[a]); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	keep := make([]bool, n)
	for _, i := range order[:target] {
		keep[i] = true
	}
	return c.keep(func(i int) bool { return keep[i] }), nil
}

// Center moves the cloud so the per-axis median of its centres sits on the origin and returns the offset it added.
func (c *Cloud) Center() [3]float64 {
	if len(c.Splats) == 0 {
		return [3]float64{}
	}
	med := c.Stats().Median
	var off [3]float64
	for k := range 3 {
		off[k] = -med[k]
	}
	for i := range c.Splats {
		for k := range 3 {
			c.Splats[i].Pos[k] = float32(float64(c.Splats[i].Pos[k]) + off[k])
		}
	}
	return off
}
