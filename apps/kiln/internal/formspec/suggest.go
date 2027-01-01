package formspec

import (
	"fmt"
	"slices"
	"strings"
)

// keyAlias is one way to write what a key of another tool means: the keys Kiln takes for it, all of which the mapping must accept, and how to write them, "<keys> instead" when empty.
type keyAlias struct {
	keys  []string
	write string
}

// keyAliases maps a key other tools or formats use, in lower case without _ and -, to what a Kiln format writes instead, in order of preference; the first whose keys all exist in the mapping is the one suggested.
var keyAliases = map[string][]keyAlias{}

func init() {
	alias := func(names string, as ...keyAlias) {
		for name := range strings.FieldsSeq(names) {
			keyAliases[name] = as
		}
	}
	key := func(k string) keyAlias { return keyAlias{keys: []string{k}} }
	say := func(write string, keys ...string) keyAlias { return keyAlias{keys: keys, write: write} }

	alias("position location translation translate origin loc offset at", say("pos: [x, y, z]", "pos"), say("x, y and posZ, each a number", "x", "y", "posZ"))
	alias("center centre", say("pos: [x, y, z], the middle of the shape", "pos"))
	alias("z", key("posZ"))
	alias("rotation rotate rotationeuler euler angles orientation", say("rot: [x, y, z] in radians or rotDeg: [x, y, z] in degrees", "rot", "rotDeg"), say("rot: [x, y, z] in radians (90 degrees is 1.5708)", "rot"), say("rotX, rotY and rotZ, each in radians (90 degrees is 1.5708)", "rotX", "rotY", "rotZ"))
	alias("rotationdegrees rotdegrees rotdeg", say("rotDeg: [x, y, z]", "rotDeg"), say("rot: [x, y, z] in radians (90 degrees is 1.5708)", "rot"), say("rotX, rotY and rotZ, each in radians (90 degrees is 1.5708)", "rotX", "rotY", "rotZ"))
	alias("scale", say("scaleX, scaleY and scaleZ, each a number", "scaleX", "scaleY", "scaleZ"), say("shape: ellipsoid, radii: [x, y, z] for a stretched sphere, or the size: of a box", "shape", "radii", "size"))
	alias("size dimensions dims extents", say("size: [width, height, depth]", "size"), say("scaleX, scaleY and scaleZ, which are the size of a mesh: box in metres", "scaleX", "scaleY", "scaleZ"), key("radii"))
	alias("colour rgb albedo basecolor diffuse diffusecolor tint color color1 color2 colors fill", key("baseColor"), say("color: '#rrggbb'", "color"), say("tint: '#rrggbb'", "tint"), say("material: <name>, with materials: {<name>: {color: '#rrggbb'}} at the top of the file", "material"))
	alias("metalness metal", key("metallic"))
	alias("rough", key("roughness"))
	alias("emission emissioncolor emit glow emissivecolor", say("emissive: '#rrggbb'", "emissive"))
	alias("emissionstrength emissiveintensity emissivestrength", key("emissiveStrength"), key("emissiveIntensity"))
	alias("energy power strength brightness lumens watts", key("intensity"))
	alias("transparency alpha", key("opacity"), key("alpha"))
	alias("type kind primitive geometry geo", key("kind"), key("shape"), key("primitive"), key("pattern"), key("op"), key("preset"))
	alias("shape", key("primitive"), key("mesh"), key("kind"), key("pattern"))
	alias("op operation boolean", key("op"), say("primitive: for the part's shape, and ops: [{op: subtract, part: {...}}] for what is done to it", "primitive", "ops"))
	alias("difference subtract cut union intersect intersection boolean booleans holes", say("ops: [{op: subtract, part: {primitive: cylinder, radius: 2, height: 9}}] (union and intersect alike)", "primitive", "ops"), say("op: union, subtract or intersect", "op"))
	alias("cube", say("primitive: box, size: [width, height, depth]", "primitive", "size"), say("shape: box, size: [width, height, depth]", "shape", "size"), say("mesh: box, with scaleX, scaleY and scaleZ", "mesh"))
	alias("sphere", say("primitive: sphere, radius: 1", "primitive", "radius"), say("shape: sphere, radius: 1", "shape", "radius"), say("mesh: sphere", "mesh"))
	alias("cylinder", say("primitive: cylinder, radius: 1, height: 2", "primitive", "radius", "height"), say("shape: capsule, a: [x, y, z], b: [x, y, z], radius: 1, which has round ends", "shape", "a", "b", "radius"), say("mesh: cylinder", "mesh"))
	alias("linearextrude extrude", say("primitive: extrude2d, profile: [[x, y], ...], height: 1", "primitive", "profile", "height"))
	alias("rotateextrude lathe revolve", say("primitive: revolve, profile: [[radius, height], ...]", "primitive", "profile"))
	alias("bevel chamfer fillet rounding roundness cornerradius", say("ops: [{op: bevel, edges: sharp, width: 1, segments: 3}]", "ops"), key("round"), key("width"))
	alias("modifiers", key("ops"))
	alias("subdivision subdivisions subsurf", say("ops: [{op: subsurf, levels: 1}]", "ops"))
	alias("shell thickness solidify", say("ops: [{op: shell, thickness: 1}]", "ops"))
	alias("r rad", key("radius"), key("width"))
	alias("radius", key("width"))
	alias("d diameter dia", say("radius, half the diameter", "radius"))
	alias("r1 radius1 bottomradius", key("radiusBottom"), key("radius"))
	alias("r2 radius2 topradius", key("radiusTop"), key("radiusB"))
	alias("h", key("height"), key("length"))
	alias("height depth length", key("height"), say("size: [width, height, depth] of a box; a capsule runs from a: [x, y, z] to b: [x, y, z], a tube from: [x, y, z] to: [x, y, z]", "size", "a", "b", "from", "to"), say("size: [width, height, depth]", "size", "pos"), key("length"))
	alias("w", key("width"))
	alias("$fn fn segments sides", key("segments"))
	alias("start from p1 begin", say("a: [x, y, z] of a capsule or from: [x, y, z] of a tube", "a", "from"), key("from"), key("a"))
	alias("end to p2", say("b: [x, y, z] of a capsule or to: [x, y, z] of a tube", "b", "to"), key("to"), key("b"))
	alias("blend smoothing smoothk smooth", key("k"))
	alias("major", key("majorRadius"), key("radius"))
	alias("minor tube minorradius thicknessradius", key("minorRadius"), key("tubeRadius"))
	alias("symmetry mirrorx symmetric", say("mirror: x", "mirror"))
	alias("resolution res", key("size"), key("resolution"))
	alias("detail voxels voxelsize", key("resolution"))
	alias("unit", say("units: mm (or m, cm, in)", "units"))
	alias("name", key("id"), key("name"))
	alias("id", key("name"))
	alias("parent bone attach parentbone", key("attachTo"), say("children: [...] of the parent, or the object's own group", "children"))
	alias("file path src source mesh url filename uri", say("sculpt: <file>.sculpt.yaml, cad: <file>.cad.yaml or model: <file>.glb", "sculpt", "cad", "model"), key("model"), key("file"), key("texture"), key("path"))
	alias("object node obj bonename", key("target"))
	alias("channel datapath", key("property"))
	alias("keyframes frames points", key("keys"), key("points"))
	alias("duration seconds", key("length"), key("duration"))
	alias("t frame", key("time"))
	alias("easing ease interpolation", key("interp"))
	alias("fps", key("rate"))
	alias("lookat target", key("lookAt"), key("target"))
	alias("focallength lens fieldofview", say("fov: 40, the vertical angle in degrees", "fov"))
	alias("castshadow castshadows shadow", key("shadows"))
	alias("angledeg", key("angleDeg"))
	alias("primitives shapes", key("parts"), key("primitives"))
	alias("components nodes meshes objects items elements", key("parts"), key("primitives"), say("layers: [{name: world, space: world, objects: [...]}]", "layers"), key("children"))
	alias("frequency freq", key("period"), key("frequency"))
	alias("animations clips", key("tracks"))
}

// maxListedKeys is the longest list of known keys UnknownKeyFix writes out, in bytes; the reference holds a longer one.
const maxListedKeys = 260

// UnknownKeyFix is the fix for key, which the mapping does not accept: the keys it is an alias of and how to write them, the known key it is a likely misspelling of, or else the known keys, or where to look them up when they are many and format has a reference (kiln spec <format>).
func UnknownKeyFix(key string, known []string, format string) string {
	folded := foldKey(key)
	for _, k := range known {
		if foldKey(k) == folded {
			return "write " + k + " instead"
		}
	}
	for _, alt := range keyAliases[folded] {
		if slices.ContainsFunc(alt.keys, func(k string) bool { return !slices.Contains(known, k) }) {
			continue
		}
		if alt.write != "" {
			return "write " + alt.write
		}
		return "write " + strings.Join(alt.keys, ", ") + " instead"
	}
	if near := nearKey(key, known); near != "" {
		return fmt.Sprintf("did you mean %q?", near)
	}
	list := "use one of: " + strings.Join(known, ", ")
	if format != "" && len(list) > maxListedKeys {
		return "kiln spec " + format + " shows the keys"
	}
	return list
}

// foldKey returns key in lower case without _ and -, so base_color, Base-Color and baseColor are one.
func foldKey(key string) string {
	return strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(key))
}

// nearKey returns the known key that key is a likely misspelling of: one edit away for every three letters of it, or the same letters in another order. Words of one or two letters are too close to others to tell.
func nearKey(key string, known []string) string {
	if len(key) < 3 {
		return ""
	}
	letters := func(s string) string {
		b := []byte(strings.ToLower(s))
		slices.Sort(b)
		return string(b)
	}
	best, bestD := "", max(1, len(key)/3)+1
	for _, k := range known {
		d := editDistance(strings.ToLower(key), strings.ToLower(k))
		if letters(key) == letters(k) {
			d = 1
		}
		if len(k) > 2 && d < bestD {
			best, bestD = k, d
		}
	}
	return best
}

// valueAliases maps a value other tools use, in lower case without _, - and spaces, to the values Kiln formats write for it; the first among a key's choices is the one suggested.
var valueAliases = map[string][]string{}

func init() {
	for names, values := range map[string][]string{
		"add join merge fuse plus or":               {"union"},
		"difference diff sub subtraction cut minus": {"subtract"},
		"intersection common and":                   {"intersect"},
		"color colour vertexpaint":                  {"paint"},
		"cube cuboid block roundedbox rect":         {"box"},
		"uvsphere icosphere ball orb":               {"sphere"},
		"cylinder rod pill stick line":              {"cylinder", "capsule"},
		"cone taper frustum":                        {"cone", "tube"},
		"pipe rope hose curve sweep":                {"tube", "pipe", "sweep"},
		"donut ring":                                {"torus"},
		"grid quad ground floor":                    {"plane", "grid"},
		"fillet chamfer round rounded":              {"bevel"},
		"subdivide subdivision subsurface":          {"subsurf"},
		"hollow":                                    {"shell"},
		"sun sunlight dirlight":                     {"directional"},
		"omni lamp bulb":                            {"point"},
		"spotlight":                                 {"spot"},
		"arealight softbox":                         {"area"},
		"ambient hemi":                              {"hemisphere"},
		"simplex gradientnoise":                     {"perlin"},
		"brick":                                     {"bricks"},
		"tile":                                      {"tiles"},
		"wood":                                      {"planks"},
		"cellular worley":                           {"voronoi"},
		"normal over":                               {"mix"},
		"array repeat":                              {"linear"},
		"circular polar":                            {"radial"},
	} {
		for name := range strings.FieldsSeq(names) {
			valueAliases[name] = values
		}
	}
}

// ValueFix is the fix for value, which is none of the choices of a key: the choice other tools call that, or the one it is a likely misspelling of, else rest, which says what the choices are.
func ValueFix(key, value string, choices []string, rest string) string {
	folded := strings.ReplaceAll(foldKey(value), " ", "")
	for _, c := range choices {
		if foldKey(c) == folded {
			return "write " + key + ": " + c
		}
	}
	for _, v := range valueAliases[folded] {
		if slices.Contains(choices, v) {
			return "write " + key + ": " + v
		}
	}
	if near := nearKey(value, choices); near != "" {
		return "write " + key + ": " + near
	}
	return rest
}

// Nearest returns the candidate closest to s by case-insensitive edit distance, when it is close enough to be a likely typo, or "".
func Nearest(s string, candidates []string) string {
	best, bestD := "", 0
	for _, c := range candidates {
		d := editDistance(strings.ToLower(s), strings.ToLower(c))
		if best == "" || d < bestD {
			best, bestD = c, d
		}
	}
	if best == "" || bestD > max(2, len(s)/3) {
		return ""
	}
	return best
}

// Typo reports whether s is a small typo of name, ignoring case, and in how many edits: one, or one for every four letters of a longer s. A word of fewer than four letters is too close to others to tell.
func Typo(s, name string) (edits int, ok bool) {
	if len(s) < 4 {
		return 0, false
	}
	edits = editDistance(strings.ToLower(s), strings.ToLower(name))
	return edits, edits <= len(s)/4
}

// editDistance is how many letters must be put in, left out, changed or swapped with the next to turn a into b, in bytes.
func editDistance(a, b string) int {
	older := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], older[j-2]+1)
			}
		}
		older, prev, cur = prev, cur, older
	}
	return prev[len(b)]
}
