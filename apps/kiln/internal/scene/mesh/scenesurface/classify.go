package scenesurface

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Surface names the substance a material stands for, which picks the maps Dress gives it.
type Surface string

const (
	Wood Surface = "wood"
	// Metal is a metal whose finish Finish picks.
	Metal    Surface = "metal"
	Polished Surface = "polished"
	Brushed  Surface = "brushed"
	Cast     Surface = "cast"
	Worn     Surface = "worn"
	Stone    Surface = "stone"
	// Marble is polished and veined, Concrete poured with a few pores, Plaster smoothed by a trowel, stucco and adobe too, and Terracotta fired clay without a glaze.
	Marble     Surface = "marble"
	Concrete   Surface = "concrete"
	Plaster    Surface = "plaster"
	Terracotta Surface = "terracotta"
	// Brick and Masonry are walls of bricks and of cut stones, laid in level courses. A piece as small as one of them is plain stone.
	Brick   Surface = "brick"
	Masonry Surface = "masonry"
	// Tiles are the square ones of floors and walls. Roof is clay tiles, Slate and Shingle are flat pieces of stone and of wood, and Thatch is straw, all in courses up the slopes of a roof and plain on its edges and undersides.
	Tiles   Surface = "tiles"
	Roof    Surface = "roof"
	Slate   Surface = "slate"
	Shingle Surface = "shingle"
	Thatch  Surface = "thatch"
	// Bark grows up a trunk and along a branch.
	Bark  Surface = "bark"
	Cloth Surface = "cloth"
	// Twill is woven in slanting ribs, as denim and tweed are, and Knit in rows of stitches.
	Twill  Surface = "twill"
	Knit   Surface = "knit"
	Wicker Surface = "wicker"
	// Velvet has a nap in place of a weave, felt and baize too: even, in broad soft strokes, and pale where the eye grazes it.
	Velvet  Surface = "velvet"
	Leather Surface = "leather"
	Rope    Surface = "rope"
	Foliage Surface = "foliage"
	Grass   Surface = "grass"
	Straw   Surface = "straw"
	Paint   Surface = "paint"
	// PolishedWood is the wood of furniture, instruments and cases, sanded fine under oil or lacquer: a close, quiet grain in one piece, without boards, cracks or sawn ends.
	PolishedWood Surface = "polished-wood"
	// PaintedWood is wood under a coat of paint, through which the grain only just shows.
	PaintedWood Surface = "painted-wood"
	// Glaze is the coloured glass on pottery, which Dress draws over the whole pot: it ran down, drew back from the rim and leaves the foot bare.
	Glaze Surface = "glaze"
	Moss  Surface = "moss"
	Soil  Surface = "soil"
	// Sand is fine grained with soft ripples.
	Sand Surface = "sand"
	// Plain is a material that keeps its flat colour: glass, light, liquid, skin and what a tile would only dirty.
	Plain Surface = "plain"
	// Kept is a material that Options.Only or Skip leaves as it is.
	Kept Surface = "kept"
)

// Surfaces are the surfaces a material can be given, in the order a message lists them.
var Surfaces = []Surface{Wood, PolishedWood, Metal, Polished, Brushed, Cast, Worn, Stone, Marble, Concrete, Plaster, Terracotta, Brick, Masonry, Tiles, Roof, Slate, Shingle, Thatch, Bark, Soil, Sand, Moss, Cloth, Twill, Knit, Wicker, Velvet, Leather, Rope, Foliage, Grass, Straw, Paint, PaintedWood, Glaze, Crystal, Bread, Ember, Sky, Plain}

// surfaceWords are the words of a material's name that tell its surface.
var surfaceWords = map[Surface]string{
	Plain:      "glass glow emissive emitter light lights lamp led neon lens screen water liquid lava flame fire ember embers beacon headlight taillight bulb crystal gem jewel ice skin eye eyes iris pupil teeth tooth hair window windows display visor filament plasma energy hologram mirror reflector decal label glyph rune smoke steam",
	Wood:       "wood wooden timber oak pine walnut mahogany birch cedar teak ebony maple cherry bamboo plank planks board boards beam beams log logs trunk endgrain heartwood sapwood driftwood plywood parquet crate barrel stave staves piling spruce fir larch poplar elm beech hickory rosewood redwood sequoia mdf chipboard joist rafter rafters",
	Wicker:     "wicker rattan basket basketwork",
	Metal:      "metal steel iron brass bronze copper gold golden silver chrome aluminum aluminium titanium tin pewter gunmetal galvanized lead nickel zinc alloy blade chain rivet rivets bolt bolts nail nails hinge hinges hardware rust rusty wrought",
	Stone:      "stone rock granite limestone sandstone slate basalt gravel boulder plinth quartzite flint",
	Marble:     "marble travertine onyx alabaster",
	Concrete:   "concrete cement mortar screed asphalt tarmac",
	Plaster:    "plaster stucco render adobe drywall gypsum whitewash limewash roughcast daub chalk",
	Terracotta: "terracotta clay flowerpot",
	Tiles:      "tile tiles tiled",
	Roof:       "roof roofs roofing pantile pantiles",
	Slate:      "slates",
	Shingle:    "shingle shingles shake shakes",
	Thatch:     "thatch thatched",
	Brick:      "brick bricks brickwork firebrick",
	Masonry:    "masonry ashlar stonework cobble cobblestone cobblestones flagstone flagstones",
	Bark:       "bark stump branch branches",
	Cloth:      "cloth fabric canvas linen silk satin wool cotton burlap hessian jute muslin gauze lace nylon polyester flannel corduroy towel sail sails banner flag curtain cushion pillow blanket carpet rug tarp awning sack mattress upholstery bedding sheet tent",
	Twill:      "denim jeans twill tweed serge gabardine",
	Knit:       "knit knitted knitwear crochet crocheted sweater jumper pullover cardigan beanie mitten mittens",
	Velvet:     "velvet velour velveteen felt baize nap plush fleece chenille",
	Leather:    "leather hide rawhide suede strap straps saddle holster",
	Rope:       "rope ropes twine cord cordage rigging hemp string",
	Foliage:    "leaf leaves foliage bush hedge ivy vine canopy fern shrub",
	Grass:      "grass turf lawn meadow pasture sod",
	Straw:      "straw hay reeds haystack",
	Moss:       "moss lichen",
	Soil:       "dirt mud soil earth ground",
	Sand:       "sand dune dunes",
	Glaze:      "glaze glazed ceramic ceramics porcelain celadon majolica faience raku tenmoku stoneware earthenware",
	Bread:      "bread loaf loaves baguette bun buns pastry croissant croissants biscuit biscuits cookie cookies",
	Paint:      "paint painted plastic rubber enamel lacquer vinyl tire tyre tread resin fiberglass hull acrylic bakelite silicone foam sponge paper cardboard wax candle soap cork snow bone ivory",
}

var wordSurface = invert(surfaceWords)

// coatWords in a name say that paint covers the wood or metal it names too.
var coatWords = map[string]bool{"painted": true, "paint": true, "lacquered": true, "enamelled": true, "enameled": true}

// quarried are the stones walls are built of, and wallWords beside one of them in a name say that it is laid in courses.
var quarried = map[string]bool{"stone": true, "sandstone": true, "limestone": true, "granite": true}

var wallWords = map[string]bool{"wall": true, "walls": true, "floor": true, "paving": true, "pavement": true, "chimney": true}

// invert gives the surface of each word of words.
func invert(words map[Surface]string) map[string]Surface {
	m := map[string]Surface{}
	for s, list := range words {
		for w := range strings.FieldsSeq(list) {
			m[w] = s
		}
	}
	return m
}

// nameWords splits a material's name into its words, in small letters, and takes the s off a word that tells a surface only without it.
func nameWords(name string) []string {
	words := strings.FieldsFunc(strings.ToLower(splitCamel(name)), func(r rune) bool { return !unicode.IsLetter(r) })
	for i, w := range words {
		one := strings.TrimSuffix(w, "s")
		if _, ok := wordSurface[w]; !ok && wordSurface[one] != "" {
			words[i] = one
		}
	}
	return words
}

// workedWords are the words of a metal's name that say how it was worked, and metalWords the metals that are mostly seen in one finish.
var (
	workedWords = map[Surface]string{
		Polished: "polished mirror shiny glossy plated",
		Brushed:  "brushed satin machined milled anodized anodised",
		Cast:     "cast wrought forged hammered blackened",
		Worn:     "worn rust rusty rusted weathered aged old antique tarnished battered scratched corroded galvanized",
	}
	metalWords = map[Surface]string{Polished: "chrome chromed gold golden", Brushed: "stainless", Cast: "iron gunmetal"}

	wordWorked, wordMetal = invert(workedWords), invert(metalWords)
)

// The roughness up to which a metal whose name does not tell its finish is polished, and brushed.
const (
	polishedTo = 0.36
	brushedTo  = 0.55
)

// Finish tells how the metal m is worked: by the last word of its name that says so, else by how rough it is and which metal it is. A dark metal is no brushed one.
func Finish(m *scenemodel.Material) Surface {
	words := nameWords(m.Name)
	last := func(of map[string]Surface) Surface {
		for i := len(words) - 1; i >= 0; i-- {
			if s, ok := of[words[i]]; ok {
				return s
			}
		}
		return ""
	}
	if s := last(wordWorked); s != "" {
		return s
	}
	if m.Roughness <= polishedTo {
		return Polished
	}
	if s := last(wordMetal); s != "" {
		return s
	}
	if _, _, v := hsv(m); m.Roughness <= brushedTo && v > 0.4 {
		return Brushed
	}
	return Cast
}

// Classify tells the surface of m by the last word of its name that names one ("cast_iron" is metal, "wood_stain_red" wood, "painted_steel" paint, "glazed_clay" glaze) and, without one, by its parameters: metallic is metal, a rough one with a sheen velvet, a rough brown wood, a rough grey stone, a rough green foliage and any other opaque colour paint. A transparent, emissive or unlit material is plain whatever its name, except for coal that burns and a sky behind a window.
func Classify(m *scenemodel.Material) Surface {
	if burning(m) {
		return Ember
	}
	if m.AlphaMode == render3d.AlphaOpaque && !m.Unlit && heavenly(m) {
		return Sky
	}
	if grownCrystal(m) {
		return Crystal
	}
	if m.AlphaMode == render3d.AlphaBlend || m.BaseColor.W < 1 || m.Transmission > 0 || m.Unlit || max(m.Emissive.X, m.Emissive.Y, m.Emissive.Z) > 0 {
		return Plain
	}
	words := nameWords(m.Name)
	coated := m.Metallic < 0.6 && slices.ContainsFunc(words, func(w string) bool { return coatWords[w] })
	for i := len(words) - 1; i >= 0; i-- {
		s, ok := wordSurface[words[i]]
		if !ok {
			continue
		}
		if s == Glaze && slices.ContainsFunc(words, func(w string) bool { return wordSurface[w] == Tiles }) {
			return Tiles
		}
		if s != Plain && s != Tiles && s != Roof && m.Metallic < 0.6 && (slices.Contains(words, "glazed") || slices.Contains(words, "glaze")) {
			return Glaze
		}
		if coated && s == Wood {
			return PaintedWood
		}
		if s == Wood && finished(m, words) {
			return PolishedWood
		}
		if coated && s == Metal {
			return Paint
		}
		if c := covering(s, words, m); c != "" {
			return c
		}
		if words[i] == "trunk" && (len(words) == 1 || slices.Contains(words, "tree")) {
			return Bark
		}
		if s == Masonry && slices.Contains(words, "brick") {
			return Brick
		}
		if s == Stone && quarried[words[i]] && slices.ContainsFunc(words, func(w string) bool { return wallWords[w] }) {
			return Masonry
		}
		if s != Metal && s != Plain && m.Metallic >= 0.6 {
			return Metal
		}
		return s
	}
	switch {
	case m.Metallic >= 0.5:
		return Metal
	case m.Roughness >= 0.6 && max(m.Sheen.Color[0], m.Sheen.Color[1], m.Sheen.Color[2]) > 0:
		return Velvet
	case m.Roughness >= 0.6 && brown(m):
		return Wood
	case m.Roughness >= 0.75 && grey(m):
		return Stone
	case m.Roughness >= 0.6 && green(m):
		return Foliage
	}
	return Paint
}

// The words that tell what covers a roof, and the metals of sheets that do.
var (
	roofWords  = words("roof roofs roofing")
	slateWords = words("slate slates asphalt stone")
	shakeWords = words("shingle shingles shake shakes cedar wood wooden")
	sheetWords = words("metal steel iron tin zinc copper lead")
)

// covering is what covers a roof of the material m, whose name has the given words, the last telling one of which means the surface s, or "" where m is no roof. Where the name only says that it is a roof, a red or a brown one has clay tiles and another slates; a smooth one is a sheet of something, as on a car.
func covering(s Surface, name []string, m *scenemodel.Material) Surface {
	has := func(of map[string]bool) bool { return slices.ContainsFunc(name, func(w string) bool { return of[w] }) }
	if m.Metallic >= 0.6 {
		return ""
	}
	if s == Shingle {
		if has(slateWords) {
			return Slate
		}
		return ""
	}
	if s != Roof && (!has(roofWords) || s != Tiles && s != Stone && s != Terracotta && s != Concrete) {
		return ""
	}
	h, sat, _ := hsv(m)
	switch {
	case slices.ContainsFunc(name, func(w string) bool { return wordSurface[w] == Thatch || w == "straw" }):
		return Thatch
	case has(slateWords):
		return Slate
	case has(shakeWords):
		return Shingle
	case has(sheetWords) || m.Roughness < 0.5:
		return Paint
	case sat >= 0.3 && (h <= 45 || h >= 340):
		return Roof
	}
	return Slate
}

// finishWords in the name of a wood say that it is sanded and lacquered.
var finishWords = words("polished varnished lacquered veneer veneered")

// timberWords in the name of a wood say that it is rough timber, whatever its gloss.
var timberWords = words("timber log logs trunk beam beams plank planks board boards endgrain heartwood sapwood driftwood crate barrel stave staves piling cut")

// lacquerTo is the roughness up to which a wood is sanded and sealed, as on furniture. Sawn timber is rougher.
const lacquerTo = 0.6

// finished reports whether the wood m, whose name has the given words, is polished: by its name, its clearcoat or its gloss.
func finished(m *scenemodel.Material, name []string) bool {
	has := func(of map[string]bool) bool { return slices.ContainsFunc(name, func(w string) bool { return of[w] }) }
	return m.Clearcoat > 0 || has(finishWords) || m.Roughness <= lacquerTo && !has(timberWords)
}

// splitCamel puts a space before each capital that follows a small letter.
func splitCamel(s string) string {
	var b strings.Builder
	var prev rune
	for _, r := range s {
		if unicode.IsUpper(r) && unicode.IsLower(prev) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

// hsv returns the sRGB hue in degrees, saturation and value of m's linear base colour.
func hsv(m *scenemodel.Material) (h, s, v float64) {
	r, g, b := toSRGB(float64(m.BaseColor.X)), toSRGB(float64(m.BaseColor.Y)), toSRGB(float64(m.BaseColor.Z))
	v = max(r, g, b)
	d := v - min(r, g, b)
	if d <= 0 || v <= 0 {
		return 0, 0, v
	}
	switch v {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	if h *= 60; h < 0 {
		h += 360
	}
	return h, d / v, v
}

func toSRGB(c float64) float64 {
	c = min(max(c, 0), 1)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func brown(m *scenemodel.Material) bool {
	h, s, v := hsv(m)
	return h >= 14 && h <= 42 && s >= 0.3 && s <= 0.8 && v >= 0.15 && v <= 0.8
}

func green(m *scenemodel.Material) bool {
	h, s, v := hsv(m)
	return h >= 70 && h <= 150 && s >= 0.3 && v >= 0.15 && v <= 0.8
}

func grey(m *scenemodel.Material) bool {
	_, s, v := hsv(m)
	return s <= 0.18 && v >= 0.2 && v <= 0.85
}
