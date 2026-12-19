package framedata

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

func TestWindows(t *testing.T) {
	events := []anim3d.ClipEvent{
		{Time: 0.1, Name: EventIFrameStart}, {Time: 0.2, Name: EventIFrameEnd},
		{Time: 0.3, Name: EventHitStart, Payload: "left"}, {Time: 0.5, Name: EventHitEnd},
		{Time: 0.6, Name: EventHitStart}, {Time: 0.61, Name: EventHitEnd},
	}
	hits, err := pairSpans(events, EventHitStart, EventHitEnd)
	if err != nil || len(hits) != 2 || side(hits[0].payload) != "l" || side(hits[1].payload) != "r" {
		t.Fatalf("hits %+v %v", hits, err)
	}
	for _, c := range []struct {
		fps  int
		want []Window
	}{
		// The second hit is shorter than a frame at 30 fps and still holds the frame after it starts.
		{30, []Window{{9, 14}, {18, 18}}},
		{60, []Window{{18, 29}, {36, 36}}},
	} {
		if got := runs(frameSet(hits, c.fps, c.fps)); len(got) != len(c.want) || got[0] != c.want[0] || got[1] != c.want[1] {
			t.Fatalf("fps %d: windows %+v, want %+v", c.fps, got, c.want)
		}
	}
	for _, bad := range [][]anim3d.ClipEvent{
		{{Time: 0.3, Name: EventHitStart}},
		{{Time: 0.3, Name: EventHitEnd}},
		{{Time: 0.3, Name: EventHitStart}, {Time: 0.4, Name: EventHitStart}, {Time: 0.5, Name: EventHitEnd}},
	} {
		if _, err := pairSpans(bad, EventHitStart, EventHitEnd); err == nil {
			t.Fatalf("%+v paired", bad)
		}
	}
}

func TestQuatRoundTrip(t *testing.T) {
	for _, q := range [][4]float64{{0, 0, 0, 1}, {0.5, 0.5, 0.5, 0.5}, {0, 1, 0, 0}, {0.1, -0.7, 0.2, 0.68}} {
		n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
		for i := range q {
			q[i] /= n
		}
		got := axesQuat(quatAxes(q))
		sign := 1.0
		if q[3] < 0 || (q[3] == 0 && got[1]*q[1] < 0) {
			sign = -1
		}
		for i := range 4 {
			if math.Abs(got[i]-sign*q[i]) > 1e-9 {
				t.Fatalf("%v came back as %v", q, got)
			}
		}
	}
}

func TestEngineAxes(t *testing.T) {
	// A box turned 90 degrees about Y in glTF keeps its corners where the engine's importer puts the mesh.
	b := Box{Center: [3]float64{1, 2, 3}, Rotation: [4]float64{0, math.Sqrt2 / 2, 0, math.Sqrt2 / 2}, HalfExtents: [3]float64{0.1, 0.2, 0.3}, Shape: ShapeBox}
	for name, a := range map[string]frameAxes{"unity": unityAxes, "unreal": unrealAxes} {
		c := a.point(b.Center)
		axes := quatAxes(a.quat(b.Rotation))
		h := a.half(b.HalfExtents)
		src := quatAxes(b.Rotation)
		for _, s := range [][3]float64{{1, 1, 1}, {-1, 1, -1}, {1, -1, 1}} {
			// The corner in glTF, mapped into the engine.
			p := b.Center
			for i := range 3 {
				p = add(p, mul(src[i], s[i]*b.HalfExtents[i]))
			}
			want := a.point(p)
			// Some corner of the mapped box lands on it.
			found := false
			for k := range 8 {
				q := c
				for i := range 3 {
					sg := -1.0
					if k&(1<<i) != 0 {
						sg = 1
					}
					q = add(q, mul(axes[i], sg*h[i]))
				}
				if length(sub(q, want)) < 1e-4 {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: corner %v of the glTF box is no corner of the mapped box", name, want)
			}
		}
	}
}
