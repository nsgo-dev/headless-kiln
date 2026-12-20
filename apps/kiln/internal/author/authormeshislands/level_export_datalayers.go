package authormeshislands

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// LevelDataLayerMatchers are the ways a -data-layers rule picks level objects: by one of the object's groups, by its level object ID (a path.Match glob such as ruin_*), or by the scene layer it sits in.
var LevelDataLayerMatchers = []string{"group", "id", "layer"}

// levelDataLayerEditor is the state word of a rule that marks its layer editor-only.
const levelDataLayerEditor = "editor"

// LevelDataLayerRule puts the level objects one matcher picks into a named NSGo Game data layer: Spec is the rule as given, for messages; Match is one of LevelDataLayerMatchers and Value the group, ID glob or scene layer it matches; State is the layer's initial state, empty for NSGo Game's default (active), and EditorOnly marks the layer editor-only.
type LevelDataLayerRule struct {
	Spec       string
	Layer      string
	Match      string
	Value      string
	State      sceneformat.DataLayerState
	EditorOnly bool
}

// LevelDataLayerReport is one data layer of the NSGo Game level: its declaration and the objects that joined it, in level order, each with its subtree.
type LevelDataLayerReport struct {
	Name       string   `json:"name"`
	State      string   `json:"state"`
	EditorOnly bool     `json:"editorOnly,omitempty"`
	Objects    []string `json:"objects"`
}

// ParseLevelDataLayers parses -data-layers: comma-separated layer=matcher:value[:state] rules, the matcher one of LevelDataLayerMatchers and the state unloaded, loaded, active or editor. A layer may take several rules, which must not give it different states.
func ParseLevelDataLayers(spec string) ([]LevelDataLayerRule, error) {
	var rules []LevelDataLayerRule
	for raw := range strings.SplitSeq(spec, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		name, rest, ok := strings.Cut(raw, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("%q: want layer=matcher:value[:state]", raw)
		}
		match, value, ok := strings.Cut(rest, ":")
		if !ok || !slices.Contains(LevelDataLayerMatchers, match) {
			return nil, fmt.Errorf("%q: the matcher must be one of %s, as in %s=group:%s", raw, strings.Join(LevelDataLayerMatchers, ", "), name, name)
		}
		r := LevelDataLayerRule{Spec: raw, Layer: name, Match: match, Value: value}
		if v, st, ok := strings.Cut(value, ":"); ok {
			r.Value = v
			switch s := sceneformat.DataLayerState(st); s {
			case sceneformat.DataLayerUnloaded, sceneformat.DataLayerLoaded, sceneformat.DataLayerActive:
				r.State = s
			case levelDataLayerEditor:
				r.EditorOnly = true
			default:
				return nil, fmt.Errorf("%q: state %q: want unloaded, loaded, active or editor", raw, st)
			}
		}
		if r.Value == "" {
			return nil, fmt.Errorf("%q: %s needs a value", raw, match)
		}
		if match == "id" {
			if _, err := path.Match(r.Value, ""); err != nil {
				return nil, fmt.Errorf("%q: bad glob: %w", raw, err)
			}
		}
		rules = append(rules, r)
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("no rules: want layer=matcher:value[:state], as in night=group:night")
	}
	states := map[string]sceneformat.DataLayerState{}
	for _, r := range rules {
		if r.State == "" {
			continue
		}
		if st, ok := states[r.Layer]; ok && st != r.State {
			return nil, fmt.Errorf("%q: data layer %q is already %s", r.Spec, r.Layer, st)
		}
		states[r.Layer] = r.State
	}
	return rules, nil
}

// levelDataLayers is the data layers the NSGo Game level declares and the layers each level node joins.
type levelDataLayers struct {
	decls   []sceneformat.DataLayerDoc
	members [][]string
	report  []LevelDataLayerReport
	diags   []diag.Diagnostic
}

// dataLayers declares the scene's own data layers, which the level keeps with each object's memberships, then the rules' layers, and puts each node a rule matches into its layer unless an ancestor is already in it, since NSGo Game unloads and pauses an object's whole subtree with it. It reports a rule that matches nothing, and an object in two layers, which exists only while both allow it.
func (lv *level) dataLayers(src []sceneformat.DataLayerDoc, rules []LevelDataLayerRule) (*levelDataLayers, error) {
	dl := &levelDataLayers{decls: slices.Clone(src), members: make([][]string, len(lv.nodes))}
	for i, n := range lv.nodes {
		if n.doc != nil {
			dl.members[i] = slices.Clone(n.doc.DataLayers)
		}
	}
	srcDeclared := map[string]bool{}
	for _, d := range src {
		srcDeclared[d.Name] = true
	}
	ruleDecl := map[string]int{}
	for _, r := range rules {
		if srcDeclared[r.Layer] {
			return nil, fmt.Errorf("-data-layers %q: the scene already declares data layer %q", r.Spec, r.Layer)
		}
		k, ok := ruleDecl[r.Layer]
		if !ok {
			k = len(dl.decls)
			ruleDecl[r.Layer] = k
			dl.decls = append(dl.decls, sceneformat.DataLayerDoc{Name: r.Layer})
			dl.report = append(dl.report, LevelDataLayerReport{Name: r.Layer, Objects: []string{}})
		}
		d := &dl.decls[k]
		if r.State != "" {
			d.State = r.State
		}
		d.EditorOnly = d.EditorOnly || r.EditorOnly
	}
	// inherited is the layers a node is in through itself and its ancestors; parents come before their children in lv.nodes, so a parent's is final when its children are reached.
	inherited := make([][]string, len(lv.nodes))
	matched := make([]bool, len(rules))
	for i, n := range lv.nodes {
		if n.parent >= 0 {
			inherited[i] = slices.Clone(inherited[n.parent])
		}
		for _, name := range dl.members[i] {
			if !slices.Contains(inherited[i], name) {
				inherited[i] = append(inherited[i], name)
			}
		}
		added := false
		for ri, r := range rules {
			if !levelRuleMatches(r, n) {
				continue
			}
			matched[ri] = true
			if slices.Contains(inherited[i], r.Layer) {
				continue
			}
			inherited[i] = append(inherited[i], r.Layer)
			dl.members[i] = append(dl.members[i], r.Layer)
			added = true
			rep := &dl.report[ruleDecl[r.Layer]-len(src)]
			rep.Objects = append(rep.Objects, n.name)
		}
		// Only a node that joins a layer itself is reported, not each child that inherits the overlap from it.
		if added && len(inherited[i]) > 1 {
			dl.diags = append(dl.diags, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLevelDataLayerOverlap, Stage: diag.StageExport, Object: n.name, Message: fmt.Sprintf("%s is in data layers %s, so it exists only while every one of them allows it", n.name, strings.Join(inherited[i], ", ")), Fix: "narrow the rules so each object joins one layer, or give the layers a parent chain in the scene's dataLayers"})
		}
	}
	for ri, r := range rules {
		if !matched[ri] {
			dl.diags = append(dl.diags, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLevelDataLayerEmpty, Stage: diag.StageExport, Message: fmt.Sprintf("-data-layers %q matches no level object, so data layer %s gets none from it", r.Spec, r.Layer), Fix: levelRuleFix(r)})
		}
	}
	for k := range dl.report {
		d := dl.decls[len(src)+k]
		dl.report[k].State = string(d.EffectiveState())
		dl.report[k].EditorOnly = d.EditorOnly
	}
	return dl, nil
}

// levelRuleMatches reports whether rule r picks node n: a layer rule its top-level objects only, as their children go with them.
func levelRuleMatches(r LevelDataLayerRule, n levelNode) bool {
	switch r.Match {
	case "group":
		return n.doc != nil && slices.Contains(n.doc.Groups, r.Value)
	case "id":
		ok, _ := path.Match(r.Value, n.name)
		return ok
	case "layer":
		return n.parent < 0 && n.layer == r.Value
	}
	return false
}

func levelRuleFix(r LevelDataLayerRule) string {
	switch r.Match {
	case "group":
		return fmt.Sprintf("add %s to the groups of the objects it should hold", r.Value)
	case "id":
		return "match the level's object IDs, the scene's with characters other than letters, digits, _ and - replaced by _"
	}
	return "name one of the scene's layers"
}
