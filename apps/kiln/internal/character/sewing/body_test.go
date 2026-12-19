package sewing

import (
	"sync"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
)

var templateOnce struct {
	sync.Once
	body *Body
	err  error
}

// templateBody is Kiln's template body on its standard skeleton, each triangle in the region of its first vertex's strongest joint.
func templateBody(t testing.TB) *Body {
	t.Helper()
	templateOnce.Do(func() {
		sk, err := basebody.NewSkeleton(basebody.StandardLandmarks)
		if err != nil {
			templateOnce.err = err
			return
		}
		b, err := basebody.Build(basebody.Layout(sk))
		if err != nil {
			templateOnce.err = err
			return
		}
		infl, err := basebody.Weights(b, sk)
		if err != nil {
			templateOnce.err = err
			return
		}
		body := &Body{}
		hips := sk.Pos("Hips")
		for _, j := range sk.Joints {
			body.Joints = append(body.Joints, Joint{Name: j.Name, Pos: j.Pos})
		}
		region := func(v int) Region {
			in := infl[v]
			best := 0
			for k := range 4 {
				if in.Weights[k] > in.Weights[best] {
					best = k
				}
			}
			j := sk.Joints[in.Joints[best]]
			return JointRegion(j.Name, j.Pos, hips[0])
		}
		for _, tri := range b.Triangles() {
			body.Tris = append(body.Tris, [3]v3{b.Pos[tri[0]], b.Pos[tri[1]], b.Pos[tri[2]]})
			body.Regions = append(body.Regions, region(tri[0]))
		}
		templateOnce.body = body
	})
	if templateOnce.err != nil {
		t.Fatal(templateOnce.err)
	}
	return templateOnce.body
}
