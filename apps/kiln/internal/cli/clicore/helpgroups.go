package clicore

import (
	"strings"
	"unicode/utf8"
)

// HelpGroup is a purpose kiln help sorts the commands by: the overview lists its core commands, kiln help -all every command in it.
type HelpGroup struct {
	// ID names the group in kiln help -json.
	ID string
	// Title heads the group in kiln help.
	Title string
	// Core are the commands most tasks of the group start from, in the order the overview lists them; each is in no other group's Core.
	Core []string
	// Note is a line the overview prints under the core commands, such as where the rest of the group is; "" for none.
	Note string
}

// HelpGroups are the groups of kiln help in the order it lists them, chosen from the workflow the agent skill teaches; the last, other, holds the commands HelpGroupOf cannot place, of which there should be none.
var HelpGroups = []HelpGroup{
	{ID: "author", Title: "Author or import", Core: []string{"init", "spec", "sculpt", "cad", "assemble", "import", "convert", "assets"}},
	{ID: "check", Title: "Check and inspect", Core: []string{"check", "inspect", "gltfcheck", "perf"}},
	{ID: "review", Title: "Render and review", Core: []string{"review", "views", "render", "turntable", "frames", "storyboard", "scopes", "texdiff"}},
	{ID: "reference", Title: "Match reference art", Core: []string{"reference", "compare", "fit", "project"}},
	{ID: "mesh", Title: "Mesh tools", Core: []string{"mesh", "meshclean", "remesh", "quadremesh", "lodgen", "boolean", "bevel", "subdiv", "mirror", "pivot", "merge"}},
	{ID: "uv", Title: "UVs", Core: []string{"uv", "unwrap", "uvfix", "lightmapuv", "texel"}},
	{ID: "material", Title: "Materials and textures", Core: []string{"texture", "material", "matswap", "matops", "atlas", "texpack", "texseamless"}},
	{ID: "bake", Title: "Bake", Core: []string{"bakemaps", "cage", "multires", "bake", "vcolor", "vat"}},
	{ID: "rig", Title: "Rig and skin", Core: []string{"rig", "rigcheck", "retargetmap", "shape"}},
	{ID: "animate", Title: "Animate", Core: []string{"clip", "retarget", "animtrim", "animspeed", "animsplit", "animgraph", "rootmotion", "lip", "spring", "pose"}},
	{ID: "game", Title: "Export and ship to a game", Core: []string{"export", "glbopt", "budgetfit", "lodpack", "collision", "hull", "vrm"}},
	{ID: "art2d", Title: "2D art and UI", Core: []string{"sprite", "icon", "uikit", "cursor", "spriteslice"}},
	{ID: "audio", Title: "Sound and music", Core: []string{"sfx", "music", "enginesound", "audiopack"}},
	{ID: "scene", Title: "Scenes and levels", Core: []string{"mood", "lighting", "camera", "sky", "terrain", "scatter", "navmesh", "probes"}},
	{ID: "automate", Title: "Pipelines and agents", Core: []string{"pipeline", "batch", "plan", "mcp", "skill"}},
	{ID: "generate", Title: "Generators", Core: []string{"gen", "character"},
		Note: "kiln gen also runs the generators of meshes (building, prop, vehicle), themed kits (tavern, castle) and textures: list them with kiln gen -list, or find one with kiln gen -search."},
	{ID: "other", Title: "Other"},
}

// helpGroupPlaces are the commands, by the ID of their group, that helpGroupRules would put in the wrong one or in none, reviewed by what an agent looks for when it needs them: a stray word of a summary, such as the bones of a pose exporter, says little about that. Add a new command here when the rules misplace it.
var helpGroupPlaces = map[string][]string{
	"author":    {"garment"},
	"check":     {"heatmap", "meshanalysis", "meshboundsfix", "meshdiff", "meshlodcheck"},
	"review":    {"preview", "showcase"},
	"reference": {"facescore"},
	"mesh":      {"chip", "edgemark", "extrude", "fur", "lowpoly", "maskextract", "parts", "skinmesh", "transfer"},
	"uv":        {"meshuvcheck", "triplanar"},
	"material":  {"decalstamp", "glbtex", "slopemat", "swatch", "tintmask"},
	"bake":      {"animimpostor"},
	"rig":       {"clothmask", "clothproxy", "meshskinfix", "morph", "vehiclerig", "vweight"},
	"animate":   {"audiobake", "buildmod", "camtrack", "fcurve", "matanim", "meshcache", "morphanim", "softbody", "warpwin"},
	"game":      {"bullets", "emitter", "enginenames", "hidemask", "hitbox", "interact", "localize", "physprop", "socket", "spawnwaves", "storeart", "storeshots"},
	"art2d":     {"abilityicons", "aseprite", "cardface", "cardfit", "cardtable", "colorcycle", "cropset", "fontatlas", "matchset", "mergeset", "parallax", "portrait", "prompts", "rig2d", "rotsprite", "touchkit"},
	"audio":     {"rumble"},
	"scene":     {"crowd", "daylight", "footprint", "navlink", "occluder", "pathexport", "portal", "road", "roadnet", "settle", "tilemap", "tilemap3d"},
	"automate":  {"help", "version"},
	"generate":  {"tripo"},
}

// helpPlacedGroup is helpGroupPlaces by command: the index of its group in HelpGroups.
var helpPlacedGroup = map[string]int{}

func init() {
	for id, names := range helpGroupPlaces {
		for _, name := range names {
			if _, ok := helpPlacedGroup[name]; ok {
				panic("clicore: helpGroupPlaces places " + name + " twice")
			}
			helpPlacedGroup[name] = helpGroupIndex(id)
		}
	}
}

// helpGroupRule places a command neither a group's Core nor helpGroupPlaces names: a command whose name starts with one of prefixes, or whose summary's first helpLeadWords words hold one of words in any form helpStem gives the same stem, goes in group.
type helpGroupRule struct {
	group    string
	prefixes []string
	words    []string
}

// helpGroupRules are tried in order after helpGroupPlaces; the first that matches places the command.
var helpGroupRules = []helpGroupRule{
	{group: "animate", prefixes: []string{"anim"}},
	{group: "uv", prefixes: []string{"uv", "udim"}},
	{group: "rig", prefixes: []string{"skin", "bone"}},
	{group: "material", prefixes: []string{"tex", "mat"}},
	{group: "art2d", prefixes: []string{"sprite", "tile", "ui"}},
	{group: "audio", prefixes: []string{"audio", "sfx"}},
	{group: "game", prefixes: []string{"glb"}},
	{group: "mesh", prefixes: []string{"mesh"}},
	{group: "author", words: []string{"import", "scaffold", "kitbash", "authoring", "gaussian", "link"}},
	{group: "check", words: []string{"audit", "validate", "lint", "check", "inspect", "measure", "budget", "dependency"}},
	{group: "animate", words: []string{"animation", "animated", "clip", "keyframe", "motion", "simulate", "pose", "cloth"}},
	{group: "rig", words: []string{"skeleton", "bones", "rig", "skin weights", "skinned", "morph target", "blend shape"}},
	{group: "uv", words: []string{"uv"}},
	{group: "bake", words: []string{"bake", "lightmap"}},
	{group: "material", words: []string{"texture", "material", "pbr", "normal map"}},
	{group: "scene", words: []string{"level", "terrain", "heightmap", "scene", "navigation", "world", "sky", "spawn", "track"}},
	{group: "audio", words: []string{"sound", "audio", "voice", "music"}},
	{group: "art2d", words: []string{"sprite", "2d", "pixel", "card", "ui"}},
	{group: "game", words: []string{"icon", "playtest", "gamepad", "game", "engine", "unity", "unreal", "godot"}},
	{group: "review", words: []string{"render", "preview", "compare", "drawing"}},
	{group: "automate", words: []string{"pipeline", "yaml queue", "agent", "schema"}},
	{group: "mesh", words: []string{"mesh", "model", "deform", "vertices", "vertex", "edge", "boundary", "quad", "cut", "wrap", "snap", "shell", "reduce", "faces", "triangle", "geometry", "blender"}},
	{group: "reference", words: []string{"concept", "silhouette"}},
	{group: "generate", words: []string{"generate"}},
}

// helpLeadWords is how many words at the start of a summary the rules read: what a command does comes first, and the details after it name things of other groups.
const helpLeadWords = 10

// helpGroupIndex maps a group's ID to its index in HelpGroups.
func helpGroupIndex(id string) int {
	for i, g := range HelpGroups {
		if g.ID == id {
			return i
		}
	}
	panic("clicore: no help group " + id)
}

// HelpCoreGroup returns the index in HelpGroups of the group that lists the command name as core, or -1 when none does.
func HelpCoreGroup(name string) int {
	for i, g := range HelpGroups {
		for _, c := range g.Core {
			if c == name {
				return i
			}
		}
	}
	return -1
}

// HelpGroupOf returns the index in HelpGroups of the group kiln help -all lists the command name in: the group that lists it as core, else the one of helpGroupPlaces, else the generators for a command that generates something procedural, else the first rule of helpGroupRules that matches, else other. A mesh or tex command is never among the generators: those are in kiln gen's catalog, and what is left in the table works on an input.
func HelpGroupOf(name, summary string) int {
	if g := HelpCoreGroup(name); g >= 0 {
		return g
	}
	if g, ok := helpPlacedGroup[name]; ok {
		return g
	}
	tool := strings.HasPrefix(name, "mesh") || strings.HasPrefix(name, "tex")
	if !tool && (strings.HasPrefix(summary, "Generate procedural ") || strings.HasPrefix(summary, "Generate a procedural ")) {
		return helpGroupIndex("generate")
	}
	lead := helpWords(firstClause(summary))
	lead = lead[:min(len(lead), helpLeadWords)]
	first := " " + helpStems(strings.Join(lead, " ")) + " "
	for _, r := range helpGroupRules {
		for _, p := range r.prefixes {
			if strings.HasPrefix(name, p) {
				return helpGroupIndex(r.group)
			}
		}
		for _, w := range r.words {
			if strings.Contains(first, " "+helpStems(w)+" ") {
				return helpGroupIndex(r.group)
			}
		}
	}
	return helpGroupIndex("other")
}

// helpStems returns the stems of the words of s, joined by spaces.
func helpStems(s string) string {
	words := helpWords(s)
	for i, w := range words {
		words[i] = helpStem(w)
	}
	return strings.Join(words, " ")
}

// firstClause returns summary up to its first colon or semicolon without its parenthesised asides and the space before each, the part that says what the command does before the details.
func firstClause(summary string) string {
	var b strings.Builder
	depth := 0
	for _, r := range summary {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case depth > 0:
		case r == ':' || r == ';':
			return joinClause(b.String())
		default:
			b.WriteRune(r)
		}
	}
	return joinClause(b.String())
}

// joinClause returns s with one space between its words and none before a comma, where an aside was left out.
func joinClause(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), " ,", ",")
}

// ShortSummary returns summary's first clause cut to at most width bytes, as the kiln help overview shows it.
func ShortSummary(summary string, width int) string {
	return CutSummary(firstClause(summary), width)
}

// CutSummary returns summary cut to at most width bytes at a word boundary, ending in "..." when cut.
func CutSummary(summary string, width int) string {
	if len(summary) <= width {
		return summary
	}
	cut := strings.LastIndexByte(summary[:width-3], ' ')
	if cut <= 0 {
		for cut = width - 3; cut > 0 && !utf8.RuneStart(summary[cut]); cut-- {
		}
		return summary[:cut] + "..."
	}
	return strings.TrimRight(summary[:cut], " ,;") + "..."
}
