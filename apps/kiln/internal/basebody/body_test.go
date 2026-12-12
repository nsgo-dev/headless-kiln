package basebody

import (
	"math"
	"strings"
	"testing"
)

func standardBody(t *testing.T) (*Skeleton, *Body) {
	t.Helper()
	sk, err := NewSkeleton(StandardLandmarks)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	return sk, b
}

func TestSkeletonHasEveryVRMBone(t *testing.T) {
	sk, _ := standardBody(t)
	if got := len(sk.Joints); got != 52 {
		t.Fatalf("%d joints, want 52", got)
	}
	fingers := 0
	for _, j := range sk.Joints {
		for _, f := range append([]string{"Thumb"}, Fingers...) {
			if strings.Contains(j.Name, f) {
				fingers++
			}
		}
	}
	if fingers != 30 {
		t.Fatalf("%d finger bones, want 30", fingers)
	}
	for _, n := range []string{"UpperChest", "LeftToes", "RightToes", "LeftThumbMetacarpal", "RightLittleDistal"} {
		if sk.Index(n) < 0 {
			t.Errorf("no %s joint", n)
		}
	}
	for i, j := range sk.Joints {
		if j.Parent >= i {
			t.Errorf("%s's parent comes after it", j.Name)
		}
	}
}

func TestBodyQuadsFaceOut(t *testing.T) {
	_, b := standardBody(t)
	if len(b.Quads) == 0 {
		t.Fatal("no quads")
	}
	for qi, q := range b.Quads {
		n := cross(sub(b.Pos[q[2]], b.Pos[q[0]]), sub(b.Pos[q[3]], b.Pos[q[1]]))
		if length(n) < 1e-12 {
			continue
		}
		tb := b.Tubes[b.QuadTube[qi]]
		var c V3
		for _, v := range q {
			c = add(c, scale(b.Pos[v], 0.25))
		}
		var out V3
		if b.Cap[qi] {
			si := b.Station[q[0]]
			inner := 1
			if si > 0 {
				inner = si - 1
			}
			out = sub(tb.Stations[si].C, tb.Stations[inner].C)
		} else {
			out = sub(c, tb.Stations[b.Station[q[0]]].C)
		}
		if dot(n, out) <= 0 {
			t.Fatalf("quad %d of %s (cap %v) faces in", qi, tb.Name, b.Cap[qi])
		}
	}
}

func TestBodyWeights(t *testing.T) {
	sk, b := standardBody(t)
	w, err := Weights(b, sk)
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for v, in := range w {
		sum := 0.0
		for k := range 4 {
			sum += in.Weights[k]
			if in.Weights[k] > 0 {
				used[sk.Joints[in.Joints[k]].Name] = true
			}
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Fatalf("vertex %d weighs %g in all", v, sum)
		}
	}
	for _, j := range sk.Joints {
		if j.Name == "Hips" {
			continue
		}
		if !used[j.Name] {
			t.Errorf("no vertex is weighted to %s", j.Name)
		}
	}
	// A fingertip is its distal bone's alone; the forearm's middle is the lower arm's.
	ti := b.TubeIndex("indexL")
	tip := b.Vertex(ti, len(b.Tubes[ti].Stations)-1, 0)
	if j := sk.Joints[w[tip].Joints[0]].Name; j != "LeftIndexDistal" || w[tip].Weights[0] != 1 {
		t.Errorf("the index tip is %s at %g", j, w[tip].Weights[0])
	}
	ai := b.TubeIndex("armL")
	fore := b.Vertex(ai, 11, 3)
	if j := sk.Joints[w[fore].Joints[0]].Name; j != "LeftLowerArm" {
		t.Errorf("the forearm's middle is %s's", j)
	}
}
