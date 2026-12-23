package scenefbx

import (
	"strings"
	"unicode"
)

// ToonMaterialSure is the least share of a material's surface the triangle by triangle split must give one part for ClassifyToonMaterials to take that part without a hint in the material's name.
const ToonMaterialSure = 0.75

// ToonMaterialReport is the part ClassifyToonMaterials gave one material of a model of several, kept whole.
type ToonMaterialReport struct {
	// Name is the material's own name, Part the part it draws.
	Name string `json:"name"`
	Part string `json:"part"`
	// By is what decided the part: name, a word in the material's name, or surface, the share of its surface the triangle by triangle split gives the part, Share.
	By    string  `json:"by"`
	Share float64 `json:"share"`
	// Unsure is set when the surface decided with a share under ToonMaterialSure.
	Unsure bool `json:"unsure,omitempty"`
}

// toonNameHints are the words of a material's name that say which part it draws, as rigged and modelled characters name their materials (VRoid's Hair, Face, Body_SKIN, Tops_CLOTH, a Blender export's Hood or Shirt).
var toonNameHints = map[string]uint8{
	"hair": ToonHair, "bang": ToonHair, "fringe": ToonHair, "ponytail": ToonHair, "braid": ToonHair, "ahoge": ToonHair, "twintail": ToonHair, "pigtail": ToonHair,
	"face": ToonFace, "eye": ToonFace, "eyes": ToonFace, "eyeline": ToonFace, "eyewhite": ToonFace, "iris": ToonFace, "pupil": ToonFace, "brow": ToonFace, "eyebrow": ToonFace, "lash": ToonFace, "eyelash": ToonFace, "mouth": ToonFace, "teeth": ToonFace, "tooth": ToonFace, "tongue": ToonFace,
	"skin": toonSkin, "body": toonSkin,
	"cloth": ToonCloth, "clothes": ToonCloth, "clothing": ToonCloth, "garment": ToonCloth, "outfit": ToonCloth, "uniform": ToonCloth, "costume": ToonCloth,
	"hood": ToonCloth, "hoodie": ToonCloth, "collar": ToonCloth, "scarf": ToonCloth, "shirt": ToonCloth, "tshirt": ToonCloth, "top": ToonCloth, "tops": ToonCloth, "blouse": ToonCloth, "sweater": ToonCloth, "vest": ToonCloth, "jacket": ToonCloth, "coat": ToonCloth, "cape": ToonCloth, "cloak": ToonCloth, "sleeve": ToonCloth, "dress": ToonCloth, "skirt": ToonCloth,
	"pants": ToonCloth, "trousers": ToonCloth, "jeans": ToonCloth, "shorts": ToonCloth, "bottoms": ToonCloth, "sock": ToonCloth, "socks": ToonCloth, "shoe": ToonCloth, "shoes": ToonCloth, "boot": ToonCloth, "boots": ToonCloth, "glove": ToonCloth, "gloves": ToonCloth,
	"hat": ToonCloth, "cap": ToonCloth, "helmet": ToonCloth, "bag": ToonCloth, "belt": ToonCloth, "strap": ToonCloth, "ribbon": ToonCloth, "armor": ToonCloth, "armour": ToonCloth, "accessory": ToonCloth, "accessories": ToonCloth,
}

// ToonNamePart is the part the words of a material's name say it draws, split at anything but a letter and where a lower-case letter meets an upper-case one, false when none says or two disagree. Skin counts only when no other part's word is there, as a face's material is often suffixed _SKIN.
func ToonNamePart(name string) (uint8, bool) {
	var words []string
	var cur []rune
	prev := rune(0)
	for _, r := range name {
		switch {
		case !unicode.IsLetter(r):
			words, cur = append(words, string(cur)), cur[:0]
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			words, cur = append(words, string(cur)), append(cur[:0], r)
		default:
			cur = append(cur, r)
		}
		prev = r
	}
	words = append(words, string(cur))
	found := map[uint8]bool{}
	for _, w := range words {
		if k, ok := toonNameHints[strings.ToLower(w)]; ok {
			found[k] = true
		}
	}
	if len(found) > 1 {
		delete(found, toonSkin)
	}
	if len(found) != 1 {
		return 0, false
	}
	for k := range found {
		return k, true
	}
	return 0, false
}

// ClassifyToonMaterials keeps whole each material of a model of several, as a rigged or modelled character's materials already part it, setting every triangle of a material to the one part it draws: the part the material's name says, or else the part the triangle by triangle split (ClassifyToonParts), which reads the colours and where they lie about the head, gives most of its surface. mat is each source part's material, by its index in names. It reports each material's part in names' order.
func ClassifyToonMaterials(tris []ToonTri, mat []int, names []string) []ToonMaterialReport {
	area := make([][ToonPartCount]float64, len(names))
	for _, t := range tris {
		area[mat[t.Src]][t.Part] += float64(t.Area)
	}
	out := make([]ToonMaterialReport, len(names))
	part := make([]uint8, len(names))
	for m, name := range names {
		total, best := 0.0, uint8(0)
		for k := range uint8(ToonPartCount) {
			total += area[m][k]
			if area[m][k] > area[m][best] {
				best = k
			}
		}
		share := 0.0
		if total > 0 {
			share = area[m][best] / total
		}
		r := ToonMaterialReport{Name: name, By: "surface", Share: round3(share)}
		if k, ok := ToonNamePart(name); ok {
			best, r.By = k, "name"
			if total > 0 {
				r.Share = round3(area[m][k] / total)
			}
		} else {
			r.Unsure = share < ToonMaterialSure
		}
		part[m], r.Part = best, ToonPartNames[best]
		out[m] = r
	}
	for i := range tris {
		tris[i].Part = part[mat[tris[i].Src]]
	}
	return out
}

func round3(v float64) float64 { return float64(int64(v*1000+0.5)) / 1000 }
