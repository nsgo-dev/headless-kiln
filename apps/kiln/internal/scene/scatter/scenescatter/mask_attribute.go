package scenescatter

import (
	"maps"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// MaskMesh moves the four-channel shader mask a generator keeps in m's linear colours into the custom FLOAT VEC4 vertex attribute attr, whose name starts with an underscore, and clears the colours. glTF multiplies COLOR_0 into the base colour, so a mask written there tints the surface in every viewer and engine, while loaders that do not know an underscore-prefixed attribute ignore it. A mesh without colours is returned unchanged; m's Custom map is copied, not modified. NSGo Game's SimplifyMesh and Subdivide still drop custom attributes (https://github.com/nsgo-dev/nsgo-game/issues/4124).
func MaskMesh(m render3d.Mesh, attr string) render3d.Mesh {
	if len(m.LinearColors) == 0 {
		return m
	}
	data := make([]float32, 0, 4*len(m.LinearColors))
	for _, c := range m.LinearColors {
		data = append(data, c.X, c.Y, c.Z, c.W)
	}
	custom := make(map[string]render3d.VertexAttribute, len(m.Custom)+1)
	maps.Copy(custom, m.Custom)
	custom[attr] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: 4, Data: data}
	m.Custom, m.LinearColors = custom, nil
	return m
}

// MaskAttributeName returns attr when m carries that custom attribute, as MaskMesh writes it, else "".
func MaskAttributeName(m render3d.Mesh, attr string) string {
	if _, ok := m.Custom[attr]; ok {
		return attr
	}
	return ""
}
