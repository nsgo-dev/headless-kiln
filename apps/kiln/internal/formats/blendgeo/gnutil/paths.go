package gnutil

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Get Nested Bundle Paths lists the paths of a bundle's leaves, sorted by their bytes. A nested bundle is a leaf when it is typed, holding a string item named Type, and is otherwise gone into; an untyped empty bundle has no leaves. As files saved from Blender 5.2 evaluate it.

// The node's Mode and Pattern Mode menus, as files store them; its Data Type menu stores socket type numbers.
const (
	modeAll        = 0
	modeBundleType = 1
	modeDataType   = 2

	patternExact    = 0
	patternWildcard = 1
)

// typeItem is the name of the item that gives a bundle its type.
const typeItem = "Type"

// nestedBundlePaths lists the paths of the leaves of its Bundle input that its mode picks: all of them, the typed bundles whose type matches Bundle Type, or the leaves of Data Type, typed bundles being bundles.
func nestedBundlePaths(x *gn.Exec) error {
	b, err := bundleIn(x)
	if err != nil {
		return err
	}
	menus := make([]int32, 3)
	for i, k := range []string{"Mode", "Pattern Mode", "Data Type"} {
		m, err := x.Single(k, gn.TMenu)
		if err != nil {
			return err
		}
		menus[i] = m.I[0]
	}
	pattern, err := x.Single("Bundle Type", gn.TString)
	if err != nil {
		return err
	}
	var paths []string
	walkLeaves(b, "", func(path string, v gn.Value) {
		switch menus[0] {
		case modeAll:
		case modeBundleType:
			t, ok := bundleType(v)
			if !ok || !matchType(t, pattern.S[0], menus[1] == patternWildcard) {
				return
			}
		case modeDataType:
			if v.Type != gn.Type(menus[2]) {
				return
			}
		default:
			return
		}
		paths = append(paths, path)
	})
	slices.Sort(paths)
	list := gn.NewArray(gn.TString, len(paths))
	copy(list.S, paths)
	x.Set("Paths", gn.ListValue(list))
	return nil
}

// walkLeaves calls leaf for each leaf of b with its path under prefix.
func walkLeaves(b *gn.Bundle, prefix string, leaf func(path string, v gn.Value)) {
	for _, it := range b.Items {
		path := prefix + it.Name
		if _, typed := bundleType(it.Value); it.Value.Bundle != nil && !typed {
			walkLeaves(it.Value.Bundle, path+"/", leaf)
			continue
		}
		leaf(path, it.Value)
	}
}

// bundleType returns the type of a typed bundle, false for any other value.
func bundleType(v gn.Value) (string, bool) {
	if v.Bundle == nil {
		return "", false
	}
	t, ok := v.Bundle.Get(typeItem)
	if !ok || t.Type != gn.TString || t.Field == nil || !t.Field.IsSingle() {
		return "", false
	}
	return t.Field.Value().S[0], true
}

// matchType reports whether type t matches pattern p, which matches nothing when empty; a wildcard pattern's first star stands for any run of characters, the rest of it matched as it is.
func matchType(t, p string, wildcard bool) bool {
	if p == "" {
		return false
	}
	if wildcard {
		if pre, suf, ok := strings.Cut(p, "*"); ok {
			return strings.HasPrefix(t, pre) && strings.HasSuffix(t, suf)
		}
	}
	return t == p
}
