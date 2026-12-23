package blendbbone

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestSegmentsMatchBlender holds Segments to Blender 5.2's segment matrices for random rigs of B-Bones and plain bones (testdata/bbrigs_b52, made by internal/formats/blend/testdata/gen/make_bones_fixtures.py): every handle type with custom handles that are B-Bones or plain bones, parents and children, connected or not, the handles' scale, ease and end roll, Scale Easing, and the bones' own and posed curve values, at rest and posed with uniform scales. A curve with a handle under a tenth of the line between the handles' points gets its end tangent from endTangent's fitted bend, which it holds only to a tenth.
func TestSegmentsMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/bbrigs_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/bbrigs_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Segments map[string]map[string]struct{ Rest, Pose [][16]float64 }
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, o := range sc.Objects {
		if o.Armature == nil {
			continue
		}
		basis := func(b *blend.Bone) blend.Transform { return o.Pose[b.Name] }
		poses := map[*blend.Bone]blend.Mat4{}
		for _, b := range o.Armature.Bones {
			parent := blend.Identity()
			if b.Parent != nil {
				parent = poses[b.Parent]
			}
			poses[b] = b.PoseMatrix(parent, basis(b).Matrix())
		}
		p := &Pose{Matrix: func(b *blend.Bone) blend.Mat4 { return poses[b] }, Basis: basis}
		for _, b := range o.Armature.Bones {
			w, ok := want.Segments[o.Name][b.Name]
			if b.BBone.Segments < 2 {
				if ok {
					t.Errorf("%s:%s: read as a plain bone, Blender has %d segments", o.Name, b.Name, len(w.Rest)-1)
				}
				continue
			}
			for _, side := range []struct {
				name string
				p    *Pose
				want [][16]float64
			}{{"rest", nil, w.Rest}, {"posed", p, w.Pose}} {
				got := Segments(o.Armature, b, side.p)
				if len(got) != len(side.want) {
					t.Errorf("%s:%s %s: %d segment ends, want %d", o.Name, b.Name, side.name, len(got), len(side.want))
					continue
				}
				gap := 0.0
				for i := range got {
					for k := range 16 {
						gap = max(gap, math.Abs(got[i][k]-side.want[i][k]))
					}
				}
				tol := 1e-4
				if c := curve(o.Armature, b, side.p); shortHandle(c) {
					tol = 0.1
					t.Logf("%s:%s %s: a handle is short, segment matrices %g from Blender's", o.Name, b.Name, side.name, gap)
				}
				if gap > tol {
					t.Errorf("%s:%s %s: segment matrices %g from Blender's, more than %g", o.Name, b.Name, side.name, gap, tol)
				}
				checked++
			}
		}
	}
	if checked < 100 {
		t.Errorf("checked %d B-Bone poses, want at least 100", checked)
	}
}

// shortHandle reports whether either of curve c's handles is under a tenth of the line between the two handles' points, where endTangent bends the tangent at that end.
func shortHandle(c shape) bool {
	q := norm(sub(add(c.tail, c.h2), c.h1))
	return norm(c.h1) < 0.1*q || norm(c.h2) < 0.1*q
}
