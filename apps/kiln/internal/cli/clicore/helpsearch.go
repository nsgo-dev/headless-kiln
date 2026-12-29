package clicore

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// HelpTopic is one entry kiln help -search ranks: a command of the table, or an entry a catalog command adds, such as one kind of kiln gen.
type HelpTopic struct {
	// Name is what the agent runs after kiln, such as "lodgen" or "gen mesh barrel".
	Name string
	// Summary is the topic's line in kiln help.
	Summary string
	// Flags are the names of its flags, without the dash.
	Flags []string
	// Core is whether a group of the kiln help overview lists it.
	Core bool
	// Generator is whether it is in kiln gen's catalog, each entry of which makes one kind of asset.
	Generator bool
}

// HelpMatch is a topic kiln help -search found and how well it matches the query.
type HelpMatch struct {
	// Topic is the index of the topic in the index's Topics.
	Topic int
	// Score is higher for a better match, rounded to three decimals.
	Score float64
}

// Weights of HelpIndex.Search's scoring, a BM25 ranking of the summaries with bonuses for the name, to which the phrases of searchsaid.tsv add theirs.
const (
	helpBM25K1        = 1.2
	helpBM25B         = 0.75
	helpSynonymWeight = 0.5  // a synonym of a query word counts half as much as the word
	helpFlagWeight    = 0.3  // a flag named like a query word counts this share of the word's IDF
	helpNameExact     = 8.0  // the name, or the kind of a generator, is the word or two words of the query in a row, such as fishingboat for fishing boat
	helpNamePart      = 3.0  // the name starts or ends with the word, such as decimate in meshdecimate
	helpNameInner     = 0.5  // the word is only inside the name, such as rug in corrugated, which is no whole word
	helpFamilyMatch   = 2.0  // a generator of the family a word of the query names, such as kit
	helpAsideWeight   = 0.65 // a word after the first preposition, such as terrain in place trees on the terrain, says less about the task
	helpCoreBoost     = 1.3  // the overview lists the topic
	helpGeneratorCut  = 0.55 // a generator, when the query does not ask to generate or name just its kind
	helpTaskBonus     = 14.0 // helpTasks names the topic for the query
)

// helpStopWords are query words too common to say what the task is.
var helpStopWords = map[string]bool{}

// helpPrepositions start the aside of a query, whose words count helpAsideWeight.
var helpPrepositions = map[string]bool{}

// helpFamilyWords are the words of a query that name a family of kiln gen.
var helpFamilyWords = map[string]string{"mesh": "mesh", "prop": "mesh", "props": "mesh", "kit": "kit", "kits": "kit", "texture": "tex", "textures": "tex", "material": "tex"}

// helpGenerateWords in a query ask for something to be generated, so generators keep their score.
var helpGenerateWords = map[string]bool{}

// helpSynonyms maps the stem of a word to the stems of the words that mean the same to kiln.
var helpSynonyms = map[string][]string{}

func init() {
	for _, w := range strings.Fields("a an the my our your this that these those it its i me we us you for to of with without and or in on onto into from by be is are was as at so some any all each every can could should would will how do does doing get got use using want need needs please kiln file files new one make create") {
		helpStopWords[w] = true
	}
	for _, w := range strings.Fields("of from for on in with without behind around inside onto after at") {
		helpPrepositions[w] = true
	}
	for _, w := range strings.Fields("generate generator procedural synthesize synthesise") {
		helpGenerateWords[helpStem(w)] = true
	}
	for _, group := range [][]string{
		{"convert", "export", "transcode"},
		{"decimate", "simplify", "reduce", "lod", "polycount", "decimation"},
		{"triangle", "tri", "tris", "poly", "polygon", "polycount"},
		{"seam", "seamless", "tileable", "tile", "wrap"},
		{"texture", "tex", "image"},
		{"check", "validate", "audit", "lint", "verify", "budget"},
		{"inspect", "report", "info", "stats", "analyze", "analyse", "measure"},
		{"rig", "skeleton", "armature", "bone", "bones"},
		{"skin", "weights", "skinning"},
		{"animation", "anim", "animate", "clip", "keyframe", "motion"},
		{"walk", "gait", "locomotion", "run", "cycle"},
		{"turntable", "orbit", "spin", "360"},
		{"uv", "uvs", "unwrap"},
		{"material", "shader", "pbr"},
		{"collision", "collider", "physics", "hull"},
		{"character", "avatar", "humanoid"},
		{"terrain", "landscape", "heightmap"},
		{"sprite", "spritesheet", "2d", "flipbook"},
		{"import", "load"},
		{"glb", "gltf"},
		{"repair", "fix", "clean", "cleanup"},
		{"hole", "holes", "watertight", "manifold"},
		{"smooth", "relax"},
		{"lightmap", "gi"},
		{"sky", "skybox", "hdri", "atmosphere"},
		{"reference", "concept", "turnaround"},
		{"compare", "diff", "difference"},
		{"retarget", "mocap", "bvh"},
		{"render", "picture", "screenshot", "png"},
		{"mobile", "phone", "web", "platform", "budget"},
		{"lipsync", "lip", "viseme", "dialogue"},
		{"blendshape", "shape", "morph", "expression", "expressions"},
		{"subtract", "boolean", "union", "intersect", "cut"},
		{"subdivide", "subdiv", "subdivision"},
		{"remesh", "retopology", "retopologize", "retopo", "topology"},
		{"pivot", "origin"},
		{"scatter", "distribute", "foliage"},
		{"merge", "join", "combine"},
		{"size", "resize", "downscale", "memory", "vram"},
		{"frame", "frames", "video", "mp4", "gif"},
		{"navmesh", "pathfinding", "navigation"},
		{"gamepad", "controller", "joystick"},
		{"join", "stitch"},
		{"place", "scatter", "distribute"},
		{"rust", "rusty"},
		{"weather", "rust", "grime", "wet"},
		{"ambient", "ambience"},
		{"fall", "drop"},
		{"measure", "height", "dimension"},
	} {
		stems := make([]string, len(group))
		for i, w := range group {
			stems[i] = helpStem(w)
		}
		for _, s := range stems {
			for _, o := range stems {
				addSynonym(s, o)
			}
		}
	}
	// These words also find the others, but not the other way round: a search for icon does not want a renderer.
	for word, others := range map[string]string{
		"thumbnail": "icon render preview", "lower": "decimate reduce", "shrink": "compress reduce", "small": "compress reduce", "compress": "optimize shrink",
		"cube": "box primitive", "primitive": "box cylinder", "cape": "cloth spring", "hair": "spring",
	} {
		for _, o := range strings.Fields(others) {
			addSynonym(helpStem(word), helpStem(o))
		}
	}
}

// addSynonym makes a query with the stem s find o too.
func addSynonym(s, o string) {
	if o != s && !slices.Contains(helpSynonyms[s], o) {
		helpSynonyms[s] = append(helpSynonyms[s], o)
	}
}

// helpTasks name the command to run for a task whose words its summary lacks, or that other summaries hold more often: a query with every one of words in this order, in any form helpStem gives the same stem and with any words between them, adds helpTaskBonus to the topic name. Words are as ReadSearchQuery gives them, so height map is heightmap.
var helpTasks = []struct{ words, name string }{
	{"recolor", "matswap"},
	{"change color", "matswap"},
	{"drop shadow", "texoutline"},
	{"human body", "gen mesh mannequin"},
	{"human base", "gen mesh mannequin"},
	{"base mesh", "gen mesh mannequin"},
	{"unwrap", "uv"},
	{"normal from heightmap", "texheight2normal"},
	{"heightmap to normal", "texheight2normal"},
	{"heightmap into normal", "texheight2normal"},
	{"heightmap from normal", "texnormal2height"},
	{"normal to heightmap", "texnormal2height"},
	{"normal into heightmap", "texnormal2height"},
	{"bake ao", "bakemaps"},
	{"controller button", "prompts"},
	{"gamepad button", "prompts"},
	{"walk cycle", "clip"},
	{"character walk", "clip"},
	{"character run", "clip"},
	{"character jump", "clip"},
	{"character attack", "clip"},
	{"character wave", "clip"},
	{"wave hand", "clip"},
	{"remove background", "texchroma"},
	{"basic shapes", "cad"},
	{"obj glb", "convert"},
	{"fbx glb", "convert"},
	{"stl glb", "convert"},
	{"glb obj", "export"},
	{"glb fbx", "export"},
	{"glb stl", "export"},
	{"hex bolt", "cad"},
	{"nut bolt", "cad"},
	{"bolt thread", "cad"},
	{"box", "cad"},
	{"cube", "cad"},
	{"cylinder", "cad"},
	{"sphere", "cad"},
}

// HelpTaskNames returns the topics helpTasks names for the words of a query.
func HelpTaskNames(words []string) []string {
	var names []string
	for _, t := range helpTasks {
		rest := words
		if !slices.ContainsFunc(helpWords(t.words), func(w string) bool {
			i := slices.IndexFunc(rest, func(r string) bool { return helpStem(r) == helpStem(w) })
			rest = rest[i+1:]
			return i < 0
		}) {
			names = append(names, t.name)
		}
	}
	return names
}

// helpWords splits s into lowercase words of letters and digits.
func helpWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// helpSuffixes are the endings helpStem strips, tried in order, each with what replaces it.
var helpSuffixes = [][2]string{
	{"ations", "ate"}, {"ation", "ate"}, {"ings", ""}, {"ing", ""}, {"ied", "y"}, {"ies", "y"}, {"able", ""}, {"ible", ""},
	{"less", ""}, {"ness", ""}, {"ly", ""}, {"ed", ""}, {"es", "e"}, {"s", ""},
}

// helpStem returns a stem of the lowercase word w good enough to match its other forms: tiles, tiling and tileable all give til, rigged gives rig, recolour gives recolor.
func helpStem(w string) string {
	// British and American spellings are one word.
	w = strings.Replace(w, "colour", "color", 1)
	for range 2 {
		for _, s := range helpSuffixes {
			stem, ok := strings.CutSuffix(w, s[0])
			if !ok || len(stem)+len(s[1]) < 3 || (s[0] == "s" && strings.HasSuffix(stem, "s")) {
				continue
			}
			w = stem + s[1]
			if (s[0] == "ed" || s[0] == "ing" || s[0] == "ings") && len(w) > 3 && w[len(w)-1] == w[len(w)-2] && !strings.ContainsRune("lsz", rune(w[len(w)-1])) {
				w = w[:len(w)-1]
			}
			break
		}
	}
	if len(w) > 3 && strings.HasSuffix(w, "e") {
		w = w[:len(w)-1]
	}
	return w
}

// helpDoc is a topic as Search scores it.
type helpDoc struct {
	name   string // the topic's name, or a generator's kind, such as barrel of gen mesh barrel
	stem   string // the stem of the name
	family string // the family of a generator, "" for a command
	tf     map[string]int
	flags  map[string]bool
	length int
}

// HelpIndex holds topics ready for Search.
type HelpIndex struct {
	Topics []HelpTopic
	docs   []helpDoc
	df     map[string]int // how many topics hold a stem
	length float64        // the average length of a topic
	said   *SaidIndex
}

// NewHelpIndex reads the words of topics.
func NewHelpIndex(topics []HelpTopic) *HelpIndex {
	x := &HelpIndex{Topics: topics, docs: make([]helpDoc, len(topics)), df: map[string]int{}}
	total := 0
	names := make([]string, len(topics))
	for i, t := range topics {
		names[i] = t.Name
		d := helpDoc{name: strings.ToLower(t.Name), tf: map[string]int{}, flags: map[string]bool{}}
		if f := strings.Fields(d.name); t.Generator && len(f) == 3 {
			d.family, d.name = f[1], f[2]
		}
		d.stem = helpStem(d.name)
		for _, w := range append([]string{d.name}, replacePhrases(helpWords(t.Summary), false)...) {
			d.tf[helpStem(w)]++
			d.length++
		}
		for _, f := range t.Flags {
			for _, w := range helpWords(f) {
				d.flags[helpStem(w)] = true
			}
		}
		for s := range d.tf {
			x.df[s]++
		}
		total += d.length
		x.docs[i] = d
	}
	x.said = NewSaidIndex(names)
	x.length = float64(total) / float64(max(len(topics), 1))
	return x
}

// Called reports whether a word of query is in the name of the topic at i or in one of its everyday phrases, rather than only in its summary or flags.
func (x *HelpIndex) Called(i int, query string) bool {
	return slices.ContainsFunc(helpWords(query), func(w string) bool {
		return len(w) >= 3 && strings.Contains(x.docs[i].name, w) || x.said.HoldsAt(i, w)
	})
}

// idf weighs the stem s by how few topics hold it.
func (x *HelpIndex) idf(s string) float64 {
	n, f := float64(len(x.docs)), float64(x.df[s])
	return math.Log(1 + (n-f+0.5)/(f+0.5))
}

// Search ranks the topics by how well their names, summaries and phrases match query and returns at most limit of them, best first, ties in the order of Topics; a topic that matches nothing of the query is left out.
func (x *HelpIndex) Search(query string, limit int) []HelpMatch {
	type term struct {
		stem, word string // word is the query's own word, "" for a synonym
		weight     float64
	}
	var terms []term
	weightOf := map[string]int{}
	add := func(stem, word string, w float64) {
		if i, ok := weightOf[stem]; ok {
			if w > terms[i].weight {
				terms[i].word, terms[i].weight = word, w
			}
			return
		}
		weightOf[stem] = len(terms)
		terms = append(terms, term{stem, word, w})
	}
	words := ReadSearchQuery(query).Words
	telling := 0 // words that are no stop words
	for _, w := range words {
		if !helpStopWords[w] {
			telling++
		}
	}
	// "make a boat" asks for a boat, "make the texture tile" for a tool.
	generate := len(words) > 1 && slices.Contains([]string{"make", "create", "build"}, words[0]) && (words[1] == "a" || words[1] == "an")
	families := map[string]bool{}
	pairs := map[string]bool{} // the stem of each two words in a row, written as one
	weight := 1.0
	for i, w := range words {
		if i > 0 && !helpStopWords[w] && !helpStopWords[words[i-1]] {
			pairs[helpStem(words[i-1]+w)] = true
		}
		if f := helpFamilyWords[w]; f != "" {
			families[f] = true
		}
		if helpPrepositions[w] && len(terms) > 0 {
			weight = helpAsideWeight
		}
		s := helpStem(w)
		// A query of nothing but stop words, such as kiln, is about them, and a number, such as a triangle count, is about nothing unless it has a synonym, as 360 does.
		if helpStopWords[w] && telling > 0 || !strings.ContainsFunc(w, unicode.IsLetter) && helpSynonyms[s] == nil {
			continue
		}
		generate = generate || helpGenerateWords[s]
		add(s, w, weight)
		for _, syn := range helpSynonyms[s] {
			add(syn, "", weight*helpSynonymWeight)
		}
	}
	if len(terms) == 0 && hanOnly(query) == "" {
		return nil
	}

	bonus := map[string]float64{}
	for _, name := range HelpTaskNames(words) {
		bonus[name] = helpTaskBonus
	}

	said := x.said.Scorer(query)
	var matches []HelpMatch
	for i, d := range x.docs {
		topic := x.Topics[i]
		score := 0.0
		for _, t := range terms {
			s := 0.0
			if tf := float64(d.tf[t.stem]); tf > 0 {
				s += x.idf(t.stem) * tf * (helpBM25K1 + 1) / (tf + helpBM25K1*(1-helpBM25B+helpBM25B*float64(d.length)/x.length))
			}
			if d.flags[t.stem] {
				s += helpFlagWeight * x.idf(t.stem)
			}
			switch {
			case d.stem == t.stem || d.name == t.word:
				s += helpNameExact
			case len(t.stem) >= 3 && (strings.HasPrefix(d.name, t.stem) || strings.HasSuffix(d.name, t.stem) || strings.HasSuffix(d.stem, t.stem)):
				s += helpNamePart
			case len(t.stem) >= 3 && strings.Contains(d.name, t.stem):
				s += helpNameInner
			}
			score += t.weight * s
		}
		if pairs[d.stem] {
			score += helpNameExact
		}
		if score > 0 && families[d.family] {
			score += helpFamilyMatch
		}
		phrases := said(i)
		if score == 0 && bonus[topic.Name] == 0 && phrases == 0 {
			continue
		}
		if topic.Core {
			score *= helpCoreBoost
		}
		// A query that is only the kind of a generator, such as rug, asks for it as much as for any tool.
		if j, ok := weightOf[d.stem]; topic.Generator && !generate && !(telling <= 1 && ok && terms[j].word != "") {
			score *= helpGeneratorCut
		}
		score += bonus[topic.Name] + phrases
		matches = append(matches, HelpMatch{Topic: i, Score: math.Round(score*1000) / 1000})
	}
	slices.SortStableFunc(matches, func(a, b HelpMatch) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}
