package basebody

import "math"

// Lid moves one eye's lids: Upper and Lower give where the margin's point at u (0 the inner corner, 1 the outer) goes, in world X and Y; nil leaves that lid at rest. The two loops behind the upper margin and the one behind the lower follow part of the way, and the margin's roll into the socket flattens as the lids meet.
type Lid struct {
	Upper, Lower func(u float64) V2
}

// Pose is a state of the head's skin: the lids, the lips, the jaw turned down by Jaw radians, Puff pushing the cheeks out by that many metres and Sneer lifting the nose's sides.
type Pose struct {
	Lids [2]Lid
	// Lips gives where the lips' seam point at u (0 the right corner, 1 the left) goes on the upper and the lower lip, in world X and Y; the corners take the upper. The rings behind follow part of the way, and the jaw leaves them to it; nil leaves the lips to the jaw.
	Lips  func(u float64) (upper, lower V2)
	Jaw   float64
	JawX  float64 // turn about Y, radians, toward the character's left
	JawZ  float64 // forward, metres
	Puff  float64
	Sneer [2]float64
}

// upperFollow and lowerFollow are how much of the margin's move each upper and lower lid loop takes.
var (
	upperFollow = []float64{1, 0.72, 0.36}
	lowerFollow = []float64{1, 0.45}
	lipFollow   = []float64{1, 0.85, 0.6, 0.3}
)

// Posed is where every vertex of the head lies in pose p.
func (h *Head) Posed(p Pose) []V3 {
	out := append([]V3(nil), h.Pos...)
	s := &h.Spec
	for k := range 2 {
		lid := p.Lids[k]
		if lid.Upper == nil && lid.Lower == nil {
			continue
		}
		l := &h.Eyes[k]
		rest := s.Eyes[k]
		up, lo := polyline(rest.Upper), polyline(rest.Lower)
		M := len(l.Rings[0])
		// Each point's move in front-face coordinates, from where its margin point goes.
		for j := range M {
			isUp := l.Upper[j] && j != l.Corner[0] && j != l.Corner[1]
			isCorner := j == l.Corner[0] || j == l.Corner[1]
			if isCorner {
				continue
			}
			u := l.U[j]
			var to, from V2
			var follow []float64
			switch {
			case isUp && lid.Upper != nil:
				to, from, follow = lid.Upper(u), up(u), upperFollow
			case !isUp && lid.Lower != nil:
				to, from, follow = lid.Lower(u), lo(u), lowerFollow
			default:
				continue
			}
			// How open the eye is at u, against its rest opening: the margin's roll goes as it closes.
			restGap := up(u)[1] - lo(u)[1]
			var otherTo V2
			if isUp {
				otherTo = lo(u)
				if lid.Lower != nil {
					otherTo = lid.Lower(u)
				}
			} else {
				otherTo = up(u)
				if lid.Upper != nil {
					otherTo = lid.Upper(u)
				}
			}
			open := 1.0
			if restGap > 1e-6 {
				open = min(max(math.Abs(to[1]-otherTo[1])/restGap, 0), 1)
			}
			ab0, err0 := s.FrontAB(from[0], from[1])
			ab1, err1 := s.FrontAB(to[0], to[1])
			if err0 != nil || err1 != nil {
				continue
			}
			d := V2{ab1[0] - ab0[0], ab1[1] - ab0[1]}
			for rk, f := range follow {
				v := l.Rings[rk][j]
				ab := l.ab[rk][j]
				ab = V2{ab[0] + d[0]*f, ab[1] + d[1]*f}
				q := s.FrontPoint(ab[0], ab[1])
				if rk < len(lidRoll) {
					q = tuck(h.EyeCenter[k], h.EyeRadius[k], q, lidRoll[rk]*open)
				}
				out[v] = q
			}
		}
	}
	if p.Puff != 0 || p.Sneer != [2]float64{} {
		for v, q := range out {
			if !h.onFront[v] {
				continue
			}
			mouthY := s.Mouth.Seam[len(s.Mouth.Seam)/2][1]
			for side := -1.0; side <= 1; side += 2 {
				// The cheek's centre, beside the mouth and up toward the eye.
				cx := s.Shape.CX + side*0.042
				cy := mouthY + 0.012
				d := math.Hypot(q[0]-cx, (q[1]-cy)*0.8) / 0.03
				if p.Puff != 0 && d < 1 {
					w := (1 - d*d) * (1 - d*d)
					out[v] = add(out[v], scale(h.Nrm[v], p.Puff*w))
				}
				k := 0
				if side > 0 {
					k = 1
				}
				if p.Sneer[k] != 0 {
					nx := s.Nose[0] + side*0.006
					d := math.Hypot(q[0]-nx, q[1]-(s.Nose[1]+0.004)) / 0.009
					if d < 1 {
						w := (1 - d*d) * (1 - d*d)
						out[v][1] += p.Sneer[k] * w
					}
				}
			}
		}
	}
	var lips map[int]bool
	if p.Lips != nil {
		lips = map[int]bool{}
		l := &h.Mouth
		seam := polyline(s.Mouth.Seam)
		for j := range l.Rings[0] {
			u := l.U[j]
			up, lo := p.Lips(u)
			to := lo
			if l.Upper[j] {
				to = up
			}
			from := seam(u)
			ab0, err0 := s.FrontAB(from[0], from[1])
			ab1, err1 := s.FrontAB(to[0], to[1])
			if err0 != nil || err1 != nil {
				continue
			}
			d := V2{ab1[0] - ab0[0], ab1[1] - ab0[1]}
			for rk, f := range lipFollow {
				v := l.Rings[rk][j]
				ab := l.ab[rk][j]
				out[v] = s.FrontPoint(ab[0]+d[0]*f, ab[1]+d[1]*f)
				lips[v] = true
			}
		}
	}
	if p.Jaw != 0 || p.JawX != 0 || p.JawZ != 0 {
		for v := range out {
			if w := h.Jaw[v]; w > 0 && !lips[v] {
				out[v] = add(out[v], scale(sub(h.JawTurn(out[v], p.Jaw, p.JawX, p.JawZ), out[v]), w))
			}
		}
	}
	return out
}

// JawTurn is where q goes when the jaw opens by open radians, turns toward the character's left by side radians and slides forward by fwd metres, about JawPivot.
func (h *Head) JawTurn(q V3, open, side, fwd float64) V3 {
	d := sub(q, h.JawPivot)
	// Open: the chin goes down, about the X axis.
	c, s := math.Cos(open), math.Sin(open)
	d = V3{d[0], d[1]*c - d[2]*s, d[1]*s + d[2]*c}
	c, s = math.Cos(side), math.Sin(side)
	d = V3{d[0]*c + d[2]*s, d[1], -d[0]*s + d[2]*c}
	return add(add(h.JawPivot, d), V3{0, 0, fwd})
}

// Mesh is the head's skin as an indexed mesh with no unused vertices: its positions, normals and UVs at rest, its quads, and for every kept vertex its index among Head.Pos.
type Mesh struct {
	Pos   []V3
	Nrm   []V3
	UV    []V2
	Quads [][4]int
	From  []int
}

// Mesh drops the vertices no quad uses, those of the grid the patches replaced.
func (h *Head) Mesh() Mesh {
	used := make([]int, len(h.Pos))
	for i := range used {
		used[i] = -1
	}
	var m Mesh
	for _, q := range h.Quads {
		var nq [4]int
		for c, v := range q {
			if used[v] < 0 {
				used[v] = len(m.Pos)
				m.Pos = append(m.Pos, h.Pos[v])
				m.Nrm = append(m.Nrm, h.Nrm[v])
				m.UV = append(m.UV, h.UV[v])
				m.From = append(m.From, v)
			}
			nq[c] = used[v]
		}
		m.Quads = append(m.Quads, nq)
	}
	return m
}

// SkinAt is the skin seen from the front at world (x, y) and its normal, from the head's front face, before the nose.
func (h *Head) SkinAt(x, y float64) (V3, V3, bool) {
	ab, err := h.Spec.FrontAB(x, y)
	if err != nil {
		return V3{}, V3{}, false
	}
	p := h.Spec.FrontPoint(ab[0], ab[1])
	return p, h.Spec.Shape.normal(p), true
}
