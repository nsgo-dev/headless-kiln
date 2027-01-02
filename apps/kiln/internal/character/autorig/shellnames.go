package autorig

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// PartName is a name the mesh's maker gave some of its triangles, such as a sculpt's group, a node or a material, in the words of whoever made it.
type PartName struct {
	Name string
	// From and To are the vertices it names, up to but not including To: a connected solid most of whose vertices they are has the name.
	From, To int
	// Box, when it is not nil, is the bounding box of the solid it names instead, in the mesh's frame.
	Box *[2][3]float64
}

// PartNames are the names of a model's connected solids as kiln sculpt and kiln cad keep them in the .glb they write (asset.extras.kilnParts), each with the solid's bounding box in shares of the model's own, so they still find their solids when the vertices are numbered anew, thinned out, moved or scaled. A model changed otherwise has solids no box fits, and those go without a name.
type PartNames struct {
	Version int         `json:"version"`
	Solids  []SolidName `json:"solids"`
	// Joints are the joints the sculpt knows, by the names of landmarks, each in shares of the model's box as the solids' boxes are.
	Joints map[string][3]float64 `json:"joints,omitempty"`
}

// WithJoints is n, nil for none, with the joints at of m in it.
func (n *PartNames) WithJoints(m Mesh, at map[string][3]float64) *PartNames {
	if len(at) == 0 || len(m.Positions) == 0 {
		return n
	}
	if n == nil {
		n = &PartNames{Version: partNamesVersion}
	}
	lo, hi := bounds(m)
	n.Joints = make(map[string][3]float64, len(at))
	for name, p := range at {
		var s [3]float64
		for a, x := range boxShare(p, lo, hi) {
			s[a] = math.Round(x*1e4) / 1e4
		}
		n.Joints[name] = s
	}
	return n
}

// SolidName is one solid of PartNames.
type SolidName struct {
	Name string `json:"name"`
	// Box is the least x, y and z and then the greatest, from 0 to 1.
	Box [6]float64 `json:"box"`
}

const (
	partNamesVersion = 1
	// partNamesMost is the most solids PartNames keeps, the largest first.
	partNamesMost = 400
	// partNamesNear is how far, as a share of the model's box, a solid's box may be from the one a name was given with.
	partNamesNear = 0.01
	// partNamesWords is how many names of the pieces a solid was made from its name holds after its group's.
	partNamesWords = 3
	// partNameSep parts a group's name and those of its pieces.
	partNameSep = "/"
)

// NameParts names the connected solids of m: nameOf gives each vertex's group and piece, either of which may be empty, and a solid takes the group of most of its vertices and the names of the pieces that hold most of them. It returns nil for a mesh of which no solid has a name.
func NameParts(m Mesh, nameOf func(v int) (group, name string)) *PartNames {
	if len(m.Triangles) == 0 {
		return nil
	}
	pm := splitPieces(m)
	lo, hi := bounds(m)
	out := &PartNames{Version: partNamesVersion}
	order := make([]int, len(pm.pieces))
	for i := range order {
		order[i] = i
	}
	size := func(i int) float64 { return length(sub(pm.pieces[i].Max, pm.pieces[i].Min)) }
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(size(b), size(a)) })
	for _, i := range order {
		if len(out.Solids) == partNamesMost {
			break
		}
		p := &pm.pieces[i]
		groups, names := map[string]int{}, map[string]int{}
		for _, v := range p.Vertices {
			g, n := nameOf(int(v))
			groups[g]++
			names[n]++
		}
		words := topNames(groups, len(p.Vertices)/2, 1)
		for _, n := range topNames(names, len(p.Vertices)/12, partNamesWords) {
			if !slices.Contains(words, n) {
				words = append(words, n)
			}
		}
		if len(words) == 0 {
			continue
		}
		s := SolidName{Name: strings.Join(words, partNameSep)}
		for a, x := range slices.Concat(boxShare(p.Min, lo, hi), boxShare(p.Max, lo, hi)) {
			s.Box[a] = math.Round(x*1e4) / 1e4
		}
		out.Solids = append(out.Solids, s)
	}
	if len(out.Solids) == 0 {
		return nil
	}
	return out
}

// NameNested is NameParts for a mesh whose parts stand in groups within groups, as those of a CAD file do: pathOf gives the names of each vertex's groups, the outermost first, and its part's. It returns nil too for a model that is no figure by its names, which has no use for them.
func NameNested(m Mesh, pathOf func(v int) []string) *PartNames {
	n := NameParts(m, func(v int) (group, name string) { return strings.Join(whatFirst(pathOf(v)), partNameSep), "" })
	if n == nil {
		return nil
	}
	var head, leg bool
	for _, s := range n.Solids {
		for _, name := range strings.Split(s.Name, partNameSep) {
			switch kindOfName(name) {
			case partHead, partHood:
				head = true
			case partLegs, partFoot:
				leg = true
			}
		}
	}
	if !head || !leg {
		return nil
	}
	return n
}

// whatFirst is path with the groups that only say where on the body a part is behind the names that say what it is: leg, cuisse and rim as cuisse, rim and leg.
func whatFirst(path []string) []string {
	for i, name := range path {
		switch kindOfName(name) {
		case partLegs, partArm, partTorso, partUnknown:
			continue
		case partPlate, partBand, partFoot, partHand, partBelt, partPack, partHeld:
			return slices.Concat(path[i:], path[:i])
		}
		break
	}
	return path
}

// topNames are the names in count that count at least least times, most first and at most most of them, but the empty one.
func topNames(count map[string]int, least, most int) []string {
	var out []string
	for n, c := range count {
		if n != "" && c > 0 && c >= least {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b)) })
	return out[:min(len(out), most)]
}

// boxShare is where p lies in the box from lo to hi, 0 to 1 along each axis.
func boxShare(p, lo, hi [3]float64) []float64 {
	out := make([]float64, 3)
	for a := range out {
		if d := hi[a] - lo[a]; d > 0 {
			out[a] = (p[a] - lo[a]) / d
		}
	}
	return out
}

// In returns the names for m, a mesh that was the named model before turn, a turn by right angles, stood it in the canonical frame; nil for names of a version it does not know.
func (n *PartNames) In(m Mesh, turn func(p [3]float64) [3]float64) []PartName {
	if n == nil || n.Version != partNamesVersion || len(m.Positions) == 0 {
		return nil
	}
	from, to := boxBefore(m, turn)
	var out []PartName
	for _, s := range n.Solids[:min(len(n.Solids), partNamesMost)] {
		var c [2][3]float64
		for e := range 2 {
			for k := range 3 {
				c[e][k] = from[k] + s.Box[3*e+k]*(to[k]-from[k])
			}
			c[e] = turn(c[e])
		}
		var box [2][3]float64
		for k := range 3 {
			box[0][k], box[1][k] = math.Min(c[0][k], c[1][k]), math.Max(c[0][k], c[1][k])
		}
		out = append(out, PartName{Name: s.Name, Box: &box})
	}
	return out
}

// JointsIn returns the joints in m, a mesh as In takes it, by the names of their landmarks.
func (n *PartNames) JointsIn(m Mesh, turn func(p [3]float64) [3]float64) map[string][3]float64 {
	if n == nil || n.Version != partNamesVersion || len(m.Positions) == 0 || len(n.Joints) == 0 {
		return nil
	}
	from, to := boxBefore(m, turn)
	out := make(map[string][3]float64, len(n.Joints))
	for name, s := range n.Joints {
		var p [3]float64
		for k := range 3 {
			p[k] = from[k] + s[k]*(to[k]-from[k])
		}
		out[name] = turn(p)
	}
	return out
}

// boxBefore is the box of m, a mesh that turn stood in the canonical frame, before that turn.
func boxBefore(m Mesh, turn func(p [3]float64) [3]float64) (from, to [3]float64) {
	lo, hi := bounds(m)
	// back is turn undone: the turn is orthogonal, so its rows are where it takes the axes.
	ex, ey, ez := turn([3]float64{1, 0, 0}), turn([3]float64{0, 1, 0}), turn([3]float64{0, 0, 1})
	back := func(p [3]float64) [3]float64 { return [3]float64{dot(p, ex), dot(p, ey), dot(p, ez)} }
	a, b := back(lo), back(hi)
	for k := range 3 {
		from[k], to[k] = math.Min(a[k], b[k]), math.Max(a[k], b[k])
	}
	return from, to
}

// partKind is what a solid of a dressed figure is, as far as a name or its shape says.
type partKind uint8

const (
	partUnknown partKind = iota
	// partHead is the head and all that is fixed to it: the face, hair, hats, helmets and glasses.
	partHead
	// partHood is a hood or a collar, which goes from the head or the neck to the shoulders.
	partHood
	// partTorso is a body or what clothes it: a shirt, a coat, a robe.
	partTorso
	// partSkirt hangs from the waist round both legs, partCape down the back from the shoulders.
	partSkirt
	partCape
	partLegs
	partArm
	partHand
	partFoot
	// partBelt goes round or hangs from the trunk: a belt, a strap, a bag, a buckle; partPack rides the back.
	partBelt
	partPack
	// partBand goes round a limb: a cuff, a bracelet, a bandage.
	partBand
	// partPlate is a hard plate worn over the cloth.
	partPlate
	// partHeld is what a hand carries.
	partHeld
)

// partWords are the everyday words for each kind, singular, and partUnknown for some that would be taken for another. A word of a name also counts when it ends in one of them, as bootcuff and handbag do, or begins with one, as shoelace does.
var partWords = func() map[string]partKind {
	out := map[string]partKind{}
	for _, w := range []struct {
		kind  partKind
		words string
	}{
		{partHead, "head face skull hair beard moustache mustache goatee whisker sideburn brow eyebrow eye eyeball eyelid eyelash lash iris pupil glint nose snout muzzle ear mouth lip teeth tooth tongue cheek jaw chin cap hat beret bonnet fedora helmet helm headgear headwear eyewear hairclip crown tiara diadem headband headdress headphone headphones headset hairband hairpin glasses spectacles goggle goggles eyepatch monocle mask visor horn antler antenna earring fringe bang bangs braid ponytail pigtail bun wig curl lock gill plume feather halo veil turban"},
		{partHood, "hood cowl collar neck neckline ruff gorget"},
		{partTorso, "torso chest shirt tunic jacket coat robe dress vest waistcoat gown sweater jumper hoodie pullover blouse cardigan kimono toga cassock habit doublet jerkin bodysuit jumpsuit overall overalls dungarees corset bodice abdomen belly ribcage gambeson surcoat hauberk chainmail mail tee tabard"},
		{partSkirt, "skirt kilt petticoat apron loincloth hem peplum"},
		{partCape, "cape cloak mantle shawl poncho"},
		{partLegs, "leg thigh trouser trousers pants shorts breeches jeans legging leggings tights shin calf sock stocking"},
		{partArm, "arm forearm upperarm sleeve"},
		{partHand, "hand glove mitten palm finger thumb fist gauntlet"},
		{partFoot, "footwear boot shoe foot feet sandal sneaker slipper sabaton sole heel toe toecap clog"},
		{partBelt, "belt sash strap buckle bag pouch satchel purse holster scabbard sheath canteen bandolier baldric girdle cummerbund flask lanyard keyring fauld brooch pendant necklace amulet medallion button clasp tie bowtie badge medal"},
		{partPack, "backpack rucksack knapsack pack quiver bedroll jetpack"},
		{partBand, "cuff bracelet wristband bangle bracer vambrace anklet garter greave kneepad kneecap elbowpad armband armlet wristwatch bandage wrap legwarmer"},
		{partPlate, "armour armor plate pauldron breastplate cuirass chestplate backplate spaulder epaulet epaulette poleyn couter cuisse rerebrace tasset shoulderpad"},
		{partUnknown, "gear rear wear clip block clock thorn twig probe console wheel surface bulkhead charm alarm flash elbow"},
		{partHeld, "staff sword wand axe hammer shield spear bow torch lantern stick cane weapon dagger knife mace gun rifle pistol broom umbrella club scythe trident lance halberd pickaxe shovel broomstick sceptre scepter crook"},
	} {
		for _, s := range strings.Fields(w.words) {
			out[s] = w.kind
		}
	}
	return out
}()

// kindOf tells what the first of names that says anything names, but that a plate which another name puts on the head is part of the head: a group of plates may hold the helmet's crest too. The last word of an English name says what the thing is and those before it which one, as in belt buckle, so each name is read from its end.
func kindOf(names []string) partKind {
	found := partUnknown
	for _, name := range names {
		if k := kindOfName(name); found == partUnknown || found == partPlate && k == partHead {
			found = k
		}
	}
	return found
}

func kindOfName(name string) partKind {
	words := nameWords(name)
	for i := len(words) - 1; i >= 0; i-- {
		if k := wordKind(words[i]); k != partUnknown {
			if words[i] == "cap" && i > 0 && slices.Contains([]string{"knee", "toe", "elbow", "shoulder"}, words[i-1]) {
				return partPlate
			}
			return k
		}
	}
	return partUnknown
}

// wordKind is the kind of one word, partUnknown for one the list has nothing for.
func wordKind(w string) partKind {
	forms := []string{w, strings.TrimSuffix(w, "s"), strings.TrimSuffix(w, "es")}
	for _, f := range forms {
		if k, ok := partWords[f]; ok {
			return k
		}
	}
	// The longest known word it ends in, or else begins with.
	const least = 3
	for _, f := range forms[:2] {
		for cut := 1; cut <= len(f)-least; cut++ {
			if k, ok := partWords[f[cut:]]; ok {
				return k
			}
		}
	}
	for end := len(w) - 1; end >= least+1; end-- {
		if k, ok := partWords[w[:end]]; ok {
			return k
		}
	}
	return partUnknown
}

// nameTheirs gives each piece of pm the names that are its own, the boxes' first.
func (pm *pieceMesh) nameTheirs(names []PartName) [][]string {
	out := make([][]string, len(pm.pieces))
	if len(names) == 0 {
		return out
	}
	lo, hi := bounds(Mesh{Positions: pm.pos})
	near := partNamesNear * max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	for i := range pm.pieces {
		p := &pm.pieces[i]
		best, bd := "", near
		for _, n := range names {
			if n.Box == nil {
				continue
			}
			d := 0.0
			for a := range 3 {
				d = math.Max(d, math.Max(math.Abs(n.Box[0][a]-p.Min[a]), math.Abs(n.Box[1][a]-p.Max[a])))
			}
			if d < bd {
				best, bd = n.Name, d
			}
		}
		if best != "" {
			out[i] = append(out[i], strings.Split(best, partNameSep)...)
			p.Name = out[i][0]
		}
		for _, n := range names {
			// What names all of the figure tells no part of it from another.
			if n.Box != nil || n.Name == "" || 5*(n.To-n.From) > 4*len(pm.of) {
				continue
			}
			in := 0
			for _, v := range p.Vertices {
				if int(v) >= n.From && int(v) < n.To {
					in++
				}
			}
			if 2*in > len(p.Vertices) {
				out[i] = append(out[i], n.Name)
			}
		}
	}
	return out
}
