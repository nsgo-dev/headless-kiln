package fontatlas

import (
	"bufio"
	"bytes"
	"encoding/json"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func build(t *testing.T, chars string, mode string, em float64) *Atlas {
	t.Helper()
	a, err := Build(goregular.TTF, []rune(chars), Options{Mode: mode, EmSize: em, PxRange: DefaultPxRange, Padding: DefaultPadding})
	if err != nil {
		t.Fatalf("Build %s %q: %v", mode, chars, err)
	}
	return a
}

// TestSDFSignMatchesCoverage checks every texel the rasterised coverage calls clearly inside or outside: the stored distance to the outline, (0.5 - v) * pxRange, is negative inside and positive outside.
func TestSDFSignMatchesCoverage(t *testing.T) {
	for _, mode := range []string{ModeSDF, ModeMSDF, ModeMTSDF} {
		a := build(t, "AOg&8", mode, 24)
		for gi := range a.Glyphs {
			g := &a.Glyphs[gi]
			cov := coverage(&g.shape, g.cell)
			checked := 0
			for row := range g.cell.h {
				for i := range g.cell.w {
					c := cov.AlphaAt(i, row).A
					if c > 16 && c < 240 {
						continue
					}
					px := a.Image.NRGBAAt(g.Rect.X+i, g.Rect.Y+row)
					v := float64(px.R) / 255
					if mode != ModeSDF {
						v = median(float64(px.R), float64(px.G), float64(px.B)) / 255
					}
					d := (0.5 - v) * a.PxRange
					if inside := c >= 240; inside != (d < 0) {
						t.Errorf("%s %q texel (%d,%d): coverage %d but outline distance %.3f", mode, g.Unicode, i, row, c, d)
					}
					if mode == ModeMTSDF {
						if inside := c >= 240; inside != (px.A > 127) {
							t.Errorf("mtsdf %q texel (%d,%d): coverage %d but true SDF %d", g.Unicode, i, row, c, px.A)
						}
					}
					checked++
				}
			}
			if checked < g.cell.w*g.cell.h/2 {
				t.Fatalf("%s %q: only %d of %d texels checked", mode, g.Unicode, checked, g.cell.w*g.cell.h)
			}
		}
	}
}

const upsample = 8

// mismatches reconstructs each glyph at upsample times the atlas resolution, thresholds it at 0.5 and compares it with the coverage of the outline rasterised at that resolution; near limits the count to samples within that many texels of a corner of the outline.
func mismatches(t *testing.T, a *Atlas, near float64) (miss, total int) {
	t.Helper()
	for gi := range a.Glyphs {
		g := &a.Glyphs[gi]
		c := g.cell
		hi := cell{left: c.left * upsample, bottom: c.bottom * upsample, w: c.w * upsample, h: c.h * upsample, scale: c.scale * upsample}
		ref := coverage(&g.shape, hi)
		corners := sharpCorners(&g.shape)
		for row := range hi.h {
			for i := range hi.w {
				x := (float64(i) + 0.5) / upsample
				y := (float64(row) + 0.5) / upsample
				if near > 0 {
					p := vec{(float64(c.left) + x) / c.scale, (float64(c.bottom+c.h) - y) / c.scale}
					if !slices.ContainsFunc(corners, func(q vec) bool { return p.sub(q).length()*c.scale <= near }) {
						continue
					}
				}
				s := a.Sample(float64(g.Rect.X)+x, float64(g.Rect.Y)+y)
				v := s[0]
				if a.Mode == ModeMSDF || a.Mode == ModeMTSDF {
					v = median(s[0], s[1], s[2])
				}
				if (v > 0.5) != (ref.AlphaAt(i, row).A >= 128) {
					miss++
				}
				total++
			}
		}
	}
	return miss, total
}

// sharpCorners are the contour vertices where the outline turns by more than 60 degrees.
func sharpCorners(s *shape) []vec {
	var out []vec
	for _, c := range s.contours {
		for i, e := range c.edges {
			prev := c.edges[(i+len(c.edges)-1)%len(c.edges)]
			if prev.direction(1).normalize().dot(e.direction(0).normalize()) < 0.5 {
				out = append(out, e.p[0])
			}
		}
	}
	return out
}

// TestMSDFReconstructionKeepsCorners holds the median reconstruction to the outline everywhere, and requires it to keep sharp corners that the single-channel field rounds off.
func TestMSDFReconstructionKeepsCorners(t *testing.T) {
	const chars = "EHLTkxZ4"
	msdf := build(t, chars, ModeMSDF, 24)
	sdf := build(t, chars, ModeSDF, 24)

	miss, total := mismatches(t, msdf, 0)
	if frac := float64(miss) / float64(total); frac > 0.01 {
		t.Errorf("msdf reconstruction differs from the coverage raster at %d of %d samples (%.2f%%), want at most 1%%", miss, total, 100*frac)
	}

	mc, mt := mismatches(t, msdf, 1.5)
	sc, st := mismatches(t, sdf, 1.5)
	t.Logf("near corners: msdf %d/%d, sdf %d/%d; overall msdf %d/%d", mc, mt, sc, st, miss, total)
	if mt == 0 || mt != st {
		t.Fatalf("corner neighbourhoods differ: msdf %d samples, sdf %d", mt, st)
	}
	if 4*mc >= sc {
		t.Errorf("msdf misses %d samples near corners, sdf %d; want msdf under a quarter of sdf", mc, sc)
	}

	// One corner sampled directly: just inside the outer bottom-left corner of L, where the single-channel field's rounding pulls the reading towards outside.
	l := msdf.glyph('L')
	ls := sdf.glyph('L')
	corner := sharpCorners(&l.shape)[0]
	for _, q := range sharpCorners(&l.shape) {
		if q.x+q.y < corner.x+corner.y {
			corner = q
		}
	}
	inset := 0.3 / msdf.EmSize
	p := corner.add(vec{inset, inset})
	at := func(a *Atlas, g *Glyph) float64 {
		x := p.x*a.EmSize - float64(g.cell.left)
		y := float64(g.cell.bottom+g.cell.h) - p.y*a.EmSize
		s := a.Sample(float64(g.Rect.X)+x, float64(g.Rect.Y)+y)
		if a.Mode == ModeSDF {
			return s[0]
		}
		return median(s[0], s[1], s[2])
	}
	mv, sv := at(msdf, l), at(sdf, ls)
	t.Logf("just inside the corner of L at %v: msdf %.3f, sdf %.3f", corner, mv, sv)
	if mv <= 0.5 || mv <= sv {
		t.Errorf("msdf reads %.3f just inside the corner of L at %v, sdf %.3f; want msdf inside (> 0.5) and above sdf", mv, corner, sv)
	}
}

// TestEdgeColoringSeparatesCorners checks that the two edges meeting at every corner share no colour, so some channel sees only one of them.
func TestEdgeColoringSeparatesCorners(t *testing.T) {
	a := build(t, "EHMNVWkx4#", ModeMSDF, 16)
	threshold := math.Sin(angleThreshold)
	corners := 0
	for _, g := range a.Glyphs {
		for ci, c := range g.shape.contours {
			for i, e := range c.edges {
				prev := c.edges[(i+len(c.edges)-1)%len(c.edges)]
				if e.color == colorBlack || e.color.channels() < 2 {
					t.Errorf("%q contour %d edge %d has colour %d, want two or three channels", g.Unicode, ci, i, e.color)
				}
				if !isCorner(prev.direction(1).normalize(), e.direction(0).normalize(), threshold) {
					continue
				}
				corners++
				if prev.color == e.color {
					t.Errorf("%q contour %d: edges %d and %d meet at a corner with the same colour %d", g.Unicode, ci, (i+len(c.edges)-1)%len(c.edges), i, e.color)
				}
			}
		}
	}
	if corners < 20 {
		t.Fatalf("only %d corners found", corners)
	}
}

func (c edgeColor) channels() int {
	return int(c&1) + int(c>>1&1) + int(c>>2&1)
}

func TestTeardropColoring(t *testing.T) {
	// A single cubic loop: its one corner is where it closes on itself.
	s := shape{contours: []contour{{edges: []edge{
		{order: 3, p: [4]vec{{0, 0}, {-2, 3}, {2, 3}, {0, 0}}},
	}}}}
	s.colorEdges()
	edges := s.contours[0].edges
	if len(edges) != 3 {
		t.Fatalf("teardrop of 1 edge split into %d, want 3", len(edges))
	}
	if edges[0].color == edges[len(edges)-1].color {
		t.Errorf("edges on both sides of the corner share colour %d", edges[0].color)
	}
}

// TestOrientReversesCounterClockwiseOutlines checks that an outline drawn the PostScript way, outer contours counter-clockwise, is turned back into the orientation the distances assume.
func TestOrientReversesCounterClockwiseOutlines(t *testing.T) {
	a := build(t, "O", ModeSDF, 16)
	want := a.Glyphs[0].shape
	var rev shape
	for _, c := range want.contours {
		edges := slices.Clone(c.edges)
		slices.Reverse(edges)
		for i := range edges {
			edges[i].reverse()
		}
		rev.contours = append(rev.contours, contour{edges: edges})
	}
	rev.orient()
	for ci := range want.contours {
		if !slices.Equal(rev.contours[ci].edges, want.contours[ci].edges) {
			t.Fatalf("contour %d not restored by orient", ci)
		}
	}
	g := a.Glyphs[0]
	field := sdfField(&rev, g.cell, a.PxRange)
	for i, v := range field.v {
		if b := toByte(v); b != a.Image.Pix[a.Image.PixOffset(g.Rect.X+i%g.cell.w, g.Rect.Y+i/g.cell.w)] {
			t.Fatalf("texel %d of the reversed outline is %d, want %d", i, b, a.Image.Pix[a.Image.PixOffset(g.Rect.X+i%g.cell.w, g.Rect.Y+i/g.cell.w)])
		}
	}
}

func TestPackingHasNoOverlaps(t *testing.T) {
	a := build(t, string(mustCharset(t, "ascii")), ModeMSDF, 12)
	var rects []image.Rectangle
	for _, g := range a.Glyphs {
		if g.Plane == nil {
			continue
		}
		r := image.Rect(g.Rect.X, g.Rect.Y, g.Rect.X+g.Rect.W, g.Rect.Y+g.Rect.H)
		if !r.In(a.Image.Bounds()) {
			t.Errorf("%q at %v lies outside the %v atlas", g.Unicode, r, a.Image.Bounds())
		}
		if r.Dx() != g.cell.w || r.Dy() != g.cell.h {
			t.Errorf("%q packed as %v, cell is %dx%d", g.Unicode, r, g.cell.w, g.cell.h)
		}
		// Grow by the padding on one side: neighbours must then still not overlap.
		rects = append(rects, image.Rect(r.Min.X, r.Min.Y, r.Max.X+a.Padding, r.Max.Y+a.Padding))
	}
	for i := range rects {
		for j := i + 1; j < len(rects); j++ {
			if rects[i].Overlaps(rects[j]) {
				t.Errorf("cells %v and %v overlap with padding %d", rects[i], rects[j], a.Padding)
			}
		}
	}
	if len(rects) != 94 {
		t.Errorf("%d outlined ascii glyphs, want 94 (all but the space)", len(rects))
	}
}

func mustCharset(t *testing.T, spec string) []rune {
	t.Helper()
	cs, err := ParseCharset(spec)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func TestParseCharset(t *testing.T) {
	for _, tc := range []struct {
		spec string
		n    int
		has  []rune
	}{
		{"ascii", 95, []rune{' ', '~'}},
		{"32-126", 95, []rune{'A'}},
		{"latin1", 95 + 96, []rune{'é'}},
		{"kana", 64 + 96 + 96 + 63, []rune{'あ', 'ア', '。', 'ｱ'}},
		{"0x41-0x43, U+00E9,65", 4, []rune{'A', 'C', 'é'}},
	} {
		cs, err := ParseCharset(tc.spec)
		if err != nil {
			t.Fatalf("%q: %v", tc.spec, err)
		}
		if len(cs) != tc.n {
			t.Errorf("%q: %d characters, want %d", tc.spec, len(cs), tc.n)
		}
		for _, r := range tc.has {
			if !slices.Contains(cs, r) {
				t.Errorf("%q lacks %q", tc.spec, r)
			}
		}
	}
	for _, bad := range []string{"cjk-everything", "126-32", "0x110000", "0-0x10FFFF"} {
		if _, err := ParseCharset(bad); err == nil {
			t.Errorf("%q parsed, want an error", bad)
		}
	}
	if got := string(CharsetFromText("bab\n\ta\uFEFF")); got != "ab" {
		t.Errorf("CharsetFromText = %q, want \"ab\"", got)
	}
}

// parseBMFont reads the tags and key=value pairs of BMFont text lines.
func parseBMFont(t *testing.T, data []byte) []map[string]string {
	t.Helper()
	var lines []map[string]string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		tag, rest, _ := strings.Cut(line, " ")
		m := map[string]string{"": tag}
		for rest != "" {
			rest = strings.TrimLeft(rest, " ")
			k, v, ok := strings.Cut(rest, "=")
			if !ok {
				t.Fatalf("bad BMFont field in %q", line)
			}
			if strings.HasPrefix(v, `"`) {
				end := strings.Index(v[1:], `"`) + 1
				m[k], rest = v[1:end], v[end+1:]
				continue
			}
			val, next, _ := strings.Cut(v, " ")
			m[k], rest = val, next
		}
		lines = append(lines, m)
	}
	return lines
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	v, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLayoutsParseBack(t *testing.T) {
	a := build(t, "AVTWaeoy.,To ", ModeMSDF, 32)
	if len(a.Kerning) == 0 {
		if a.KerningNote == "" {
			t.Error("no kerning and no note saying why")
		}
		t.Logf("Go Regular: %s", a.KerningNote)
		// Go Regular has no pair kerning, so pairs are injected to hold the writers to the layout, in the (first, second) order Build lists them.
		a.Kerning = []Kerning{{'A', 'V', -0.0625}, {'T', 'o', -0.09}, {'V', 'A', -0.0625}}
	}

	lines := parseBMFont(t, a.BMFont("font.png"))
	tags := map[string]int{}
	var chars, kerns []map[string]string
	for _, l := range lines {
		tags[l[""]]++
		switch l[""] {
		case "char":
			chars = append(chars, l)
		case "kerning":
			kerns = append(kerns, l)
		case "common":
			if atoi(t, l["scaleW"]) != a.Width() || atoi(t, l["scaleH"]) != a.Height() {
				t.Errorf("common scale %sx%s, atlas %dx%d", l["scaleW"], l["scaleH"], a.Width(), a.Height())
			}
		case "page":
			if l["file"] != "font.png" {
				t.Errorf("page file %q", l["file"])
			}
		case "distanceField":
			if l["fieldType"] != "msdf" || l["distanceRange"] != "4" {
				t.Errorf("distanceField line %v", l)
			}
		}
	}
	for _, tag := range []string{"info", "common", "page", "distanceField", "chars", "kernings"} {
		if tags[tag] != 1 {
			t.Errorf("%d %q lines, want 1", tags[tag], tag)
		}
	}
	if len(chars) != len(a.Glyphs) {
		t.Fatalf("%d chars, %d glyphs", len(chars), len(a.Glyphs))
	}
	for i, c := range chars {
		g := a.Glyphs[i]
		if rune(atoi(t, c["id"])) != g.Unicode {
			t.Errorf("char %d id %s, glyph %q", i, c["id"], g.Unicode)
		}
		if atoi(t, c["xadvance"]) != int(math.Round(g.Advance*a.EmSize)) {
			t.Errorf("%q xadvance %s, advance %g em", g.Unicode, c["xadvance"], g.Advance)
		}
		if g.Plane != nil && (atoi(t, c["x"]) != g.Rect.X || atoi(t, c["width"]) != g.Rect.W) {
			t.Errorf("%q at x=%s width=%s, packed %+v", g.Unicode, c["x"], c["width"], g.Rect)
		}
	}
	for _, k := range kerns {
		want := a.kerning(rune(atoi(t, k["first"])), rune(atoi(t, k["second"])))
		if got := atoi(t, k["amount"]); got == 0 || got != int(math.Round(want*a.EmSize)) {
			t.Errorf("kerning %v, layout %g em", k, want)
		}
	}

	data, err := a.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var l JSONLayout
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	if l.Atlas.Type != "msdf" || l.Atlas.DistanceRange == nil || *l.Atlas.DistanceRange != 4 || l.Atlas.YOrigin != "bottom" || l.Atlas.Width != a.Width() {
		t.Errorf("atlas %+v", l.Atlas)
	}
	if len(l.Glyphs) != len(chars) || len(l.Kerning) != len(a.Kerning) {
		t.Fatalf("%d glyphs and %d kerning pairs in JSON, %d and %d in the atlas", len(l.Glyphs), len(l.Kerning), len(chars), len(a.Kerning))
	}
	for i, g := range l.Glyphs {
		c := chars[i]
		if rune(atoi(t, c["id"])) != g.Unicode || int(math.Round(g.Advance*a.EmSize)) != atoi(t, c["xadvance"]) {
			t.Errorf("JSON glyph %+v disagrees with BMFont %v", g, c)
		}
		if (g.PlaneBounds == nil) != (g.AtlasBounds == nil) || (g.Unicode == ' ') != (g.PlaneBounds == nil) {
			t.Errorf("glyph %q bounds %v %v", g.Unicode, g.PlaneBounds, g.AtlasBounds)
			continue
		}
		if g.AtlasBounds == nil {
			continue
		}
		// Texel-centre bounds span the cell less one texel, in both the atlas and the plane.
		w := g.AtlasBounds.Right - g.AtlasBounds.Left + 1
		pw := (g.PlaneBounds.Right-g.PlaneBounds.Left)*a.EmSize + 1
		if int(w) != atoi(t, c["width"]) || math.Abs(pw-w) > 1e-9 {
			t.Errorf("%q atlas width %g, plane width %g px, BMFont width %s", g.Unicode, w, pw, c["width"])
		}
		top := float64(a.Height()) - g.AtlasBounds.Top - 0.5
		if int(top) != atoi(t, c["y"]) {
			t.Errorf("%q atlas top %g from the top, BMFont y %s", g.Unicode, top, c["y"])
		}
		// BMFont's offsets place the cell where the plane bounds do.
		if xo := float64(atoi(t, c["xoffset"])); math.Abs(xo-(g.PlaneBounds.Left*a.EmSize-0.5)) > 1e-9 {
			t.Errorf("%q xoffset %g, plane left %g px", g.Unicode, xo, g.PlaneBounds.Left*a.EmSize)
		}
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	for _, mode := range []string{ModeAlpha, ModeSDF, ModeMSDF, ModeMTSDF} {
		a := build(t, "Kiln@&", mode, 20)
		b := build(t, "Kiln@&", mode, 20)
		ja, _ := a.JSON()
		jb, _ := b.JSON()
		if !bytes.Equal(a.Image.Pix, b.Image.Pix) || !bytes.Equal(ja, jb) || !bytes.Equal(a.BMFont("x.png"), b.BMFont("x.png")) {
			t.Errorf("%s: two builds differ", mode)
		}
	}
}

func TestAlphaAtlasMatchesCoverage(t *testing.T) {
	a := build(t, "Ag", ModeAlpha, 20)
	for _, g := range a.Glyphs {
		cov := coverage(&g.shape, g.cell)
		inked := 0
		for row := range g.cell.h {
			for i := range g.cell.w {
				px := a.Image.NRGBAAt(g.Rect.X+i, g.Rect.Y+row)
				if px.A != cov.AlphaAt(i, row).A || px.R != 255 {
					t.Fatalf("%q texel (%d,%d) = %v, coverage %d", g.Unicode, i, row, px, cov.AlphaAt(i, row).A)
				}
				if px.A > 0 {
					inked++
				}
			}
		}
		if inked == 0 {
			t.Errorf("%q has no ink", g.Unicode)
		}
	}
}

func TestRenderTextDrawsInk(t *testing.T) {
	a := build(t, "Kiln", ModeMSDF, 16)
	img := a.RenderText("Kiln", 64)
	dark := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 128 {
			dark++
		}
	}
	if b := img.Bounds(); b.Dx() < 100 || b.Dy() < 60 || dark < b.Dx()*b.Dy()/20 {
		t.Errorf("render %v has %d dark pixels", b, dark)
	}
}

func TestBuildRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		chars string
		opts  Options
	}{
		"mode":    {"A", Options{Mode: "psdf", EmSize: 16, PxRange: 4}},
		"em":      {"A", Options{Mode: ModeSDF, EmSize: 0, PxRange: 4}},
		"range":   {"A", Options{Mode: ModeMSDF, EmSize: 16, PxRange: 0}},
		"empty":   {"", Options{Mode: ModeSDF, EmSize: 16, PxRange: 4}},
		"missing": {"\u4e00", Options{Mode: ModeSDF, EmSize: 16, PxRange: 4}},
		"space":   {" ", Options{Mode: ModeSDF, EmSize: 16, PxRange: 4}},
	} {
		if _, err := Build(goregular.TTF, []rune(tc.chars), tc.opts); err == nil {
			t.Errorf("%s: built, want an error", name)
		}
	}
}

// TestArtifactCheckClosesPinches holds the junction of K, where the two arms meet the stem at reflex corners a fraction of a texel apart and the per-channel distances alone leave a hole in the ink, to the outline: within two texels of the junction, the reconstruction may miss no ink more than a tenth of a texel inside the outline.
func TestArtifactCheckClosesPinches(t *testing.T) {
	a := build(t, "K", ModeMSDF, 32)
	g := &a.Glyphs[0]
	c := g.cell
	// The junction is the pair of contour vertices closest to each other.
	var junction vec
	closest := math.Inf(1)
	for _, ct := range g.shape.contours {
		for i := range ct.edges {
			for j := range i {
				if d := ct.edges[i].p[0].sub(ct.edges[j].p[0]).length(); d < closest {
					closest, junction = d, mix(ct.edges[i].p[0], ct.edges[j].p[0], 0.5)
				}
			}
		}
	}
	if closest*c.scale > 0.1 {
		t.Fatalf("no pinch in K: its closest vertices are %.2f texels apart", closest*c.scale)
	}
	worst := 0.0
	for row := range c.h * upsample {
		for i := range c.w * upsample {
			x := (float64(i) + 0.5) / upsample
			y := (float64(row) + 0.5) / upsample
			p := vec{(float64(c.left) + x) / c.scale, (float64(c.bottom+c.h) - y) / c.scale}
			if p.sub(junction).length()*c.scale > 2 {
				continue
			}
			best := farDist
			for ci := range g.shape.contours {
				for ei := range g.shape.contours[ci].edges {
					if d, _ := g.shape.contours[ci].edges[ei].signedDistance(p); d.less(best) {
						best = d
					}
				}
			}
			s := a.Sample(float64(g.Rect.X)+x, float64(g.Rect.Y)+y)
			if m := median(s[0], s[1], s[2]); m <= 0.5 && best.dist > 0 {
				worst = max(worst, best.dist*c.scale)
			}
		}
	}
	t.Logf("deepest hole near the junction of K: %.3f texels inside the outline", worst)
	if worst > 0.1 {
		t.Errorf("the reconstruction leaves a hole %.2f texels inside the outline near the junction of K, want at most 0.1", worst)
	}
}
