package scenesurface

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
)

// solidWords name what is one stuff all through where Classify takes it for paint, and rustless the metals that do not rust.
var (
	solidWords = words("plastic rubber vinyl tire tyre tread resin fiberglass hull")
	rustless   = words("brass bronze copper gold golden silver chrome chromed aluminum aluminium titanium tin pewter nickel zinc lead stainless galvanized gunmetal")
)

// sliceWords in the name of a wood say that it is the face of a log that was sawn through.
var sliceWords = words("cut endgrain rings heartwood sapwood slice")

func words(list string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(list) {
		m[w] = true
	}
	return m
}

// body tells what wear brings out on the pieces of k that are drawn with the surface s, or with maps of their own for "", and whether that rusts.
func (k *skin) body(s Surface) (scenelook.Body, bool) {
	if s == "" {
		s = k.surface
	}
	names := nameWords(k.name)
	has := func(of map[string]bool) bool { return slices.ContainsFunc(names, func(w string) bool { return of[w] }) }
	switch s {
	case Wood, planks, Shingle, Bark, logEnd, sawnEnd, soundEnd, boardsEnd:
		return scenelook.Wood, false
	case PolishedWood:
		return scenelook.PolishedWood, false
	case PaintedWood:
		return scenelook.PaintedWood, false
	case Paint:
		if has(solidWords) {
			return scenelook.Plastic, false
		}
		return scenelook.PaintedMetal, !has(rustless)
	case Glaze:
		return scenelook.Plastic, false
	case Stone, Brick, Masonry, Marble, Concrete, Plaster, Terracotta, Tiles, Roof, Slate:
		return scenelook.Stone, false
	case Leather:
		return scenelook.Leather, false
	case Cloth, Twill, Knit:
		return scenelook.Cloth, false
	case Velvet:
		return scenelook.Velvet, false
	case Polished, Brushed, Cast, Worn:
		lo, hi := min(k.mean[0], k.mean[1], k.mean[2]), max(k.mean[0], k.mean[1], k.mean[2])
		// A coloured metal is brass, bronze or copper whatever it is called.
		rusts := !has(rustless) && hi-lo < 0.35*hi
		dark := hi < 0.12 || hi < 0.25 && (s == Cast || s == Worn)
		if dark {
			return scenelook.DarkMetal, rusts
		}
		return scenelook.BareMetal, rusts
	}
	return scenelook.Growth, false
}
