package mediasprite

import (
	"fmt"
	"image"
	"math"
	"math/bits"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Packing names SpriteAtlasResult.Packing records for a Polygon atlas.
const (
	SpritePackingPolygon = "polygon"
	SpritePackingRect    = "rect"
)

// SpriteAtlasFormatMeshes reports whether format carries a mesh per sprite, which a polygon-packed atlas needs because its sprites' rectangles overlap: kiln's json, phaser (TexturePacker's vertices, verticesUV and triangles), unity (vertices and triangles for Sprite.OverrideGeometry) and cocos2d (format 3's polygon strings).
func SpriteAtlasFormatMeshes(format string) bool {
	switch format {
	case SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser, SpriteAtlasFormatUnity, SpriteAtlasFormatCocos2d:
		return true
	}
	return false
}

// polyShape is one sprite's outline, its triangles and its footprint in every orientation the packer may try.
type polyShape struct {
	sp      *preparedSprite
	poly    []ipt // outline in pixels of the crop
	tris    [][3]int
	orients []polyOrient
	area    int // upright footprint pixels
}

type pspan struct{ a, b int }

// polyOrient is a shape turned rot quarter turns clockwise: the pixels it claims on the sheet (the outline's squares grown by the extrude) as row spans from (ox, oy) in the turned crop's pixels, w x h, and the same grown by the pad, from (ox-pad, oy-pad), which it reserves against its neighbours.
type polyOrient struct {
	rot     int
	ox, oy  int
	w, h    int
	rows    [][]pspan
	padRows [][]pspan
}

// turnPoint turns a pixel-corner point of a w x h crop rot quarter turns clockwise (y down), into the turned crop's own corner space.
func turnPoint(p ipt, rot, w, h int) ipt {
	switch rot {
	case 1:
		return ipt{h - p[1], p[0]}
	case 2:
		return ipt{w - p[0], h - p[1]}
	case 3:
		return ipt{p[1], w - p[0]}
	}
	return p
}

// unturnPixel maps pixel (u, v) of a w x h crop turned rot quarter turns clockwise back to the crop's own pixel.
func unturnPixel(u, v, rot, w, h int) (int, int) {
	switch rot {
	case 1:
		return v, h - 1 - u
	case 2:
		return w - 1 - u, h - 1 - v
	case 3:
		return w - 1 - v, u
	}
	return u, v
}

func maskSpans(m []bool, w, h int) [][]pspan {
	rows := make([][]pspan, h)
	for y := range h {
		for x := 0; x < w; {
			if !m[y*w+x] {
				x++
				continue
			}
			s := x
			for x < w && m[y*w+x] {
				x++
			}
			rows[y] = append(rows[y], pspan{s, x})
		}
	}
	return rows
}

func newPolyShape(sp *preparedSprite, opts SpriteAtlasOptions) *polyShape {
	verts := opts.PolygonVerts
	if verts == 0 {
		verts = DefaultSpritePolygonVerts
	}
	poly := spriteOutline(sp.src, sp.crop, opts.PolygonThreshold, opts.PolygonDilate, verts)
	tris := triangulateOutline(poly)
	if tris == nil {
		poly = []ipt{{0, 0}, {sp.crop.W, 0}, {sp.crop.W, sp.crop.H}, {0, sp.crop.H}}
		tris = triangulateOutline(poly)
	}
	s := &polyShape{sp: sp, poly: poly, tris: tris}
	rots := []int{0}
	if opts.Rotate != SpriteRotateNone {
		rots = []int{0, 1, 2, 3}
	}
	for _, r := range rots {
		tp := make([]ipt, len(poly))
		for i, p := range poly {
			tp[i] = turnPoint(p, r, sp.crop.W, sp.crop.H)
		}
		m, x0, y0, w, h := rasterPolygonConservative(tp)
		m, w, h = growMask(m, w, h, opts.Extrude)
		o := polyOrient{rot: r, ox: x0 - opts.Extrude, oy: y0 - opts.Extrude, w: w, h: h, rows: maskSpans(m, w, h)}
		pm, pw, ph := growMask(m, w, h, opts.Pad)
		o.padRows = maskSpans(pm, pw, ph)
		if r == 0 {
			for _, row := range o.rows {
				for _, sn := range row {
					s.area += sn.b - sn.a
				}
			}
		}
		s.orients = append(s.orients, o)
	}
	return s
}

// polyShapes fits every sprite's outline, in packing order: largest footprint first, then longest side, then name.
func polyShapes(items []*preparedSprite, opts SpriteAtlasOptions) []*polyShape {
	shapes := make([]*polyShape, len(items))
	for i, sp := range items {
		shapes[i] = newPolyShape(sp, opts)
	}
	slices.SortFunc(shapes, func(a, b *polyShape) int {
		if a.area != b.area {
			return b.area - a.area
		}
		am, bm := max(a.orients[0].w, a.orients[0].h), max(b.orients[0].w, b.orients[0].h)
		if am != bm {
			return bm - am
		}
		return strings.Compare(a.sp.name, b.sp.name)
	})
	return shapes
}

// occGrid is the packer's occupancy raster: one bit per sheet pixel, so collisions are exact at the sheet's own resolution.
type occGrid struct {
	w, h, words int
	bits        []uint64
}

func newOccGrid(w, h int) *occGrid {
	words := (w + 63) / 64
	return &occGrid{w: w, h: h, words: words, bits: make([]uint64, words*h)}
}

// firstSet is the first occupied x in [lo, hi) of row y, or -1.
func (g *occGrid) firstSet(y, lo, hi int) int {
	row := g.bits[y*g.words : (y+1)*g.words]
	for lo < hi {
		wi := lo >> 6
		if word := row[wi] >> uint(lo&63); word != 0 {
			if p := lo + bits.TrailingZeros64(word); p < hi {
				return p
			}
			return -1
		}
		lo = (wi + 1) << 6
	}
	return -1
}

// runEnd is the first free x at or after p in row y, or the grid's width.
func (g *occGrid) runEnd(y, p int) int {
	row := g.bits[y*g.words : (y+1)*g.words]
	for p < g.w {
		wi := p >> 6
		if word := ^row[wi] >> uint(p&63); word != 0 {
			return min(p+bits.TrailingZeros64(word), g.w)
		}
		p = (wi + 1) << 6
	}
	return g.w
}

// collide returns -1 when o fits with its top left at (x, y), else the next x that can.
func (g *occGrid) collide(o *polyOrient, x, y int) int {
	for r, row := range o.rows {
		for _, s := range row {
			if p := g.firstSet(y+r, x+s.a, x+s.b); p >= 0 {
				return g.runEnd(y+r, p) - s.a
			}
		}
	}
	return -1
}

func (g *occGrid) mark(o *polyOrient, x, y, pad int) {
	for r, row := range o.padRows {
		yy := y - pad + r
		if yy < 0 || yy >= g.h {
			continue
		}
		line := g.bits[yy*g.words : (yy+1)*g.words]
		for _, s := range row {
			for xx := max(x-pad+s.a, 0); xx < min(x-pad+s.b, g.w); xx++ {
				line[xx>>6] |= 1 << uint(xx&63)
			}
		}
	}
}

// firstFit is the bottom-left fill position for o: the topmost row, then leftmost column, where it fits.
func (g *occGrid) firstFit(o *polyOrient) (int, int, bool) {
	for y := 0; y+o.h <= g.h; y++ {
		for x := 0; x+o.w <= g.w; {
			nx := g.collide(o, x, y)
			if nx < 0 {
				return x, y, true
			}
			x = nx
		}
	}
	return 0, 0, false
}

type polyPlaced struct {
	s    *polyShape
	o    *polyOrient
	x, y int
}

// polyFill places shapes in order onto a w x h sheet, each at the orientation whose first fit reaches least far down, then left, then turns least; with skip it passes over shapes that no longer fit and returns them, otherwise it stops at the first.
func polyFill(shapes []*polyShape, w, h, pad int, skip bool) ([]polyPlaced, []*polyShape) {
	g := newOccGrid(w, h)
	placed := make([]polyPlaced, 0, len(shapes))
	var rest []*polyShape
	for i, s := range shapes {
		best, bx, by := -1, 0, 0
		for oi := range s.orients {
			o := &s.orients[oi]
			x, y, ok := g.firstFit(o)
			if !ok {
				continue
			}
			if best < 0 {
				best, bx, by = oi, x, y
				continue
			}
			bo := &s.orients[best]
			if y+o.h < by+bo.h || (y+o.h == by+bo.h && x < bx) {
				best, bx, by = oi, x, y
			}
		}
		if best < 0 {
			if !skip {
				return nil, shapes[i:]
			}
			rest = append(rest, s)
			continue
		}
		o := &s.orients[best]
		g.mark(o, bx, by, pad)
		placed = append(placed, polyPlaced{s: s, o: o, x: bx, y: by})
	}
	return placed, rest
}

func polyUsedBounds(placed []polyPlaced) (int, int) {
	w, h := 1, 1
	for _, p := range placed {
		w, h = max(w, p.x+p.o.w), max(h, p.y+p.o.h)
	}
	return w, h
}

// packPolygonMinimal finds the smallest sheet within maxSize that holds every shape. Packing is cheap next to fitting outlines, so it tries two placement orders, shapes as given (largest footprint first) and tallest first, at every power-of-two size from the smallest with Pow2, or at about forty widths from the widest shape to twice the square root of the total footprint otherwise, measuring each by the area it uses.
func packPolygonMinimal(shapes []*polyShape, maxSize int, opts SpriteAtlasOptions) (int, int, []polyPlaced, bool) {
	minW, minH, total := 1, 1, 0
	for _, s := range shapes {
		o := s.orients[0]
		if len(s.orients) > 1 {
			d := min(o.w, o.h)
			minW, minH = max(minW, d), max(minH, d)
		} else {
			minW, minH = max(minW, o.w), max(minH, o.h)
		}
		total += s.area
	}
	if minW > maxSize || minH > maxSize {
		return 0, 0, nil, false
	}
	tallest := slices.Clone(shapes)
	slices.SortStableFunc(tallest, func(a, b *polyShape) int { return b.orients[0].h - a.orients[0].h })
	orders := [][]*polyShape{shapes, tallest}
	if opts.Pow2 {
		type dim struct{ w, h int }
		var cands []dim
		for w := mediatexpack.NextPowerOfTwo(minW); w <= maxSize; w *= 2 {
			for h := mediatexpack.NextPowerOfTwo(minH); h <= maxSize; h *= 2 {
				if w*h >= total {
					cands = append(cands, dim{w, h})
				}
			}
		}
		slices.SortFunc(cands, func(a, b dim) int {
			if a.w*a.h != b.w*b.h {
				return a.w*a.h - b.w*b.h
			}
			if max(a.w, a.h) != max(b.w, b.h) {
				return max(a.w, a.h) - max(b.w, b.h)
			}
			return a.w - b.w
		})
		for _, c := range cands {
			for _, order := range orders {
				if placed, rest := polyFill(order, c.w, c.h, opts.Pad, false); len(rest) == 0 {
					return c.w, c.h, placed, true
				}
			}
		}
		return 0, 0, nil, false
	}
	var bestPlaced []polyPlaced
	bestW, bestH := 0, 0
	try := func(order []*polyShape, w int) {
		placed, rest := polyFill(order, w, maxSize, opts.Pad, false)
		if len(rest) > 0 {
			return
		}
		uw, uh := polyUsedBounds(placed)
		uw, uh = max(uw, minW), max(uh, minH)
		if bestPlaced == nil || isBetterDim(uw, uh, bestW, bestH) {
			bestW, bestH, bestPlaced = uw, uh, placed
		}
	}
	sq := int(math.Ceil(math.Sqrt(float64(total))))
	lo, hi := minW, min(maxSize, max(2*sq, minW))
	const steps = 40
	for _, order := range orders {
		try(order, maxSize)
		for i := 0; i <= steps; i++ {
			if w := lo + (hi-lo)*i/steps; w < maxSize {
				try(order, w)
			}
		}
	}
	return bestW, bestH, bestPlaced, bestPlaced != nil
}

// drawPolygonPage draws placed shapes onto a w x h sheet and builds its entries. Each sheet pixel a shape claims shows the crop pixel it turns back to, clamped to the crop, so the extrude repeats the crop's edge as the rectangle packer's does.
func drawPolygonPage(placed []polyPlaced, w, h int, opts SpriteAtlasOptions) *SpriteAtlasResult {
	atlas := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW, invH := 1.0/float64(w), 1.0/float64(h)
	var entries []SpriteAtlasEntry
	sourceArea, packedArea, aliases := 0, 0, 0
	rotated := false
	for _, p := range placed {
		sp, o := p.s.sp, p.o
		cw, ch := sp.crop.W, sp.crop.H
		for r, row := range o.rows {
			for _, s := range row {
				for lx := s.a; lx < s.b; lx++ {
					cx, cy := unturnPixel(o.ox+lx, o.oy+r, o.rot, cw, ch)
					cx, cy = min(max(cx, 0), cw-1), min(max(cy, 0), ch-1)
					si := sp.src.PixOffset(sp.crop.X+cx, sp.crop.Y+cy)
					di := atlas.PixOffset(p.x+lx, p.y+r)
					copy(atlas.Pix[di:di+4], sp.src.Pix[si:si+4])
				}
			}
		}
		fx, fy := p.x-o.ox, p.y-o.oy
		fw, fh := cw, ch
		if o.rot%2 == 1 {
			fw, fh = ch, cw
		}
		e := SpriteAtlasEntry{
			Name:             sp.name,
			Frame:            SpriteRect{X: fx, Y: fy, W: cw, H: ch},
			Rotated:          (o.rot == 1 && opts.Rotate == SpriteRotateCW) || (o.rot == 3 && opts.Rotate == SpriteRotateCCW),
			Rotation:         o.rot * 90,
			Trimmed:          sp.trimmed,
			SpriteSourceSize: sp.crop,
			SourceSize:       SpriteSize{W: sp.srcW, H: sp.srcH},
			UV:               [4]float64{roundUV(float64(fx) * invW), roundUV(float64(fy) * invH), roundUV(float64(fx+fw) * invW), roundUV(float64(fy+fh) * invH)},
		}
		rotated = rotated || o.rot != 0
		setSpriteMesh(&e, p.s, o.rot, sp.crop)
		entries = append(entries, e)
		sourceArea += sp.srcW * sp.srcH
		packedArea += cw * ch
		for _, a := range sp.aliases {
			ae := e
			ae.Name, ae.Trimmed, ae.SpriteSourceSize, ae.SourceSize, ae.AliasOf = a.name, a.trimmed, a.crop, SpriteSize{W: a.srcW, H: a.srcH}, sp.name
			setSpriteMesh(&ae, p.s, o.rot, a.crop)
			entries = append(entries, ae)
			sourceArea += a.srcW * a.srcH
			aliases++
		}
	}
	slices.SortFunc(entries, func(a, b SpriteAtlasEntry) int { return strings.Compare(a.Name, b.Name) })
	res := &SpriteAtlasResult{
		Image: atlas, Width: w, Height: h, Entries: entries,
		Efficiency: math.Round(float64(packedArea)/float64(w*h)*10000) / 100,
		SourceArea: sourceArea, PackedArea: packedArea,
		Trimmed: opts.Trim, Pow2: opts.Pow2, Pad: opts.Pad, Extrude: opts.Extrude, Aliases: aliases,
		Packing: SpritePackingPolygon,
	}
	if sourceArea > 0 {
		res.TrimSavedPct = math.Round((1-float64(packedArea)/float64(sourceArea))*10000) / 100
	}
	if rotated {
		res.Rotation = opts.Rotate
	}
	return res
}

// setSpriteMesh gives e its shape's mesh: the outline in pixels of the untrimmed source, which crop places it in, and turned rot quarter turns clockwise onto the sheet with the turned crop's top left at e.Frame's.
func setSpriteMesh(e *SpriteAtlasEntry, s *polyShape, rot int, crop SpriteRect) {
	e.Vertices = make([][2]int, len(s.poly))
	e.VerticesUV = make([][2]int, len(s.poly))
	for i, p := range s.poly {
		e.Vertices[i] = [2]int{p[0] + crop.X, p[1] + crop.Y}
		t := turnPoint(p, rot, s.sp.crop.W, s.sp.crop.H)
		e.VerticesUV[i] = [2]int{t[0] + e.Frame.X, t[1] + e.Frame.Y}
	}
	e.Triangles = slices.Clone(s.tris)
}

// attachRectMeshes gives the entries of a rectangle-packed page their shapes' meshes; the outline lies inside the crop, so the rectangle the page stores holds every pixel the mesh draws.
func attachRectMeshes(res *SpriteAtlasResult, shapes map[string]*polyShape) {
	for i := range res.Entries {
		e := &res.Entries[i]
		primary := e.Name
		if e.AliasOf != "" {
			primary = e.AliasOf
		}
		rot := 0
		if e.Rotated {
			rot = 1
			if res.Rotation == SpriteRotateCCW {
				rot = 3
			}
		}
		setSpriteMesh(e, shapes[primary], rot, e.SpriteSourceSize)
	}
}

func shapesByName(shapes []*polyShape) map[string]*polyShape {
	m := make(map[string]*polyShape, len(shapes))
	for _, s := range shapes {
		m[s.sp.name] = s
	}
	return m
}

// packPolygonAtlas packs items by outline and keeps the result only when its sheet is smaller than the rectangle packer's (rect, ok); either way the entries carry their meshes and the result both areas.
func packPolygonAtlas(items []*preparedSprite, maxSize int, opts SpriteAtlasOptions, rect *SpriteAtlasResult, rectOK bool) (*SpriteAtlasResult, error) {
	shapes := polyShapes(items, opts)
	w, h, placed, ok := packPolygonMinimal(shapes, maxSize, opts)
	rectArea := 0
	if rectOK {
		rectArea = rect.Width * rect.Height
	}
	polyArea := 0
	if ok {
		polyArea = w * h
	}
	var res *SpriteAtlasResult
	switch {
	case ok && (!rectOK || polyArea < rectArea):
		res = drawPolygonPage(placed, w, h, opts)
	case rectOK:
		res = rect
		res.Packing = SpritePackingRect
		attachRectMeshes(res, shapesByName(shapes))
	default:
		return nil, fmt.Errorf("sprites (%d items) do not fit within max-size %dx%d", len(items), maxSize, maxSize)
	}
	res.PolygonArea, res.RectArea = polyArea, rectArea
	return res, nil
}

// packPolygonPages packs items by outline onto as many pages of pageSize as they need, each then shrunk as a single atlas is; nil when one does not fit a page.
func packPolygonPages(items []*preparedSprite, pageSize, maxSize int, opts SpriteAtlasOptions) ([]*SpriteAtlasResult, map[string]*polyShape) {
	shapes := polyShapes(items, opts)
	byName := shapesByName(shapes)
	var pages []*SpriteAtlasResult
	for len(shapes) > 0 {
		placed, rest := polyFill(shapes, pageSize, pageSize, opts.Pad, true)
		if len(placed) == 0 {
			return nil, byName
		}
		page := make([]*polyShape, len(placed))
		for i, p := range placed {
			page[i] = p.s
		}
		w, h, pl, ok := packPolygonMinimal(page, maxSize, opts)
		if !ok {
			w, h, pl = pageSize, pageSize, placed
		}
		pages = append(pages, drawPolygonPage(pl, w, h, opts))
		shapes = rest
	}
	return pages, byName
}

func pagesArea(pages []*SpriteAtlasResult) int {
	a := 0
	for _, p := range pages {
		a += p.Width * p.Height
	}
	return a
}
