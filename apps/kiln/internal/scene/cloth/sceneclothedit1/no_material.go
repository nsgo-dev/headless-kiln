package sceneclothedit1

import (
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

const (
	// NoMaterialMetallic and NoMaterialRoughness are the matte surface kiln gives a mesh whose file has no material for it, as its .ply reader does.
	NoMaterialMetallic  = 0
	NoMaterialRoughness = 0.8
)

// MatteWithoutMaterial makes the parts an .stl or .obj model gives no material a plain matte surface. NSGo Game reads them as glTF primitives without a material, which glTF draws as full metal; a model written from them would state that as the material the file asked for.
func (s *Scene) MatteWithoutMaterial() {
	if s == nil || s.Built == nil || s.Doc == nil {
		return
	}
	bare := map[string]bool{}
	for _, l := range s.Doc.Layers {
		sceneformat.WalkObjects(l.Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if ext := strings.ToLower(path.Ext(o.Model)); ext == ".stl" || ext == ".obj" {
				if doc, err := s.Assets.Model(o.Model); err == nil && slices.ContainsFunc(doc.Meshes, meshWithoutMaterial) {
					bare[o.ID] = true
				}
			}
			return true
		})
	}
	for _, d := range s.Built.Drawables {
		if d == nil || !bare[d.Object] {
			continue
		}
		for i := range d.Parts {
			m := &d.Parts[i].Material
			// glTF's defaults, which no .mtl entry reads as.
			if m.MetallicRoughnessTexture == nil && m.BaseColorTexture == nil && m.Metallic == 1 && m.Roughness == 1 && m.BaseColor == (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
				m.Metallic, m.Roughness = NoMaterialMetallic, NoMaterialRoughness
			}
		}
	}
}

func meshWithoutMaterial(m gltf.Mesh) bool {
	return slices.ContainsFunc(m.Primitives, func(p gltf.Primitive) bool { return p.Material < 0 })
}
