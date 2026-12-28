package sceneface

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ShapeSetReport is how a model's morph target names meet a named set that face capture and engines bind by name, such as ARKit's 52.
type ShapeSetReport struct {
	Set      string        `json:"set"`
	Expected int           `json:"expected"`
	Present  []string      `json:"present"`
	Misnamed []ShapeRename `json:"misnamed,omitempty"`
	Missing  []string      `json:"missing,omitempty"`
	Extra    []string      `json:"extra,omitempty"`
	// Map is the -map value of kiln shape rename that gives Misnamed their set names.
	Map string `json:"map,omitempty"`
	// OffHead are the set's shapes that move mostly what the model's head bone does not carry.
	OffHead *ShapesOffHead `json:"offHead,omitempty"`
}

// ShapeSetNames returns the names of shape set set: arkit or visemes.
func ShapeSetNames(set string) ([]string, bool) {
	switch set {
	case "arkit":
		return scenecore1.ARKitShapeNames, true
	case "visemes":
		return scenecore1.VisemeShapeNames, true
	}
	return nil, false
}

// CheckShapeSet matches the morph target names on b's visible drawables against set. A name equal to a set name is present; one that differs only in case, separators, a namespace prefix such as Maya's blendShape1., a viseme_ prefix or the side written as _L, .L or Left is misnamed and gets a rename; set names neither match are missing, and the model's other names are extra.
func CheckShapeSet(b *scenemodel.Built, set string) (ShapeSetReport, error) {
	want, ok := ShapeSetNames(set)
	rep := ShapeSetReport{Set: set, Expected: len(want), Present: []string{}}
	if !ok {
		return rep, fmt.Errorf("unknown shape set %q (want arkit or visemes)", set)
	}
	var have []string
	for _, s := range ListMorphShapes(b) {
		have = append(have, s.Name)
	}
	used := map[string]bool{}
	var unmatched []string
	for _, w := range want {
		if slices.Contains(have, w) {
			rep.Present = append(rep.Present, w)
			used[w] = true
		} else {
			unmatched = append(unmatched, w)
		}
	}
	var maps []string
	for _, w := range unmatched {
		key := shapeSetKey(w)
		i := slices.IndexFunc(have, func(h string) bool { return !used[h] && shapeSetKey(h) == key })
		if i < 0 {
			rep.Missing = append(rep.Missing, w)
			continue
		}
		used[have[i]] = true
		rep.Misnamed = append(rep.Misnamed, ShapeRename{Old: have[i], New: w})
		maps = append(maps, have[i]+"="+w)
	}
	for _, h := range have {
		if !used[h] {
			rep.Extra = append(rep.Extra, h)
		}
	}
	rep.Map = strings.Join(maps, ",")
	matched := slices.Clone(rep.Present)
	for _, m := range rep.Misnamed {
		matched = append(matched, m.Old)
	}
	rep.OffHead = findShapesOffHead(b, matched)
	return rep, nil
}

// shapeSetKey folds name to what CheckShapeSet compares: lower-case letters and digits after any namespace prefix and viseme prefix, with the side, if any, after a bar.
func shapeSetKey(name string) string {
	side := ""
	n := strings.TrimSpace(name)
	if len(n) >= 2 && strings.ContainsRune("._- ", rune(n[len(n)-2])) {
		switch n[len(n)-1] {
		case 'L', 'l':
			side, n = "left", n[:len(n)-2]
		case 'R', 'r':
			side, n = "right", n[:len(n)-2]
		}
	}
	if i := strings.LastIndexAny(n, ".:|"); i >= 0 {
		n = n[i+1:]
	}
	var sb strings.Builder
	for _, r := range n {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(unicode.ToLower(r))
		}
	}
	k := strings.TrimPrefix(sb.String(), "viseme")
	if side == "" {
		for _, s := range []string{"left", "right"} {
			if strings.HasSuffix(k, s) && len(k) > len(s) {
				side, k = s, strings.TrimSuffix(k, s)
				break
			}
		}
	}
	return k + "|" + side
}
