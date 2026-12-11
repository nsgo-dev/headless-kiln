package scene

import (
	"reflect"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// unwrapTextureNames gives every texture the materials of b draw back the name its image had in the file. NSGo Game names a texture it loads "image <n> (<image name>)" and writes Texture.Name back as the image's name, so each load and export of a model, which a kiln pipeline does once a step, wrapped the name once more, into "image 0 (image 0 (image 0 (hair)))".
func unwrapTextureNames(b *scenemodel.Built) {
	if b == nil {
		return
	}
	texType := reflect.TypeFor[*scenemodel.Texture]()
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := reflect.ValueOf(&d.Parts[pi].Material).Elem()
			for i := range m.NumField() {
				f := m.Field(i)
				if f.Type() != texType || f.IsNil() || !f.CanInterface() {
					continue
				}
				t := f.Interface().(*scenemodel.Texture)
				t.Name = imageName(t.Name)
			}
		}
	}
}

// imageName is name without the "image <n> (...)" wrappers NSGo Game puts around an image's name, "" when the image had none.
func imageName(name string) string {
	for {
		out, changed := unwrapImageOnce(name)
		if !changed {
			break
		}
		name = out
	}
	if isBareImageName(name) {
		return ""
	}
	return name
}

// unwrapImageOnce replaces each "image <n> (<x>)" in s, x with balanced parentheses, by x.
func unwrapImageOnce(s string) (string, bool) {
	var b strings.Builder
	changed := false
	for i := 0; i < len(s); {
		j := strings.Index(s[i:], "image ")
		if j < 0 {
			b.WriteString(s[i:])
			break
		}
		start := i + j
		b.WriteString(s[i:start])
		k := start + len("image ")
		digits := k
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		end := -1
		if k > digits && strings.HasPrefix(s[k:], " (") && (start == 0 || s[start-1] == '(') {
			depth := 0
			for q := k + 1; q < len(s); q++ {
				if s[q] == '(' {
					depth++
				} else if s[q] == ')' {
					depth--
					if depth == 0 {
						end = q
						break
					}
				}
			}
		}
		if end < 0 {
			b.WriteString(s[start:k])
			i = k
			continue
		}
		b.WriteString(s[k+2 : end])
		changed = true
		i = end + 1
	}
	return b.String(), changed
}

// isBareImageName reports whether s is "image <n>", the name NSGo Game gives an image that has none.
func isBareImageName(s string) bool {
	rest, ok := strings.CutPrefix(s, "image ")
	if !ok || rest == "" {
		return false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
