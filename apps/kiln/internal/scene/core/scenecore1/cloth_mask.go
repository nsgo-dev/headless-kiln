package scenecore1

import (
	"maps"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// withCustomAttribute returns a copy of custom, a render3d.Mesh.Custom, with the FLOAT attribute name of components values per vertex set to values, which ExportGLB writes as an accessor of that name.
func WithCustomAttribute(custom map[string]render3d.VertexAttribute, name string, components int, values []float32) map[string]render3d.VertexAttribute {
	out := maps.Clone(custom)
	if out == nil {
		out = map[string]render3d.VertexAttribute{}
	}
	out[name] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: components, Data: values}
	return out
}
