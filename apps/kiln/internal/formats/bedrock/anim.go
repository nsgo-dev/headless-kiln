package bedrock

import (
	"math"
	"strconv"
	"strings"
)

// clipKeys is one clip as Bedrock keys it: per bone, the rotation (ZYX degrees added to the rest rotation), position (units added to the pivot's offset from its parent's, in the parent's frame) and scale (times the rest scale) at every time, in Bedrock's frame, nil where a channel never leaves rest.
type clipKeys struct {
	name   string
	times  []float64
	length float64
	loop   bool
	bones  []boneKeys
}

type boneKeys struct {
	bone          int
	rot, pos, scl []Vec3
}

// keys converts m's clips to Bedrock keys.
func (g *geo) keys(m *Model) []clipKeys {
	var out []clipKeys
	for _, c := range m.Clips {
		if len(c.Times) == 0 || len(c.Poses) != len(c.Times) {
			continue
		}
		ck := clipKeys{name: c.Name, length: round4(c.Times[len(c.Times)-1])}
		for _, t := range c.Times {
			ck.times = append(ck.times, round4(t))
		}
		n := len(g.bones)
		rot, pos, scl := make([][]Vec3, n), make([][]Vec3, n), make([][]Vec3, n)
		prev := append([]Vec3(nil), g.rest...)
		for k := range c.Times {
			pose := c.Poses[k]
			for i := range n {
				b := &g.bones[i]
				p := pose[i]
				q := qnorm(p.Rot)
				var off Vec3
				if b.parent < 0 {
					off = sub(scale(turn(p.Origin), UnitsPerMetre), b.pivot)
				} else {
					pp := pose[b.parent]
					pq := qnorm(pp.Rot)
					q = qmul(qconj(pq), q)
					off = sub(scale(turn(qrot(qconj(pq), sub(p.Origin, pp.Origin))), UnitsPerMetre), sub(b.pivot, g.bones[b.parent].pivot))
				}
				e := eulerNear(turnQ(q), prev[i])
				prev[i] = e
				rot[i] = append(rot[i], round4v(mirrorRot(degrees(sub(e, g.rest[i])))))
				pos[i] = append(pos[i], round4v(mirror(off)))
				scl[i] = append(scl[i], round4v(p.Scale))
			}
		}
		ck.loop = len(c.Times) > 1
		for i := range n {
			bk := boneKeys{bone: i}
			if !constant(rot[i], Vec3{}, 1e-3) {
				bk.rot = rot[i]
			}
			if !constant(pos[i], Vec3{}, 1e-4) {
				bk.pos = pos[i]
			}
			if !constant(scl[i], Vec3{1, 1, 1}, 1e-4) {
				bk.scl = scl[i]
			}
			if bk.rot == nil && bk.pos == nil && bk.scl == nil {
				continue
			}
			ck.bones = append(ck.bones, bk)
			last := len(c.Times) - 1
			if !near(rot[i][0], rot[i][last], 0.5) || !near(pos[i][0], pos[i][last], 0.01) || !near(scl[i][0], scl[i][last], 1e-3) {
				ck.loop = false
			}
		}
		out = append(out, ck)
	}
	return out
}

func near(a, b Vec3, tol float64) bool {
	return math.Abs(a[0]-b[0]) <= tol && math.Abs(a[1]-b[1]) <= tol && math.Abs(a[2]-b[2]) <= tol
}

func constant(vs []Vec3, v Vec3, tol float64) bool {
	for _, x := range vs {
		if !near(x, v, tol) {
			return false
		}
	}
	return true
}

// timeKey formats a key time as Bedrock's files write it, with a decimal point.
func timeKey(t float64) string {
	s := strconv.FormatFloat(t, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// animName is a clip's Bedrock name, animation.<model>.<clip>, lower case with only the characters Bedrock names allow.
func animName(identifier, clip string) string {
	return "animation." + strings.TrimPrefix(identifier, "geometry.") + "." + sanitizeName(clip)
}

// Identifier is the geometry identifier of a model named name: geometry.<name>, lower case with only the characters Bedrock names allow.
func Identifier(name string) string { return "geometry." + sanitizeName(name) }

func sanitizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "clip"
	}
	return b.String()
}
