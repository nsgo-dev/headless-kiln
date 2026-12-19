package spriteextrude

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// swordRows is an 8x8 sword: a diagonal blade, a guard and a pommel ring with a one-pixel hole at (1, 6). No two solid pixels touch only at a corner, so every edge of its mesh joins exactly two triangles.
var swordRows = []string{
	".....###",
	"....####",
	"...####.",
	".#####..",
	"..###...",
	"####....",
	"#.#.....",
	"###.....",
}

// Sword draws swordRows: blade grey, guard gold and grip brown, with (7, 0) at alpha 128, exactly the default cutoff, and a stray (0, 0) at alpha 127 just below it.
func Sword() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y, row := range swordRows {
		for x, c := range row {
			if c != '#' {
				continue
			}
			col := color.NRGBA{200, 205, 215, 255}
			switch {
			case y == 3 || y == 4 && x == 2:
				col = color.NRGBA{220, 170, 40, 255}
			case y >= 5:
				col = color.NRGBA{120, 70, 30, 255}
			}
			img.SetNRGBA(x, y, col)
		}
	}
	img.SetNRGBA(7, 0, color.NRGBA{230, 235, 245, 128})
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 127})
	return img
}

// ring is a 16x16 disc of radius 6.5 around (8, 8) with a hole of radius 2.6, and a separate 2x2 gem at the top left.
func ring() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			d := math.Hypot(float64(x)+0.5-8, float64(y)+0.5-8)
			if d <= 6.5 && d >= 2.6 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(40 + 12*x), uint8(200 - 8*y), 90, 255})
			}
		}
	}
	for y := range 2 {
		for x := range 2 {
			img.SetNRGBA(x, y, color.NRGBA{60, 120, 255, 255})
		}
	}
	return img
}

type pkey [3]float32

func key(m render3d.Mesh, i uint32) pkey {
	p := m.Positions[i]
	return pkey{p.X, p.Y, p.Z}
}

// assertClosed checks that every edge, matched by position, is walked as often in one direction as in the other, so the surface is closed and consistently wound; with manifold, each edge also joins exactly two triangles. No triangle may be degenerate.
func assertClosed(t *testing.T, m render3d.Mesh, manifold bool) {
	t.Helper()
	type edge [2]pkey
	count := map[edge]int{}
	for tri := 0; tri < len(m.Indices); tri += 3 {
		a, b, c := m.Positions[m.Indices[tri]], m.Positions[m.Indices[tri+1]], m.Positions[m.Indices[tri+2]]
		ab := [3]float64{float64(b.X - a.X), float64(b.Y - a.Y), float64(b.Z - a.Z)}
		ac := [3]float64{float64(c.X - a.X), float64(c.Y - a.Y), float64(c.Z - a.Z)}
		if cr := cross3(ab, ac); dot3(cr, cr) < 1e-18 {
			t.Fatalf("triangle %d is degenerate: %v %v %v", tri/3, a, b, c)
		}
		for k := range 3 {
			count[edge{key(m, m.Indices[tri+k]), key(m, m.Indices[tri+(k+1)%3])}]++
		}
	}
	for e, n := range count {
		back := count[edge{e[1], e[0]}]
		if n != back {
			t.Fatalf("edge %v walked %d times one way and %d the other: the mesh is open", e, n, back)
		}
		if manifold && n != 1 {
			t.Fatalf("edge %v joins %d triangles, want 2", e, 2*n)
		}
	}
}

// frontUVTris are the texture-space triangles, in pixels, of the faces whose normal points along +Z.
func frontUVTris(m render3d.Mesh, w, h int) [][3][2]float64 {
	var out [][3][2]float64
	for tri := 0; tri < len(m.Indices); tri += 3 {
		if m.Normals[m.Indices[tri]].Z < 0.99 {
			continue
		}
		var t [3][2]float64
		for k := range 3 {
			uv := m.UVs[m.Indices[tri+k]]
			t[k] = [2]float64{float64(uv.X) * float64(w), float64(uv.Y) * float64(h)}
		}
		out = append(out, t)
	}
	return out
}

func inTri(t [3][2]float64, p [2]float64) bool {
	s := func(a, b [2]float64) float64 { return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0]) }
	d0, d1, d2 := s(t[0], t[1]), s(t[1], t[2]), s(t[2], t[0])
	return (d0 >= 0 && d1 >= 0 && d2 >= 0) || (d0 <= 0 && d1 <= 0 && d2 <= 0)
}

func covered(tris [][3][2]float64, p [2]float64) bool {
	for _, t := range tris {
		if inTri(t, p) {
			return true
		}
	}
	return false
}

func TestPixelSword(t *testing.T) {
	img := Sword()
	m, tex, rep, err := Mesh(img, Options{Name: "sword.png"})
	if err != nil {
		t.Fatal(err)
	}
	if tex == nil || !bytes.Equal(tex.Pix, img.Pix) {
		t.Error("the pixel style changed the texture")
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	// 28 solid pixels merge, rows first, into the 10 rectangles worked out by hand from swordRows.
	if rep.OpaquePixels != 28 || rep.Rects != 10 {
		t.Fatalf("opaque %d, rects %d; want 28 and 10", rep.OpaquePixels, rep.Rects)
	}
	// Each face of n corners, its own and those of other faces lying on its edges, gives n-2 triangles: 136 for the 10 rectangles a side and the walls, pinned so a change to the merge shows. One quad per pixel face would take 2*(2*28+boundary edges).
	if rep.Triangles != 136 || rep.Triangles != len(m.Indices)/3 {
		t.Errorf("triangles = %d (mesh %d), want 136", rep.Triangles, len(m.Indices)/3)
	}
	s := &sprite{img: img, w: 8, h: 8, cut: alphaCut(DefaultAlphaCutoff)}
	if naive := 2 * (2*28 + len(boundarySegments(s))); rep.Triangles >= naive {
		t.Errorf("greedy meshing gave %d triangles, no fewer than a quad per pixel face (%d)", rep.Triangles, naive)
	}
	assertClosed(t, m, true)

	// One pixel thick, 1/16 m per pixel, centred on the opaque pixels' bounds (the whole 8x8 image here).
	want := Bounds{Min: [3]float64{-0.25, -0.25, -1.0 / 32}, Max: [3]float64{0.25, 0.25, 1.0 / 32}, Size: [3]float64{0.5, 0.5, 0.0625}}
	if rep.Bounds != want {
		t.Errorf("bounds = %+v, want %+v", rep.Bounds, want)
	}

	// Every front-face texel is a solid pixel and every solid pixel is covered, and the texture follows the position.
	front := frontUVTris(m, 8, 8)
	for y := range 8 {
		for x := range 8 {
			c := [2]float64{float64(x) + 0.5, float64(y) + 0.5}
			if got := covered(front, c); got != s.solid(x, y) {
				t.Errorf("pixel (%d, %d): front face covers it %v, solid %v", x, y, got, s.solid(x, y))
			}
		}
	}
	for i, p := range m.Positions {
		if m.Normals[i].Z < 0.99 {
			continue
		}
		uv := m.UVs[i]
		if math.Abs(float64(uv.X)*8-4-float64(p.X)*16) > 1e-5 || math.Abs(4-float64(uv.Y)*8-float64(p.Y)*16) > 1e-5 {
			t.Fatalf("front vertex %v has uv %v", p, uv)
		}
	}
	// Each wall samples the centre of the solid pixel it borders.
	for tri := 0; tri < len(m.Indices); tri += 3 {
		n := m.Normals[m.Indices[tri]]
		if math.Abs(float64(n.Z)) > 0.01 {
			continue
		}
		var cu, cv float64
		var cx, cy float64
		for k := range 3 {
			i := m.Indices[tri+k]
			cu += float64(m.UVs[i].X) / 3
			cv += float64(m.UVs[i].Y) / 3
			cx += float64(m.Positions[i].X) / 3
			cy += float64(m.Positions[i].Y) / 3
		}
		x, y := int(math.Floor(cu*8)), int(math.Floor(cv*8))
		if !s.solid(x, y) {
			t.Fatalf("wall triangle %d samples empty pixel (%d, %d)", tri/3, x, y)
		}
		// The sampled pixel sits just inside the wall, against the normal.
		px, py := (float64(x)+0.5-4)/16, (4-float64(y)-0.5)/16
		if d := (cx-px)*float64(n.X) + (cy-py)*float64(n.Y); math.Abs(d-1.0/32) > 0.02 {
			t.Fatalf("wall triangle %d samples pixel (%d, %d), %v from its centre along the normal", tri/3, x, y, d)
		}
	}
}

func TestPixelDiagonalTouch(t *testing.T) {
	// Two pixels meeting only at a corner: the walls around that corner meet four to an edge, still closed.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 255})
	img.SetNRGBA(1, 1, color.NRGBA{255, 255, 255, 255})
	m, _, rep, err := Mesh(img, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rects != 2 || rep.Walls != 8 {
		t.Fatalf("rects %d walls %d, want 2 and 8", rep.Rects, rep.Walls)
	}
	assertClosed(t, m, false)
}

func TestPixelOptions(t *testing.T) {
	img := Sword()
	m, _, rep, err := Mesh(img, Options{PixelSize: 0.1, Depth: 0.3, Pivot: Pivot{Mode: PivotBottom}, Axis: "y", AlphaCutoff: 0.4})
	if err != nil {
		t.Fatal(err)
	}
	// Cutoff 0.4 (alpha 102) makes the stray (0, 0) solid too; lying flat, the sprite's bottom edge sits on z = 0 and its depth runs along y.
	if rep.OpaquePixels != 29 {
		t.Errorf("opaque = %d, want 29", rep.OpaquePixels)
	}
	want := Bounds{Min: [3]float64{-0.4, -0.15, -0.8}, Max: [3]float64{0.4, 0.15, 0}, Size: [3]float64{0.8, 0.3, 0.8}}
	for k := range 3 {
		if math.Abs(rep.Bounds.Min[k]-want.Min[k]) > 1e-6 || math.Abs(rep.Bounds.Max[k]-want.Max[k]) > 1e-6 {
			t.Fatalf("bounds = %+v, want %+v", rep.Bounds, want)
		}
	}
	assertClosed(t, m, false)
	for i, n := range m.Normals {
		if n.Y > 0.99 && math.Abs(float64(m.Positions[i].Y)-0.15) > 1e-6 {
			t.Fatalf("front vertex %v is not on the top face", m.Positions[i])
		}
	}
	if _, _, _, err := Mesh(img, Options{Style: StylePixel, Bevel: 0.01}); err == nil {
		t.Error("a pixel-style bevel was accepted")
	}
	if _, _, _, err := Mesh(image.NewNRGBA(image.Rect(0, 0, 4, 4)), Options{}); err == nil {
		t.Error("a transparent image was accepted")
	}
}

func TestTriangulateConvex(t *testing.T) {
	// A 3x2 rectangle with points on three sides: no triangle may be degenerate and the area must add up.
	p := [][2]int64{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {3, 1}, {3, 2}, {2, 2}, {0, 2}}
	tris := triangulateConvex(p)
	if len(tris) != len(p)-2 {
		t.Fatalf("%d triangles, want %d", len(tris), len(p)-2)
	}
	var area int64
	for _, tr := range tris {
		a := (p[tr[1]][0]-p[tr[0]][0])*(p[tr[2]][1]-p[tr[0]][1]) - (p[tr[1]][1]-p[tr[0]][1])*(p[tr[2]][0]-p[tr[0]][0])
		if a <= 0 {
			t.Fatalf("triangle %v has area %d", tr, a)
		}
		area += a
	}
	if area != 12 {
		t.Errorf("twice the area = %d, want 12", area)
	}
}

// boundarySegments are the unit pixel edges between a solid pixel and an empty one or the image border, as segments in pixels.
func boundarySegments(s *sprite) [][2][2]float64 {
	var out [][2][2]float64
	for y := 0; y <= s.h; y++ {
		for x := 0; x < s.w; x++ {
			if s.solid(x, y-1) != s.solid(x, y) {
				out = append(out, [2][2]float64{{float64(x), float64(y)}, {float64(x + 1), float64(y)}})
			}
		}
	}
	for x := 0; x <= s.w; x++ {
		for y := 0; y < s.h; y++ {
			if s.solid(x-1, y) != s.solid(x, y) {
				out = append(out, [2][2]float64{{float64(x), float64(y)}, {float64(x), float64(y + 1)}})
			}
		}
	}
	return out
}

func segDist(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	u := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / (dx*dx + dy*dy)
	u = min(max(u, 0), 1)
	return math.Hypot(p[0]-a[0]-u*dx, p[1]-a[1]-u*dy)
}

func nearest(p [2]float64, segs [][2][2]float64) float64 {
	d := math.Inf(1)
	for _, s := range segs {
		d = min(d, segDist(p, s[0], s[1]))
	}
	return d
}

// capOutline is the boundary of the front cap: the edges of front triangles no other front triangle shares, in texture pixels.
func capOutline(m render3d.Mesh, w, h int) [][2][2]float64 {
	front := frontUVTris(m, w, h)
	type e [2][2]float64
	count := map[e]int{}
	for _, t := range front {
		for k := range 3 {
			count[e{t[k], t[(k+1)%3]}]++
		}
	}
	var out [][2][2]float64
	for ed := range count {
		if count[e{ed[1], ed[0]}] == 0 {
			out = append(out, [2][2]float64(ed))
		}
	}
	return out
}

func TestSmoothRing(t *testing.T) {
	img := ring()
	const tol = 1.0
	m, tex, rep, err := Mesh(img, Options{Style: StyleSmooth, Tolerance: tol})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	if rep.Islands != 2 || rep.Holes != 1 {
		t.Fatalf("islands %d holes %d, want 2 and 1", rep.Islands, rep.Holes)
	}
	if rep.MaxError > tol {
		t.Errorf("max error %v over the tolerance", rep.MaxError)
	}
	assertClosed(t, m, true)

	s := &sprite{img: img, w: 16, h: 16, cut: alphaCut(DefaultAlphaCutoff)}
	segs := boundarySegments(s)
	outline := capOutline(m, 16, 16)
	// Marching squares runs within half a pixel of the pixel edges; simplifying adds at most the tolerance.
	const slack = tol + 0.5
	for _, e := range outline {
		for _, f := range []float64{0, 0.5} {
			p := [2]float64{e[0][0] + f*(e[1][0]-e[0][0]), e[0][1] + f*(e[1][1]-e[0][1])}
			if d := nearest(p, segs); d > slack {
				t.Fatalf("outline point %v is %v from the alpha boundary", p, d)
			}
		}
	}
	for _, sg := range segs {
		mid := [2]float64{(sg[0][0] + sg[1][0]) / 2, (sg[0][1] + sg[1][1]) / 2}
		if d := nearest(mid, outline); d > slack {
			t.Fatalf("alpha boundary at %v is %v from the outline", mid, d)
		}
	}
	// The hole stays open and the ring and the gem are capped.
	front := frontUVTris(m, 16, 16)
	if covered(front, [2]float64{8, 8}) {
		t.Error("the hole is capped")
	}
	for _, p := range [][2]float64{{8, 3}, {13, 8}, {1, 1}} {
		if !covered(front, p) {
			t.Errorf("solid point %v is not capped", p)
		}
	}
	// The texture is the sprite's own colours, bled outward so the outline never samples the background.
	if tex == nil || tex.NRGBAAt(8, 3) != img.NRGBAAt(8, 3) {
		t.Error("the smooth texture lost a solid pixel's colour")
	}
	if c := tex.NRGBAAt(8, 1); c.A != 255 || c == (color.NRGBA{}) {
		t.Errorf("the background next to the ring was not bled: %v", c)
	}
}

func TestSmoothBevel(t *testing.T) {
	img := ring()
	flat, _, flatRep, err := Mesh(img, Options{Style: StyleSmooth, Depth: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	m, _, rep, err := Mesh(img, Options{Style: StyleSmooth, Depth: 0.25, Bevel: 0.03, BevelSteps: 3})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Bevel <= 0 || rep.Bevel > 0.03 || rep.BevelSteps != 3 {
		t.Fatalf("bevel %v steps %d", rep.Bevel, rep.BevelSteps)
	}
	if rep.Triangles <= flatRep.Triangles || len(flat.Positions) >= len(m.Positions) {
		t.Errorf("the bevel added nothing: %d vs %d triangles", rep.Triangles, flatRep.Triangles)
	}
	assertClosed(t, m, true)
	// The bevel keeps the outline's footprint and the depth.
	if rep.Bounds.Size != flatRep.Bounds.Size {
		t.Errorf("bevelled size %v, flat %v", rep.Bounds.Size, flatRep.Bounds.Size)
	}
}

func TestBuildGLB(t *testing.T) {
	for _, style := range []string{StylePixel, StyleSmooth} {
		t.Run(style, func(t *testing.T) {
			export := func() []byte {
				b, _, err := Build(Sword(), Options{Name: "sword.png", Style: style}, Material{BaseColor: [3]float32{1, 1, 1}, Roughness: 0.8})
				if err != nil {
					t.Fatal(err)
				}
				raw, _, err := sceneexportglb.ExportGLB(b, nil)
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			raw := export()
			if !bytes.Equal(raw, export()) {
				t.Fatal("two builds wrote different bytes")
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Materials) != 1 || len(doc.Textures) != 1 || len(doc.Samplers) != 1 {
				t.Fatalf("%d materials, %d textures, %d samplers", len(doc.Materials), len(doc.Textures), len(doc.Samplers))
			}
			mat := doc.Materials[0]
			if mat.AlphaMode != gltf.AlphaMask || math.Abs(float64(mat.AlphaCutoff)-127.5/255) > 1e-6 || mat.DoubleSided || mat.BaseColorTexture == nil {
				t.Errorf("material = %+v, want MASK at 127.5/255, single-sided, textured", mat)
			}
			smp := doc.Samplers[0]
			wantFilter := gltf.FilterNearest
			if style == StyleSmooth {
				wantFilter = gltf.FilterLinear
			}
			if smp.MagFilter != wantFilter || smp.MinFilter != wantFilter {
				t.Errorf("sampler filters (%d, %d), want %d", smp.MagFilter, smp.MinFilter, wantFilter)
			}
		})
	}
}

func TestParsePivot(t *testing.T) {
	for in, want := range map[string]Pivot{
		"":          {Mode: PivotCenter},
		"center":    {Mode: PivotCenter},
		"Bottom":    {Mode: PivotBottom},
		"0.5, 0.75": {Mode: PivotCustom, X: 0.5, Y: 0.75},
	} {
		got, err := ParsePivot(in)
		if err != nil || got != want {
			t.Errorf("ParsePivot(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"top", "1", "a,b", "NaN,0"} {
		if _, err := ParsePivot(in); err == nil {
			t.Errorf("ParsePivot(%q) accepted", in)
		}
	}
}
