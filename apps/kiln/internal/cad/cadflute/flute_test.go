package cadflute

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

func pipe(t *testing.T) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Pipe(1, .9, 3, 48)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// sound fails unless m is one closed solid that goes through itself nowhere.
func sound(t *testing.T, m *cadcore.PolyMesh) cadcore.TopologyReport {
	t.Helper()
	rep := m.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("not closed: %+v", rep)
	}
	if n, at := m.SelfIntersections(); n > 0 {
		t.Fatalf("%d faces go through others, at %v", n, at)
	}
	return rep
}

// highest is the greatest distance from the y axis of m's vertices between two heights and two angles, in degrees from +z to +x.
func highest(m *cadcore.PolyMesh, y0, y1, from, to float64) float64 {
	hi := 0.0
	for _, v := range m.Verts {
		if a := math.Atan2(v.X, v.Z) * 180 / math.Pi; v.Y >= y0 && v.Y <= y1 && a >= from && a <= to {
			hi = max(hi, math.Hypot(v.X, v.Z))
		}
	}
	return hi
}

// TestColumn flutes a pipe all round: the ridges keep the size it was drawn with, the channels are as deep as asked, both walls move alike and the ends stay round.
func TestColumn(t *testing.T) {
	m := pipe(t)
	before := sound(t, m)
	out, err := Work(m, Options{Count: 16, Depth: .05, Axis: 1, From: .1, To: .9, Fan: 1})
	if err != nil {
		t.Fatal(err)
	}
	after := sound(t, out)
	if after.Volume >= before.Volume || after.Volume < .8*before.Volume {
		t.Errorf("the volume goes from %.3f to %.3f", before.Volume, after.Volume)
	}
	if hi := highest(out, -1.05, 1.05, -180, 180); math.Abs(hi-1) > 1e-6 {
		t.Errorf("the ridges stand at %.4f, want 1", hi)
	}
	outer := math.Inf(1)
	for _, v := range out.Verts {
		if r := math.Hypot(v.X, v.Z); math.Abs(v.Y) < 1.05 && r > .93 {
			outer = min(outer, r)
		}
	}
	if math.Abs(outer-.95) > .004 {
		t.Errorf("the channels go down to %.4f, want .95", outer)
	}
	for _, v := range out.Verts {
		if r := math.Hypot(v.X, v.Z); math.Abs(v.Y) > 1.45 && math.Abs(r-1) > .004 && math.Abs(r-.9) > .004 {
			t.Fatalf("the rim is no longer round: %.4f at %v", r, v)
		}
	}
}

// TestFan lays a row over part of the way round that is half as wide at its foot: nothing beside it moves.
func TestFan(t *testing.T) {
	out, err := Work(pipe(t), Options{Count: 7, Depth: -.04, Axis: 1, From: .2, To: 1, Fan: .5, Arc: math.Pi / 2, Turn: math.Pi / 2})
	if err != nil {
		t.Fatal(err)
	}
	sound(t, out)
	if hi := highest(out, .9, 1.5, 50, 130); math.Abs(hi-1.04) > .002 {
		t.Errorf("the beads stand up to %.4f, want 1.04", hi)
	}
	if hi := highest(out, .9, 1.5, -180, 44); hi > 1+1e-9 {
		t.Errorf("the pipe swells to %.4f beside the row", hi)
	}
	// Three tenths up, the row is about half as wide.
	if hi := highest(out, -.8, -.7, 50, 62); hi > 1+1e-9 {
		t.Errorf("the pipe swells to %.4f beside the foot of the fan", hi)
	}
	if hi := highest(out, -.8, -.5, 70, 110); hi < 1.02 {
		t.Errorf("the foot of the fan stands up to %.4f only", hi)
	}
}

// TestPlate flutes a plate that goes part of the way round without saying where: the row takes all of it and leaves its sides where they are.
func TestPlate(t *testing.T) {
	m, err := cadcore.Revolve([]cadcore.Vec2{{X: .9, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: .9, Y: 1}}, 12, 1.2)
	if err != nil {
		t.Fatal(err)
	}
	sound(t, m)
	out, err := Work(m, Options{Count: 5, Depth: .04, Axis: 1, From: .1, To: .9, Fan: 1})
	if err != nil {
		t.Fatal(err)
	}
	sound(t, out)
	r := &row{Options: Options{Axis: 1}}
	turn, arc := r.extent(m, 1e-9)
	if math.Abs(arc-1.2) > 1e-6 {
		t.Fatalf("the plate goes %.4f round, want 1.2", arc)
	}
	low := 0
	for _, v := range out.Verts {
		if d := 1 - math.Hypot(v.X, v.Z); v.Y > .2 && v.Y < .8 && d > .03 && d < .05 {
			low++
			r.Turn = turn
			if a := math.Abs(r.turn(v, 0)); a > .6-.1 {
				t.Errorf("a channel lies %.3f off the middle, over the side", a)
			}
		}
	}
	if low < 5 {
		t.Errorf("%d places are deep in a channel", low)
	}
}

// TestSlant flutes a pipe with a slanted top: the flutes end as far from it all round.
func TestSlant(t *testing.T) {
	m := pipe(t)
	top := func(v cadcore.Vec3) float64 { return 1.5 + .6*v.Z/math.Hypot(v.X, v.Z) }
	for i, v := range m.Verts {
		if v.Y > 0 {
			m.Verts[i].Y = top(v)
		}
	}
	out, err := Work(m, Options{Count: 16, Depth: .05, Axis: 1, From: .1, To: .8, Fan: 1})
	if err != nil {
		t.Fatal(err)
	}
	sound(t, out)
	deep := map[bool]int{}
	for _, v := range out.Verts {
		r := math.Hypot(v.X, v.Z)
		if r < .93 {
			continue
		}
		share := (v.Y + 1.5) / (top(v) + 1.5)
		if share > .803 && r < .99 {
			t.Errorf("a flute is %.4f deep %.3f of the way up", 1-r, share)
		}
		if share > .6 && share < .803 && r < .97 {
			deep[v.Z > 0]++
		}
	}
	if deep[true] == 0 || deep[false] == 0 {
		t.Errorf("the flutes have no upper end on one side: %v", deep)
	}
}

// TestShell runs flutes out over the rim of a disc.
func TestShell(t *testing.T) {
	m, err := cadcore.Revolve([]cadcore.Vec2{{X: 0, Y: 0}, {X: .5, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: .1}, {X: .5, Y: .25}, {X: 0, Y: .3}}, 36, 2*math.Pi)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Work(m, Options{Count: 9, Depth: .06, Axis: 1, Radial: true, From: .2, To: 1, Fan: 1})
	if err != nil {
		t.Fatal(err)
	}
	sound(t, out)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range out.Verts {
		if r := math.Hypot(v.X, v.Z); r > .999 && v.Y > .02 {
			lo, hi = min(lo, v.Y), max(hi, v.Y)
		}
	}
	if math.Abs(hi-.1) > 1e-6 || math.Abs(lo-.04) > .003 {
		t.Errorf("the rim goes from %.4f to %.4f, want .04 to .1", lo, hi)
	}
}

// TestEnds flutes a plain cylinder, whose ends are one face each that the axis goes through: on them, and along it from end to end.
func TestEnds(t *testing.T) {
	m, err := cadcore.Cylinder(1, .2, 48)
	if err != nil {
		t.Fatal(err)
	}
	for name, o := range map[string]Options{
		"on the ends":      {Count: 24, Depth: .03, Axis: 1, Radial: true, From: .25, To: .95, Fan: 1},
		"from the middle":  {Count: 9, Depth: .03, Axis: 1, Radial: true, From: 0, To: 1, Fan: 1},
		"from end to end":  {Count: 20, Depth: .03, Axis: 1, From: 0, To: 1, Fan: 1},
		"over part of one": {Count: 5, Depth: .03, Axis: 1, Radial: true, From: 0, To: 1, Fan: 1, Arc: 2},
	} {
		t.Run(name, func(t *testing.T) {
			before := sound(t, m)
			out, err := Work(m, o)
			if err != nil {
				t.Fatal(err)
			}
			after := sound(t, out)
			if off := 1 - after.Volume/before.Volume; off < .01 || off > .1 {
				t.Errorf("the volume goes from %.4f to %.4f", before.Volume, after.Volume)
			}
		})
	}
}

// TestBall works rays into a ball, whose sides run back to the axis at both ends.
func TestBall(t *testing.T) {
	m, err := cadcore.Sphere(1, 12, 6)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []Options{{Count: 12, Depth: .1, Axis: 2, Radial: true, From: .3, To: .96, Fan: 1}, {Count: 7, Depth: .08, Axis: 1, From: .1, To: .9, Fan: 1}} {
		out, err := Work(m, o)
		if err != nil {
			t.Fatal(err)
		}
		if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
			t.Errorf("%+v leaves it open: %+v", o, rep)
		}
	}
}

func TestRefuses(t *testing.T) {
	good := Options{Count: 5, Depth: .01, Axis: 1, From: .1, To: .9, Fan: 1}
	for name, change := range map[string]func(o *Options){
		"count": func(o *Options) { o.Count = 0 }, "depth": func(o *Options) { o.Depth = 0 }, "between": func(o *Options) { o.From = .95 }, "fan": func(o *Options) { o.Fan = 0 },
	} {
		o := good
		change(&o)
		if _, err := Work(pipe(t), o); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}
