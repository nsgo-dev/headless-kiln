package spriteshatter

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// crescent is a w x h sprite with a concave bite, a hole, a soft half-transparent rim and a stray speck, so cells come out concave, holed and split.
func crescent(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	rx, ry := float64(w)*0.45, float64(h)*0.45
	for y := range h {
		for x := range w {
			px, py := float64(x)+0.5, float64(y)+0.5
			e := math.Hypot((px-cx)/rx, (py-cy)/ry)
			bite := math.Hypot((px-cx-rx*0.8)/(rx*0.5), (py-cy)/(ry*0.5)) < 1
			hole := math.Hypot((px-cx+rx*0.35)/(rx*0.15), (py-cy)/(ry*0.2)) < 1
			switch {
			case e < 0.92 && !bite && !hole:
				img.SetNRGBA(x, y, color.NRGBA{uint8(90 + x*3%120), uint8(60 + y*5%150), 180, 255})
			case e < 1 && !bite && !hole:
				img.SetNRGBA(x, y, color.NRGBA{40, 40, 60, 110})
			}
		}
	}
	img.SetNRGBA(1, 1, color.NRGBA{255, 255, 255, 255})
	return img
}

func shatter(t *testing.T, img image.Image, o Options) *Result {
	t.Helper()
	r, err := Shatter(img, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func variants() map[string]Options {
	uniform := DefaultOptions()
	uniform.Pieces, uniform.Seed = 24, 7
	impact := uniform
	impact.Impact = &Vec{20, 30}
	radial := impact
	radial.Radial = true
	exact := uniform
	exact.Tolerance = 0
	return map[string]Options{"uniform": uniform, "impact": impact, "radial": radial, "exact": exact}
}

func TestShardsTileTheSprite(t *testing.T) {
	src := crescent(96, 64)
	for name, o := range variants() {
		t.Run(name, func(t *testing.T) {
			r := shatter(t, src, o)
			cover := make([]int, 96*64)
			rebuilt := image.NewNRGBA(src.Rect)
			for _, s := range r.Shards {
				if s.Image.Rect.Dx() != s.W || s.Image.Rect.Dy() != s.H {
					t.Fatalf("%s: image %v, want %dx%d", s.Name, s.Image.Rect, s.W, s.H)
				}
				for y := range s.H {
					for x := range s.W {
						p := s.Image.NRGBAAt(x, y)
						if p.A == 0 {
							continue
						}
						cover[(s.Y+y)*96+s.X+x]++
						rebuilt.SetNRGBA(s.X+x, s.Y+y, p)
					}
				}
			}
			for i, n := range cover {
				opaque := src.Pix[i*4+3] > 0
				if (opaque && n != 1) || (!opaque && n != 0) {
					t.Fatalf("pixel %d,%d (alpha %d) is in %d shards", i%96, i/96, src.Pix[i*4+3], n)
				}
			}
			if !bytes.Equal(rebuilt.Pix, src.Pix) {
				t.Fatal("the shards do not rebuild the sprite")
			}
			mass := 0.0
			for _, s := range r.Shards {
				mass += s.Mass
			}
			if math.Abs(mass-o.Mass) > 1e-3 {
				t.Fatalf("masses sum to %v, want %v", mass, o.Mass)
			}
		})
	}
}

// inside reports whether p lies strictly inside the clockwise convex loop.
func inside(loop [][2]float64, p Vec) bool {
	for i := range loop {
		if cross(Vec(loop[i]), Vec(loop[(i+1)%len(loop)]), p) <= 1e-3 {
			return false
		}
	}
	return true
}

func TestCollidersAreConvexAndInsideTheirShard(t *testing.T) {
	src := crescent(96, 64)
	for name, o := range variants() {
		t.Run(name, func(t *testing.T) {
			r := shatter(t, src, o)
			solid, covered := 0, 0
			for i := range r.Owner {
				if float64(src.Pix[i*4+3]) > o.Threshold*255 {
					solid++
				}
			}
			for si, s := range r.Shards {
				pivot := Vec(s.Pivot)
				for _, piece := range s.Pieces {
					if len(piece) < 3 || len(piece) > spritephysics.MaxPieceVerts {
						t.Fatalf("%s: piece of %d vertices", s.Name, len(piece))
					}
					loop := make([]Vec, len(piece))
					for i, q := range piece {
						loop[i] = Vec{q[0] + pivot[0], q[1] + pivot[1]}
						if q := loop[i]; q[0] < float64(s.X)-o.Tolerance-1e-3 || q[1] < float64(s.Y)-o.Tolerance-1e-3 || q[0] > float64(s.X+s.W)+o.Tolerance+1e-3 || q[1] > float64(s.Y+s.H)+o.Tolerance+1e-3 {
							t.Fatalf("%s: vertex %v outside its rectangle %d,%d %dx%d", s.Name, q, s.X, s.Y, s.W, s.H)
						}
					}
					if polyArea(loop) <= 0 {
						t.Fatalf("%s: piece %v is not clockwise", s.Name, piece)
					}
					for i := range loop {
						if cross(loop[i], loop[(i+1)%len(loop)], loop[(i+2)%len(loop)]) < -1e-3 {
							t.Fatalf("%s: piece %v is not convex", s.Name, piece)
						}
					}
					abs := make([][2]float64, len(loop))
					for i, q := range loop {
						abs[i] = q
					}
					for y := range 64 {
						for x := range 96 {
							if !inside(abs, Vec{float64(x) + 0.5, float64(y) + 0.5}) {
								continue
							}
							covered++
							k := y*96 + x
							switch {
							case r.Owner[k] == si:
							case o.Tolerance == 0:
								t.Fatalf("%s: pixel %d,%d inside its collider belongs to shard %d", s.Name, x, y, r.Owner[k])
							case r.Owner[k] >= 0:
								t.Fatalf("%s: collider reaches pixel %d,%d of shard %d", s.Name, x, y, r.Owner[k])
							}
						}
					}
				}
			}
			if ratio := float64(covered) / float64(solid); ratio < 0.85 || ratio > 1.1 {
				t.Fatalf("colliders cover %d pixel centres of %d solid pixels", covered, solid)
			}
		})
	}
}

func TestPieceCount(t *testing.T) {
	src := crescent(96, 64)
	for _, n := range []int{1, 2, 5, 24, 80} {
		o := DefaultOptions()
		o.Pieces, o.Seed = n, 3
		r := shatter(t, src, o)
		if len(r.Shards) < 1 || len(r.Shards) > n {
			t.Fatalf("-pieces %d gave %d shards", n, len(r.Shards))
		}
		if n >= 5 && len(r.Shards) < n/2 {
			t.Fatalf("-pieces %d gave only %d shards", n, len(r.Shards))
		}
	}
	o := DefaultOptions()
	o.Pieces, o.Seed, o.MinArea = 40, 3, 0
	few := shatter(t, src, o)
	o.MinArea = 300
	merged := shatter(t, src, o)
	if len(merged.Shards) >= len(few.Shards) || merged.Merged == 0 {
		t.Fatalf("-min-area 300 left %d shards of %d", len(merged.Shards), len(few.Shards))
	}
	for _, s := range merged.Shards {
		if float64(s.Area) < o.MinArea {
			t.Fatalf("%s has %d pixels, under -min-area", s.Name, s.Area)
		}
	}
	if len(merged.Shards)+merged.Merged+merged.EmptyCells != len(merged.Seeds) {
		t.Fatalf("%d shards, %d merged and %d empty do not add up to %d seeds", len(merged.Shards), merged.Merged, merged.EmptyCells, len(merged.Seeds))
	}
}

func TestImpactGathersSmallShards(t *testing.T) {
	src := crescent(96, 64)
	o := DefaultOptions()
	o.Pieces, o.Seed, o.MinArea = 40, 11, 0
	o.Impact = &Vec{24, 32}
	r := shatter(t, src, o)
	var nearA, farA, nearN, farN float64
	for _, s := range r.Shards {
		if s.Distance < 20 {
			nearA, nearN = nearA+float64(s.Area), nearN+1
		} else {
			farA, farN = farA+float64(s.Area), farN+1
		}
		if s.Distance > 1e-6 && math.Abs(math.Hypot(s.Impulse[0], s.Impulse[1])-1) > 1e-3 {
			t.Fatalf("%s: impulse %v is not a unit vector", s.Name, s.Impulse)
		}
		want := Vec{s.Pivot[0] - 24, s.Pivot[1] - 32}
		if want[0]*s.Impulse[0]+want[1]*s.Impulse[1] < 0 {
			t.Fatalf("%s: impulse %v points towards the impact", s.Name, s.Impulse)
		}
	}
	if nearN < 3 || farN < 3 || nearA/nearN*2 > farA/farN {
		t.Fatalf("near the impact %v shards average %v pixels, far %v average %v", nearN, nearA/nearN, farN, farA/farN)
	}
}

func encode(t *testing.T, r *Result) []byte {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Shards {
		data = append(data, s.Image.Pix...)
	}
	return data
}

func TestDeterministic(t *testing.T) {
	src := crescent(96, 64)
	for name, o := range variants() {
		a, b := encode(t, shatter(t, src, o)), encode(t, shatter(t, src, o))
		if !bytes.Equal(a, b) {
			t.Fatalf("%s: two runs differ", name)
		}
		o.Seed++
		if bytes.Equal(a, encode(t, shatter(t, src, o))) {
			t.Fatalf("%s: another seed gave the same shards", name)
		}
	}
}

func TestRadialSeeds(t *testing.T) {
	src := crescent(96, 64)
	o := DefaultOptions()
	o.Pieces, o.Radial, o.MinArea = 31, true, 0
	r := shatter(t, src, o)
	if r.Seeding != SeedingRadial || len(r.Seeds) > 31 || len(r.Seeds) < 25 {
		t.Fatalf("radial seeding %q placed %d seeds", r.Seeding, len(r.Seeds))
	}
	if r.Seeds[0] != [2]float64{48, 32} {
		t.Fatalf("the first radial seed is %v, want the centre", r.Seeds[0])
	}
	// The seeds after the first sit on rings: each ring's distances stay close together.
	rings := 0
	last := -1.0
	for _, s := range r.Seeds[1:] {
		d := math.Hypot(s[0]-48, s[1]-32)
		if d > last+5 {
			rings++
		}
		last = d
	}
	if rings < 2 {
		t.Fatalf("radial seeds form %d rings", rings)
	}
}

func TestOptionsValidate(t *testing.T) {
	bad := []func(*Options){
		func(o *Options) { o.Pieces = 0 },
		func(o *Options) { o.Pieces = MaxPieces + 1 },
		func(o *Options) { o.ImpactBias = 1.5 },
		func(o *Options) { o.MinArea = -1 },
		func(o *Options) { o.Threshold = 1 },
		func(o *Options) { o.Tolerance = math.Inf(1) },
		func(o *Options) { o.Mass = 0 },
		func(o *Options) { o.Impact = &Vec{math.NaN(), 0} },
	}
	for i, f := range bad {
		o := DefaultOptions()
		f(&o)
		if _, err := Shatter(crescent(8, 8), o); err == nil {
			t.Fatalf("case %d: want an error", i)
		}
	}
	if _, err := Shatter(image.NewNRGBA(image.Rect(0, 0, 4, 4)), DefaultOptions()); err == nil {
		t.Fatal("a transparent image shattered")
	}
}

func TestPreviewGolden(t *testing.T) {
	o := DefaultOptions()
	o.Pieces, o.Seed, o.MinArea = 6, 5, 4
	o.Impact = &Vec{8, 7}
	r := shatter(t, crescent(24, 14), o)
	img := r.Preview(DefaultSpread, 1)
	if img.Rect.Dx() > 64 || img.Rect.Dy() > 36 {
		t.Fatalf("preview is %v, over 64x36", img.Rect)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "crescent-impact.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}
