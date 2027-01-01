package glassvolume

import "strings"

// Kind is how a transparent material looks that only its name describes.
type Kind struct{ IOR, Roughness float64 }

var kinds = map[string]float64{
	"glass": 1.5, "plexiglass": 1.49, "plexiglas": 1.49,
	"crystal": 1.55, "quartz": 1.55, "gem": 1.7, "gemstone": 1.7, "jewel": 1.7,
	"diamond": 2.42, "ruby": 1.77, "sapphire": 1.77, "emerald": 1.58, "aquamarine": 1.58, "amethyst": 1.55, "citrine": 1.55, "topaz": 1.62, "garnet": 1.75, "peridot": 1.67,
}

// looks are the words that say how a thing looks, not what it is.
var looks = map[string]bool{}

func init() {
	for _, w := range strings.Fields("red orange amber yellow green lime olive teal cyan blue navy indigo violet purple pink magenta brown black white grey gray gold golden silver clear tinted colored coloured dark light deep pale bright thick thin smoked smoky frosted polished main inner outer") {
		looks[w] = true
	}
}

// Named is the kind of the material called name when that is a glass or a gem, such as glass, green_glass, glass_dark or ruby-2. What a name only says is there beside another thing, as in glass_frame, is that thing's.
func Named(name string) (Kind, bool) {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r < 'a' || r > 'z' })
	frosted := false
	for i := len(words) - 1; i >= 0; i-- {
		frosted = frosted || words[i] == "frosted"
		if ior, ok := kinds[words[i]]; ok {
			for _, w := range words[:i] {
				frosted = frosted || w == "frosted"
			}
			k := Kind{IOR: ior, Roughness: Roughness}
			if frosted {
				k.Roughness = 0.45
			}
			return k, true
		}
		if len(words[i]) > 1 && !looks[words[i]] {
			break
		}
	}
	return Kind{}, false
}
