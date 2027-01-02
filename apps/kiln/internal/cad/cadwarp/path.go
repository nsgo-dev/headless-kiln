package cadwarp

import (
	"encoding/json"
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Frame is where the coordinates of a warp stand: their origin and their axes.
type Frame struct{ O, X, Y, Z cadcore.Vec3 }

// To is where the point v of the frame lies.
func (f *Frame) To(v cadcore.Vec3) cadcore.Vec3 {
	return f.O.Add(f.X.Scale(v.X)).Add(f.Y.Scale(v.Y)).Add(f.Z.Scale(v.Z))
}

// From is the point p in the coordinates of the frame.
func (f *Frame) From(p cadcore.Vec3) cadcore.Vec3 {
	r, yz := p.Sub(f.O), f.Y.Cross(f.Z)
	d := 1 / f.X.Dot(yz)
	return cadcore.Vec3{X: r.Dot(yz) * d, Y: r.Dot(f.Z.Cross(f.X)) * d, Z: r.Dot(f.X.Cross(f.Y)) * d}
}

// Leg is one warp on a part: a field in the frame of what it bends, and the axis of the body that the part belongs to when that stands by itself (Field.Upright).
type Leg struct {
	Frame Frame
	Field *Field
	Body  *cadcore.Vec3
}

// At is where the leg takes p.
func (l *Leg) At(p cadcore.Vec3) cadcore.Vec3 {
	if p = l.Frame.From(p); l.Body != nil {
		return l.Frame.To(l.Field.Upright(p, *l.Body))
	}
	return l.Frame.To(l.Field.At(p))
}

// Path is the warps on a part, the innermost first.
type Path []Leg

// At is where the path takes p.
func (w Path) At(p cadcore.Vec3) cadcore.Vec3 {
	for i := range w {
		p = w[i].At(p)
	}
	return p
}

// Back is the point that the path takes to p, and whether it found one.
func (w Path) Back(p cadcore.Vec3) (cadcore.Vec3, bool) {
	for i := len(w) - 1; i >= 0; i-- {
		l := &w[i]
		wide := l.Field.Reach() * l.Frame.X.Len()
		from, off := p, l.At(p).Sub(p)
		// Newton's steps, no longer than a tenth of the whole.
		for range 40 {
			if off.Len() < 1e-7*wide {
				break
			}
			x, y, z := Turn(l.At, from, 1e-5*wide)
			yz := y.Cross(z)
			d := x.Dot(yz)
			if math.Abs(d) < 1e-9 {
				return p, false
			}
			by := cadcore.Vec3{X: off.Dot(yz), Y: off.Dot(z.Cross(x)), Z: off.Dot(x.Cross(y))}.Scale(1 / d)
			if n := by.Len(); n > wide/10 {
				by = by.Scale(wide / 10 / n)
			}
			from = from.Sub(by)
			off = l.At(from).Sub(p)
		}
		if !(off.Len() < 1e-4*wide) {
			return p, false
		}
		p = from
	}
	return p, true
}

// Moved is the path in coordinates that are scale times as large and then lie by further along.
func (w Path) Moved(scale float64, by cadcore.Vec3) Path {
	if w == nil {
		return nil
	}
	out := make(Path, len(w))
	for i, l := range w {
		l.Frame = Frame{O: l.Frame.O.Scale(scale).Add(by), X: l.Frame.X.Scale(scale), Y: l.Frame.Y.Scale(scale), Z: l.Frame.Z.Scale(scale)}
		out[i] = l
	}
	return out
}

type vec3 [3]float32

func thin(v cadcore.Vec3) vec3 { return vec3{float32(v.X), float32(v.Y), float32(v.Z)} }
func (v vec3) wide() cadcore.Vec3 {
	return cadcore.Vec3{X: float64(v[0]), Y: float64(v[1]), Z: float64(v[2])}
}

// legDoc is a Leg as it is written.
type legDoc struct {
	Frame [4]vec3   `json:"frame"`
	Up    int       `json:"up"`
	Body  *vec3     `json:"body,omitempty"`
	Steps []stepDoc `json:"steps"`
}

type stepDoc struct {
	Kind   string  `json:"kind"`
	Amount float32 `json:"amount,omitempty"`
	Axis   int     `json:"axis"`
	Toward int     `json:"toward,omitempty"`
	Back   bool    `json:"back,omitempty"`
	Whole  bool    `json:"whole,omitempty"`
	Line   []vec3  `json:"line,omitempty"`
	Lo     vec3    `json:"lo"`
	Hi     vec3    `json:"hi"`
}

// MarshalJSON writes the leg as a file carries it.
func (l Leg) MarshalJSON() ([]byte, error) {
	d := legDoc{Frame: [4]vec3{thin(l.Frame.O), thin(l.Frame.X), thin(l.Frame.Y), thin(l.Frame.Z)}, Up: l.Field.up}
	if l.Body != nil {
		v := thin(*l.Body)
		d.Body = &v
	}
	for _, s := range l.Field.steps {
		sd := stepDoc{Kind: s.Kind, Amount: float32(s.Amount), Axis: s.Axis, Toward: s.Toward, Back: s.Back, Whole: s.Whole, Lo: thin(s.lo), Hi: thin(s.hi)}
		for _, p := range s.Line {
			sd.Line = append(sd.Line, thin(p))
		}
		d.Steps = append(d.Steps, sd)
	}
	return json.Marshal(d)
}

// UnmarshalJSON reads a leg from a file, which may hold anything.
func (l *Leg) UnmarshalJSON(raw []byte) error {
	var d legDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		return err
	}
	bad := errors.New("not the warp of a part")
	axis := func(a int) bool { return a >= 0 && a < 3 }
	*l = Leg{Frame: Frame{d.Frame[0].wide(), d.Frame[1].wide(), d.Frame[2].wide(), d.Frame[3].wide()}, Field: &Field{up: d.Up}}
	if det := l.Frame.X.Dot(l.Frame.Y.Cross(l.Frame.Z)); !axis(d.Up) || len(d.Steps) == 0 || !(math.Abs(det) > 1e-18) {
		return bad
	}
	if d.Body != nil {
		v := d.Body.wide()
		l.Body = &v
	}
	for i, sd := range d.Steps {
		s := step{Step: Step{Kind: sd.Kind, Amount: float64(sd.Amount), Axis: sd.Axis, Toward: sd.Toward, Back: sd.Back, Whole: sd.Whole}, lo: sd.Lo.wide(), hi: sd.Hi.wide(), up: d.Up}
		if !axis(s.Axis) || !axis(s.Toward) || len(sd.Line) == 1 {
			return bad
		}
		for _, p := range sd.Line {
			s.Line = append(s.Line, p.wide())
		}
		if s.Line != nil {
			s.line = newLine(s.Line, s.Axis)
		}
		if i == 0 {
			l.Field.box = cadcore.BBox{Min: s.lo, Max: s.hi}
		}
		l.Field.steps = append(l.Field.steps, s)
	}
	return nil
}
