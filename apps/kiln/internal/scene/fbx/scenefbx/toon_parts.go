package scenefbx

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Toon parts, in the order ToonCharacter numbers them.
const (
	ToonCloth = iota
	toonSkin
	ToonFace
	ToonHair
	ToonPartCount
)

var ToonPartNames = [ToonPartCount]string{"cloth", "skin", "face", "hair"}

// IsToonPart reports whether name is one of the parts ToonCharacter makes: cloth, skin, face or hair.
func IsToonPart(name string) bool { return slices.Contains(ToonPartNames[:], name) }

// toonPresets are the looks of the parts. Skin and face shadows are warm, the skin's a pale rose rather than peach, since a generator's albedo is already orange where the skin turns from its light and a peach shadow would deepen it to tan; and the face's darkest band starts past the terminator, so the face is mostly lit and its shadow is a soft blush rather than a grey patch; hair and cloth shadows are cool, as anime colour scripts paint them. Outline colours are filled in from each part's own colour.
//
// Each part has a row of the model's ramp, the same two bands with, on skin and face, a warmer band just short of the terminator where light scattered under the skin reddens it, and a rim tinted as the part is lit: cool on hair and cloth, warm on skin. The hair's outline thins toward the strands' ends, the face's thickens under the chin and vanishes about the eyes and mouth (toonOutlineAlpha), and the skin's carries a mask a later step thins, as the rig's template hands do at the wrist.
var ToonPresets = [ToonPartCount]ToonLook{
	ToonCloth: {
		Toon: ToonBands{Bands: 2, Smoothness: 0.06, Threshold: 0.05, ShadowColor: "#b8a6d0", Rim: 0.15}, Outline: &ToonOutline{Width: 1.5},
		Ramp:     &ToonRamp{Row: ToonCloth, Stops: []ToonRampStop{{At: -1, Color: "#b8a6d0"}, {At: 0.05, Color: "#ffffff"}}},
		RimColor: "#e6ecff",
	},
	toonSkin: {
		Toon: ToonBands{Bands: 2, Smoothness: 0.08, Threshold: 0, ShadowColor: "#e2c4d4", Rim: 0.1}, Outline: &ToonOutline{Width: 1.2},
		Ramp:        &ToonRamp{Row: toonSkin, Stops: []ToonRampStop{{At: -1, Color: "#e2c4d4"}, {At: -0.06, Color: "#f4c6bc"}, {At: 0, Color: "#ffffff"}}},
		RimColor:    "#ffe6dc",
		OutlineMask: &ToonOutlineMask{Max: 1},
	},
	ToonFace: {
		Toon: ToonBands{Bands: 2, Smoothness: 0.1, Threshold: -0.3, ShadowColor: "#f2cbbf", Rim: 0.05}, Outline: &ToonOutline{Width: 0.7},
		Ramp:        &ToonRamp{Row: ToonFace, Stops: []ToonRampStop{{At: -1, Color: "#f2cbbf"}, {At: -0.36, Color: "#f8c8bc"}, {At: -0.3, Color: "#ffffff"}}},
		RimColor:    "#ffe8e0",
		OutlineMask: &ToonOutlineMask{Max: ToonChinOutline},
	},
	ToonHair: {
		Toon: ToonBands{Bands: 2, Smoothness: 0.05, Threshold: 0.05, ShadowColor: "#a9b2dc", Rim: 0.2}, Outline: &ToonOutline{Width: 1.6},
		Ramp:        &ToonRamp{Row: ToonHair, Stops: []ToonRampStop{{At: -1, Color: "#a9b2dc"}, {At: 0.05, Color: "#ffffff"}}},
		RimColor:    "#dcf0ff",
		OutlineMask: &ToonOutlineMask{Max: 1},
	},
}

// Outline mask shapes: the face's outline under the chin is toonChinOutline times its width, fading to its width over the lower toonChinReach of the face below its centre; the hair's thins to toonHairTipOutline of its width over the lowest toonHairTipReach of the hair's height; the face's painted lines darker than toonInkLuma, lashes and brows, draw none, and neither does the face within toonFeatureReach of the painted eyes and mouth, measured in their half sizes, fading in over toonFeatureFade more.
const (
	ToonChinOutline    = 1.4
	toonChinReach      = 0.35
	ToonHairTipOutline = 0.35
	toonHairTipReach   = 0.4
	toonInkLuma        = 0.3
	toonFeatureReach   = 1.4
	toonFeatureFade    = 0.6
)

// toonDebugColors are the flat sRGB colours ToonOptions.Debug paints the parts.
var ToonDebugColors = [ToonPartCount][3]float32{
	ToonCloth: {0.35, 0.55, 0.95},
	toonSkin:  {0.95, 0.65, 0.45},
	ToonFace:  {0.95, 0.3, 0.45},
	ToonHair:  {0.3, 0.85, 0.45},
}

// ToonOptions selects what ToonCharacter does besides splitting the parts.
type ToonOptions struct {
	// Face is the share, 0 to 1, by which the face's normals turn toward those of an ellipsoid around the head, so cel bands cross the face as they cross a ball, without the shadows of the nose, lips and cheeks, and the inverted-hull outline does not trace them.
	Face float32
	// Ring is the strength, 0 to 1, of the hair's angel ring: a cel highlight the toon shader draws as a band across the strands, which rings the crown and slides along the hair as the view and the light move.
	Ring float32
	// Lines is the strength, 0 to 1, of the ink painted into the clothes' base colour texture along creases.
	Lines float32
	// Flat is the share, 0 to 1, by which the base colour texture moves to flat cel colours: the painted lighting divided out, then a few flat colours per region of each part (flattenToonTextures).
	Flat float32
	// FlatKeep names the parts, of cloth, skin, face and hair, whose base colour Flat leaves as painted: a texture projected from concept views carries the design's own highlights and gradients, which delighting would flatten, so a surface that shows them keeps them, while one later steps rebuild from its colours is delit.
	FlatKeep []string
	// Debug paints each part a flat colour instead of its texture, to check the split.
	Debug bool
	// FaceShadow shades the face from a threshold map of the light's angle about the head instead of N·L, so the shadow sweeps across it in one clean line as the light turns (toonFaceShadow).
	FaceShadow bool
}

// ToonPartReport is one part ToonCharacter made.
type ToonPartReport struct {
	Part      string   `json:"part"`
	Material  string   `json:"material"`
	Triangles int      `json:"triangles"`
	Look      ToonLook `json:"look"`
	// Colors are the part's flat cel colours, as #rrggbb.
	Colors []string `json:"colors,omitempty"`
}

// ToonHead is the head ToonCharacter found, in rest world coordinates.
type ToonHead struct {
	Center [3]float32 `json:"center"`
	Radii  [3]float32 `json:"radii"`
	// Facing is the horizontal direction the face looks.
	Facing [3]float32 `json:"facing"`
	ChinY  float32    `json:"chinY"`
	NeckY  float32    `json:"neckY"`
}

// ToonReport is what ToonCharacter did.
type ToonReport struct {
	// Left is the maps the parts could not keep; see sceneuvsets.ToFirst.
	Left  []sceneuvsets.Left `json:"-"`
	Parts []ToonPartReport   `json:"parts"`
	Head  *ToonHead          `json:"head,omitempty"`
	// Materials are the parts a model of several materials drew, one per material, kept whole.
	Materials    []ToonMaterialReport `json:"materials,omitempty"`
	FaceVertices int                  `json:"faceVertices,omitempty"`
	LineTexels   int                  `json:"lineTexels,omitempty"`
	MouthTexels  int                  `json:"mouthTexels,omitempty"`
	// FaceShadow is the size of the face texture laid out for the face shadow map, as WxH, when the face has one.
	FaceShadow string `json:"faceShadow,omitempty"`
}

// toonSrc is one part of b ToonCharacter splits, with its vertices at their rest world placement.
type ToonSrc struct {
	D    *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi   int                  `json:"-" yaml:"-" xml:"-"`
	Wpos []math3d.Vec3        `json:"-" yaml:"-" xml:"-"`
	Wnrm []math3d.Vec3
	// inv takes a world direction back to the part's own space, one per vertex.
	Inv []math3d.Mat4 `json:"-" yaml:"-" xml:"-"`
	// tex is the base colour texture's image as NRGBA, or nil.
	Tex *image.NRGBA `json:"-" yaml:"-" xml:"-"`
	// factor is the base colour factor in sRGB.
	Factor [3]float32 `json:"-" yaml:"-" xml:"-"`
	Tri0   int
}

// toonTri is one triangle of the model.
type ToonTri struct {
	Src      int       `json:"-" yaml:"-" xml:"-"`
	V        [3]uint32 `json:"-" yaml:"-" xml:"-"`
	Centroid math3d.Vec3
	// normal is the triangle's unit geometric normal.
	Normal math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Color  [3]float32  `json:"-" yaml:"-" xml:"-"`
	Area   float32
	Part   uint8
}

// triColor is the sRGB colour of triangle v: the texture at its centroid and at three points between the centroid and its corners, which a triangle straddling two painted areas averages, times the base colour factor.
func (s *ToonSrc) TriColor(uvs []math3d.Vec2, v [3]uint32) [3]float32 {
	if s.Tex == nil || len(uvs) <= int(max(v[0], v[1], v[2])) {
		return s.Factor
	}
	a, b, c := uvs[v[0]], uvs[v[1]], uvs[v[2]]
	ctr := math3d.Vec2{X: (a.X + b.X + c.X) / 3, Y: (a.Y + b.Y + c.Y) / 3}
	var sum [3]float32
	for _, uv := range []math3d.Vec2{ctr, lerp2(ctr, a, 0.6), lerp2(ctr, b, 0.6), lerp2(ctr, c, 0.6)} {
		px := sampleNRGBA(s.Tex, uv)
		for k := range 3 {
			sum[k] += px[k]
		}
	}
	return [3]float32{sum[0] / 4 * s.Factor[0], sum[1] / 4 * s.Factor[1], sum[2] / 4 * s.Factor[2]}
}

func lerp2(a, b math3d.Vec2, t float32) math3d.Vec2 {
	return math3d.Vec2{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
}

// sampleNRGBA is the sRGB colour of img's texel under uv, wrapping.
func sampleNRGBA(img *image.NRGBA, uv math3d.Vec2) [3]float32 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x := int(math.Floor(float64(uv.X-float32(math.Floor(float64(uv.X)))) * float64(w)))
	y := int(math.Floor(float64(uv.Y-float32(math.Floor(float64(uv.Y)))) * float64(h)))
	x, y = min(max(x, 0), w-1), min(max(y, 0), h-1)
	o := y*img.Stride + x*4
	return [3]float32{float32(img.Pix[o]) / 255, float32(img.Pix[o+1]) / 255, float32(img.Pix[o+2]) / 255}
}

func ToNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, src, b.Min, draw.Src)
	return dst
}

func LinearToSRGB3(c math3d.Vec4) [3]float32 {
	f := func(v float32) float32 {
		v = Clamp32(v, 0, 1)
		if v <= 0.0031308 {
			return v * 12.92
		}
		return float32(1.055*math.Pow(float64(v), 1/2.4) - 0.055)
	}
	return [3]float32{f(c.X), f(c.Y), f(c.Z)}
}

func Normalize3(v math3d.Vec3) math3d.Vec3 {
	l := v.Len()
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return v.Scale(1 / l)
}

func Smoothstep32(e0, e1, x float32) float32 {
	if e1 == e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := Clamp32((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

// toonVertexNormals is the unit area-weighted vertex normals of a triangle list.
func ToonVertexNormals(pos []math3d.Vec3, idx []uint32) []math3d.Vec3 {
	n := make([]math3d.Vec3, len(pos))
	for t := 0; t+2 < len(idx); t += 3 {
		a, b, c := pos[idx[t]], pos[idx[t+1]], pos[idx[t+2]]
		fn := b.Sub(a).Cross(c.Sub(a))
		for k := range 3 {
			n[idx[t+k]] = n[idx[t+k]].Add(fn)
		}
	}
	for i := range n {
		n[i] = Normalize3(n[i])
	}
	return n
}

// weldToonVertices numbers the vertices of srcs by rest world position, so vertices a UV seam or a part boundary duplicates share a number.
func WeldToonVertices(srcs []ToonSrc) ([][]int32, int) {
	var box math3d.AABB
	first := true
	for _, s := range srcs {
		for _, p := range s.Wpos {
			if first {
				box, first = math3d.AABB{Min: p, Max: p}, false
				continue
			}
			box.Min, box.Max = box.Min.Min(p), box.Max.Max(p)
		}
	}
	diag := float64(box.Max.Sub(box.Min).Len())
	scale := 1e5 / max(diag, 1e-9)
	type key [3]int64
	ids := map[key]int32{}
	out := make([][]int32, len(srcs))
	for si, s := range srcs {
		out[si] = make([]int32, len(s.Wpos))
		for v, p := range s.Wpos {
			k := key{int64(math.Round(float64(p.X) * scale)), int64(math.Round(float64(p.Y) * scale)), int64(math.Round(float64(p.Z) * scale))}
			id, ok := ids[k]
			if !ok {
				id = int32(len(ids))
				ids[k] = id
			}
			out[si][v] = id
		}
	}
	return out, len(ids)
}

// toonHeadShape is the head of the character: an ellipsoid at center with radii, facing the horizontal direction facing, its chin at chinY and the narrowest part of its neck at neckY.
type ToonHeadShape struct {
	Center, Radii, Facing math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	ChinY, NeckY          float32
}

// roughSkin reports whether an sRGB colour is in the range of skin tones a generator paints: a red-to-yellow hue, some but not much saturation, and not dark.
func RoughSkin(c [3]float32) bool {
	h, s, v := hsv(c)
	return (h <= 50 || h >= 345) && s >= 0.1 && s <= 0.62 && v >= 0.42
}

func hsv(c [3]float32) (h, s, v float32) {
	mx, mn := max(c[0], c[1], c[2]), min(c[0], c[1], c[2])
	v = mx
	if mx <= 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	if d <= 1e-6 {
		return 0, s, v
	}
	switch mx {
	case c[0]:
		h = 60 * float32(math.Mod(float64((c[1]-c[2])/d), 6))
	case c[1]:
		h = 60 * ((c[2]-c[0])/d + 2)
	default:
		h = 60 * ((c[0]-c[1])/d + 4)
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func hsvToRGB(h, s, v float32) [3]float32 {
	c := v * s
	hp := float64(h) / 60
	x := c * float32(1-math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float32
	switch {
	case hp < 1:
		r, g = c, x
	case hp < 2:
		r, g = x, c
	case hp < 3:
		g, b = c, x
	case hp < 4:
		g, b = x, c
	case hp < 5:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	return [3]float32{r + m, g + m, b + m}
}

func colorDist(a, b [3]float32) float32 {
	d0, d1, d2 := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return float32(math.Sqrt(float64(d0*d0 + d1*d1 + d2*d2)))
}

// findToonHead finds the head of an upright character standing on +Y, and returns it with the skin flag of each triangle. Skin is first a rough range of tones; the head is the skin and other surface in the top of the model, the face the skin there, the chin the height at which the face's skin narrows into the neck and the neck where it is narrowest; skin is then the triangles whose colour is near the face's median.
func FindToonHead(tris []ToonTri, box math3d.AABB) (ToonHeadShape, []bool) {
	top, height := box.Max.Y, box.Max.Y-box.Min.Y
	// The skull's vertical axis: the centroid of the top seventh, as -protect head finds it.
	var cx, cz, cw float64
	for i := range tris {
		if c := tris[i].Centroid; c.Y >= top-height/7 {
			w := float64(tris[i].Area)
			cx, cz, cw = cx+float64(c.X)*w, cz+float64(c.Z)*w, cw+w
		}
	}
	axis := math3d.Vec3{X: (box.Min.X + box.Max.X) / 2, Z: (box.Min.Z + box.Max.Z) / 2}
	if cw > 0 {
		axis = math3d.Vec3{X: float32(cx / cw), Z: float32(cz / cw)}
	}
	horiz := func(p math3d.Vec3) float32 {
		dx, dz := p.X-axis.X, p.Z-axis.Z
		return float32(math.Sqrt(float64(dx*dx + dz*dz)))
	}

	rough := make([]bool, len(tris))
	for i := range tris {
		rough[i] = RoughSkin(tris[i].Color)
	}
	// Skin near the axis in the top quarter: face, ears and neck, without the hands of a raised arm.
	bandLo := top - height/4
	reach := height / 9
	inBand := func(i int) bool {
		c := tris[i].Centroid
		return rough[i] && c.Y >= bandLo && horiz(c) <= reach
	}
	// The face looks where the normals of that skin point on the whole: the neck and ears turn every way and cancel, the face does not. Its normals hold better than its centroid's offset from the axis when a fringe covers one cheek.
	var fx, fz float64
	for i := range tris {
		if inBand(i) {
			w := float64(tris[i].Area)
			fx, fz = fx+float64(tris[i].Normal.X)*w, fz+float64(tris[i].Normal.Z)*w
		}
	}
	facing := math3d.Vec3{Z: 1}
	if f := (math3d.Vec3{X: float32(fx), Z: float32(fz)}); f.Len() > 0 {
		facing = Normalize3(f)
	}
	// Widths are measured across the facing.
	right := Normalize3(math3d.Vec3{Y: 1}.Cross(facing))
	nBins := 60
	binH := (top - bandLo) / float32(nBins)
	minX, maxX := make([]float32, nBins), make([]float32, nBins)
	area := make([]float32, nBins)
	for i := range minX {
		minX[i], maxX[i] = float32(math.Inf(1)), float32(math.Inf(-1))
	}
	for i := range tris {
		if !inBand(i) {
			continue
		}
		c := tris[i].Centroid
		bin := min(int((c.Y-bandLo)/binH), nBins-1)
		lat := c.Sub(axis).Dot(right)
		minX[bin], maxX[bin] = min(minX[bin], lat), max(maxX[bin], lat)
		area[bin] += tris[i].Area
	}
	width := func(i int) float32 {
		if area[i] <= 0 {
			return 0
		}
		return maxX[i] - minX[i]
	}
	// The widest skin bin is the face; below it the width falls to the chin and the neck, and rises again at the shoulders.
	widest := -1
	for i := nBins - 1; i >= 0; i-- {
		if widest < 0 || width(i) > width(widest) {
			widest = i
		}
	}
	shape := ToonHeadShape{Facing: facing}
	faceW := float32(0)
	if widest >= 0 {
		faceW = width(widest)
	}
	chin, neck := -1, -1
	if widest > 0 && faceW > 0 {
		for i := widest - 1; i >= 0; i-- {
			w := width(i)
			if chin < 0 && w > 0 && w < 0.55*faceW {
				chin = i
			}
			if chin >= 0 {
				// The neck is within a short reach of the chin; below it, a neckline opening onto the chest narrows the skin further.
				if float32(chin-i)*binH > height/40 {
					break
				}
				if neck < 0 || (w > 0 && w <= width(neck)) {
					neck = i
				}
				if neck >= 0 && w > 1.35*width(neck) {
					break
				}
			}
		}
	}
	if chin < 0 || neck < 0 || faceW <= 0 {
		// No face to measure: an anime head is about a sixth of the height.
		shape.ChinY = top - height/6.5
		shape.NeckY = shape.ChinY - height/40
		faceW = height / 10
	} else {
		shape.ChinY = bandLo + (float32(chin)+0.5)*binH
		shape.NeckY = bandLo + (float32(neck)+0.5)*binH
	}
	// The face's top: the highest skin in reach above the chin.
	faceTop := shape.ChinY
	for i := range tris {
		c := tris[i].Centroid
		if rough[i] && c.Y > faceTop && horiz(c) <= reach {
			faceTop = c.Y
		}
	}
	rx := max(faceW/2, height/40)
	ry := max((faceTop-shape.ChinY)/2, rx)
	shape.Center = math3d.Vec3{X: axis.X, Y: (faceTop + shape.ChinY) / 2, Z: axis.Z}
	shape.Radii = math3d.Vec3{X: rx, Y: ry, Z: rx}

	// Skin: the rough tones near the colour of the cheeks, the lower front of the face that neither hair nor painted features cover, and about as saturated, which takes out a blonde or ginger hair whose hue is in the rough range and an orange accessory.
	var ref [3]float64
	var refW float64
	for i := range tris {
		c := tris[i].Centroid
		if rough[i] && c.Y > shape.ChinY && c.Y < shape.Center.Y && c.Sub(shape.Center).Dot(facing) > 0.5*rx {
			w := float64(tris[i].Area)
			for k := range 3 {
				ref[k] += float64(tris[i].Color[k]) * w
			}
			refW += w
		}
	}
	skin := rough
	if refW > 0 {
		rc := [3]float32{float32(ref[0] / refW), float32(ref[1] / refW), float32(ref[2] / refW)}
		_, rs, _ := hsv(rc)
		skin = make([]bool, len(tris))
		for i := range tris {
			_, ts, _ := hsv(tris[i].Color)
			skin[i] = rough[i] && colorDist(tris[i].Color, rc) < 0.35 && ts <= rs+0.25
		}
	}
	return shape, skin
}

// classifyToonParts sets each triangle's part. Above the neck, skin near the head is face, and the other surface splits by connected regions: a small region mostly bordered by face, such as an eye, a brow or a mouth painted on, is face, a region neither of the hair's colour nor reaching the crown is an accessory and cloth, and the rest is hair. Hair then grows down over connected surface of its colour, for hair longer than the neck, and the rest is skin or cloth.
func ClassifyToonParts(tris []ToonTri, skin []bool, head ToonHeadShape, box math3d.AABB, nWeld int, triWeld func(int) [3]int32) {
	height := box.Max.Y - box.Min.Y
	nearHead := func(p math3d.Vec3) bool {
		dx, dz := p.X-head.Center.X, p.Z-head.Center.Z
		return dx*dx+dz*dz <= (2.2*head.Radii.X)*(2.2*head.Radii.X)
	}
	// Triangles by welded vertex, for adjacency.
	start := make([]int32, nWeld+1)
	for t := range tris {
		for _, w := range triWeld(t) {
			start[w+1]++
		}
	}
	for i := range nWeld {
		start[i+1] += start[i]
	}
	fill := slices.Clone(start[:nWeld])
	adj := make([]int32, start[nWeld])
	for t := range tris {
		for _, w := range triWeld(t) {
			adj[fill[w]] = int32(t)
			fill[w]++
		}
	}
	neighbours := func(t int, fn func(int)) {
		for _, w := range triWeld(t) {
			for _, n := range adj[start[w]:start[w+1]] {
				if int(n) != t {
					fn(int(n))
				}
			}
		}
	}

	inHead := make([]bool, len(tris))
	for t := range tris {
		c := tris[t].Centroid
		inHead[t] = c.Y > head.NeckY && nearHead(c)
		switch {
		case skin[t] && inHead[t]:
			tris[t].Part = ToonFace
		case skin[t]:
			tris[t].Part = toonSkin
		default:
			tris[t].Part = ToonCloth
		}
	}
	// Regions of the non-skin surface above the neck.
	comp := make([]int32, len(tris))
	for i := range comp {
		comp[i] = -1
	}
	type region struct {
		tris            []int
		faceBorder, all int
		front           float32
	}
	var regions []region
	var headOther int
	for t := range tris {
		if !inHead[t] || skin[t] || comp[t] >= 0 {
			continue
		}
		id := int32(len(regions))
		r := region{}
		stack := []int{t}
		comp[t] = id
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			r.tris = append(r.tris, cur)
			neighbours(cur, func(n int) {
				switch {
				case inHead[n] && !skin[n]:
					if comp[n] < 0 {
						comp[n] = id
						stack = append(stack, n)
					}
				default:
					r.all++
					if tris[n].Part == ToonFace {
						r.faceBorder++
					}
				}
			})
		}
		var fw float32
		for _, rt := range r.tris {
			c := tris[rt].Centroid
			r.front += c.Sub(head.Center).Dot(head.Facing) * tris[rt].Area
			fw += tris[rt].Area
		}
		if fw > 0 {
			r.front /= fw
		}
		headOther += len(r.tris)
		regions = append(regions, r)
	}
	// The hair is the largest region and those of its colour or reaching the top of the head; another region, such as a clip, a ribbon or a brooch at the collar, is an accessory, drawn as cloth.
	largest := -1
	for i, r := range regions {
		if largest < 0 || len(r.tris) > len(regions[largest].tris) {
			largest = i
		}
	}
	var hairRef [3]float32
	if largest >= 0 {
		hairRef = regionColor(tris, regions[largest].tris)
	}
	crown := box.Max.Y - height/14
	for i, r := range regions {
		part := uint8(ToonHair)
		switch {
		case len(r.tris)*8 < headOther && r.all > 0 && float32(r.faceBorder) >= 0.6*float32(r.all) && r.front > 0:
			part = ToonFace
		case i != largest && colorDist(regionColor(tris, r.tris), hairRef) > 0.2 && !slices.ContainsFunc(r.tris, func(t int) bool { return tris[t].Centroid.Y >= crown }):
			part = ToonCloth
		}
		for _, t := range r.tris {
			tris[t].Part = part
		}
	}
	markPaintedFeatures(tris, head)
	// Hair below the neck: connected surface of the hair's colour, down to the waist.
	hairMean := MeanPartColor(tris, ToonHair)
	var queue []int
	for t := range tris {
		if tris[t].Part == ToonHair {
			queue = append(queue, t)
		}
	}
	waist := box.Max.Y - 0.55*height
	for len(queue) > 0 {
		cur := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		neighbours(cur, func(n int) {
			tr := &tris[n]
			if tr.Part != ToonCloth || tr.Centroid.Y < waist || colorDist(tr.Color, hairMean) > 0.12 {
				return
			}
			tr.Part = ToonHair
			queue = append(queue, n)
		})
	}
	// Skin regions below the head that are as a whole much more saturated than the face are an accessory, such as an orange brooch or button: its shaded side passes the per-triangle test, but its mean stays orange, while arms and legs, shaded as they are, stay near the face's saturation.
	faceRef := MeanPartColor(tris, ToonFace)
	_, faceSat, _ := hsv(faceRef)
	seen := make([]bool, len(tris))
	for t := range tris {
		if tris[t].Part != toonSkin || seen[t] {
			continue
		}
		region := []int{t}
		seen[t] = true
		for i := 0; i < len(region); i++ {
			neighbours(region[i], func(n int) {
				if !seen[n] && tris[n].Part == toonSkin {
					seen[n] = true
					region = append(region, n)
				}
			})
		}
		rc := regionColor(tris, region)
		_, rs, _ := hsv(rc)
		if rs > faceSat+0.1 {
			for _, r := range region {
				tris[r].Part = ToonCloth
			}
		}
	}
}

// markPaintedFeatures turns to face the hair triangles that lie on the face's own surface: eyes, brows and lashes a generator paints onto the face, which touch the hair at their corners and so join its region. The face's surface is mapped on a grid across the front of the head as the depth, along the facing, of its skin, filled in over the holes the features leave; a triangle in the eye and brow band that lies on that surface, rather than in front of it as a fringe does or behind it as the back of the hair does, and inside the face, with skin on both sides of it and below, is a feature.
func markPaintedFeatures(tris []ToonTri, head ToonHeadShape) {
	const cells = 24
	rx, ry := head.Radii.X, head.Radii.Y
	right := Normalize3(math3d.Vec3{Y: 1}.Cross(head.Facing))
	lo, hi := head.ChinY, head.Center.Y+0.45*ry
	if hi <= lo || rx <= 0 {
		return
	}
	cellOf := func(c math3d.Vec3) (int, int, float32, bool) {
		d := c.Sub(head.Center)
		lat := d.Dot(right)
		x := int((lat/(1.2*rx) + 1) / 2 * cells)
		y := int((c.Y - lo) / (hi - lo) * cells)
		if x < 0 || x >= cells || y < 0 || y >= cells {
			return 0, 0, 0, false
		}
		return x, y, d.Dot(head.Facing), true
	}
	depth := make([]float32, cells*cells)
	has := make([]bool, cells*cells)
	for i := range tris {
		if tris[i].Part != ToonFace {
			continue
		}
		x, y, dp, ok := cellOf(tris[i].Centroid)
		if !ok || dp <= 0 {
			continue
		}
		if k := y*cells + x; !has[k] || dp > depth[k] {
			depth[k], has[k] = dp, true
		}
	}
	// A feature lies inside the face: skin on either side of it across the face and below it, which the hair at the sides of the face does not have.
	inside := make([]bool, cells*cells)
	for y := range cells {
		for x := range cells {
			left, right, below := false, false, false
			for i := range x {
				left = left || has[y*cells+i]
			}
			for i := x + 1; i < cells; i++ {
				right = right || has[y*cells+i]
			}
			for j := range y {
				below = below || has[j*cells+x]
			}
			inside[y*cells+x] = left && right && below
		}
	}
	// Fill the holes: a cell takes the mean of its known neighbours, a ring at a time, which spans a painted eye a quarter of the face wide.
	for range 5 {
		next, nextHas := slices.Clone(depth), slices.Clone(has)
		for y := range cells {
			for x := range cells {
				if has[y*cells+x] {
					continue
				}
				var sum float32
				n := 0
				for _, o := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := x+o[0], y+o[1]
					if nx >= 0 && nx < cells && ny >= 0 && ny < cells && has[ny*cells+nx] {
						sum += depth[ny*cells+nx]
						n++
					}
				}
				if n >= 2 {
					next[y*cells+x], nextHas[y*cells+x] = sum/float32(n), true
				}
			}
		}
		depth, has = next, nextHas
	}
	for i := range tris {
		if tris[i].Part != ToonHair {
			continue
		}
		c := tris[i].Centroid
		if math.Abs(float64(c.Sub(head.Center).Dot(right))) > float64(rx) {
			continue
		}
		x, y, dp, ok := cellOf(c)
		if !ok || !has[y*cells+x] || !inside[y*cells+x] {
			continue
		}
		if s := depth[y*cells+x]; dp >= s-0.2*rx && dp <= s+0.05*rx {
			tris[i].Part = ToonFace
		}
	}
}

// regionColor is the area-weighted mean sRGB colour of the triangles ts.
func regionColor(tris []ToonTri, ts []int) [3]float32 {
	var sum [3]float64
	var w float64
	for _, t := range ts {
		a := float64(tris[t].Area)
		for c := range 3 {
			sum[c] += float64(tris[t].Color[c]) * a
		}
		w += a
	}
	if w <= 0 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	return [3]float32{float32(sum[0] / w), float32(sum[1] / w), float32(sum[2] / w)}
}

// meanPartColor is the area-weighted mean sRGB colour of the triangles of part k.
func MeanPartColor(tris []ToonTri, k uint8) [3]float32 {
	var sum [3]float64
	var w float64
	for i := range tris {
		if tris[i].Part != k {
			continue
		}
		a := float64(tris[i].Area)
		for c := range 3 {
			sum[c] += float64(tris[i].Color[c]) * a
		}
		w += a
	}
	if w <= 0 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	return [3]float32{float32(sum[0] / w), float32(sum[1] / w), float32(sum[2] / w)}
}

// outlineColor is the ink of a part of colour c: its hue, deeper and darker, as anime outlines are coloured lines rather than black.
func OutlineColor(c [3]float32) string {
	h, s, v := hsv(c)
	rgb := hsvToRGB(h, Clamp32(s*1.4+0.15, 0, 0.85), Clamp32(v*0.42, 0.12, 0.45))
	return fmt.Sprintf("#%02x%02x%02x", byte(rgb[0]*255+0.5), byte(rgb[1]*255+0.5), byte(rgb[2]*255+0.5))
}

// faceNormal turns n, the normal at p, toward the head ellipsoid's normal there by share, fading out over the chin into the neck so the shading under the jaw and the neck below it stays the mesh's own.
func (h ToonHeadShape) FaceNormal(p, n math3d.Vec3, share float32) math3d.Vec3 {
	d := p.Sub(h.Center)
	e := Normalize3(math3d.Vec3{X: d.X / (h.Radii.X * h.Radii.X), Y: d.Y / (h.Radii.Y * h.Radii.Y), Z: d.Z / (h.Radii.Z * h.Radii.Z)})
	w := share * Smoothstep32(h.NeckY, h.ChinY+0.35*(h.Center.Y-h.ChinY), p.Y)
	return Normalize3(n.Scale(1 - w).Add(e.Scale(w)))
}

// Angel ring shape: the strand highlight's size and edge softness, in NSGo Game's toon specular terms, and how far the hair's own colour is lifted toward white to colour it.
const (
	ringSize       = 0.06
	ringSmoothness = 0.03
	ringLift       = 0.75
)

// hairRing returns t with the angel ring of hair of mean sRGB colour hairMean at strength: a strand highlight, which the toon shader draws as a band across strands running along the part's local Y axis, so on upright hair it rings the crown. Its colour is the hair's own lifted toward white, so it reads as a sheen on that hair rather than a white stripe.
func HairRing(t ToonBands, hairMean [3]float32, strength float32) ToonBands {
	var c [3]float32
	for i := range 3 {
		c[i] = SrgbToLinear32(1-(1-hairMean[i])*(1-ringLift)) * strength
	}
	t.Specular = SrgbHex(c[0], c[1], c[2])
	t.SpecularSize, t.SpecularSmoothness, t.SpecularStrands = ringSize, ringSmoothness, true
	return t
}

// toonLuma is the luma of an sRGB colour.
func toonLuma(c [3]float32) float32 {
	return 0.299*c[0] + 0.587*c[1] + 0.114*c[2]
}

// paintToonTriangle paints the texels of dst under triangle tr's UV footprint, widened by a texel so neighbouring charts leave no unpainted seam, with fn of the texel's rest world position and normal and its original colour.
func paintToonTriangle(s *ToonSrc, tr *ToonTri, dst *image.NRGBA, fn func(p, n math3d.Vec3, c [3]float32) ([3]float32, bool)) int {
	return PaintToonTriangleBary(s, tr, dst, func(b [3]float32, c [3]float32) ([3]float32, bool) {
		p := s.Wpos[tr.V[0]].Scale(b[0]).Add(s.Wpos[tr.V[1]].Scale(b[1])).Add(s.Wpos[tr.V[2]].Scale(b[2]))
		n := Normalize3(s.Wnrm[tr.V[0]].Scale(b[0]).Add(s.Wnrm[tr.V[1]].Scale(b[1])).Add(s.Wnrm[tr.V[2]].Scale(b[2])))
		return fn(p, n, c)
	})
}

// paintToonTriangleBary rasterizes triangle tr in s's texture space and sets each texel of dst it covers to fn of the texel's barycentric coordinates and its colour in s.tex, returning how many it changed.
func PaintToonTriangleBary(s *ToonSrc, tr *ToonTri, dst *image.NRGBA, fn func(b [3]float32, c [3]float32) ([3]float32, bool)) int {
	uvs := s.D.Parts[s.Pi].Mesh.UVs
	if len(uvs) <= int(max(tr.V[0], tr.V[1], tr.V[2])) {
		return 0
	}
	changed := 0
	InternalRasterUVTriangle([3]math3d.Vec2{uvs[tr.V[0]], uvs[tr.V[1]], uvs[tr.V[2]]}, s.Tex.Rect.Dx(), s.Tex.Rect.Dy(), func(tx, ty int, bary [3]float32) {
		o := ty*s.Tex.Stride + tx*4
		c := [3]float32{float32(s.Tex.Pix[o]) / 255, float32(s.Tex.Pix[o+1]) / 255, float32(s.Tex.Pix[o+2]) / 255}
		nc, ok := fn(bary, c)
		if !ok {
			return
		}
		for k := range 3 {
			dst.Pix[o+k] = byte(Clamp32(nc[k], 0, 1)*255 + 0.5)
		}
		changed++
	})
	return changed
}

// rasterUVTriangle calls fn with every texel of an iw x ih image that the triangle of texture coordinates uv covers, widened by three quarters of a texel so neighbouring charts leave no unpainted seam, and the texel's barycentric coordinates, clamped into the triangle. A triangle off the unit square is drawn where it wraps to.
func InternalRasterUVTriangle(uv [3]math3d.Vec2, iw, ih int, fn func(tx, ty int, bary [3]float32)) {
	w, h := float32(iw), float32(ih)
	var px, py [3]float32
	for k := range 3 {
		px[k], py[k] = uv[k].X*w, uv[k].Y*h
	}
	ox := float32(math.Floor(float64(min(px[0], px[1], px[2]) / w)))
	oy := float32(math.Floor(float64(min(py[0], py[1], py[2]) / h)))
	for k := range 3 {
		px[k] -= ox * w
		py[k] -= oy * h
	}
	area := (px[1]-px[0])*(py[2]-py[0]) - (px[2]-px[0])*(py[1]-py[0])
	if math.Abs(float64(area)) < 1e-9 {
		return
	}
	x0, x1 := int(math.Floor(float64(min(px[0], px[1], px[2])-1))), int(math.Ceil(float64(max(px[0], px[1], px[2])+1)))
	y0, y1 := int(math.Floor(float64(min(py[0], py[1], py[2])-1))), int(math.Ceil(float64(max(py[0], py[1], py[2])+1)))
	// The signed distance in texels from each edge, positive inside.
	edgeLen := [3]float32{}
	for k := range 3 {
		a, b := (k+1)%3, (k+2)%3
		edgeLen[k] = float32(math.Hypot(float64(px[b]-px[a]), float64(py[b]-py[a])))
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			cx, cy := float32(x)+0.5, float32(y)+0.5
			var bary [3]float32
			inside := true
			for k := range 3 {
				a, b := (k+1)%3, (k+2)%3
				e := (px[b]-px[a])*(cy-py[a]) - (py[b]-py[a])*(cx-px[a])
				bary[k] = e / area
				if edgeLen[k] > 0 && bary[k]*float32(math.Abs(float64(area)))/edgeLen[k] < -0.75 {
					inside = false
				}
			}
			if !inside {
				continue
			}
			for k := range 3 {
				bary[k] = max(bary[k], 0)
			}
			sum := bary[0] + bary[1] + bary[2]
			if sum <= 0 {
				continue
			}
			fn(((x%iw)+iw)%iw, ((y%ih)+ih)%ih, [3]float32{bary[0] / sum, bary[1] / sum, bary[2] / sum})
		}
	}
}

// creaseInkStart and creaseInkFull are the groove depths, as a share of creaseField's radius, at which ink begins and reaches full strength, on the clothes and, as mouthInkStart and mouthInkFull, at the mouth.
const (
	CreaseInkStart = 0.06
	CreaseInkFull  = 0.16
	MouthInkStart  = 0.06
	MouthInkFull   = 0.2
)

// creaseField is the depth of the groove at each welded vertex: how far the surface around it, smoothed over a radius of a 150th of the model's height, lies in front of it along its normal, as a share of that radius; folds and hems score high, open surface near zero, ridges below zero. The smoothing is repeated averaging over neighbours, as many rounds as spread it over the radius at the mesh's edge length, so the field measures folds of one size on a dense mesh and a coarse one alike.
func CreaseField(srcs []ToonSrc, tris []ToonTri, weld [][]int32, nWeld int, triWeld func(int) [3]int32, height float32) []float32 {
	pos := make([]math3d.Vec3, nWeld)
	nrm := make([]math3d.Vec3, nWeld)
	for si, s := range srcs {
		for v, w := range weld[si] {
			pos[w] = s.Wpos[v]
			nrm[w] = nrm[w].Add(s.Wnrm[v])
		}
	}
	type edge struct{ a, b int32 }
	seen := map[edge]bool{}
	nbr := make([][]int32, nWeld)
	var edgeSum float64
	for t := range tris {
		w := triWeld(t)
		for k := range 3 {
			a, b := w[k], w[(k+1)%3]
			if a == b {
				continue
			}
			e := edge{min(a, b), max(a, b)}
			if seen[e] {
				continue
			}
			seen[e] = true
			nbr[a] = append(nbr[a], b)
			nbr[b] = append(nbr[b], a)
			edgeSum += float64(pos[a].Sub(pos[b]).Len())
		}
	}
	field := make([]float32, nWeld)
	if len(seen) == 0 || height <= 0 {
		return field
	}
	radius := height / 150
	meanEdge := float32(edgeSum / float64(len(seen)))
	rounds := 2
	if meanEdge > 0 {
		rounds = int(min(max(math.Round(float64(2*radius*radius/(meanEdge*meanEdge))), 2), 80))
	}
	smooth := slices.Clone(pos)
	next := make([]math3d.Vec3, nWeld)
	for range rounds {
		for v := range nWeld {
			if len(nbr[v]) == 0 {
				next[v] = smooth[v]
				continue
			}
			var sum math3d.Vec3
			for _, u := range nbr[v] {
				sum = sum.Add(smooth[u])
			}
			next[v] = smooth[v].Scale(0.5).Add(sum.Scale(0.5 / float32(len(nbr[v]))))
		}
		smooth, next = next, smooth
	}
	for v := range nWeld {
		field[v] = smooth[v].Sub(pos[v]).Dot(Normalize3(nrm[v])) / radius
	}
	return field
}

// toonSubPart is the triangles of p whose triPart entry is k, as a part of their own with the vertices they use renumbered in first-use order, their skin influences and vertex colours following them; normals, when not nil, replaces the normals of the vertices it has an entry for, and alpha, when not nil, the vertex colours' alpha, the vertices without colours taking white. It reports false when no triangle is k.
func ToonSubPart(p *scenemodel.Part, triPart []int, k int, normals []math3d.Vec3, useNormals bool, alpha []float32) (scenemodel.Part, bool) {
	m := p.Mesh
	n := len(m.Positions)
	remap := make([]int32, n)
	for i := range remap {
		remap[i] = -1
	}
	var out render3d.Mesh
	var vc []math3d.Vec4
	var sk *scenemodel.PartSkin
	if p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n {
		sk = &scenemodel.PartSkin{}
	}
	any := false
	for t, tp := range triPart {
		if tp != k {
			continue
		}
		any = true
		for c := range 3 {
			src := m.Indices[3*t+c]
			if remap[src] < 0 {
				remap[src] = int32(len(out.Positions))
				out.Positions = append(out.Positions, m.Positions[src])
				if len(m.Normals) == n {
					nn := m.Normals[src]
					if useNormals && normals != nil && normals[src] != (math3d.Vec3{}) {
						nn = normals[src]
					}
					out.Normals = append(out.Normals, nn)
				}
				if len(m.UVs) == n {
					out.UVs = append(out.UVs, m.UVs[src])
				}
				if len(m.UV2s) == n {
					out.UV2s = append(out.UV2s, m.UV2s[src])
				}
				if len(m.Tangents) == n {
					out.Tangents = append(out.Tangents, m.Tangents[src])
				}
				if len(m.Colors) == n {
					out.Colors = append(out.Colors, m.Colors[src])
				}
				if len(m.LinearColors) == n {
					out.LinearColors = append(out.LinearColors, m.LinearColors[src])
				}
				switch {
				case len(alpha) == n:
					c := math3d.Vec4{X: 1, Y: 1, Z: 1}
					if len(p.VertexColors) == n {
						c = p.VertexColors[src]
					}
					c.W = alpha[src]
					vc = append(vc, c)
				case len(p.VertexColors) == n:
					vc = append(vc, p.VertexColors[src])
				}
				if sk != nil {
					sk.Joints = append(sk.Joints, p.Skin.Joints[src])
					sk.Weights = append(sk.Weights, p.Skin.Weights[src])
				}
			}
			out.Indices = append(out.Indices, uint32(remap[src]))
		}
	}
	if !any {
		return scenemodel.Part{}, false
	}
	// A fresh part: the source's resource keys name its whole mesh and its material, which this part no longer is.
	return scenemodel.Part{Mesh: out, VertexColors: vc, Material: p.Material, Lightmap: p.Lightmap, Skin: sk}, true
}

// toonFeature is a painted eye or mouth seen from the front: its centre and half sizes in world X and Y.
type ToonFeature struct {
	Cx, Cy, Hw, Hh float32 `json:"-" yaml:"-" xml:"-"`
}

// outlineShare is the share of its outline a face point p facing along n keeps near the features: none within toonFeatureReach of one, in its half sizes, on the front of the face, all of it toonFeatureFade further out. The hull of the eyes' and mouth's folds would otherwise draw lines across the face wherever they turn from the view.
func outlineShare(features []ToonFeature, facing, p, n math3d.Vec3) float32 {
	if n.Dot(facing) <= 0 {
		return 1
	}
	share := float32(1)
	for _, f := range features {
		if f.Hw <= 0 || f.Hh <= 0 {
			continue
		}
		dx, dy := (p.X-f.Cx)/f.Hw, (p.Y-f.Cy)/f.Hh
		r := float32(math.Sqrt(float64(dx*dx + dy*dy)))
		share = min(share, Smoothstep32(toonFeatureReach, toonFeatureReach+toonFeatureFade, r))
	}
	return share
}

// toonOutlineAlpha is, for the parts whose look has an outline mask, each source vertex's outline width as that mask's vertex alpha (ToonOutlineMask), by part and source: the hair's thins toward its lowest ends, the face's widens under the chin and has none about the painted eyes and mouth (outlineShare of features), a vertex of the face's painted ink, a lash or a brow, has none, and the skin's is whole. A vertex no triangle of the part uses keeps 1.
func ToonOutlineAlpha(srcs []ToonSrc, tris []ToonTri, head ToonHeadShape, features []ToonFeature) [ToonPartCount][][]float32 {
	var out [ToonPartCount][][]float32
	hairTop, hairLow := float32(math.Inf(-1)), float32(math.Inf(1))
	for t := range tris {
		if tris[t].Part != ToonHair {
			continue
		}
		for _, v := range tris[t].V {
			y := srcs[tris[t].Src].Wpos[v].Y
			hairTop, hairLow = max(hairTop, y), min(hairLow, y)
		}
	}
	for _, k := range []uint8{toonSkin, ToonFace, ToonHair} {
		m := ToonPresets[k].OutlineMask
		if m == nil || m.Max <= 0 {
			continue
		}
		out[k] = make([][]float32, len(srcs))
		for si := range srcs {
			a := make([]float32, len(srcs[si].Wpos))
			for i := range a {
				a[i] = 1
			}
			out[k][si] = a
		}
		for t := range tris {
			tr := &tris[t]
			if tr.Part != k {
				continue
			}
			s := &srcs[tr.Src]
			for _, v := range tr.V {
				y := s.Wpos[v].Y
				w := float32(1)
				switch k {
				case ToonHair:
					tip := float32(0)
					if hairTop > hairLow {
						tip = Smoothstep32(1-toonHairTipReach, 1, (hairTop-y)/(hairTop-hairLow))
					}
					w = 1 - (1-ToonHairTipOutline)*tip
				case ToonFace:
					w = 1 + (ToonChinOutline-1)*(1-Smoothstep32(head.ChinY, head.ChinY+toonChinReach*(head.Center.Y-head.ChinY), y))
					if len(features) > 0 {
						w *= outlineShare(features, head.Facing, s.Wpos[v], s.Wnrm[v])
					}
				}
				a := w / m.Max
				if k == ToonFace && toonLuma(tr.Color) < toonInkLuma {
					a = 0
				}
				// A vertex shared with ink keeps none; otherwise every triangle gives it the same.
				if out[k][tr.Src][v] != 0 {
					out[k][tr.Src][v] = a
				}
			}
		}
	}
	return out
}
