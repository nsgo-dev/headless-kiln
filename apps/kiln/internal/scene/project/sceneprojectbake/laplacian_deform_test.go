package sceneprojectbake

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelaplaciandeform"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bumpyCylinder is an open cylinder along +Y with radial bumps and a UV seam: the first column is repeated at u = 1, so seam vertices are split.
func bumpyCylinder(segs, rings int, radius, height, bump float64) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		y := v * height
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			th := 2 * math.Pi * u
			rad := radius * (1 + bump*math.Sin(6*th)*math.Cos(6*math.Pi*v))
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(rad * math.Cos(th)), Y: float32(y), Z: float32(rad * math.Sin(th))})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(math.Cos(th)), Z: float32(math.Sin(th))})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := range uint32(rings) {
		for s := range uint32(segs) {
			a := r*stride + s
			b := a + 1
			c := a + stride
			d := c + 1
			m.Indices = append(m.Indices, a, c, b, b, c, d)
		}
	}
	return m
}

func builtOf(m render3d.Mesh) *scenemodel.Built {
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "cyl", Node: scene3d.NewNode("cyl"), Parts: []scenemodel.Part{{Mesh: m}}}}}
}

func cylinderLaplacianOptions() scenelaplaciandeform.LaplacianDeformOptions {
	return scenelaplaciandeform.LaplacianDeformOptions{
		Anchor: []scenecore5.MaskSpec{{Type: sceneclothproxy.MaskBox, Min: [3]float64{-1, -1, -1}, Max: [3]float64{1, 0.15, 1}}},
		Handle: []scenecore5.MaskSpec{{Type: sceneclothproxy.MaskBox, Min: [3]float64{-1, 1.85, -1}, Max: [3]float64{1, 3, 1}}},
	}
}

func TestLaplacianDeformZeroMotionKeepsMesh(t *testing.T) {
	m := bumpyCylinder(16, 12, 0.3, 2, 0.1)
	b := builtOf(m)
	opts := cylinderLaplacianOptions()
	opts.Repeat = 3
	rep, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.AnchorVertices == 0 || rep.HandleVertices == 0 || rep.FreeVertices == 0 {
		t.Fatalf("unexpected report %+v", rep)
	}
	got := b.Drawables[0].Parts[0].Mesh.Positions
	for i, p := range m.Positions {
		if d := got[i].Sub(p).Len(); d > 1e-6 {
			t.Fatalf("vertex %d moved %g with no handle motion", i, d)
		}
	}
}

func TestLaplacianDeformConstraintsAndSeams(t *testing.T) {
	m := bumpyCylinder(16, 12, 0.3, 2, 0.1)
	b := builtOf(m)
	opts := cylinderLaplacianOptions()
	opts.Translate = [3]float64{-0.6, -0.2, 0.1}
	opts.RotateAxis = [3]float64{0, 0, 1}
	opts.RotateDeg = 50
	opts.Scale = [3]float64{1.2, 1, 1.2}
	opts.Repeat = 2
	rep, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), b, opts)
	if err != nil {
		t.Fatal(err)
	}
	xf := scenelaplaciandeform.NewHandleTransform(rep.Pivot, opts)
	out := b.Drawables[0].Parts[0].Mesh
	seam := map[scenecore3.QuantVert]math3d.Vec3{}
	for i, p := range m.Positions {
		switch {
		case p.Y <= 0.15:
			if out.Positions[i] != p {
				t.Fatalf("anchor vertex %d moved from %v to %v", i, p, out.Positions[i])
			}
		case p.Y >= 1.85:
			want := scenelaplaciandeform.Vec3From64(xf.Apply(scenesculpt.Vec64(p)))
			if d := out.Positions[i].Sub(want).Len(); d > 1e-6 {
				t.Fatalf("handle vertex %d is %g from its target", i, d)
			}
		}
		k := scenecore5.QuantizeWorld(p)
		disp := out.Positions[i].Sub(p)
		if q, ok := seam[k]; ok {
			if q.Sub(disp).Len() > 1e-6 {
				t.Fatalf("split vertex %d at %v moved apart: %v vs %v", i, p, q, disp)
			}
		} else {
			seam[k] = disp
		}
	}
	if len(out.UVs) != len(m.UVs) || out.UVs[0] != m.UVs[0] {
		t.Fatal("UVs changed")
	}
	if len(out.Normals) != len(out.Positions) {
		t.Fatal("normals not recomputed")
	}
}

// bumpHeightError compares each free vertex's bump height, its offset from the centroid of its one-ring along its smooth normal, before and after a deformation, relative to the rest heights. Vertices are welded across the UV seam and free between y = lo and y = hi.
func bumpHeightError(rest, def render3d.Mesh, lo, hi float64) float64 {
	weld, rp := scenelaplaciandeform.LaplacianWeld(rest)
	nW := len(rp)
	heights := func(m render3d.Mesh) []float64 {
		n := scenecore2.CloneMesh(m)
		scenemesh.RecomputeSmoothNormals(&n, weld, nW)
		pos := make([][3]float64, nW)
		nrm := make([][3]float64, nW)
		for v, w := range weld {
			pos[w], nrm[w] = scenesculpt.Vec64(m.Positions[v]), scenesculpt.Vec64(n.Normals[v])
		}
		nbr := make([]map[int]bool, nW)
		for i := range nbr {
			nbr[i] = map[int]bool{}
		}
		for t := 0; t+2 < len(m.Indices); t += 3 {
			v := [3]int{weld[m.Indices[t]], weld[m.Indices[t+1]], weld[m.Indices[t+2]]}
			for k := range 3 {
				a, b := v[k], v[(k+1)%3]
				nbr[a][b], nbr[b][a] = true, true
			}
		}
		out := make([]float64, nW)
		for i := range nW {
			var c [3]float64
			for j := range nbr[i] {
				for k := range 3 {
					c[k] += pos[j][k] / float64(len(nbr[i]))
				}
			}
			for k := range 3 {
				out[i] += (pos[i][k] - c[k]) * nrm[i][k]
			}
		}
		return out
	}
	hr, hd := heights(rest), heights(def)
	var errSum, refSum float64
	for i := range nW {
		if rp[i][1] <= lo || rp[i][1] >= hi {
			continue
		}
		errSum += math.Abs(hd[i] - hr[i])
		refSum += math.Abs(hr[i])
	}
	return errSum / refSum
}

func TestLaplacianDeformPreservesDetailBetterThanLinearBlend(t *testing.T) {
	m := bumpyCylinder(24, 24, 0.3, 2, 0.15)
	cases := []struct {
		name      string
		axis      [3]float64
		deg       float64
		translate [3]float64
		ratio     float64
	}{
		{"bend", [3]float64{0, 0, 1}, 45, [3]float64{-0.6, -0.15, 0}, 0.7},
		{"twist", [3]float64{0, 1, 0}, 120, [3]float64{}, 0.6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := cylinderLaplacianOptions()
			opts.RotateAxis, opts.RotateDeg, opts.Translate, opts.Repeat = tc.axis, tc.deg, tc.translate, 4
			b := builtOf(m)
			rep, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), b, opts)
			if err != nil {
				t.Fatal(err)
			}
			// Naive linear blending moves each vertex part of the way to its handle-transformed position, by height between the anchor and the handle.
			xf := scenelaplaciandeform.NewHandleTransform(rep.Pivot, opts)
			lin := scenecore2.CloneMesh(m)
			for i, p := range m.Positions {
				s := min(max((float64(p.Y)-0.15)/(1.85-0.15), 0), 1)
				q := scenesculpt.Vec64(p)
				tq := xf.Apply(q)
				lin.Positions[i] = scenelaplaciandeform.Vec3From64([3]float64{q[0] + s*(tq[0]-q[0]), q[1] + s*(tq[1]-q[1]), q[2] + s*(tq[2]-q[2])})
			}
			lapErr := bumpHeightError(m, b.Drawables[0].Parts[0].Mesh, 0.15, 1.85)
			linErr := bumpHeightError(m, lin, 0.15, 1.85)
			t.Logf("bump height error laplacian=%.4f linear=%.4f", lapErr, linErr)
			if lapErr >= tc.ratio*linErr {
				t.Fatalf("laplacian bump height error %.4f is not below %.1f x linear blending's %.4f", lapErr, tc.ratio, linErr)
			}
		})
	}
}

func TestLaplacianDeformDeterministic(t *testing.T) {
	opts := cylinderLaplacianOptions()
	opts.RotateAxis = [3]float64{1, 0, 0}
	opts.RotateDeg = 35
	opts.Translate = [3]float64{0, 0, 0.4}
	opts.Repeat = 3
	var first []math3d.Vec3
	for range 3 {
		b := builtOf(bumpyCylinder(16, 12, 0.3, 2, 0.1))
		if _, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), b, opts); err != nil {
			t.Fatal(err)
		}
		got := b.Drawables[0].Parts[0].Mesh.Positions
		if first == nil {
			first = got
			continue
		}
		for i := range got {
			if got[i] != first[i] {
				t.Fatalf("vertex %d differs between runs: %v vs %v", i, got[i], first[i])
			}
		}
	}
}

func TestLaplacianDeformRejectsEmptySelections(t *testing.T) {
	opts := cylinderLaplacianOptions()
	opts.Handle = []scenecore5.MaskSpec{{Type: sceneclothproxy.MaskBox, Min: [3]float64{5, 5, 5}, Max: [3]float64{6, 6, 6}}}
	if _, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), builtOf(bumpyCylinder(8, 4, 0.3, 2, 0)), opts); err == nil {
		t.Fatal("expected an error for a handle selecting nothing")
	}
	opts = cylinderLaplacianOptions()
	opts.Anchor = nil
	if _, err := sceneclothproxy.ApplyLaplacianDeform(context.Background(), builtOf(bumpyCylinder(8, 4, 0.3, 2, 0)), opts); err == nil {
		t.Fatal("expected an error without anchors")
	}
}

func TestLaplacianStackStep(t *testing.T) {
	spec, err := sceneclothproxy.ParseModifierStackYAML([]byte(`
vertexGroups:
  base: {type: box, min: [-1, -1, -1], max: [1, 0.15, 1]}
modifiers:
  - type: laplacian
    anchor: base
    handle: {type: box, min: [-1, 1.85, -1], max: [1, 3, 1]}
    translate: [0.3, 0, 0]
    axis: z
    degrees: 20
    repeat: 2
`))
	if err != nil {
		t.Fatal(err)
	}
	m := bumpyCylinder(16, 12, 0.3, 2, 0.1)
	b := builtOf(m)
	if _, err := sceneclothproxy.ApplyModifierStack(b, spec); err != nil {
		t.Fatal(err)
	}
	out := b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		if p.Y <= 0.15 && out.Positions[i] != p {
			t.Fatalf("anchor vertex %d moved", i)
		}
		if p.Y >= 1.85 && out.Positions[i].X-p.X < 0.1 {
			t.Fatalf("handle vertex %d did not move: %v -> %v", i, p, out.Positions[i])
		}
	}

	for _, doc := range []string{
		"modifiers:\n  - {type: laplacian, anchor: {type: box, max: [1, 1, 1]}}\n",
		"modifiers:\n  - {type: laplacian, anchor: nope, handle: {type: box, max: [1, 1, 1]}}\n",
		"modifiers:\n  - {type: laplacian, anchor: {type: box, max: [1, 1, 1]}, handle: {type: box, max: [1, 1, 1]}, repeat: 99}\n",
		"modifiers:\n  - {type: laplacian, mask: {type: box, max: [1, 1, 1]}, anchor: {type: box, max: [1, 1, 1]}, handle: {type: box, max: [1, 1, 1]}}\n",
	} {
		if _, err := sceneclothproxy.ParseModifierStackYAML([]byte(doc)); err == nil {
			t.Errorf("ParseModifierStackYAML(%q) succeeded, want an error", doc)
		}
	}
}
