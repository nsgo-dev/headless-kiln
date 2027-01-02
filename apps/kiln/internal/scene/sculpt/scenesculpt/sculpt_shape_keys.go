package scenesculpt

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// Garment is the shape of clothing (scenetailor).
const Garment = "garment"

// shapeKeys are the keys that give each shape its form, as an error on a key the shape does not take lists them.
var shapeKeys = map[string]string{
	"sphere":    "pos and radius",
	"ellipsoid": "pos and radii (three half-sizes)",
	"capsule":   "a, b (its two ends), radius and radiusB",
	"box":       "pos, size (three full sizes) and round",
	"torus":     "pos, radius and tubeRadius",
	"tube":      "points, each a pos and a radius, or from, to, length and radius, or ribs and radius",
	"panel":     "outline, thickness and wrap",
	"band":      "on, pos, rot, width, thickness, around and ornament",
	"beard":     "on, line, tips, thickness, tufts and fullness",
	"layer":     "pos, radii, rot, thickness, ragged and on",
	"eye":       "pos, radius, style, color and eye",
	"garment":   "style, on, cut, thickness and trim",
	"wing":      "pos (the shoulder), length, on, dir, rot, points and feathers",
	"fan":       "pos, length, on, dir, rot and feathers",
	"plume":     "points, on, up and feathers",
	"plumage":   "on, points, dir and feathers",
	"hand":      "a (the wrist), b (the fingertips), style, hand, radius and up",
	"leg":       "a (the shoulder or hip), b (the ground under the foot), style, leg and k",
}

// shapeAliases say how to write the shapes other tools have in the ones a sculpt knows.
var shapeAliases = map[string]string{
	"cylinder":   "for a cylinder with rounded ends write shape: capsule with radius (a capsule runs from a: [x, y, z] to b: [x, y, z]), for one with flat ends shape: tube with section: ellipse and two points",
	"cone":       "for a cone write shape: capsule with a, b, radius at a and a small radiusB at b",
	"frustum":    "for a frustum write shape: capsule with a, b, radius at a and radiusB at b",
	"cube":       "write shape: box with size",
	"cuboid":     "write shape: box with size",
	"roundedbox": "write shape: box with size and round",
	"roundbox":   "write shape: box with size and round",
	"ball":       "write shape: sphere with radius",
	"egg":        "write shape: ellipsoid with radii",
	"oval":       "write shape: ellipsoid with radii",
	"pill":       "write shape: capsule with a, b and radius",
	"ring":       "write shape: torus with radius and tubeRadius",
	"donut":      "write shape: torus with radius and tubeRadius",
	"disc":       "write shape: ellipsoid with one small entry in radii, or shape: box with a small size",
	"disk":       "write shape: ellipsoid with one small entry in radii, or shape: box with a small size",
	"plane":      "write shape: box with a small size on one axis, or shape: panel for cloth",
	"line":       "write shape: tube with points",
	"curve":      "write shape: tube with points",
	"spline":     "write shape: tube with points",
	"path":       "write shape: tube with points",
	"polyline":   "write shape: tube with points",
	"ribbon":     "write shape: tube with points that have a width",
	"sheet":      "write shape: panel with outline and thickness",
	"cloth":      "write shape: panel with outline and thickness, or for clothes shape: garment with style: waistcoat, jacket, shirt, robe, apron, skirt, trousers or cape",
	"clothes":    "write shape: garment with style: waistcoat, jacket, shirt, robe, apron, skirt, trousers or cape",
	"waistcoat":  "write shape: garment with style: waistcoat",
	"vest":       "write shape: garment with style: waistcoat",
	"jacket":     "write shape: garment with style: jacket",
	"shirt":      "write shape: garment with style: shirt",
	"robe":       "write shape: garment with style: robe",
	"apron":      "write shape: garment with style: apron",
	"skirt":      "write shape: garment with style: skirt",
	"trousers":   "write shape: garment with style: trousers",
	"cape":       "write shape: garment with style: cape",
	"belt":       "write shape: band with on, the part it goes round, pos, width and thickness",
	"strap":      "write shape: band with on, the part it goes round, pos, rot, width and thickness",
	"cuff":       "write shape: band with on, the sleeve it goes round, pos, rot, width and thickness",
	"moss":       "write shape: layer with pos and radii, the area it covers, and thickness",
	"snow":       "write shape: layer with pos and radii, the area it covers, thickness and ragged: 0.3",
	"icing":      "write shape: layer with pos and radii, the area it covers, thickness and ragged: 0",
	"lichen":     "write shape: layer with pos and radii, the area it covers, and a small thickness",
	"coat":       "write shape: layer with pos and radii, the area it covers, and thickness",
	"eyeball":    "write shape: eye with pos, radius (half its height), style and color: one makes both eyes of a mirrored head",
	"eyes":       "write shape: eye with pos, radius (half its height), style and color: one makes both eyes of a mirrored head",
	"feather":    "write shape: wing for a wing, fan for a tail, plume for a crest or long single feathers, or plumage for a cover of feathers over a body",
	"feathers":   "write shape: plumage with on, the body they cover",
	"wings":      "write shape: wing with pos, the shoulder, length, on and feathers: {fold: 1}; mirror: x on the document makes both",
	"tail":       "write shape: fan with pos, length and feathers for a bird's tail, or shape: tube with points for an animal's",
	"crest":      "write shape: plume with points from its root to its tip",
	"fist":       "write shape: hand with a, the wrist, b, the fingertips, and hand: {curl: 1}",
	"glove":      "write shape: hand with a, the wrist, b, the fingertips, and style: glove, or toon for a fat one with three fingers",
	"mitten":     "write shape: hand with a, the wrist, b, the fingertips, and style: mitten",
	"fingers":    "write shape: hand with a, the wrist, and b, the fingertips: it makes palm, fingers and thumb",
	"palm":       "write shape: hand with a, the wrist, and b, the fingertips: it makes palm, fingers and thumb",
	"paw":        "write shape: leg with a, the shoulder or hip, and b, the ground under the foot: it makes the leg, the paw, its toes and claws",
	"foot":       "for an animal write shape: leg with a, the shoulder or hip, and b, the ground under the foot",
	"hoof":       "write shape: leg with a, the shoulder or hip, b, the ground under the foot, and style: hoof, or cloven for two toes",
	"claw":       "write shape: leg for a leg with its claws, or shape: tube with points whose radius runs to 0",
	"legs":       "write shape: leg with a, the shoulder or hip, and b, the ground under the foot; mirror: x on the document makes both",
	"hair":       "write shape: tube with locks for hair, or shape: beard for a beard",
}

// UnknownShapeError is the message and the fix of a primitive whose shape no sculpt knows.
func UnknownShapeError(shape string) (msg, fix string) {
	key := strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(shape))
	if fix = shapeAliases[key]; fix == "" {
		fix = formspec.ValueFix("shape", shape, []string{"sphere", "ellipsoid", "capsule", "box", "torus", "tube", "panel", "band", "beard", "layer", "eye", "garment", "wing", "fan", "plume", "plumage", "hand", "leg"}, "")
	}
	return fmt.Sprintf("unknown shape %q (want sphere, ellipsoid, capsule, box, torus, tube, panel, band, beard, layer, eye, garment, wing, fan, plume, plumage, hand or leg)", shape), fix
}

// unknownPrimitiveKeys rewrites the errors ds about the primitive at field, the mapping n, whose keys it does not know: when its shape is unknown too they all come from that, so one error on the shape takes their place, and otherwise a key with no likely spelling is answered with the keys the shape takes.
func (w *StrictWalker) unknownPrimitiveKeys(n *yaml.Node, field string, from int) {
	unknown := -1
	for i := from; i < len(w.Ds); i++ {
		if strings.HasPrefix(w.Ds[i].Message, "unknown key ") && w.Ds[i].Field[:strings.LastIndexByte(w.Ds[i].Field, '.')+1] == field+"." {
			unknown = i
			break
		}
	}
	shape := mappingValue(n, "shape")
	if unknown < 0 || shape == nil || shape.Kind != yaml.ScalarNode {
		return
	}
	name := strings.ToLower(strings.TrimSpace(shape.Value))
	keys, known := shapeKeys[name]
	kept := w.Ds[:from:from]
	for i := from; i < len(w.Ds); i++ {
		d := w.Ds[i]
		own := strings.HasPrefix(d.Message, "unknown key ") && d.Field[:strings.LastIndexByte(d.Field, '.')+1] == field+"."
		switch {
		case !own:
		case !known:
			continue
		case strings.HasPrefix(d.Fix, "kiln spec "):
			article := "a"
			if name == "ellipsoid" || name == "eye" {
				article = "an"
			}
			d.Fix = fmt.Sprintf("%s %s takes %s; %s every primitive takes", article, name, keys, d.Fix)
		}
		kept = append(kept, d)
	}
	w.Ds = kept
	if !known {
		msg, fix := UnknownShapeError(shape.Value)
		w.schemaErr(shape, field+".shape", msg, fix)
	}
}

// mappingValue is the value of key in the mapping n, its own or one it merges with <<, or nil.
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	var merged []*yaml.Node
	for k := 0; k+1 < len(n.Content); k += 2 {
		vn := SnapResolveAlias(n.Content[k+1])
		switch n.Content[k].Value {
		case key:
			return vn
		case "<<":
			if vn.Kind == yaml.SequenceNode {
				merged = append(merged, vn.Content...)
			} else {
				merged = append(merged, vn)
			}
		}
	}
	for _, m := range merged {
		if m = SnapResolveAlias(m); m.Kind == yaml.MappingNode {
			if v := mappingValue(m, key); v != nil {
				return v
			}
		}
	}
	return nil
}
