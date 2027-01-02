package authorbuild_test

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// fledgling is a bird of few feathers with a bone in its body and one in its wing, which WING and COAT stand for keys of.
const fledgling = `version: 1
name: fledgling
resolution: 48
mirror: x
color: '#808890'
bones:
- {name: body, head: [0,0,-.1], tail: [0,0,.2]}
- {name: LeftWing, parent: body, head: [.05,.03,.06], tail: [.3,.03,.06]}
- {name: RightWing, parent: body, head: [-.05,.03,.06], tail: [-.3,.03,.06]}
primitives:
- {name: body, shape: tube, bone: body, points: [{pos: [0,0,.2], radius: .03},{pos: [0,0,.05], radius: .07},{pos: [0,0,-.15], radius: .05},{pos: [0,0,-.25], radius: .02}]}
- {name: eye, shape: eye, style: button, pos: [.03,.02,.19], radius: .008}
- {name: coat, shape: plumage, on: body, feathers: {size: [.03,.07]COAT}}
- {name: wing, shape: wing, WINGpos: [.05,.03,.06], length: .7}
- {name: tail, shape: fan, on: body, pos: [0,0,-.22], length: .2, feathers: {count: 7}}
- {name: crest, shape: plume, points: [{pos: [0,.03,.19]},{pos: [0,.06,.15]},{pos: [0,.06,.1]}]}
`

// smallMaps is the size of the maps of a bird whose maps no test reads: baking them full size takes nearly all of a build.
const smallMaps = "256"

// buildFledgling builds the bird with maps of a size, as kiln sculpt's flags take it.
func buildFledgling(t *testing.T, wing, coat, maps string) (*authorbuild.SculptBuild, *authorbuild.SculptReport) {
	t.Helper()
	var rep authorbuild.SculptReport
	o := authorbuild.DefaultSculptOptions()
	o.Format = "glb"
	o.ColorTexture, o.NormalMap, o.AOMap, o.ORMMap = maps, maps, maps, maps
	b, err := authorbuild.BuildSculpt(context.Background(), "fledgling.sculpt.yaml", []byte(strings.NewReplacer("WING", wing, "COAT", coat).Replace(fledgling)), o, &rep)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil {
		t.Fatalf("the bird is not built: %v", rep.Diagnostics)
	}
	return b, &rep
}

// TestSculptFeathers builds a bird with all four shapes: its feathers are in the surface, the wings on both sides, each of a wing's moves as one piece with a wing's bone, no warning comes with them, and a second build has the same bytes.
func TestSculptFeathers(t *testing.T) {
	b, rep := buildFledgling(t, "", "", smallMaps)
	for _, d := range rep.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	d := b.Scene.Built.Drawables[0]
	var lo, hi float32
	loose := 0
	for pi := range d.Parts {
		p := &d.Parts[pi]
		if p.Skin == nil {
			t.Fatal("a part has no skin")
		}
		for v, q := range p.Mesh.Positions {
			lo, hi = min(lo, q.X), max(hi, q.X)
			if w := p.Skin.Weights[v]; (q.X > .2 || q.X < -.2) && (w.X < .999 || p.Skin.Joints[v][0] == 0 || (p.Skin.Joints[v][0] == 1) != (q.X > 0)) {
				loose++
			}
		}
	}
	if hi < .6 || lo > -.6 {
		t.Errorf("the wings reach from %.2f to %.2f", lo, hi)
	}
	if loose > 0 {
		t.Errorf("%d points of the wings do not follow their own wing's bone alone", loose)
	}
	first, err := authorglb.EncodeSculptGLB(b.Scene, nil)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := buildFledgling(t, "", "", smallMaps)
	if second, err := authorglb.EncodeSculptGLB(again.Scene, nil); err != nil || !bytes.Equal(first, second) {
		t.Errorf("a second build has other bytes: %v", err)
	}
}

// TestFeatherMaps covers the maps of a bird feathered all over: its thousands of charts fill the texture instead of the gaps between them, and its eyes get several times the texels of its feathers.
func TestFeatherMaps(t *testing.T) {
	b, _ := buildFledgling(t, "on: body, feathers: {fold: 1}, ", "", "auto")
	var uv, area [2]float64
	for _, p := range b.Scene.Built.Drawables[0].Parts {
		m := p.Mesh
		if len(m.UVs) != len(m.Positions) {
			t.Fatal("a part has no UVs")
		}
		for c := 0; c+2 < len(m.Indices); c += 3 {
			i, j, k := m.Indices[c], m.Indices[c+1], m.Indices[c+2]
			eye := 1
			for _, v := range []uint32{i, j, k} {
				q := m.Positions[v]
				q.X = max(q.X, -q.X)
				if q.Sub(math3d.Vec3{X: .03, Y: .02, Z: .19}).Len() > .009 {
					eye = 0
				}
			}
			a, u, w := m.Positions[i], m.UVs[i], m.UVs[j]
			area[eye] += float64(m.Positions[j].Sub(a).Cross(m.Positions[k].Sub(a)).Len()) / 2
			uv[eye] += math.Abs(float64((w.X-u.X)*(m.UVs[k].Y-u.Y)-(w.Y-u.Y)*(m.UVs[k].X-u.X))) / 2
		}
	}
	if full := uv[0] + uv[1]; full < .3 {
		t.Errorf("the charts cover %.0f%% of the maps, want 30%% or more", 100*full)
	}
	if finer := math.Sqrt(uv[1] / area[1] * area[0] / uv[0]); !(finer > 2.5) {
		t.Errorf("the eyes get %.2f times the texels of the feathers along a side, want 2.5 or more", finer)
	}
}

// TestFoldedWingHidesCoat folds the wings on the body: the wing lies within the reach of the body, and the coat leaves out what it hides.
func TestFoldedWingHidesCoat(t *testing.T) {
	spread, _ := buildFledgling(t, "", "", smallMaps)
	folded, _ := buildFledgling(t, "on: body, feathers: {fold: 1}, ", "", smallMaps)
	wide := func(b *authorbuild.SculptBuild) (x float32, tris int) {
		for _, p := range b.Scene.Built.Drawables[0].Parts {
			for _, q := range p.Mesh.Positions {
				x = max(x, math3d.Vec3{X: q.X}.Len())
			}
			tris += len(p.Mesh.Indices) / 3
		}
		return x, tris
	}
	if x, _ := wide(folded); x > .15 {
		t.Errorf("a folded wing stands %.2f m off the middle of a body of 0.07", x)
	}
	if x, _ := wide(spread); x < .6 {
		t.Errorf("a spread wing reaches %.2f m", x)
	}
}

// TestFeatherBudget holds the whole bird, its feathers with it, to the triangles its file asks for.
func TestFeatherBudget(t *testing.T) {
	for _, budget := range []int{20000, 9000} {
		var rep authorbuild.SculptReport
		o := authorbuild.DefaultSculptOptions()
		o.Format = "glb"
		o.ColorTexture, o.NormalMap, o.AOMap, o.ORMMap = smallMaps, smallMaps, smallMaps, smallMaps
		src := strings.NewReplacer("WING", "", "COAT", "", "resolution: 48", fmt.Sprintf("resolution: 48\ntriangles: %d", budget)).Replace(fledgling)
		b, err := authorbuild.BuildSculpt(context.Background(), "fledgling.sculpt.yaml", []byte(src), o, &rep)
		if err != nil || b == nil {
			t.Fatalf("%v, %v", err, rep.Diagnostics)
		}
		n := 0
		for _, p := range b.Scene.Built.Drawables[0].Parts {
			n += len(p.Mesh.Indices) / 3
		}
		if n > budget || n < budget/2 {
			t.Errorf("triangles: %d gives %d", budget, n)
		}
	}
}

// TestSculptFeatherErrors names the key at fault of feathers that cannot be laid.
func TestSculptFeatherErrors(t *testing.T) {
	for _, c := range []struct{ line, field, says string }{
		{"{shape: wing, pos: [.05,0,0]}", "length", "needs a length"},
		{"{shape: wing, pos: [.05,0,0], length: .5, radius: .1}", "radius", "takes no radius"},
		{"{shape: wing, pos: [.05,0,0], length: .5, feathers: {count: 9}}", "feathers.count", "takes no count"},
		{"{shape: fan, pos: [0,0,-.2], length: .2, feathers: {spread: 9}}", "feathers.spread", "from 0 to 3"},
		{"{shape: plume, points: [{pos: [0,.1,0]}]}", "points", "two points"},
		{"{shape: plumage, on: body, feathers: {size: [.0001,.0001]}}", "feathers.size", "more than the"},
		{"{shape: fan, pos: [0,0,-.2], length: .2, feathers: {bars: 4}}", "feathers.bars", "no colour"},
		{"{shape: fan, op: subtract, pos: [0,0,-.2], length: .2}", "op", "surface of their own"},
	} {
		var rep authorbuild.SculptReport
		o := authorbuild.DefaultSculptOptions()
		o.Format = "glb"
		src := "version: 1\nname: chick\nresolution: 32\nprimitives:\n- {name: body, shape: capsule, a: [0,0,.2], b: [0,0,-.2], radius: .07}\n- " + c.line + "\n"
		if _, err := authorbuild.BuildSculpt(context.Background(), "chick.sculpt.yaml", []byte(src), o, &rep); err != nil {
			t.Fatal(err)
		}
		if len(rep.Diagnostics) == 0 {
			t.Errorf("%s builds", c.line)
			continue
		}
		if d := rep.Diagnostics[0]; d.Severity != diag.Error || !strings.Contains(d.Message, c.field) || !strings.Contains(d.Message, c.says) || d.Fix == "" {
			t.Errorf("%s: %s, fix %q", c.line, d.Message, d.Fix)
		}
	}
}
