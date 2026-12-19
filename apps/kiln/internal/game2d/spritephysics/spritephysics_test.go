package spritephysics

import (
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// paint returns a w x h image opaque where solid says so and clear elsewhere.
func paint(w, h int, solid func(x, y int) bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if solid(x, y) {
				img.SetNRGBA(x, y, color.NRGBA{200, 120, 40, 255})
			}
		}
	}
	return img
}

func inDisc(x, y int, cx, cy, r float64) bool {
	dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
	return dx*dx+dy*dy <= r*r
}

func traceOne(t *testing.T, img *image.NRGBA, opts Options) FrameShapes {
	t.Helper()
	b := img.Bounds()
	s, err := Trace(img, "t.png", WholeImage("t", b.Dx(), b.Dy(), nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	return s.Frames[0]
}

func vecs(loop [][2]float64) []Vec {
	out := make([]Vec, len(loop))
	for i, p := range loop {
		out[i] = Vec(p)
	}
	return out
}

func polyArea(p Polygon) float64 {
	a := signedArea(vecs(p.Outer))
	for _, h := range p.Holes {
		a += signedArea(vecs(h))
	}
	return a
}

// insidePolygon is the even-odd rule over an island's outline and holes.
func insidePolygon(p Polygon, q Vec) bool {
	in := insideLoop(vecs(p.Outer), q)
	for _, h := range p.Holes {
		if insideLoop(vecs(h), q) {
			in = !in
		}
	}
	return in
}

func boundaryDist(fs FrameShapes, q Vec) float64 {
	d := math.Inf(1)
	for _, p := range fs.Polygons {
		for _, loop := range append([][][2]float64{p.Outer}, p.Holes...) {
			for i := range loop {
				d = min(d, segDist(q, Vec(loop[i]), Vec(loop[(i+1)%len(loop)])))
			}
		}
	}
	return d
}

// clipConvex is the part of convex loop a inside convex loop b (both clockwise on screen), by Sutherland–Hodgman.
func clipConvex(a, b []Vec) []Vec {
	out := a
	for i := range b {
		p, q := b[i], b[(i+1)%len(b)]
		in := out
		out = nil
		for j := range in {
			c, d := in[j], in[(j+1)%len(in)]
			cin, din := cross(p, q, c) >= 0, cross(p, q, d) >= 0
			if cin {
				out = append(out, c)
			}
			if cin != din {
				cc, dd := cross(p, q, c), cross(p, q, d)
				t := cc / (cc - dd)
				out = append(out, Vec{c[0] + t*(d[0]-c[0]), c[1] + t*(d[1]-c[1])})
			}
		}
		if len(out) == 0 {
			return nil
		}
	}
	return out
}

// checkPieces checks an island's pieces: convex, clockwise on screen, at most k vertices, pairwise disjoint but for their edges, and together exactly the island's area.
func checkPieces(t *testing.T, p Polygon, k int) {
	t.Helper()
	sum := 0.0
	for i, piece := range p.Pieces {
		v := vecs(piece)
		if len(v) < 3 || len(v) > k {
			t.Fatalf("piece %d has %d vertices, want 3 to %d", i, len(v), k)
		}
		for j := range v {
			if c := cross(v[(j+len(v)-1)%len(v)], v[j], v[(j+1)%len(v)]); c <= 0 {
				t.Fatalf("piece %d is not strictly convex clockwise at vertex %d (%v): %v", i, j, c, v)
			}
		}
		sum += signedArea(v)
		for _, other := range p.Pieces[i+1:] {
			if ov := clipConvex(v, vecs(other)); len(ov) >= 3 && math.Abs(signedArea(ov)) > 1e-6 {
				t.Fatalf("pieces overlap by %v: %v and %v", signedArea(ov), v, other)
			}
		}
	}
	if want := polyArea(p); math.Abs(sum-want) > 1e-6*max(1, want) {
		t.Fatalf("pieces cover %v, polygon %v", sum, want)
	}
}

func TestTraceSquareExact(t *testing.T) {
	img := paint(10, 10, func(x, y int) bool { return x >= 2 && x < 8 && y >= 3 && y < 7 })
	opts := DefaultOptions()
	opts.Tolerance = 0
	fs := traceOne(t, img, opts)
	if len(fs.Polygons) != 1 || len(fs.Polygons[0].Holes) != 0 {
		t.Fatalf("polygons %+v", fs.Polygons)
	}
	// Marching squares through pixel centres cuts each corner by half a pixel along both edges.
	want := [][2]float64{{2.5, 3}, {7.5, 3}, {8, 3.5}, {8, 6.5}, {7.5, 7}, {2.5, 7}, {2, 6.5}, {2, 3.5}}
	got := fs.Polygons[0].Outer
	start := slices.Index(got, want[0])
	if start < 0 || len(got) != len(want) {
		t.Fatalf("outline %v, want %v", got, want)
	}
	for i := range want {
		if got[(start+i)%len(got)] != want[i] {
			t.Fatalf("outline %v, want %v", got, want)
		}
	}
	if fs.Stats.Area != 23.5 || fs.Stats.SolidPixels != 24 || fs.Stats.MaxError != 0 {
		t.Fatalf("stats %+v", fs.Stats)
	}
	checkPieces(t, fs.Polygons[0], 8)
	if len(fs.Polygons[0].Pieces) != 1 {
		t.Fatalf("a convex octagon should stay one piece, got %d", len(fs.Polygons[0].Pieces))
	}
	opts.PieceVerts = 4
	fs = traceOne(t, img, opts)
	checkPieces(t, fs.Polygons[0], 4)
}

func TestTraceCircleRingIslands(t *testing.T) {
	cases := []struct {
		name          string
		img           *image.NRGBA
		islands       int
		holes         int
		area          float64
		inside, outer []Vec
	}{
		{"circle", paint(48, 48, func(x, y int) bool { return inDisc(x, y, 24, 24, 20) }), 1, 0, math.Pi * 400, []Vec{{24, 24}}, []Vec{{2, 2}}},
		{"ring", paint(48, 48, func(x, y int) bool { return inDisc(x, y, 24, 24, 20) && !inDisc(x, y, 24, 24, 9) }), 1, 1, math.Pi * (400 - 81), []Vec{{24, 7}}, []Vec{{24, 24}}},
		{"two islands", paint(40, 20, func(x, y int) bool { return inDisc(x, y, 10, 10, 7) || x >= 24 && x < 36 && y >= 4 && y < 16 }), 2, 0, math.Pi*49 + 144, []Vec{{10, 10}, {30, 10}}, []Vec{{20, 10}}},
		{"island in a hole", paint(48, 48, func(x, y int) bool {
			return inDisc(x, y, 24, 24, 20) && !inDisc(x, y, 24, 24, 12) || inDisc(x, y, 24, 24, 5)
		}), 2, 1, math.Pi * (400 - 144 + 25), []Vec{{24, 24}, {24, 6}}, []Vec{{24, 15}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := traceOne(t, c.img, DefaultOptions())
			if fs.Stats.Islands != c.islands || fs.Stats.Holes != c.holes {
				t.Fatalf("islands %d holes %d, want %d and %d", fs.Stats.Islands, fs.Stats.Holes, c.islands, c.holes)
			}
			if math.Abs(fs.Stats.Area-c.area) > 0.06*c.area {
				t.Fatalf("area %v, want about %v", fs.Stats.Area, c.area)
			}
			in := func(q Vec) bool {
				for _, p := range fs.Polygons {
					if insidePolygon(p, q) {
						return true
					}
				}
				return false
			}
			for _, q := range c.inside {
				if !in(q) {
					t.Fatalf("%v should be solid", q)
				}
			}
			for _, q := range c.outer {
				if in(q) {
					t.Fatalf("%v should be empty", q)
				}
			}
			for _, p := range fs.Polygons {
				if signedArea(vecs(p.Outer)) <= 0 {
					t.Fatal("outline is not clockwise on screen")
				}
				for _, h := range p.Holes {
					if signedArea(vecs(h)) >= 0 {
						t.Fatal("hole is not counter-clockwise on screen")
					}
				}
				checkPieces(t, p, MaxPieceVerts)
			}
		})
	}
}

// blob is a deterministic random sprite: a few overlapping discs with some discs cut out, so it has bays, holes and islands.
func blob(seed uint64, w, h int) *image.NRGBA {
	r := rand.New(rand.NewPCG(seed, 7))
	type disc struct{ x, y, r float64 }
	var add, cut []disc
	for range 2 + r.IntN(5) {
		add = append(add, disc{r.Float64() * float64(w), r.Float64() * float64(h), 3 + r.Float64()*float64(w)/4})
	}
	for range r.IntN(4) {
		cut = append(cut, disc{r.Float64() * float64(w), r.Float64() * float64(h), 1 + r.Float64()*float64(w)/8})
	}
	return paint(w, h, func(x, y int) bool {
		in := false
		for _, d := range add {
			in = in || inDisc(x, y, d.x, d.y, d.r)
		}
		for _, d := range cut {
			if inDisc(x, y, d.x, d.y, d.r) {
				return false
			}
		}
		return in
	})
}

// TestTraceTolerance checks, over random sprites, that a simplified outline stays within tolerance of the traced boundary, so every pixel centre farther than that from the outline keeps its side, and that the convex pieces always tile the polygon.
func TestTraceTolerance(t *testing.T) {
	for seed := range uint64(40) {
		img := blob(seed, 40, 32)
		for _, tol := range []float64{0, 0.5, 1, 2.5} {
			opts := DefaultOptions()
			opts.Tolerance, opts.MinArea = tol, 0
			opts.PieceVerts = 3 + int(seed%6)
			fs := traceOne(t, img, opts)
			if fs.Stats.MaxError > tol+1e-9 {
				t.Fatalf("seed %d tolerance %v: max error %v", seed, tol, fs.Stats.MaxError)
			}
			for y := range 32 {
				for x := range 40 {
					q := Vec{float64(x) + 0.5, float64(y) + 0.5}
					// The traced boundary runs through pixel edges' midpoints, at most 1/sqrt(2) from a boundary pixel's centre.
					if boundaryDist(fs, q) <= tol+0.75 {
						continue
					}
					in := false
					for _, p := range fs.Polygons {
						in = in || insidePolygon(p, q)
					}
					if solid := img.NRGBAAt(x, y).A > 127; in != solid {
						t.Fatalf("seed %d tolerance %v: pixel %d,%d solid %v but inside %v", seed, tol, x, y, solid, in)
					}
				}
			}
			for _, p := range fs.Polygons {
				checkPieces(t, p, opts.PieceVerts)
			}
		}
	}
}

func TestTraceMaxVerts(t *testing.T) {
	img := paint(64, 64, func(x, y int) bool { return inDisc(x, y, 32, 32, 28) })
	opts := DefaultOptions()
	opts.Tolerance = 0
	full := traceOne(t, img, opts)
	opts.MaxVerts = 6
	capped := traceOne(t, img, opts)
	if n := len(capped.Polygons[0].Outer); n != 6 || len(full.Polygons[0].Outer) <= 6 {
		t.Fatalf("capped outline has %d vertices, uncapped %d", n, len(full.Polygons[0].Outer))
	}
	// Six of a circle's points span a hexagon, two thirds of its area or more.
	if capped.Stats.Area < 0.6*full.Stats.Area {
		t.Fatalf("capped area %v of %v", capped.Stats.Area, full.Stats.Area)
	}
	checkPieces(t, capped.Polygons[0], 8)
}

func TestTraceThresholdDilateMinArea(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := 2; y < 8; y++ {
		for x := 2; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 100})
		}
	}
	img.SetNRGBA(15, 5, color.NRGBA{0, 0, 0, 255})
	opts := DefaultOptions()
	if fs := traceOne(t, img, opts); fs.Stats.Islands != 0 || !fs.Empty {
		t.Fatalf("alpha 100 is below the default threshold, and a lone pixel below -min-area: %+v", fs.Stats)
	}
	opts.Threshold = 0.3
	if fs := traceOne(t, img, opts); fs.Stats.Islands != 1 || fs.Stats.SolidPixels != 37 {
		t.Fatalf("threshold 0.3: %+v", fs.Stats)
	}
	opts.Dilate = 1
	if fs := traceOne(t, img, opts); fs.Stats.SolidPixels != 60+5 {
		t.Fatalf("dilate 1 grows the square by a pixel along each side, not its corners, and the speck to a plus: %+v", fs.Stats)
	}
}

// TestTraceAtlasFrames traces two frames that touch on the sheet, one of them trimmed out of a larger sprite: each is traced alone, and the trimmed one's shape is placed in its untrimmed sprite.
func TestTraceAtlasFrames(t *testing.T) {
	img := paint(16, 8, func(x, y int) bool { return x >= 4 && x < 12 && y >= 2 && y < 6 })
	atlas := `{"frames":{
		"a":{"frame":{"x":0,"y":0,"w":8,"h":8},"rotated":false,"trimmed":false,"spriteSourceSize":{"x":0,"y":0,"w":8,"h":8},"sourceSize":{"w":8,"h":8}},
		"b":{"frame":{"x":8,"y":0,"w":8,"h":8},"rotated":false,"trimmed":true,"spriteSourceSize":{"x":3,"y":1,"w":8,"h":8},"sourceSize":{"w":12,"h":10},"pivot":{"x":0.5,"y":1}}}}`
	af, err := mediasprite.SpriteAtlasFrames([]byte(atlas), 16, 8)
	if err != nil {
		t.Fatal(err)
	}
	frames := AtlasFrames(af, "s", nil)
	s, err := Trace(img, "s.png", frames, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Frames) != 2 || s.Frames[0].Name != "a" || s.Frames[1].Name != "b" {
		t.Fatalf("frames %+v", s.Frames)
	}
	if s.Frames[0].Pivot != [2]float64{4, 4} || s.Frames[1].Pivot != [2]float64{6, 10} {
		t.Fatalf("pivots %v %v", s.Frames[0].Pivot, s.Frames[1].Pivot)
	}
	for i, f := range s.Frames {
		// Each half alone is a 4x4 square against its frame's edge; the edge between the frames stays a boundary.
		alone := traceOne(t, paint(8, 8, func(x, y int) bool {
			return (i == 0 && x >= 4 || i == 1 && x < 4) && y >= 2 && y < 6
		}), DefaultOptions())
		if f.Stats != alone.Stats || len(f.Polygons) != 1 {
			t.Fatalf("frame %s stats %+v, traced alone %+v", f.Name, f.Stats, alone.Stats)
		}
		for k, p := range f.Polygons[0].Outer {
			q := alone.Polygons[0].Outer[k]
			if p != [2]float64{q[0] + float64(f.OffsetX), q[1] + float64(f.OffsetY)} {
				t.Fatalf("frame %s vertex %d at %v, alone %v", f.Name, k, p, q)
			}
		}
	}
	pv := Vec{0.25, 0.75}
	if f := AtlasFrames(af, "s", &pv)[1]; f.Pivot != (Vec{3, 7.5}) {
		t.Fatalf("-pivot 0.25,0.75 of a 12x10 sprite: %v", f.Pivot)
	}
}

func TestTraceDeterministic(t *testing.T) {
	img := blob(3, 64, 48)
	a, err := Trace(img, "b.png", WholeImage("b", 64, 48, nil), DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Trace(img, "b.png", WholeImage("b", 64, 48, nil), DefaultOptions())
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("two runs differ")
	}
}

func TestOptionsValidate(t *testing.T) {
	for _, o := range []Options{
		{Threshold: 1, PieceVerts: 8}, {Threshold: 0.5, PieceVerts: 9}, {Threshold: 0.5, PieceVerts: 2},
		{Threshold: 0.5, PieceVerts: 8, MaxVerts: 2}, {Threshold: 0.5, PieceVerts: 8, Tolerance: -1}, {Threshold: 0.5, PieceVerts: 8, Dilate: 65},
	} {
		if o.Validate() == nil {
			t.Fatalf("%+v accepted", o)
		}
	}
	if err := DefaultOptions().Validate(); err != nil {
		t.Fatal(err)
	}
}
