package sceneassembly

import (
	"image"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeBandTexels is about how many texels of the atlas are baked at once: a bake works through the atlas in full-width bands of rows, each encoded before the next begins, so the float texels held at a time do not grow with the atlas. The bands change no byte of a map.
var bakeBandTexels = 1 << 21

// bakeBandRows is how many rows a band of an atlas size texels wide has.
func bakeBandRows(size int) int {
	return min(max(bakeBandTexels/size, 1), size)
}

// atlasEncoding is how an atlas turns its float texels into an image.
type atlasEncoding uint8

const (
	encodeLinear atlasEncoding = iota // values in [0, 1]
	encodeSRGB                        // linear colors, stored in sRGB
	encodeNormal                      // unit vectors
	encodeID                          // flat colors that must not blend
)

// fill is what texels no chart reaches hold when they do not take the mean of the covered ones.
func (e atlasEncoding) fill() [3]float64 {
	if e == encodeNormal {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{}
}

// means reports whether texels no chart reaches take the mean of the covered ones.
func (e atlasEncoding) means() bool { return e == encodeLinear || e == encodeSRGB }

func (e atlasEncoding) texel8(v float64) uint8 {
	switch e {
	case encodeSRGB:
		return scenesculpt.LinearToSRGBByte(v)
	case encodeNormal:
		v = v*0.5 + 0.5
	}
	return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255))
}

func (e atlasEncoding) texel16(v float64) uint16 {
	switch e {
	case encodeSRGB:
		v = scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(v, 0, 1))
	case encodeNormal:
		v = v*0.5 + 0.5
	}
	return encodeU16(v)
}

// atlasSink turns the rows of one map, pushed from the top, into its image: charts grow by margin texels and the rest takes the fill colour. It holds back the rows a later push can still change and the ones those read, so the image does not depend on how the rows were split.
type atlasSink struct {
	size, margin int
	owner        []int32
	enc          atlasEncoding
	fill         [3]float64 // the fill colour when no texel is covered
	img8         *image.NRGBA
	img16        *image.NRGBA64
	taps         *atlasTaps
	light        []math3d.Vec3 // when set, takes the values themselves instead of the image, black where no chart reaches

	sum     [3]float64
	covered int
	end     int // rows pushed
	done    int // rows encoded
	// carry holds the undilated rows from row carryAt to end.
	carry   []float32
	carryAt int
}

// newAtlasSink starts a map over the texels owner marks covered.
func newAtlasSink(size int, owner []int32, enc atlasEncoding, fallback [3]float64, margin int, want16 bool) *atlasSink {
	s := &atlasSink{size: size, margin: margin, owner: owner, enc: enc, fill: fallback, img8: image.NewNRGBA(image.Rect(0, 0, size, size))}
	if want16 {
		s.img16 = image.NewNRGBA64(image.Rect(0, 0, size, size))
	}
	return s
}

// push adds the next rows, three values per texel, which it may overwrite.
func (s *atlasSink) push(rows []float32) {
	stride := 3 * s.size
	from := s.end
	s.end += len(rows) / stride
	if s.enc.means() {
		for i, own := range s.owner[from*s.size : s.end*s.size] {
			if own != scenesculpt.AtlasUncovered {
				s.covered++
				s.sum[0] += float64(rows[3*i])
				s.sum[1] += float64(rows[3*i+1])
				s.sum[2] += float64(rows[3*i+2])
			}
		}
	}
	lin := rows
	if len(s.carry) > 0 {
		lin = slices.Concat(s.carry, rows)
		from = s.carryAt
	}
	upto := s.size
	if s.end < s.size {
		upto = max(s.done, s.end-s.margin)
		s.carryAt = max(0, upto-s.margin)
		s.carry = append([]float32(nil), lin[(s.carryAt-from)*stride:]...)
	} else {
		s.carry = nil
	}
	owner := s.owner[from*s.size : s.end*s.size]
	var cov []bool
	if s.enc == encodeID {
		cov = dilateRowsNearest(s.size, s.end-from, lin, owner, s.margin)
	} else {
		cov = scenesculpt.DilateRows(s.size, s.end-from, lin, owner, s.margin)
	}
	scenesculpt.Parallel(upto-s.done, func(i int) {
		y := s.done + i
		for o := y * s.size; o < (y+1)*s.size; o++ {
			at := o - from*s.size
			if !cov[at] {
				continue
			}
			s.set(o, float64(lin[3*at]), float64(lin[3*at+1]), float64(lin[3*at+2]))
		}
	})
	if s.taps != nil {
		s.taps.read(lin, from*s.size, upto*s.size)
	}
	s.done = upto
}

// set encodes texel o. Until finish, a texel no chart reaches is one whose alpha is still 0.
func (s *atlasSink) set(o int, r, g, b float64) {
	if s.light != nil {
		s.light[o] = math3d.Vec3{X: float32(r), Y: float32(g), Z: float32(b)}
		return
	}
	p := s.img8.Pix[4*o : 4*o+4 : 4*o+4]
	p[0], p[1], p[2], p[3] = s.enc.texel8(r), s.enc.texel8(g), s.enc.texel8(b), 255
	if s.img16 != nil {
		setNRGBA64(s.img16, o, s.enc.texel16(r), s.enc.texel16(g), s.enc.texel16(b), 65535)
	}
}

// finish fills the texels no chart reaches, once every row is pushed, and returns the images.
func (s *atlasSink) finish() (*image.NRGBA, *image.NRGBA64) {
	fill := s.fill
	if !s.enc.means() {
		fill = s.enc.fill()
	} else if s.covered > 0 {
		for k := range fill {
			fill[k] = s.sum[k] / float64(s.covered)
		}
	}
	r8, g8, b8 := s.enc.texel8(fill[0]), s.enc.texel8(fill[1]), s.enc.texel8(fill[2])
	r16, g16, b16 := s.enc.texel16(fill[0]), s.enc.texel16(fill[1]), s.enc.texel16(fill[2])
	scenesculpt.Parallel(s.size, func(y int) {
		for o := y * s.size; o < (y+1)*s.size; o++ {
			p := s.img8.Pix[4*o : 4*o+4 : 4*o+4]
			if p[3] != 0 {
				continue
			}
			p[0], p[1], p[2], p[3] = r8, g8, b8, 255
			if s.img16 != nil {
				setNRGBA64(s.img16, o, r16, g16, b16, 65535)
			}
		}
	})
	return s.img8, s.img16
}

// finishAtlas is an atlasSink given the whole atlas at once.
func finishAtlas(size int, lin []float32, owner []int32, enc atlasEncoding, fallback [3]float64, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	s := newAtlasSink(size, owner, enc, fallback, passes, want16)
	s.push(lin)
	return s.finish()
}

// FinishNormalAtlasPair dilates lin (unit vectors in [-1, 1]) by passes texels and encodes an 8-bit NRGBA image plus, when want16 is true, a 16-bit NRGBA64 image.
func FinishNormalAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	return finishAtlas(size, lin, owner, encodeNormal, [3]float64{}, passes, want16)
}

// FinishLinearAtlasPair dilates linear [0, 1] texels by passes and encodes 8-bit NRGBA plus, when want16 is true, 16-bit NRGBA64.
func FinishLinearAtlasPair(size int, lin []float32, owner []int32, fallback [3]float64, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	return finishAtlas(size, lin, owner, encodeLinear, fallback, passes, want16)
}

// FinishSRGBAtlasPair dilates linear RGB texels by passes and encodes sRGB 8-bit NRGBA plus, when want16 is true, sRGB 16-bit NRGBA64.
func FinishSRGBAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	return finishAtlas(size, lin, owner, encodeSRGB, [3]float64{1, 1, 1}, passes, want16)
}

// FinishEmissiveAtlasPair encodes linear emission with peak normalization and configurable dilation.
func FinishEmissiveAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64, float32) {
	e := newEmissiveRows(size, owner)
	e.push(lin)
	return e.finish(passes, want16)
}

// AtlasMap is how DrawAtlas stores one of the maps it draws.
type AtlasMap struct {
	enc      atlasEncoding
	fallback [3]float64
}

// SRGBMap stores linear colours in sRGB, NormalMap unit vectors, and LinearMap values in [0, 1], for which fallback stands where no texel is covered.
func SRGBMap() AtlasMap { return AtlasMap{encodeSRGB, [3]float64{1, 1, 1}} }

func NormalMap() AtlasMap { return AtlasMap{enc: encodeNormal} }

func LinearMap(fallback [3]float64) AtlasMap { return AtlasMap{encodeLinear, fallback} }

// DrawAtlas draws maps of size texels a side over the texels owner marks covered and grows their charts by margin texels. draw fills the covered texels of the rows from up to end, three values each, in one buffer per map. It is called band after band, so the floats held at a time do not grow with the atlas, and the images do not depend on the bands.
func DrawAtlas(size int, owner []int32, margin int, maps []AtlasMap, draw func(from, end int, rows [][]float32) error) ([]*image.NRGBA, error) {
	band := bakeBandRows(size)
	sinks, held := make([]*atlasSink, len(maps)), make([][]float32, len(maps))
	for i, m := range maps {
		sinks[i] = newAtlasSink(size, owner, m.enc, m.fallback, margin, false)
		held[i] = make([]float32, 3*size*band)
	}
	rows := make([][]float32, len(maps))
	for from := 0; from < size; from += band {
		end := min(from+band, size)
		for i := range rows {
			rows[i] = held[i][:3*size*(end-from)]
		}
		if err := draw(from, end, rows); err != nil {
			return nil, err
		}
		for i, s := range sinks {
			s.push(rows[i])
		}
	}
	out := make([]*image.NRGBA, len(maps))
	for i, s := range sinks {
		out[i], _ = s.finish()
	}
	return out, nil
}

// emissiveRows holds the rows of an emissive map until the brightest texel, which scales them all, is known. Rows without light take no room.
type emissiveRows struct {
	size  int
	owner []int32
	peak  float32
	end   int
	rows  [][]float32 // as pushed; nil for a dark push
	count []int       // rows per push
}

func newEmissiveRows(size int, owner []int32) *emissiveRows {
	return &emissiveRows{size: size, owner: owner}
}

// push adds a copy of the next rows, three values per texel.
func (e *emissiveRows) push(rows []float32) {
	n := len(rows) / (3 * e.size)
	for i, own := range e.owner[e.end*e.size : (e.end+n)*e.size] {
		if own != scenesculpt.AtlasUncovered {
			e.peak = max(e.peak, rows[3*i], rows[3*i+1], rows[3*i+2])
		}
	}
	e.end += n
	e.count = append(e.count, n)
	if slices.ContainsFunc(rows, func(v float32) bool { return v != 0 }) {
		e.rows = append(e.rows, slices.Clone(rows))
	} else {
		e.rows = append(e.rows, nil)
	}
}

// finish encodes the rows as sRGB and returns the emissive factor that restores them: a texture holds at most 1, so brighter emission is scaled into it and the factor carries the scale. The factor is 0 when nothing in the atlas gives off light.
func (e *emissiveRows) finish(passes int, want16 bool) (*image.NRGBA, *image.NRGBA64, float32) {
	factor := float32(1)
	if e.peak > 1 {
		factor = e.peak
	} else if e.peak <= 0 {
		factor = 0
	}
	s := newAtlasSink(e.size, e.owner, encodeSRGB, [3]float64{1, 1, 1}, passes, want16)
	for i, rows := range e.rows {
		if rows == nil {
			rows = make([]float32, 3*e.size*e.count[i])
		} else if e.peak > 1 {
			inv := 1 / e.peak
			for k := range rows {
				rows[k] *= inv
			}
		}
		e.rows[i] = nil
		s.push(rows)
	}
	img8, img16 := s.finish()
	return img8, img16, factor
}

// dilateRowsNearest grows covered texels by passes texels over height consecutive rows of an atlas width texels wide, copying the nearest neighbour instead of averaging, so the flat colors of an id map stay exact.
func dilateRowsNearest(width, height int, lin []float32, owner []int32, passes int) []bool {
	cov := make([]bool, width*height)
	for o, own := range owner {
		cov[o] = own != scenesculpt.AtlasUncovered
	}
	// Deterministic neighbor search order: 4-connected cardinals first, then diagonals.
	dirs := [8][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	type fill struct {
		o       int
		r, g, b float32
	}
	var fills []fill
	for range passes {
		fills = fills[:0]
		for y := range height {
			for x := range width {
				o := y*width + x
				if cov[o] {
					continue
				}
				for _, d := range dirs {
					nx, ny := x+d[0], y+d[1]
					if nx < 0 || nx >= width || ny < 0 || ny >= height {
						continue
					}
					no := ny*width + nx
					if cov[no] {
						fills = append(fills, fill{o, lin[3*no], lin[3*no+1], lin[3*no+2]})
						break
					}
				}
			}
		}
		if len(fills) == 0 {
			break
		}
		for _, f := range fills {
			lin[3*f.o], lin[3*f.o+1], lin[3*f.o+2] = f.r, f.g, f.b
			cov[f.o] = true
		}
	}
	return cov
}

func encodeU16(v float64) uint16 {
	return uint16(math.Round(scenesculpt.ClampF64(v, 0, 1) * 65535.0))
}

func setNRGBA64(img *image.NRGBA64, o int, r, g, b, a uint16) {
	p := img.Pix[8*o : 8*o+8 : 8*o+8]
	p[0], p[1] = uint8(r>>8), uint8(r)
	p[2], p[3] = uint8(g>>8), uint8(g)
	p[4], p[5] = uint8(b>>8), uint8(b)
	p[6], p[7] = uint8(a>>8), uint8(a)
}

// atlasTaps reads the four texels around the UV of each low-poly vertex out of a map's dilated float rows as they pass.
type atlasTaps struct {
	size   int
	parts  []*scenemodel.Part
	order  []int // indices into texels by rising texel
	texels []int // four per vertex, in part and vertex order
	values [][3]float32
	next   int
}

func newAtlasTaps(size int, parts []*scenemodel.Part) *atlasTaps {
	t := &atlasTaps{size: size, parts: parts}
	t.each(func(_ *scenemodel.Part, _ int, x0, y0, x1, y1 int, _, _ float64) {
		t.texels = append(t.texels, y0*size+x0, y0*size+x1, y1*size+x0, y1*size+x1)
	})
	t.values = make([][3]float32, len(t.texels))
	t.order = upTo(len(t.texels))
	slices.SortStableFunc(t.order, func(a, b int) int { return t.texels[a] - t.texels[b] })
	return t
}

// each calls fn for every vertex of the parts that have UVs with the texels around it and its place between them.
func (t *atlasTaps) each(fn func(p *scenemodel.Part, v, x0, y0, x1, y1 int, tx, ty float64)) {
	last := float64(t.size - 1)
	for _, p := range t.parts {
		if n := len(p.Mesh.Positions); n == 0 || len(p.Mesh.UVs) != n {
			continue
		}
		for i, uv := range p.Mesh.UVs {
			fx := scenesculpt.ClampF64(float64(uv.X)*float64(t.size)-0.5, 0, last)
			fy := scenesculpt.ClampF64(float64(uv.Y)*float64(t.size)-0.5, 0, last)
			x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
			fn(p, i, x0, y0, min(x0+1, t.size-1), min(y0+1, t.size-1), fx-float64(x0), fy-float64(y0))
		}
	}
}

// read takes the texels before end from lin, which starts at texel from.
func (t *atlasTaps) read(lin []float32, from, end int) {
	for ; t.next < len(t.order) && t.texels[t.order[t.next]] < end; t.next++ {
		i := t.order[t.next]
		at := 3 * (t.texels[i] - from)
		t.values[i] = [3]float32(lin[at : at+3])
	}
}

// apply writes the map, sampled bilinearly at each vertex, to the parts' vertex colors.
func (t *atlasTaps) apply() {
	at := 0
	colors := map[*scenemodel.Part][]math3d.Vec4{}
	t.each(func(p *scenemodel.Part, v, _, _, _, _ int, tx, ty float64) {
		vc := colors[p]
		if vc == nil {
			vc = make([]math3d.Vec4, len(p.Mesh.Positions))
			colors[p] = vc
		}
		var c [3]float32
		for ch := range c {
			top := float64(t.values[at][ch])*(1-tx) + float64(t.values[at+1][ch])*tx
			bot := float64(t.values[at+2][ch])*(1-tx) + float64(t.values[at+3][ch])*tx
			c[ch] = float32(scenesculpt.ClampF64(top*(1-ty)+bot*ty, 0, 1))
		}
		vc[v] = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
		at += 4
	})
	for p, vc := range colors {
		p.VertexColors = vc
		p.Mesh.Colors = nil
	}
}

// bakeMap is a map the bake writes texels of.
type bakeMap uint8

const (
	mapNormal bakeMap = iota
	mapObjectNormal
	mapWorldNormal
	mapBentNormal
	mapAO
	mapCavity
	mapCurvature
	mapThickness
	mapHeight
	mapPosition
	mapMaterialID
	mapBaseColor
	mapORM
	mapEmissive
	mapOpacity
	mapCombined
	mapDiffuseLight
	mapShadow
	mapGlossy
	mapTransmission
	numBakeAtlases
)

// bakeMapSpecs says how each map is named and encoded, and the colour it takes when no texel is covered.
var bakeMapSpecs = [numBakeAtlases]struct {
	name     string
	enc      atlasEncoding
	fallback [3]float64
}{
	mapNormal:       {"normal", encodeNormal, [3]float64{}},
	mapObjectNormal: {"object-normal", encodeNormal, [3]float64{}},
	mapWorldNormal:  {"world-normal", encodeNormal, [3]float64{}},
	mapBentNormal:   {"bent-normal", encodeNormal, [3]float64{}},
	mapAO:           {"ao", encodeLinear, [3]float64{1, 1, 1}},
	mapCavity:       {"cavity", encodeLinear, [3]float64{1, 1, 1}},
	mapCurvature:    {"curvature", encodeLinear, [3]float64{0.5, 0.5, 0.5}},
	mapThickness:    {"thickness", encodeLinear, [3]float64{1, 1, 1}},
	mapHeight:       {"height", encodeLinear, [3]float64{0.5, 0.5, 0.5}},
	mapPosition:     {"position", encodeLinear, [3]float64{0.5, 0.5, 0.5}},
	mapMaterialID:   {"material-id", encodeID, [3]float64{}},
	mapBaseColor:    {"basecolor", encodeSRGB, [3]float64{1, 1, 1}},
	mapORM:          {"orm", encodeLinear, [3]float64{1, 0.55, 0}},
	mapEmissive:     {"emissive", encodeSRGB, [3]float64{1, 1, 1}},
	mapOpacity:      {"opacity", encodeLinear, [3]float64{1, 1, 1}},
	mapCombined:     {"combined", encodeSRGB, [3]float64{1, 1, 1}},
	mapDiffuseLight: {"diffuse-light", encodeLinear, [3]float64{0.5, 0.5, 0.5}},
	mapShadow:       {"shadow", encodeLinear, [3]float64{1, 1, 1}},
	mapGlossy:       {"glossy", encodeSRGB, [3]float64{}},
	mapTransmission: {"transmission", encodeSRGB, [3]float64{}},
}

// bakeTexels holds the float texels of a stretch of the maps being baked, three values each; a map that is not baked is nil.
type bakeTexels [numBakeAtlases][]float32

func newBakeTexels(want [numBakeAtlases]bool, n int) *bakeTexels {
	t := &bakeTexels{}
	for m, ok := range want {
		if ok {
			t[m] = make([]float32, 3*n)
		}
	}
	return t
}

// put writes texel at of map m, if it is baked.
func (t *bakeTexels) put(m bakeMap, at int, v [3]float64) {
	if b := t[m]; b != nil {
		b[3*at], b[3*at+1], b[3*at+2] = float32(v[0]), float32(v[1]), float32(v[2])
	}
}

// putGrey writes the same value to the three channels.
func (t *bakeTexels) putGrey(m bakeMap, at int, v float64) {
	t.put(m, at, [3]float64{v, v, v})
}

// putAO writes the ambient occlusion of texel at, which the orm map keeps in red.
func (t *bakeTexels) putAO(at int, v float64) {
	t.putGrey(mapAO, at, v)
	if b := t[mapORM]; b != nil {
		b[3*at] = float32(v)
	}
}

// putRoughMetal writes the other two channels of the orm map.
func (t *bakeTexels) putRoughMetal(at int, rough, metal float64) {
	if b := t[mapORM]; b != nil {
		b[3*at+1], b[3*at+2] = float32(rough), float32(metal)
	}
}

// bakeAtlas is the low-poly atlas a bake covers.
type bakeAtlas struct {
	size   int
	meshes []render3d.Mesh
	owner  []int32
	tris   []scenesculpt.AtlasTri
	margin int
	// adjacent fills the margins across UV seams, from the texels taps lists in rising order; nil to extend the charts only.
	adjacent *adjacentMarginPlan
	taps     []int32
}

func newBakeAtlas(size int, meshes []render3d.Mesh, margin int, marginType BakeMarginType) *bakeAtlas {
	a := &bakeAtlas{size: size, meshes: meshes, margin: margin}
	a.owner, a.tris = scenesculpt.RasterizeAtlas(size, meshes)
	if marginType == BakeMarginAdjacent && margin > 0 {
		a.adjacent = PlanAdjacentMargin(size, meshes, a.owner, a.tris, margin)
		for _, f := range a.adjacent.Fills {
			for _, t := range f.taps {
				a.taps = append(a.taps, int32(t.o))
			}
		}
		slices.Sort(a.taps)
		a.taps = slices.Compact(a.taps)
	}
	return a
}

// filled is which texels hold a value before the charts are grown: the covered ones and the margins filled across seams.
func (a *bakeAtlas) filled() []int32 {
	if a.adjacent != nil {
		return a.adjacent.owner
	}
	return a.owner
}

// bakeTexelWork bakes the texels of an atlas: aim prepares the rays that project texel o, and bake bakes it into place at of out, as a bakeWork's item does.
type bakeTexelWork struct {
	rays int
	aim  func(o int, s []bakeSample)
	bake func(o, at int, s []bakeSample, out *bakeTexels, tr *bakeTracer, mats []bool) bool
}

// onto returns the work of baking the texels place lists into out.
func (w *bakeTexelWork) onto(out *bakeTexels, place func(i int) (o, at int)) bakeWork {
	return bakeWork{
		rays: w.rays,
		aim: func(i int, s []bakeSample) {
			o, _ := place(i)
			w.aim(o, s)
		},
		item: func(i int, s []bakeSample, tr *bakeTracer, mats []bool) bool {
			o, at := place(i)
			return w.bake(o, at, s, out, tr, mats)
		},
	}
}

// bake bakes the wanted maps band by band. texel bakes the covered texel o into place at of t, each runs it over a list of them, and done gets every finished band with its first row and its texels, before the margins are filled.
func (a *bakeAtlas) bake(want [numBakeAtlases]bool, texel bakeTexelWork, each func(n int, w bakeWork) error, done func(row int, t *bakeTexels), push func(t *bakeTexels)) error {
	// The margins read texels from anywhere in the atlas, so those are baked first.
	taps := newBakeTexels(want, len(a.taps))
	if err := each(len(a.taps), texel.onto(taps, func(i int) (o, at int) { return int(a.taps[i]), i })); err != nil {
		return err
	}
	rows := bakeBandRows(a.size)
	band := newBakeTexels(want, rows*a.size)
	part := *band
	var texels []int32
	nextTap, nextFill := 0, 0
	for row := 0; row < a.size; row += rows {
		first, end := row*a.size, min(row+rows, a.size)*a.size
		for m := range part {
			if band[m] != nil {
				part[m] = band[m][:3*(end-first)]
				clear(part[m])
			}
		}
		texels = texels[:0]
		tap := nextTap
		for o := first; o < end; o++ {
			if nextTap < len(a.taps) && int(a.taps[nextTap]) == o {
				nextTap++
			} else if a.owner[o] != scenesculpt.AtlasUncovered {
				texels = append(texels, int32(o))
			}
		}
		if err := each(len(texels), texel.onto(&part, func(i int) (o, at int) { return int(texels[i]), int(texels[i]) - first })); err != nil {
			return err
		}
		for ; tap < nextTap; tap++ {
			at := int(a.taps[tap]) - first
			for m, b := range part {
				if b != nil {
					copy(b[3*at:3*at+3], taps[m][3*tap:3*tap+3])
				}
			}
		}
		done(row, &part)
		if a.adjacent != nil {
			fills := a.adjacent.Fills[nextFill:]
			n := 0
			for n < len(fills) && fills[n].O < end {
				n++
			}
			nextFill += n
			for m, b := range part {
				if b != nil {
					applyAdjacentFills(fills[:n], b, first, taps[m], a.taps, bakeMapSpecs[m].enc == encodeID)
				}
			}
		}
		push(&part)
	}
	return nil
}

// eachOnCPU runs w for every item in [0, n) on every core, as bakeGPU.each does on the GPU.
func eachOnCPU(n int, w bakeWork, nMats int) (misses, hits int, mats []bool) {
	const chunk = 256
	if nMats > 0 {
		mats = make([]bool, nMats)
	}
	var (
		next   atomic.Int64
		missed atomic.Int64
		mu     sync.Mutex
		wg     sync.WaitGroup
	)
	chunks := (n + chunk - 1) / chunk
	for range min(runtime.GOMAXPROCS(0), chunks) {
		wg.Go(func() {
			tr := &bakeTracer{}
			samples := make([]bakeSample, w.rays)
			var own []bool
			if nMats > 0 {
				own = make([]bool, nMats)
			}
			for c := next.Add(1) - 1; c < int64(chunks); c = next.Add(1) - 1 {
				m := 0
				for i := int(c) * chunk; i < min(int(c+1)*chunk, n); i++ {
					if w.aim != nil {
						w.aim(i, samples)
						for k := range samples {
							if s := &samples[k]; s.b != nil {
								traceBakeRayCPU(s.b, &s.bakeRay)
							}
						}
					}
					if w.item(i, samples, tr, own) {
						m++
					}
				}
				missed.Add(int64(m))
			}
			mu.Lock()
			defer mu.Unlock()
			for i, used := range own {
				mats[i] = mats[i] || used
			}
		})
	}
	wg.Wait()
	misses = int(missed.Load())
	return misses, n - misses, mats
}
