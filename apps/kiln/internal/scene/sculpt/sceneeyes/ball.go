package sceneeyes

import (
	"math"
	"regexp"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

var (
	ballName = regexp.MustCompile(`^eye(s|balls?|_?whites?)?([._-]?(l|r|left|right|[0-9]+))?$`)
	lidName  = regexp.MustCompile(`brow|lash|lid|ring|socket|rim|hole`)
	// ownName is a shape that moves eyes of an author's own making.
	ownName = regexp.MustCompile(`blink|wink|eye|lid|look`)
)

// IsBall reports whether p is a plain eye: a sphere or an ellipsoid whose name says it is one.
func IsBall(p *scenesculpt.SculptPrimitive) bool {
	sh, op := lower(p.Shape), lower(p.Op)
	return (sh == "sphere" || sh == "ellipsoid") && (op == "" || op == "union") && ballName.MatchString(lower(p.Name))
}

// RoundsEye reports whether the primitive name beside a plain eye is no part of it: a brow, a lid or a ring about it.
func RoundsEye(name string) bool { return lidName.MatchString(lower(name)) }

// Ball is a plain eye, as the sculpt's surfaces see it: at Pos with the axes of Rot's columns and Radii along them. What lies on it, a pupil or a glint, moves with it. Axis and Deforms are a Lens's.
type Ball struct {
	Pos, Radii [3]float64
	Rot        [3][3]float64
	Axis       int
	Deforms    []*scenesculpt.CompiledDeform
	// Fused is whether the eye is one surface with the face, which stretches after it.
	Fused bool
	// Free is whether the eye stands clear of the face, on a stalk, and so turns but never closes.
	Free bool
}

// ballShut is how high a shut ball is, of its open height, and ballTurn how far a full look turns it, in radians.
const (
	ballShut = .1
	ballTurn = .38
)

// own is p in the ball's own axes, where the ball is the unit sphere.
func (b *Ball) own(p [3]float64) (q [3]float64) {
	d := scenecore3.Sub3(p, b.Pos)
	for c := range 3 {
		for r := range 3 {
			q[c] += b.Rot[r][c] * d[r]
		}
		q[c] /= b.Radii[c]
	}
	return q
}

func (b *Ball) world(q [3]float64) [3]float64 {
	p := b.Pos
	for r := range 3 {
		for c := range 3 {
			p[r] += b.Rot[r][c] * q[c] * b.Radii[c]
		}
	}
	return p
}

// High is half the ball's height.
func (b *Ball) High() float64 {
	high := 0.0
	for c := range 3 {
		high += b.Rot[1][c] * b.Rot[1][c] * b.Radii[c] * b.Radii[c]
	}
	return math.Sqrt(high)
}

// shut is where at, of the open eye or its face, lies when it closes: in a line a little under the ball's middle.
func (b *Ball) shut(at [3]float64) [3]float64 {
	at[1] = b.Pos[1] - .25*b.High() + ballShut*(at[1]-b.Pos[1])
	return at
}

// written is p where the file puts it, before the deforms, on the written side of a mirror.
func (b *Ball) written(p [3]float64) (at [3]float64, mirrored bool) {
	at = p
	for i := len(b.Deforms) - 1; i >= 0; i-- {
		at[0], at[1], at[2] = b.Deforms[i].Inv(at[0], at[1], at[2])
	}
	if b.Axis >= 0 {
		m := at
		m[b.Axis] = -m[b.Axis]
		if scenesculpt.Norm3(b.own(m)) < scenesculpt.Norm3(b.own(at)) {
			return m, true
		}
	}
	return at, false
}

// placed is share of the way from at to to, mirrored and deformed back.
func (b *Ball) placed(at, to [3]float64, share float64, mirrored bool) [3]float64 {
	for c := range 3 {
		to[c] = at[c] + (to[c]-at[c])*share
	}
	if mirrored {
		to[b.Axis] = -to[b.Axis]
	}
	for _, d := range b.Deforms {
		to = d.Fwd(to)
	}
	return to
}

// Under is where p of the face goes that the open ball hides, or that lies close round it, as the ball closes; the caller moves it back onto the face.
func (b *Ball) Under(p [3]float64) [3]float64 {
	at, mirrored := b.written(p)
	t := min(max((scenesculpt.Norm3(b.own(at))-1.15)/.65, 0), 1)
	if t >= 1 || b.Free {
		return p
	}
	return b.placed(at, b.shut(at), 1-t*t*(3-2*t), mirrored)
}

// Move is where the vertex p goes as the eye closes (shut) or turns to look.
func (b *Ball) Move(shut bool, look [2]float64, p [3]float64) [3]float64 {
	if shut && b.Free {
		return p
	}
	at, mirrored := b.written(p)
	q := b.own(at)
	far := scenesculpt.Norm3(q)
	share := 1.0
	switch {
	case b.Fused:
		t := min(max((far-1.1)/.7, 0), 1)
		share = 1 - t*t*(3-2*t)
	case far > 1.6:
		share = 0
	}
	if share <= 0 {
		return p
	}
	var to [3]float64
	if shut {
		to = b.shut(at)
	} else {
		if mirrored && b.Axis == 0 {
			look[0] = -look[0]
		}
		// The figure faces +Z: a look to the viewer's right turns the front of the ball to +X, and one up to +Y.
		sy, cy := math.Sincos(look[0] * ballTurn)
		sp, cp := math.Sincos(look[1] * ballTurn)
		x, y, z := [3]float64{}, [3]float64{}, [3]float64{}
		for c := range 3 {
			x[c], y[c], z[c] = b.Rot[0][c], b.Rot[1][c], b.Rot[2][c]
		}
		dx, dy, dz := scenecore3.Dot3(q, x), scenecore3.Dot3(q, y), scenecore3.Dot3(q, z)
		if b.Fused {
			// The front turns, and the white stretches between it and the face it has grown into.
			t := min(max((dz/max(far, 1e-9)-.3)/.5, 0), 1)
			share *= t * t * (3 - 2*t)
		}
		dx, dz = dx*cy+dz*sy, dz*cy-dx*sy
		dy, dz = dy*cp+dz*sp, dz*cp-dy*sp
		for c := range 3 {
			q[c] = dx*x[c] + dy*y[c] + dz*z[c]
		}
		to = b.world(q)
	}
	return b.placed(at, to, share, mirrored)
}
