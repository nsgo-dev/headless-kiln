package mediasprite

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"testing"
)

// polygonSpriteSet is a fixed set of irregular procedural sprites, the kind polygon packing exists for: leaves and swords lying diagonally across their rectangles, and rings whose corners are empty. Alpha is all or nothing and every opaque pixel has its own colour, so a misplaced pixel shows.
func polygonSpriteSet() []SpriteAtlasInput {
	var in []SpriteAtlasInput
	paint := func(name string, w, h int, inside func(x, y float64) bool) {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				if inside(float64(x)+0.5, float64(y)+0.5) {
					img.SetNRGBA(x, y, color.NRGBA{R: uint8(40 + x*3), G: uint8(60 + y*5), B: uint8(len(in)*23 + x*y), A: 255})
				}
			}
		}
		in = append(in, SpriteAtlasInput{Name: name, Image: img})
	}
	// A leaf: a lens of two circular arcs along a diagonal axis.
	for i, angle := range []float64{35, 50, -40, 128, 62, -55} {
		size := 56 + 10*(i%3)
		a := angle * math.Pi / 180
		c, s := math.Cos(a), math.Sin(a)
		half := float64(size) * 0.46
		width := half * 0.36
		paint(fmt.Sprintf("leaf_%d", i), size, size, func(x, y float64) bool {
			dx, dy := x-float64(size)/2, y-float64(size)/2
			u, v := dx*c+dy*s, -dx*s+dy*c
			if math.Abs(u) > half {
				return false
			}
			return math.Abs(v) <= width*(1-(u*u)/(half*half))
		})
	}
	// A sword: a thin blade, a crossguard and a grip, laid corner to corner.
	for i, flip := range []bool{false, true, false, true} {
		size := 64 + 8*i
		paint(fmt.Sprintf("sword_%d", i), size, size, func(x, y float64) bool {
			if flip {
				x = float64(size) - x
			}
			n := float64(size)
			u := (x + y) / math.Sqrt2           // along the blade
			v := (x - y) / math.Sqrt2           // across it
			guard := n * 0.28 * math.Sqrt2      // where the crossguard sits
			length := n * math.Sqrt2 * 0.94     // tip to pommel
			switch {
			case u < 3 || u > length:
				return false
			case math.Abs(u-guard) <= 2.5:
				return math.Abs(v) <= n*0.16
			case u < guard:
				return math.Abs(v) <= 2
			default:
				return math.Abs(v) <= 3.5*(1-(u-guard)/(length-guard))+0.8
			}
		})
	}
	for i, r := range []float64{20, 26, 31} {
		size := int(2*r) + 4
		paint(fmt.Sprintf("ring_%d", i), size, size, func(x, y float64) bool {
			d := math.Hypot(x-float64(size)/2, y-float64(size)/2)
			return d <= r && d >= r*0.62
		})
	}
	return in
}

func polygonOptions(rotate bool) SpriteAtlasOptions {
	opts := DefaultSpriteAtlasOptions()
	opts.Pow2 = false
	opts.Polygon = true
	opts.PolygonThreshold = DefaultCardfitThreshold
	opts.PolygonDilate = 1
	if rotate {
		opts.Rotate = SpriteRotateCW
	}
	return opts
}

// pointInFloatPolygon is an even-odd test of p against poly.
func pointInFloatPolygon(poly [][2]int, x, y float64) bool {
	in := false
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		ay, by := float64(a[1]), float64(b[1])
		if (ay > y) != (by > y) {
			xc := float64(a[0]) + (y-ay)*float64(b[0]-a[0])/(by-ay)
			if x < xc {
				in = !in
			}
		}
	}
	return in
}

func shoelace2(p [][2]int) int64 {
	s := int64(0)
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		s += int64(a[0])*int64(b[1]) - int64(a[1])*int64(b[0])
	}
	return s
}

func triArea2(a, b, c [2]int) int64 {
	return int64(b[0]-a[0])*int64(c[1]-a[1]) - int64(b[1]-a[1])*int64(c[0]-a[0])
}

// spriteSheetMask marks the sheet pixels an entry's mesh may sample: every pixel with a sample point inside its outline on the sheet (8x8 per pixel), grown by grow pixels.
func spriteSheetMask(e SpriteAtlasEntry, w, h, grow int) []bool {
	m := make([]bool, w*h)
	x0, y0, x1, y1 := w, h, 0, 0
	for _, p := range e.VerticesUV {
		x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
	}
	for y := max(y0, 0); y < min(y1, h); y++ {
		for x := max(x0, 0); x < min(x1, w); x++ {
			for k := 0; k < 64 && !m[y*w+x]; k++ {
				if pointInFloatPolygon(e.VerticesUV, float64(x)+(float64(k%8)+0.5)/8, float64(y)+(float64(k/8)+0.5)/8) {
					m[y*w+x] = true
				}
			}
		}
	}
	if grow == 0 {
		return m
	}
	g, gw, _ := growMask(m, w, h, grow)
	out := make([]bool, w*h)
	for y := range h {
		copy(out[y*w:(y+1)*w], g[(y+grow)*gw+grow:])
	}
	return out
}

func TestPolygonPackingBeatsRectanglesWithoutOverlap(t *testing.T) {
	in := polygonSpriteSet()
	for _, rotate := range []bool{false, true} {
		t.Run(fmt.Sprintf("rotate=%v", rotate), func(t *testing.T) {
			opts := polygonOptions(rotate)
			res, err := PackSpriteAtlas(in, opts)
			if err != nil {
				t.Fatal(err)
			}
			rectOpts := opts
			rectOpts.Polygon = false
			rect, err := PackSpriteAtlas(in, rectOpts)
			if err != nil {
				t.Fatal(err)
			}
			area := res.Width * res.Height
			t.Logf("polygon %dx%d = %d px, rectangles %dx%d = %d px (%.1f%% smaller)", res.Width, res.Height, area, rect.Width, rect.Height, rect.Width*rect.Height, 100*(1-float64(area)/float64(rect.Width*rect.Height)))
			if res.Packing != SpritePackingPolygon || res.PolygonArea != area || res.RectArea != rect.Width*rect.Height {
				t.Fatalf("packing %q, areas %d and %d, sheet %d, rectangles %d", res.Packing, res.PolygonArea, res.RectArea, area, rect.Width*rect.Height)
			}
			if float64(area) > 0.8*float64(res.RectArea) {
				t.Fatalf("polygon sheet %d px is not at least 20%% below the rectangle sheet's %d px", area, res.RectArea)
			}
			if rotate && !slices.ContainsFunc(res.Entries, func(e SpriteAtlasEntry) bool { return e.Rotation != 0 }) {
				t.Fatalf("-rotate turned no sprite")
			}
			// No two outlines, each grown by the extrude and one of them also by the pad, share a pixel.
			masks := make([][]bool, len(res.Entries))
			for i, e := range res.Entries {
				masks[i] = spriteSheetMask(e, res.Width, res.Height, res.Extrude)
			}
			for i, e := range res.Entries {
				padded := spriteSheetMask(e, res.Width, res.Height, res.Extrude+res.Pad)
				for j := i + 1; j < len(res.Entries); j++ {
					for k := range padded {
						if padded[k] && masks[j][k] {
							t.Fatalf("%s (padded) and %s overlap at (%d, %d)", e.Name, res.Entries[j].Name, k%res.Width, k/res.Width)
						}
					}
				}
			}
			checkPolygonPixels(t, res, in, opts.PolygonThreshold)
			checkPolygonTriangles(t, res)
		})
	}
}

// checkPolygonPixels holds every opaque source pixel inside its outline, and maps it through the mesh onto the sheet to the very pixel that stores it.
func checkPolygonPixels(t *testing.T, res *SpriteAtlasResult, inputs []SpriteAtlasInput, threshold float64) {
	t.Helper()
	src := map[string]*image.NRGBA{}
	for _, in := range inputs {
		src[in.Name] = toNRGBANormalized(in.Image)
	}
	for _, e := range res.Entries {
		img := src[e.Name]
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				c := img.NRGBAAt(x, y)
				if float64(c.A) <= threshold*255 {
					continue
				}
				px, py := float64(x)+0.5, float64(y)+0.5
				if !pointInFloatPolygon(e.Vertices, px, py) {
					t.Fatalf("%s: opaque pixel (%d, %d) lies outside its outline %v", e.Name, x, y, e.Vertices)
				}
				mapped := false
				for _, tr := range e.Triangles {
					a, b, cc := e.Vertices[tr[0]], e.Vertices[tr[1]], e.Vertices[tr[2]]
					d := float64(triArea2(a, b, cc))
					w0 := ((float64(b[0])-px)*(float64(cc[1])-py) - (float64(b[1])-py)*(float64(cc[0])-px)) / d
					w1 := ((float64(cc[0])-px)*(float64(a[1])-py) - (float64(cc[1])-py)*(float64(a[0])-px)) / d
					w2 := 1 - w0 - w1
					if w0 < -1e-9 || w1 < -1e-9 || w2 < -1e-9 {
						continue
					}
					ua, ub, uc := e.VerticesUV[tr[0]], e.VerticesUV[tr[1]], e.VerticesUV[tr[2]]
					sx := w0*float64(ua[0]) + w1*float64(ub[0]) + w2*float64(uc[0])
					sy := w0*float64(ua[1]) + w1*float64(ub[1]) + w2*float64(uc[1])
					if got := res.Image.NRGBAAt(int(math.Floor(sx)), int(math.Floor(sy))); got != c {
						t.Fatalf("%s: pixel (%d, %d) %v maps to sheet (%.1f, %.1f) holding %v", e.Name, x, y, c, sx, sy, got)
					}
					mapped = true
					break
				}
				if !mapped {
					t.Fatalf("%s: no triangle holds pixel (%d, %d)", e.Name, x, y)
				}
			}
		}
	}
}

// checkPolygonTriangles holds the triangles to tiling the outline exactly: same winding, areas summing to the outline's, and every pixel centre of the outline's box in exactly as many triangles as the outline (one or none).
func checkPolygonTriangles(t *testing.T, res *SpriteAtlasResult) {
	t.Helper()
	for _, e := range res.Entries {
		if len(e.Vertices) < 3 || len(e.Vertices) != len(e.VerticesUV) || len(e.Triangles) == 0 || len(e.Triangles) > len(e.Vertices)-2 {
			t.Fatalf("%s: %d vertices, %d UVs, %d triangles", e.Name, len(e.Vertices), len(e.VerticesUV), len(e.Triangles))
		}
		for _, pts := range [][][2]int{e.Vertices, e.VerticesUV} {
			sum := int64(0)
			for _, tr := range e.Triangles {
				a := triArea2(pts[tr[0]], pts[tr[1]], pts[tr[2]])
				if a <= 0 {
					t.Fatalf("%s: triangle %v is wound against the outline", e.Name, tr)
				}
				sum += a
			}
			if whole := shoelace2(pts); sum != whole {
				t.Fatalf("%s: triangles cover %d, outline %d (doubled areas)", e.Name, sum, whole)
			}
		}
		x0, y0, x1, y1 := math.MaxInt, math.MaxInt, math.MinInt, math.MinInt
		for _, p := range e.Vertices {
			x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
		}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px, py := float64(x)+0.37, float64(y)+0.61
				n := 0
				for _, tr := range e.Triangles {
					if pointInFloatPolygon([][2]int{e.Vertices[tr[0]], e.Vertices[tr[1]], e.Vertices[tr[2]]}, px, py) {
						n++
					}
				}
				want := 0
				if pointInFloatPolygon(e.Vertices, px, py) {
					want = 1
				}
				if n != want {
					t.Fatalf("%s: point (%.2f, %.2f) lies in %d triangles, want %d", e.Name, px, py, n, want)
				}
			}
		}
	}
}

func TestPolygonPackingIsDeterministic(t *testing.T) {
	in := polygonSpriteSet()
	encode := func(in []SpriteAtlasInput) []byte {
		res, err := PackSpriteAtlas(in, polygonOptions(true))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, res.Image); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser, SpriteAtlasFormatCocos2d} {
			b, _, err := EncodeSpriteAtlasMetadata(res, f, "atlas.png")
			if err != nil {
				t.Fatal(err)
			}
			buf.Write(b)
		}
		return buf.Bytes()
	}
	first := encode(in)
	reversed := slices.Clone(in)
	slices.Reverse(reversed)
	if !bytes.Equal(first, encode(in)) || !bytes.Equal(first, encode(reversed)) {
		t.Fatal("polygon packing wrote different bytes for the same sprites")
	}
}

func TestPolygonPackingFallsBackToRectangles(t *testing.T) {
	// Solid squares gain nothing from outlines.
	var in []SpriteAtlasInput
	for i := range 6 {
		in = append(in, SpriteAtlasInput{Name: fmt.Sprintf("sq%d", i), Image: patternSprite(20+4*i, 20+4*i, 0, uint8(i*30))})
	}
	opts := polygonOptions(false)
	res, err := PackSpriteAtlas(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Packing != SpritePackingRect || res.RectArea != res.Width*res.Height || res.PolygonArea < res.RectArea {
		t.Fatalf("packing %q, polygon %d px, rectangles %d px, sheet %dx%d", res.Packing, res.PolygonArea, res.RectArea, res.Width, res.Height)
	}
	checkAtlasPixels(t, res, in)
	checkPolygonTriangles(t, res)
	for _, e := range res.Entries {
		if len(e.Vertices) != 4 || e.VerticesUV[0] != [2]int{e.Frame.X, e.Frame.Y} {
			t.Fatalf("%s: square sprite mesh %v on the sheet at %v", e.Name, e.Vertices, e.VerticesUV)
		}
	}
	// A rectangle-packed result may go to any format, a polygon-packed one only to formats with meshes.
	if _, _, err := EncodeSpriteAtlasMetadata(res, SpriteAtlasFormatStarling, "a.png"); err != nil {
		t.Fatal(err)
	}
	poly, err := PackSpriteAtlas(polygonSpriteSet(), opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{SpriteAtlasFormatGodot, SpriteAtlasFormatLibGDX, SpriteAtlasFormatSpine, SpriteAtlasFormatStarling} {
		if _, _, err := EncodeSpriteAtlasMetadata(poly, f, "a.png"); err == nil {
			t.Fatalf("%s accepted a polygon-packed atlas", f)
		}
	}
}

func TestPolygonPackingPagesAndAliases(t *testing.T) {
	in := polygonSpriteSet()
	in = append(in, SpriteAtlasInput{Name: "leaf_copy", Image: in[0].Image})
	opts := polygonOptions(true)
	opts.Alias = true
	opts.MaxSize = 128
	pages, err := PackSpriteAtlasPages(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, p := range pages {
		if p.Packing != SpritePackingPolygon || p.PolygonArea >= p.RectArea {
			t.Fatalf("page packing %q, %d px against %d", p.Packing, p.PolygonArea, p.RectArea)
		}
		count += len(p.Entries)
		checkPolygonPixels(t, p, in, opts.PolygonThreshold)
		checkPolygonTriangles(t, p)
	}
	if len(pages) < 2 || count != len(in) {
		t.Fatalf("%d pages holding %d of %d sprites", len(pages), count, len(in))
	}
}

func TestSpriteOutlineKeepsConcavityWithinBudget(t *testing.T) {
	// An L: a concave outline holds it in 6 vertices, its hull would waste a quarter of the box.
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			if x < 12 || y >= 28 {
				img.SetNRGBA(x, y, color.NRGBA{R: 200, A: 255})
			}
		}
	}
	crop := SpriteRect{W: 40, H: 40}
	for _, verts := range []int{4, 8, 16} {
		poly := spriteOutline(img, crop, 0.02, 0, verts)
		if len(poly) > verts || iarea2(poly) <= 0 {
			t.Fatalf("verts %d: outline %v", verts, poly)
		}
		want := int64(2 * (12*40 + 28*12))
		if verts >= 6 && iarea2(poly) != want {
			t.Fatalf("verts %d: outline %v covers %d, want the L's %d (doubled)", verts, poly, iarea2(poly), want)
		}
	}
	// A transparent sprite gets its whole rectangle.
	if poly := spriteOutline(image.NewNRGBA(image.Rect(0, 0, 3, 2)), SpriteRect{W: 3, H: 2}, 0.02, 1, 8); len(poly) != 4 || poly[2] != (ipt{3, 2}) {
		t.Fatalf("empty sprite outline %v", poly)
	}
}
