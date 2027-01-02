package scenemotif_test

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenemotif"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

func compile(t *testing.T, prims string) *sceneclothedit2.SculptField {
	t.Helper()
	f, err := tryCompile(t, prims)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func tryCompile(t *testing.T, prims string) (*sceneclothedit2.SculptField, error) {
	t.Helper()
	doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte("version: 1\nresolution: 48\nmaterials:\n- {name: gold, color: '#e0aa4a', metallic: .9, roughness: .3}\n- {name: lit, gradient: {stops: [{t: 0, color: '#ffb040', strength: 2}, {t: 1, color: '#ffb040', strength: 2}], edge: '#801008'}}\nprimitives:\n"+prims))
	for _, d := range ds {
		if d.Severity == diag.Error {
			return nil, fmt.Errorf("%s: %s", d.Field, d.Message)
		}
	}
	return sceneclothedit2.CompileSculpt(doc, 0)
}

// TestPatternRepeats checks that every motif fills its course with whole tiles that run into one another: its distance is the same a tile on, never jumps, and is negative over a share of the course that reads as a pattern.
func TestPatternRepeats(t *testing.T) {
	for _, name := range scenemotif.Names {
		const total, height = 1.57, .05
		n := scenemotif.Fit(name, total, height, 0, 7, true)
		if n%7 != 0 || n < 7 {
			t.Errorf("%s: %d tiles, want a multiple of 7", name, n)
		}
		p := scenemotif.New(name, total, height, n, true)
		pitch := total / float64(n)
		in, all := 0, 0
		const step = height / 200
		for v := -height / 2; v <= height/2; v += height / 40 {
			prev := math.NaN()
			for u := -step; u < 2*pitch; u += step {
				d := p.Dist(u, v)
				if e := p.Dist(u+3*pitch, v); math.Abs(d-e) > 1e-9 {
					t.Fatalf("%s: %v at (%v, %v) and %v three tiles on", name, d, u, v, e)
				}
				if math.Abs(d-prev) > step*1.001+1e-12 {
					t.Fatalf("%s: jumps from %v to %v at (%v, %v)", name, prev, d, u, v)
				}
				prev = d
				if all++; d < 0 {
					in++
				}
			}
		}
		if share := float64(in) / float64(all); share < .25 || share > .7 {
			t.Errorf("%s covers %.2f of its course", name, share)
		}
	}
}

// TestOrnamentCloses checks that an ornament goes round a round, an oval and a lobed body, and one tilted and off the axis, in whole motifs: cut into as many stretches as it has motifs, every one holds the same share of it, and on a lobed body the same number lies on every panel.
func TestOrnamentCloses(t *testing.T) {
	for name, tc := range map[string]struct {
		body, band string
		lobes      int
		rx, rz     float64
	}{
		"round":  {"shape: sphere, radius: .3", "pos: [0,.1,0]", 0, .3, .3},
		"oval":   {"shape: ellipsoid, radii: [.3,.25,.18]", "pos: [0,.08,0]", 0, .3, .18},
		"lobed":  {"shape: ellipsoid, radii: [.25,.21,.25], lobes: 14", "pos: [0,.1,0]", 14, .25, .25},
		"melon":  {"shape: ellipsoid, radii: [.3,.25,.2], lobes: {count: 9, phase: .3}", "pos: [0,0,0]", 9, .3, .2},
		"fluted": {"shape: tube, from: [0,-.3,0], to: [0,.3,0], radius: [[0,.1],[.5,.2],[1,.12]], lobes: {count: 20, depth: -.01}", "pos: [0,.1,0]", 20, .2, .2},
	} {
		for _, op := range []string{"op: paint, color: '#ffffff'", "color: '#a01810'"} {
			f := compile(t, "- {name: body, "+tc.body+"}\n- {shape: band, on: body, "+tc.band+", width: .05, thickness: .008, "+op+", ornament: petals}\n")
			ink := len(f.Prims) - 1
			in := f.Prims[ink].Inlay()
			if in == nil {
				t.Fatalf("%s: the last primitive is no ornament", name)
			}
			count := in.Count()
			if tc.lobes > 0 && count%tc.lobes != 0 {
				t.Errorf("%s: %d motifs on %d lobes", name, count, tc.lobes)
			}
			// The share of the ornament over the surface at every angle, each weighted by its run along the course.
			shares := make([]float64, count)
			const steps = 24000
			turns := 0.0
			var last float64
			for k := 0; k <= steps; k++ {
				p, ok := surfacePoint(f, 2*math.Pi*float64(k)/steps, f.Prims[1].Pos[1]+.004, op[:2] == "co")
				if !ok {
					t.Fatalf("%s: no surface at angle %d", name, k)
				}
				u := in.Turn(p)
				if k > 0 {
					du := u - last
					du -= float64(count) * math.Round(du/float64(count))
					if du < -1e-9 {
						t.Fatalf("%s: the course turns back at angle %d", name, k)
					}
					turns += du
					if k < steps && f.PrimDistanceOf(ink, nil, p[0], p[1], p[2]) < 0 {
						shares[int(math.Floor(u))%count] += du
					}
				}
				last = u
			}
			if math.Abs(turns-float64(count)) > .02 {
				t.Errorf("%s: the ornament turns %.3f motifs, want %d", name, turns, count)
			}
			for k, s := range shares {
				if math.Abs(s-shares[0]) > .03 || s < .05 {
					t.Errorf("%s: motif %d of %d covers %.3f of its stretch, the first %.3f", name, k, count, s, shares[0])
				}
			}
			if tc.lobes > 0 {
				// A panel's edge is a motif's edge.
				body := &f.Prims[0]
				for k := range tc.lobes {
					p, _ := surfacePoint(f, body.Panels().Angle(float64(k)+.5)+warp(tc.rx, tc.rz, body.Panels().Angle(float64(k)+.5)), f.Prims[1].Pos[1], op[:2] == "co")
					if u := in.Turn(p); math.Abs(u-math.Round(u)) > .03 {
						t.Errorf("%s: groove %d lies at motif %.3f", name, k, u)
					}
				}
			}
		}
	}
}

// warp is what an angle on the round section of an oval body differs by from that in space.
func warp(rx, rz, a float64) float64 {
	s, c := math.Sincos(a)
	return math.Remainder(math.Atan2(rx*s, rz*c)-a, 2*math.Pi)
}

// surfacePoint is the outermost point of the body, or of the band over it, at angle a and height y.
func surfacePoint(f *sceneclothedit2.SculptField, a, y float64, band bool) ([3]float64, bool) {
	s, c := math.Sincos(a)
	lo, hi := 0.0, 1.0
	for range 60 {
		m := (lo + hi) / 2
		d := f.PrimDistanceOf(0, nil, m*s, y, m*c)
		if band {
			d = min(d, f.PrimDistanceOf(1, nil, m*s, y, m*c))
		}
		if d < 0 {
			lo = m
		} else {
			hi = m
		}
	}
	return [3]float64{lo * s, y, lo * c}, lo > .01
}

// TestLobesAndOrnamentsBound checks that the bounds the samplers prune by hold for a lobed sphere, ellipsoid and tube, turned and mirrored, and for ornaments on them.
func TestLobesAndOrnamentsBound(t *testing.T) {
	f := compile(t, `- {name: a, shape: ellipsoid, pos: [.1,0,0], rot: [.3,.2,.5], radii: [.25,.2,.15], lobes: {count: 11, sharp: .5}}
- {name: b, shape: sphere, pos: [0,.5,0], radius: .2, lobes: {count: 24, depth: -.01}}
- {name: c, shape: tube, from: [-.3,-.2,0], to: [-.2,.4,.1], bend: [.1,0,0], radius: [[0,.05],[.4,.1],[1,.03]], lobes: 6}
- {shape: band, on: b, pos: [0,.5,0], width: .06, thickness: .01, ornament: fret}
- {shape: band, op: paint, on: a, pos: [.1,0,0], rot: [.3,.2,.5], width: .05, thickness: .01, color: '#ff0000', ornament: scroll}
- {shape: tube, points: [{pos: [.3,0,.3], radius: .005, width: .05},{pos: [.3,.4,.3], radius: .005, width: .06}], trim: {width: .03, ornament: wave}}
`)
	rng := rand.New(rand.NewSource(7))
	for range 4000 {
		c := [3]float64{rng.Float64()*1.2 - .6, rng.Float64()*1.4 - .5, rng.Float64()*1.2 - .6}
		r := .005 + .1*rng.Float64()
		for i := range f.Prims {
			cp := &f.Prims[i]
			lo, hi := scenesculpt.PrimInterval(cp, c[0], c[1], c[2], r)
			slope := cp.SlopeIn(nil, c[0], c[1], c[2], r)
			at := scenesculpt.EvalPrim(cp, c[0], c[1], c[2])
			for range 6 {
				d := [3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}
				s := r * math.Cbrt(rng.Float64()) / scenesculpt.Norm3(d)
				q := [3]float64{c[0] + d[0]*s, c[1] + d[1]*s, c[2] + d[2]*s}
				v := scenesculpt.EvalPrim(cp, q[0], q[1], q[2])
				if v < lo || v > hi {
					t.Fatalf("primitive %d: %v lies outside [%v, %v] within %v of %v", i, v, lo, hi, r, c)
				}
				if l := scenesculpt.Dist3(c, q); math.Abs(v-at) > slope*l+1e-9 {
					t.Fatalf("primitive %d changes by %v over %v, faster than %v", i, v-at, l, slope)
				}
			}
		}
	}
}

// TestRibs checks that ribs run up every groove of a lobed body, one each, on its surface, swollen at their joints, and that a body without lobes needs a count.
func TestRibs(t *testing.T) {
	for _, body := range []string{"shape: ellipsoid, pos: [0,.5,0], rot: [0,.4,.2], radii: [.25,.21,.2]", "shape: sphere, radius: .2", "shape: tube, from: [0,0,0], to: [0,.5,0], radius: [[0,.1],[.5,.2],[1,.08]]"} {
		f := compile(t, "- {name: body, "+body+", lobes: 9}\n- {shape: tube, ribs: body, radius: .004, joints: {count: 3, size: .5}}\n")
		if n := len(f.Prims); n != 10 {
			t.Fatalf("%s: %d primitives, want the body and 9 ribs", body, n)
		}
		for i := 1; i < 10; i++ {
			tube := f.Prims[i].Tube
			if math.Abs(tube.Rmax-.006) > 1e-6 {
				t.Errorf("%s: rib %d swells to %v, want .006", body, i, tube.Rmax)
			}
			for _, s := range tube.Segs {
				if d := scenesculpt.EvalPrim(&f.Prims[0], s.A[0], s.A[1], s.A[2]); math.Abs(d) > .003 {
					t.Errorf("%s: rib %d is %v off the body at %v", body, i, d, s.A)
				}
				if u := scenemotif.Across(f.Prims[0].Turn(s.A[0], s.A[1], s.A[2])); u < .97 {
					t.Errorf("%s: rib %d leaves its groove for %v at %v", body, i, u, s.A)
				}
			}
		}
	}
	if f := compile(t, "- {name: body, shape: sphere, radius: .2}\n- {shape: tube, ribs: {on: body, count: 5}, radius: .004}\n"); len(f.Prims) != 6 {
		t.Errorf("5 ribs on a plain ball give %d primitives", len(f.Prims))
	}
}

// TestLinesLieOnLobes checks that a line drawn a little in front of a lobed body, as a mouth on a lantern is, is laid on it all along.
func TestLinesLieOnLobes(t *testing.T) {
	f := compile(t, "- {name: body, shape: ellipsoid, pos: [0,.5,0], radii: [.25,.21,.25], lobes: 16}\n- {shape: tube, op: paint, color: '#000000', points: [{pos: [-.036,.46,.242], radius: .005},{pos: [-.02,.446,.245], radius: .007},{pos: [0,.441,.25], radius: .0075},{pos: [.02,.446,.245], radius: .007},{pos: [.036,.46,.242], radius: .005}]}\n")
	sts := f.Prims[1].Tube.Stations(.002)
	for _, s := range sts {
		if d := scenesculpt.EvalPrim(&f.Prims[0], s.Pos[0], s.Pos[1], s.Pos[2]); math.Abs(d) > .7*s.R {
			t.Errorf("the line is %v off the body at %v, where it is %v wide", d, s.Pos, s.R)
		}
	}
}

// TestPanelLight checks that a gradient with an edge gives its stops' light in the middle of a lobe and the edge's in the groove.
func TestPanelLight(t *testing.T) {
	f := compile(t, "- {name: body, shape: sphere, radius: .2, material: lit, lobes: {count: 8, depth: 0}}\n")
	w, g := make([]float64, 1), make([]float64, 1)
	mid, _ := surfacePoint(f, 0, 0, false)
	groove, _ := surfacePoint(f, math.Pi/8, 0, false)
	a, b := f.LightAt(f, nil, mid, w, g), f.LightAt(f, nil, groove, w, g)
	if !(a[0] > 1.9 && b[0] < .1 && b[0] > 0) {
		t.Errorf("the panel gives off %v in its middle and %v at its edge", a, b)
	}
}

// TestOrnamentErrors checks that mistakes are answered on their key.
func TestOrnamentErrors(t *testing.T) {
	const body = "- {name: body, shape: ellipsoid, radii: [.2,.2,.2]}\n"
	for _, tc := range []struct{ prims, want string }{
		{"- {name: body, shape: box, size: [.2,.2,.2], lobes: 8}\n", "primitives[0].lobes"},
		{"- {name: body, shape: sphere, radius: .2, lobes: 1}\n", "primitives[0].lobes.count"},
		{"- {name: body, shape: sphere, radius: .2, lobes: {count: 8, deep: .1}}\n", "primitives[0].lobes.deep"},
		{"- {name: body, shape: sphere, radius: .2, lobes: {count: 8, depth: .19}}\n", "primitives[0].lobes.depth"},
		{"- {name: body, shape: sphere, radius: .2, joints: 3}\n", "primitives[0].joints"},
		{"- {name: body, shape: sphere, radius: .2, gradient: {stops: [[0,'#ffffff'],[1,'#ffffff']], edge: {colour: '#ff0000'}}}\n", "primitives[0].gradient.edge.colour"},
		{body + "- {shape: tube, ribs: body, radius: .01}\n", "primitives[1].ribs.count"},
		{body + "- {shape: tube, ribs: nobody, radius: .01}\n", "primitives[1].ribs.on"},
		{body + "- {shape: tube, ribs: {on: body, count: 4}}\n", "primitives[1].radius"},
		{body + "- {shape: tube, ribs: {on: body, count: 4}, radius: .01, from: [0,0,0]}\n", "primitives[1].from"},
		{body + "- {shape: band, on: body, width: .05, thickness: .01, ornament: freet}\n", "primitives[1].ornament.motif"},
		{body + "- {shape: band, on: body, width: .05, thickness: .01, ornament: {motif: fret, material: brass}}\n", "primitives[1].ornament.material"},
		{body + "- {shape: band, op: paint, color: '#ffffff', on: body, width: .05, thickness: .01, ornament: {motif: fret, color: redish}}\n", "primitives[1].ornament.color"},
		{"- {name: body, shape: sphere, radius: .2, ornament: fret}\n", "primitives[0].ornament"},
	} {
		if _, err := tryCompile(t, tc.prims); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error on %s", strings.TrimSpace(tc.prims), err, tc.want)
		}
	}
}

// TestPaintedGround holds that a painted band keeps its own color as the ground of an ornament with another, and is the ornament in that color when it names none.
func TestPaintedGround(t *testing.T) {
	const body = "- {name: body, shape: ellipsoid, radii: [.2,.2,.2], color: '#00ff00'}\n"
	const band = "- {shape: band, op: paint, on: body, width: .05, thickness: .01, "
	colors := func(prims string) []string {
		var out []string
		for _, p := range compile(t, body+prims).Prims[1:] {
			c := "green"
			switch {
			case p.Color.X > .9 && p.Color.Z < .1:
				c = "red"
			case p.Color.Z > .9 && p.Color.X < .1:
				c = "blue"
			}
			if p.Inlay() != nil {
				c += " motif"
			}
			out = append(out, c)
		}
		return out
	}
	for prims, want := range map[string]string{
		band + "color: '#0000ff', ornament: {motif: cloud, color: '#ff0000'}}\n": "blue, red motif",
		band + "ornament: {motif: cloud, color: '#ff0000'}}\n":                   "red motif",
		band + "color: '#0000ff', ornament: cloud}\n":                            "blue motif",
	} {
		if got := strings.Join(colors(prims), ", "); got != want {
			t.Errorf("%s is %s, want %s", strings.TrimSpace(prims), got, want)
		}
	}
}

// TestOrnamentUnder holds that an ornament that gives up on a point certain to lose gives the same distance everywhere else.
func TestOrnamentUnder(t *testing.T) {
	f := compile(t, `
- {name: body, shape: ellipsoid, radii: [.25,.21,.25], lobes: 14}
- {op: paint, shape: band, on: body, pos: [0,.1,0], width: .05, thickness: .01, color: '#ffffff', ornament: fret}
- {shape: band, on: body, pos: [0,-.05,0], width: .05, thickness: .01, ornament: cloud}
`)
	rng := rand.New(rand.NewSource(9))
	early := make([]int, len(f.Prims))
	for range 20000 {
		p := [3]float64{.4 * (2*rng.Float64() - 1), .3 * (2*rng.Float64() - 1), .4 * (2*rng.Float64() - 1)}
		for i := range f.Prims {
			cp := &f.Prims[i]
			d := scenesculpt.EvalPrim(cp, p[0], p[1], p[2])
			lose := d + .1*(rng.Float64()-.5)
			v := scenesculpt.EvalPrimSegs(cp, nil, lose, p[0], p[1], p[2])
			if v != d && (d < lose || v < lose) {
				t.Fatalf("primitive %d at %v: %v under %v, want %v", i, p, v, lose, d)
			}
			if v != d {
				early[i]++
			}
		}
	}
	inlays := 0
	for i := range f.Prims {
		if f.Prims[i].Inlay() != nil {
			inlays++
			if early[i] == 0 {
				t.Errorf("the ornament %d never gives up early", i)
			}
		}
	}
	if inlays != 2 {
		t.Errorf("%d ornaments, want 2", inlays)
	}
}
