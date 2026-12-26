package clicore

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// HelpTopic is one entry kiln help -search ranks: a command of the table, or an entry a catalog command adds, such as one kind of kiln gen.
type HelpTopic struct {
	// Name is what the agent runs after kiln, such as "lodgen".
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
	// Topic is the index of the topic in the slice SearchHelp was given.
	Topic int
	// Score is higher for a better match, rounded to three decimals.
	Score float64
}

// Weights of SearchHelp's scoring, a BM25 ranking of the summaries with bonuses for the name.
const (
	helpBM25K1        = 1.2
	helpBM25B         = 0.75
	helpSynonymWeight = 0.5  // a synonym of a query word counts half as much as the word
	helpFlagWeight    = 0.3  // a flag named like a query word counts this share of the word's IDF
	helpNameExact     = 8.0  // the name is the word
	helpNameWord      = 4.0  // a word of the name is the word, such as carpet in gen tex carpet
	helpNamePart      = 3.0  // a word of the name starts or ends with the word, such as decimate in meshdecimate
	helpNameInner     = 0.5  // the word is only inside a word of the name, such as rug in corrugated, which is no whole word
	helpCoreBoost     = 1.3  // the overview lists the topic
	helpGeneratorCut  = 0.55 // a generator, when the query does not ask to generate
	helpTaskBonus     = 12.0 // helpTasks names the topic for the query
)

// helpStopWords are query words too common to say what the task is.
var helpStopWords = map[string]bool{}

// helpGenerateWords in a query ask for something to be generated, so generators keep their score.
var helpGenerateWords = map[string]bool{}

// helpSynonyms maps the stem of a word to the stems of the words that mean the same to kiln.
var helpSynonyms = map[string][]string{}

func init() {
	for _, w := range strings.Fields("a an the my our your this that these those it its i me we us you for to of with without and or in on onto into from by be is are was as at so some any all each every can could should would will how do does doing get got use using want need needs please kiln file files new one make create") {
		helpStopWords[w] = true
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
	} {
		stems := make([]string, len(group))
		for i, w := range group {
			stems[i] = helpStem(w)
		}
		for _, s := range stems {
			for _, o := range stems {
				if o != s && !slices.Contains(helpSynonyms[s], o) {
					helpSynonyms[s] = append(helpSynonyms[s], o)
				}
			}
		}
	}
}

// helpTasks name the command to run for a task whose words its summary lacks, or that other summaries hold more often: a query with every one of words, in any form helpStem gives the same stem, adds helpTaskBonus to the topic name.
var helpTasks = []struct{ words, name string }{
	{"recolor", "matswap"},
	{"change color", "matswap"},
	{"drop shadow", "texshadow"},
	{"human body", "meshmannequin"},
	{"human base", "meshmannequin"},
	{"base mesh", "meshmannequin"},
	{"unwrap", "uv"},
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

// helpDoc is a topic as SearchHelp scores it.
type helpDoc struct {
	name   string
	stem   string   // the stem of the name
	words  []string // the words of the name
	tf     map[string]int
	flags  map[string]bool
	length int
}

// SearchHelp ranks topics by how well they match query and returns at most limit of them, best first, ties in the order of topics; a topic that matches no word of the query is left out.
func SearchHelp(topics []HelpTopic, query string, limit int) []HelpMatch {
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
	generate := false
	asked := map[string]bool{}
	for _, w := range helpWords(query) {
		asked[helpStem(w)] = true
		if helpStopWords[w] {
			continue
		}
		s := helpStem(w)
		generate = generate || helpGenerateWords[s]
		add(s, w, 1)
		for _, syn := range helpSynonyms[s] {
			add(syn, "", helpSynonymWeight)
		}
	}
	if len(terms) == 0 {
		return nil
	}

	docs := make([]helpDoc, len(topics))
	df := map[string]int{}
	total := 0
	for i, t := range topics {
		d := helpDoc{name: strings.ToLower(t.Name), stem: helpStem(strings.ToLower(t.Name)), words: helpWords(t.Name), tf: map[string]int{}, flags: map[string]bool{}}
		for _, w := range append(helpWords(t.Name), helpWords(t.Summary)...) {
			d.tf[helpStem(w)]++
			d.length++
		}
		for _, f := range t.Flags {
			for _, w := range helpWords(f) {
				d.flags[helpStem(w)] = true
			}
		}
		for s := range d.tf {
			df[s]++
		}
		total += d.length
		docs[i] = d
	}
	n := float64(len(docs))
	avg := float64(total) / n
	idf := func(s string) float64 {
		f := float64(df[s])
		return math.Log(1 + (n-f+0.5)/(f+0.5))
	}

	bonus := map[string]float64{}
	for _, t := range helpTasks {
		if !slices.ContainsFunc(helpWords(t.words), func(w string) bool { return !asked[helpStem(w)] }) {
			bonus[t.name] = helpTaskBonus
		}
	}

	var matches []HelpMatch
	for i, d := range docs {
		score := 0.0
		for _, t := range terms {
			s := 0.0
			if tf := float64(d.tf[t.stem]); tf > 0 {
				s += idf(t.stem) * tf * (helpBM25K1 + 1) / (tf + helpBM25K1*(1-helpBM25B+helpBM25B*float64(d.length)/avg))
			}
			if d.flags[t.stem] {
				s += helpFlagWeight * idf(t.stem)
			}
			switch {
			case d.stem == t.stem || d.name == t.word:
				s += helpNameExact
			case slices.ContainsFunc(d.words, func(w string) bool { return helpStem(w) == t.stem }):
				s += helpNameWord
			case len(t.stem) >= 3 && slices.ContainsFunc(d.words, func(w string) bool {
				return strings.HasPrefix(w, t.stem) || strings.HasSuffix(w, t.stem) || strings.HasSuffix(helpStem(w), t.stem)
			}):
				s += helpNamePart
			case len(t.stem) >= 3 && strings.Contains(d.name, t.stem):
				s += helpNameInner
			}
			score += t.weight * s
		}
		if score == 0 && bonus[topics[i].Name] == 0 {
			continue
		}
		if topics[i].Core {
			score *= helpCoreBoost
		}
		if topics[i].Generator && !generate {
			score *= helpGeneratorCut
		}
		score += bonus[topics[i].Name]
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
