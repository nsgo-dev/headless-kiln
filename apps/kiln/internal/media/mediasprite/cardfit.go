package mediasprite

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Cardfit limits.
const (
	DefaultCardfitVerts     = 8
	DefaultCardfitThreshold = 0.02
	DefaultCardfitDilate    = 1
	MaxCardfitDilate        = 64
)

// cardfitDPMax is the most hull edges the exact edge-subset search runs on; a larger hull is first cut down to it by greedy edge removal, which keeps the remaining edges' lines, so the search still picks among lines of the hull.
const cardfitDPMax = 48

// CardfitVertsValid reports whether n is a vertex count cardfit fits polygons to.
func CardfitVertsValid(n int) bool { return n == 4 || n == 6 || n == 8 }

// ParseCardfitDilate parses -dilate: pixels, with or without a px suffix.
func ParseCardfitDilate(s string) (float64, error) {
	t := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "px")
	v, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
	if err != nil || math.IsNaN(v) || v < 0 || v > MaxCardfitDilate {
		return 0, fmt.Errorf("want pixels from 0 to %d, such as 1px, got %q", MaxCardfitDilate, s)
	}
	return v, nil
}

type cfPt = [2]float64

// CardfitRegion is the part of an image one card or frame shows, in pixels with y down; X0, Y0 may be fractional for a card whose UV rectangle does not fall on pixel edges.
type CardfitRegion struct {
	X0, Y0, X1, Y1 float64
}

// W and H are the region's size in pixels.
func (r CardfitRegion) W() float64 { return r.X1 - r.X0 }

func (r CardfitRegion) H() float64 { return r.Y1 - r.Y0 }

// CardfitPoints returns the corners of the opaque pixels of img inside r (alpha above threshold, as a fraction of full), each pixel taken as its square grown by dilate on every side, relative to r's top left; their convex hull is the hull of the dilated opaque area. trim is the area of the bounding box of the undilated opaque pixels clipped to r, the rectangle a sprite trim would keep, and any reports whether there was an opaque pixel.
func CardfitPoints(img *image.NRGBA, r CardfitRegion, threshold, dilate float64) (pts []cfPt, trim float64, any bool) {
	b := img.Bounds()
	x0 := max(int(math.Floor(r.X0)), b.Min.X)
	y0 := max(int(math.Floor(r.Y0)), b.Min.Y)
	x1 := min(int(math.Ceil(r.X1)), b.Max.X)
	y1 := min(int(math.Ceil(r.Y1)), b.Max.Y)
	// alpha > cut is the same test as alpha/255 > threshold without rounding the threshold.
	cut := threshold * 255
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for y := y0; y < y1; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):]
		lo, hi := -1, -1
		for x := x0; x < x1; x++ {
			if float64(row[(x-b.Min.X)*4+3]) > cut {
				if lo < 0 {
					lo = x
				}
				hi = x
			}
		}
		if lo < 0 {
			continue
		}
		any = true
		l, rr := float64(lo)-r.X0, float64(hi+1)-r.X0
		t, bt := float64(y)-r.Y0, float64(y+1)-r.Y0
		minX, maxX = min(minX, max(l, 0)), max(maxX, min(rr, r.W()))
		minY, maxY = min(minY, max(t, 0)), max(maxY, min(bt, r.H()))
		pts = append(pts, cfPt{l - dilate, t - dilate}, cfPt{rr + dilate, t - dilate}, cfPt{l - dilate, bt + dilate}, cfPt{rr + dilate, bt + dilate})
	}
	if any {
		trim = (maxX - minX) * (maxY - minY)
	}
	return pts, trim, any
}

// ToNRGBA copies img into a straight-alpha NRGBA image with its origin at 0, 0.
func ToNRGBA(img image.Image) *image.NRGBA { return toNRGBANormalized(img) }

// CardfitPolygon returns a convex polygon of at most k vertices inside the w x h rectangle from the origin that contains the convex hull of pts clipped to that rectangle, with as little area as it finds: the hull's edges are cut down to the k whose lines enclose the least area (exact among subsets of the hull's edge lines for hulls of up to cardfitDPMax edges, after greedy edge removal for larger ones), or the hull's bounding box when that is smaller. The vertices go counter-clockwise for y up, clockwise on an image. It returns nil for no points.
func CardfitPolygon(pts []cfPt, w, h float64, k int) []cfPt {
	if len(pts) == 0 {
		return nil
	}
	poly := cfClip(cfHull(pts), w, h)
	if len(poly) < 3 {
		return nil
	}
	if len(poly) <= k {
		return poly
	}
	box := cfBox(poly)
	for len(poly) > cardfitDPMax {
		next := cfGreedyStep(poly, w, h)
		if next == nil {
			break
		}
		poly = next
	}
	best := box
	if len(poly) <= cardfitDPMax {
		if p := cfMinKGon(poly, k, w, h); p != nil && cfArea(p) < cfArea(box) {
			best = p
		}
	}
	return best
}

// CardfitArea is the area of a polygon CardfitPolygon returned.
func CardfitArea(poly []cfPt) float64 { return math.Abs(cfArea(poly)) }

// CardfitContains reports whether p lies in the convex polygon poly, within eps.
func CardfitContains(poly []cfPt, p cfPt, eps float64) bool {
	n := len(poly)
	if n < 3 {
		return false
	}
	sign := 1.0
	if cfArea(poly) < 0 {
		sign = -1
	}
	for i := range n {
		a, b := poly[i], poly[(i+1)%n]
		ex, ey := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(ex, ey)
		if l == 0 {
			continue
		}
		if sign*(ex*(p[1]-a[1])-ey*(p[0]-a[0]))/l < -eps {
			return false
		}
	}
	return true
}

func cfCross(o, a, b cfPt) float64 {
	return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
}

// cfArea is the signed shoelace area, positive counter-clockwise for y up.
func cfArea(p []cfPt) float64 {
	s := 0.0
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		s += a[0]*b[1] - a[1]*b[0]
	}
	return s / 2
}

// cfHull is Andrew's monotone chain, without collinear points.
func cfHull(pts []cfPt) []cfPt {
	p := append([]cfPt(nil), pts...)
	sortPts(p)
	var lower, upper []cfPt
	for _, q := range p {
		for len(lower) >= 2 && cfCross(lower[len(lower)-2], lower[len(lower)-1], q) <= 1e-12 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, q)
	}
	for i := len(p) - 1; i >= 0; i-- {
		q := p[i]
		for len(upper) >= 2 && cfCross(upper[len(upper)-2], upper[len(upper)-1], q) <= 1e-12 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, q)
	}
	if len(lower) < 2 {
		return lower
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}

func sortPts(p []cfPt) {
	slices.SortFunc(p, func(a, b cfPt) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
}

// cfClip clips a convex polygon to [0,w] x [0,h] and drops repeated and collinear vertices.
func cfClip(poly []cfPt, w, h float64) []cfPt {
	type plane struct {
		axis int
		v    float64
		keep float64 // +1 keeps p[axis] >= v, -1 keeps p[axis] <= v
	}
	for _, pl := range []plane{{0, 0, 1}, {0, w, -1}, {1, 0, 1}, {1, h, -1}} {
		if len(poly) == 0 {
			return nil
		}
		in := func(p cfPt) bool { return pl.keep*(p[pl.axis]-pl.v) >= 0 }
		var out []cfPt
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			ia, ib := in(a), in(b)
			if ia {
				out = append(out, a)
			}
			if ia != ib {
				t := (pl.v - a[pl.axis]) / (b[pl.axis] - a[pl.axis])
				q := cfPt{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])}
				q[pl.axis] = pl.v
				out = append(out, q)
			}
		}
		poly = out
	}
	return cfSimplify(poly)
}

func cfSimplify(poly []cfPt) []cfPt {
	for changed := true; changed && len(poly) >= 3; {
		changed = false
		for i := 0; i < len(poly) && len(poly) >= 3; i++ {
			a, b, c := poly[(i+len(poly)-1)%len(poly)], poly[i], poly[(i+1)%len(poly)]
			if math.Abs(cfCross(a, b, c)) <= 1e-9*(1+math.Abs(b[0])+math.Abs(b[1])) {
				poly = append(poly[:i:i], poly[i+1:]...)
				changed = true
				i--
			}
		}
	}
	if len(poly) < 3 {
		return nil
	}
	return poly
}

func cfBox(poly []cfPt) []cfPt {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range poly {
		x0, x1 = min(x0, p[0]), max(x1, p[0])
		y0, y1 = min(y0, p[1]), max(y1, p[1])
	}
	return []cfPt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

// cfMeet returns where the line of edge a (poly[a] to poly[a+1]) meets that of edge b ahead of edge a's end and behind edge b's start, inside the w x h rectangle, which is the vertex that replaces the edges between them; ok is false when the lines do not meet there.
func cfMeet(poly []cfPt, a, b int, w, h float64) (cfPt, bool) {
	n := len(poly)
	p, p1 := poly[a%n], poly[(a+1)%n]
	q, q1 := poly[b%n], poly[(b+1)%n]
	da := cfPt{p1[0] - p[0], p1[1] - p[1]}
	db := cfPt{q1[0] - q[0], q1[1] - q[1]}
	den := da[0]*db[1] - da[1]*db[0]
	la, lb := math.Hypot(da[0], da[1]), math.Hypot(db[0], db[1])
	if den <= 1e-12*la*lb {
		return cfPt{}, false
	}
	qp := cfPt{q[0] - p[0], q[1] - p[1]}
	t := (qp[0]*db[1] - qp[1]*db[0]) / den
	u := (qp[0]*da[1] - qp[1]*da[0]) / den
	if t < 1-1e-9 || u > 1e-9 {
		return cfPt{}, false
	}
	x := cfPt{p[0] + t*da[0], p[1] + t*da[1]}
	const eps = 1e-7
	if x[0] < -eps || x[1] < -eps || x[0] > w+eps || x[1] > h+eps {
		return cfPt{}, false
	}
	x[0] = min(max(x[0], 0), w)
	x[1] = min(max(x[1], 0), h)
	return x, true
}

// cfGreedyStep removes the edge whose removal (extending its two neighbours to meet) adds the least area, or returns nil when no edge can go.
func cfGreedyStep(poly []cfPt, w, h float64) []cfPt {
	n := len(poly)
	bestI, bestA := -1, math.Inf(1)
	var bestX cfPt
	for i := range n {
		x, ok := cfMeet(poly, i+n-1, i+1, w, h)
		if !ok {
			continue
		}
		a := math.Abs(cfCross(poly[i], poly[(i+1)%n], x))
		if a < bestA {
			bestI, bestA, bestX = i, a, x
		}
	}
	if bestI < 0 {
		return nil
	}
	out := make([]cfPt, 0, n-1)
	for j := range n {
		switch j {
		case bestI:
			out = append(out, bestX)
		case (bestI + 1) % n:
		default:
			out = append(out, poly[j])
		}
	}
	return cfSimplify(out)
}

// cfMinKGon picks at most k of poly's edges whose lines bound the polygon of least area around poly inside the rectangle: a shortest cycle over edges where going from edge a to edge b costs the pocket between the two lines and poly's boundary from a to b.
func cfMinKGon(poly []cfPt, k int, w, h float64) []cfPt {
	n := len(poly)
	inf := math.Inf(1)
	cost := make([]float64, n*n)
	meet := make([]cfPt, n*n)
	for a := range n {
		for m := 1; m < n; m++ {
			b := (a + m) % n
			x, ok := cfMeet(poly, a, b, w, h)
			if !ok {
				cost[a*n+b] = inf
				continue
			}
			s := 0.0
			for i := 1; i < m; i++ {
				p, q := poly[(a+i)%n], poly[(a+i+1)%n]
				s += p[0]*q[1] - p[1]*q[0]
			}
			vb, va := poly[b], poly[(a+1)%n]
			s += vb[0]*x[1] - vb[1]*x[0] + x[0]*va[1] - x[1]*va[0]
			cost[a*n+b] = math.Abs(s) / 2
			meet[a*n+b] = x
		}
	}
	bestCost, bestStart := inf, -1
	var bestPath []int
	dp := make([][]float64, k+1)
	par := make([][]int, k+1)
	for c := range dp {
		dp[c] = make([]float64, n)
		par[c] = make([]int, n)
	}
	for s := range n {
		for c := range dp {
			for o := range n {
				dp[c][o] = inf
			}
		}
		dp[1][0] = 0
		for c := 1; c < k; c++ {
			for oa := range n {
				if dp[c][oa] == inf {
					continue
				}
				a := (s + oa) % n
				for ob := oa + 1; ob < n; ob++ {
					v := dp[c][oa] + cost[a*n+(s+ob)%n]
					if v < dp[c+1][ob] {
						dp[c+1][ob] = v
						par[c+1][ob] = oa
					}
				}
			}
		}
		for c := 3; c <= k; c++ {
			for ob := 1; ob < n; ob++ {
				v := dp[c][ob] + cost[((s+ob)%n)*n+s]
				if v < bestCost {
					bestCost, bestStart = v, s
					path := make([]int, c)
					o := ob
					for i := c - 1; i >= 0; i-- {
						path[i] = (s + o) % n
						o = par[i+1][o]
					}
					bestPath = path
				}
			}
		}
	}
	if bestStart < 0 {
		return nil
	}
	out := make([]cfPt, len(bestPath))
	for i, a := range bestPath {
		out[i] = meet[a*n+bestPath[(i+1)%len(bestPath)]]
	}
	return cfSimplify(out)
}

// CardfitFrame is one frame of a sheet: its rectangle on the image, and where that rectangle sits in the frame's untrimmed source (all zero offsets and the rectangle's own size for an untrimmed frame).
type CardfitFrame struct {
	Name    string `json:"name"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	OffsetX int    `json:"offsetX,omitempty"`
	OffsetY int    `json:"offsetY,omitempty"`
	SourceW int    `json:"sourceW"`
	SourceH int    `json:"sourceH"`
}

// CardfitGridFrames splits a w x h sheet into a cols x rows grid, named <stem>_<index> row by row from the top left, as Unity's grid slicing names them.
func CardfitGridFrames(stem string, w, h, cols, rows int) ([]CardfitFrame, error) {
	if w%cols != 0 || h%rows != 0 {
		return nil, fmt.Errorf("a %dx%d image does not split into %dx%d whole-pixel cells", w, h, cols, rows)
	}
	cw, ch := w/cols, h/rows
	var out []CardfitFrame
	for r := range rows {
		for c := range cols {
			out = append(out, CardfitFrame{Name: fmt.Sprintf("%s_%d", stem, len(out)), X: c * cw, Y: r * ch, W: cw, H: ch, SourceW: cw, SourceH: ch})
		}
	}
	return out, nil
}

// ParseCardfitFrames reads the frames of a sprite atlas JSON in the order it lists them: TexturePacker's JSON Hash or JSON Array (frame, rotated, spriteSourceSize, sourceSize), as kiln sprite writes by default, or Kiln's atlas format (name, x, y, w, h, with trim and cellWidth/cellHeight when trimmed). Rotated frames are refused.
func ParseCardfitFrames(data []byte) ([]CardfitFrame, error) {
	var top struct {
		Frames     json.RawMessage `json:"frames"`
		Trimmed    bool            `json:"trimmed"`
		CellWidth  int             `json:"cellWidth"`
		CellHeight int             `json:"cellHeight"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, err
	}
	raw := bytes.TrimSpace(top.Frames)
	if len(raw) == 0 {
		return nil, fmt.Errorf("no frames")
	}
	type tpFrame struct {
		Filename string `json:"filename"`
		Frame    *struct {
			X, Y, W, H int
		} `json:"frame"`
		Rotated          bool `json:"rotated"`
		SpriteSourceSize *struct {
			X, Y, W, H int
		} `json:"spriteSourceSize"`
		SourceSize *struct{ W, H int } `json:"sourceSize"`
		// Kiln's format.
		Name       string `json:"name"`
		X, Y, W, H int
		Trim       []int `json:"trim"`
	}
	conv := func(name string, f tpFrame) (CardfitFrame, error) {
		if f.Rotated {
			return CardfitFrame{}, fmt.Errorf("frame %q is rotated; pack the sheet without rotation", name)
		}
		var cf CardfitFrame
		if f.Frame != nil {
			cf = CardfitFrame{Name: name, X: f.Frame.X, Y: f.Frame.Y, W: f.Frame.W, H: f.Frame.H, SourceW: f.Frame.W, SourceH: f.Frame.H}
			if f.SpriteSourceSize != nil {
				cf.OffsetX, cf.OffsetY = f.SpriteSourceSize.X, f.SpriteSourceSize.Y
			}
			if f.SourceSize != nil && f.SourceSize.W > 0 && f.SourceSize.H > 0 {
				cf.SourceW, cf.SourceH = f.SourceSize.W, f.SourceSize.H
			}
		} else {
			if name == "" {
				name = f.Name
			}
			cf = CardfitFrame{Name: name, X: f.X, Y: f.Y, W: f.W, H: f.H, SourceW: f.W, SourceH: f.H}
			if top.Trimmed && len(f.Trim) == 4 && top.CellWidth > 0 && top.CellHeight > 0 {
				cf.OffsetX, cf.OffsetY, cf.SourceW, cf.SourceH = f.Trim[0], f.Trim[1], top.CellWidth, top.CellHeight
			}
		}
		if cf.W <= 0 || cf.H <= 0 {
			return CardfitFrame{}, fmt.Errorf("frame %q has no size", name)
		}
		return cf, nil
	}
	var out []CardfitFrame
	switch raw[0] {
	case '[':
		var arr []tpFrame
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, err
		}
		for i, f := range arr {
			name := f.Filename
			if name == "" && f.Name == "" {
				name = strconv.Itoa(i)
			}
			cf, err := conv(name, f)
			if err != nil {
				return nil, err
			}
			out = append(out, cf)
		}
	case '{':
		dec := json.NewDecoder(bytes.NewReader(raw))
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		for dec.More() {
			tok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			name, _ := tok.(string)
			var f tpFrame
			if err := dec.Decode(&f); err != nil {
				return nil, err
			}
			cf, err := conv(name, f)
			if err != nil {
				return nil, err
			}
			out = append(out, cf)
		}
	default:
		return nil, fmt.Errorf("frames is neither an object nor an array")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no frames")
	}
	return out, nil
}

// CardfitOptions configures FitCardfitSheet.
type CardfitOptions struct {
	// Verts is the most vertices a polygon has: 4, 6 or 8.
	Verts int
	// Threshold is the alpha, as a fraction of full, a pixel must exceed to count as opaque.
	Threshold float64
	// Dilate grows every opaque pixel by this many pixels on each side before fitting.
	Dilate float64
	// Union fits one polygon around the opaque pixels of every frame instead of one per frame; the frames must all be the same size.
	Union bool
}

// CardfitFrameResult is one frame's fitted polygon. Pixels are in the frame's rectangle on the sheet, y down; UVs the same divided by the rectangle's size; Positions those on a unit card centred on the frame, y up (u - 0.5, 0.5 - v); Triangles a fan over the vertices. An empty frame (no opaque pixel) has no polygon.
type CardfitFrameResult struct {
	CardfitFrame
	Empty     bool         `json:"empty,omitempty"`
	Vertices  int          `json:"vertices"`
	Pixels    [][2]float64 `json:"pixels"`
	UVs       [][2]float64 `json:"uvs"`
	Positions [][2]float64 `json:"positions"`
	Triangles [][3]int     `json:"triangles"`
	// FrameArea, TrimArea and Area are pixel areas: the whole rectangle, the bounding box of its opaque pixels, and the polygon.
	FrameArea float64 `json:"frameArea"`
	TrimArea  float64 `json:"trimArea"`
	Area      float64 `json:"area"`
}

// CardfitSheet is the cutout JSON kiln cardfit writes for a sheet.
type CardfitSheet struct {
	Version   int     `json:"version"`
	Image     string  `json:"image"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Mode      string  `json:"mode"`
	MaxVerts  int     `json:"maxVertices"`
	Threshold float64 `json:"threshold"`
	Dilate    float64 `json:"dilate"`
	// FrameArea, TrimArea and Area total the frames' areas; AreaVsTrim and AreaVsFrame are Area over the other two.
	FrameArea   float64              `json:"frameArea"`
	TrimArea    float64              `json:"trimArea"`
	Area        float64              `json:"area"`
	AreaVsTrim  float64              `json:"areaVsTrim"`
	AreaVsFrame float64              `json:"areaVsFrame"`
	Frames      []CardfitFrameResult `json:"frames"`
}

// FitCardfitSheet fits a polygon to the opaque area of each frame of img, or one to all of them with opts.Union.
func FitCardfitSheet(img image.Image, imageName string, frames []CardfitFrame, opts CardfitOptions) (*CardfitSheet, error) {
	if !CardfitVertsValid(opts.Verts) {
		return nil, fmt.Errorf("cardfit: vertices must be 4, 6 or 8, got %d", opts.Verts)
	}
	nrgba := toNRGBANormalized(img)
	b := nrgba.Bounds()
	for _, f := range frames {
		if f.X < 0 || f.Y < 0 || f.X+f.W > b.Dx() || f.Y+f.H > b.Dy() {
			return nil, fmt.Errorf("cardfit: frame %q (%d,%d %dx%d) lies outside the %dx%d image", f.Name, f.X, f.Y, f.W, f.H, b.Dx(), b.Dy())
		}
		if opts.Union && (f.W != frames[0].W || f.H != frames[0].H) {
			return nil, fmt.Errorf("cardfit: -union needs frames of one size; %q is %dx%d, %q %dx%d", f.Name, f.W, f.H, frames[0].Name, frames[0].W, frames[0].H)
		}
	}
	sheet := &CardfitSheet{Version: 1, Image: imageName, Width: b.Dx(), Height: b.Dy(), Mode: "per-frame", MaxVerts: opts.Verts, Threshold: opts.Threshold, Dilate: opts.Dilate}
	region := func(f CardfitFrame) CardfitRegion {
		return CardfitRegion{float64(f.X), float64(f.Y), float64(f.X + f.W), float64(f.Y + f.H)}
	}
	var union []cfPt
	if opts.Union {
		sheet.Mode = "union"
		var all []cfPt
		for _, f := range frames {
			pts, _, _ := CardfitPoints(nrgba, region(f), opts.Threshold, opts.Dilate)
			all = append(all, pts...)
		}
		union = CardfitPolygon(all, float64(frames[0].W), float64(frames[0].H), opts.Verts)
	}
	for _, f := range frames {
		r := region(f)
		pts, trim, any := CardfitPoints(nrgba, r, opts.Threshold, opts.Dilate)
		poly := union
		if !opts.Union {
			poly = CardfitPolygon(pts, r.W(), r.H(), opts.Verts)
		}
		fr := CardfitFrameResult{CardfitFrame: f, FrameArea: r.W() * r.H(), TrimArea: trim}
		if !any && !opts.Union || len(poly) == 0 {
			fr.Empty = true
			fr.Pixels, fr.UVs, fr.Positions, fr.Triangles = [][2]float64{}, [][2]float64{}, [][2]float64{}, [][3]int{}
		} else {
			fr.Area = round4(CardfitArea(poly))
			fr.Vertices = len(poly)
			for _, p := range poly {
				x, y := min(max(round4(p[0]), 0), r.W()), min(max(round4(p[1]), 0), r.H())
				u, v := roundUV(x/r.W()), roundUV(y/r.H())
				fr.Pixels = append(fr.Pixels, [2]float64{x, y})
				fr.UVs = append(fr.UVs, [2]float64{u, v})
				fr.Positions = append(fr.Positions, [2]float64{roundUV(u - 0.5), roundUV(0.5 - v)})
			}
			fr.Triangles = CardfitFan(len(poly))
		}
		sheet.FrameArea += fr.FrameArea
		sheet.TrimArea += fr.TrimArea
		sheet.Area += fr.Area
		sheet.Frames = append(sheet.Frames, fr)
	}
	sheet.Area = round4(sheet.Area)
	if sheet.TrimArea > 0 {
		sheet.AreaVsTrim = round4(sheet.Area / sheet.TrimArea)
	}
	if sheet.FrameArea > 0 {
		sheet.AreaVsFrame = round4(sheet.Area / sheet.FrameArea)
	}
	return sheet, nil
}

// CardfitFan triangulates a convex polygon of n vertices as a fan from its first vertex.
func CardfitFan(n int) [][3]int {
	out := make([][3]int, 0, max(n-2, 0))
	for i := 1; i+1 < n; i++ {
		out = append(out, [3]int{0, i, i + 1})
	}
	return out
}
