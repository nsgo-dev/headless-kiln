package scenelod

import (
	"reflect"
	"strings"
	"sync"
	"weak"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// unwrappedTextures holds the textures unwrapTextureNames has named, so a texture two materials share, or NSGo Game's asset cache hands to a later build, loses its wrapper once.
var unwrappedTextures sync.Map

// unwrapTextureNames gives every texture the materials of b draw back the name its image had in the file. NSGo Game names a texture it loads "image <n> (<image name>)", or "image <n>" for an image without one. ExportGLB writes the image's own name back for a texture whose name is still that label (https://github.com/nsgo-dev/nsgo-game/issues/3919), but that name is unexported (gltfImageName, pkg/scenemodel/build.go:605-606), and Kiln's USD and MaterialX texture names and the names it derives from a texture read Texture.Name. It takes off the one wrapper the load just added, and only that: a name an image really has, even one shaped like a wrapper, stays as it is. Every *scenemodel.Texture a Material holds is one of its own fields.
func UnwrapTextureNames(b *scenemodel.Built) {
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
				if _, done := unwrappedTextures.LoadOrStore(weak.Make(t), struct{}{}); done {
					continue
				}
				t.Name = imageName(t.Name)
			}
		}
	}
}

// imageName is name without the "image <n> (...)" wrapper NSGo Game puts around an image's name when it loads it, "" for the "image <n>" it gives an image without one, and name itself when it is neither, as for a texture kiln made.
func imageName(name string) string {
	rest, ok := strings.CutPrefix(name, "image ")
	if !ok {
		return name
	}
	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits == 0 {
		return name
	}
	if digits == len(rest) {
		return ""
	}
	inner, ok := strings.CutPrefix(rest[digits:], " (")
	if !ok || !strings.HasSuffix(inner, ")") {
		return name
	}
	// The image's own name runs to the last ")", whatever parentheses it holds.
	return inner[:len(inner)-1]
}
