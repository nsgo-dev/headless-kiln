// Package blendgen evaluates Blender's generate and cache modifiers on a .blend mesh: Bevel, Boolean, Build, Decimate, Mesh Cache, Mesh Sequence Cache, Multiresolution, Ocean, Remesh (Voxel), Screw, Skin, Solidify, Subdivision Surface and Wireframe. Each makes the mesh, or moves its vertices, as Blender's does, carrying each element's attributes along from the element it comes from.
//
// The evaluators are written from Blender's manual and from the meshes Blender itself evaluates for the fixtures the scripts in testdata/gen make, which the tests compare against; no Blender source was read to write them. Subdivision Surface and Multiresolution refine through the subdiv package, which follows OpenSubdiv, and Boolean cuts through the cadcore package's mesh boolean.
package blendgen

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Modifiers evaluate the generate and cache modifiers by blend.Modifier.Kind, as blend.Modifiers do the others: each takes the object, the mesh the modifiers before it made and the modifier, and returns the mesh it makes. A setting an evaluator does not cover is an error naming it, which the importer reports.
var Modifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){
	"bevel":        Bevel,
	"boolean":      Boolean,
	"build":        Build,
	"decimate":     Decimate,
	"meshcache":    MeshCache,
	"meshseqcache": MeshSequenceCache,
	"multires":     Multires,
	"ocean":        Ocean,
	"remesh":       Remesh,
	"screw":        Screw,
	"skin":         Skin,
	"solidify":     Solidify,
	"subsurf":      Subsurf,
	"volumetomesh": VolumeToMesh,
	"wireframe":    Wireframe,
}

// frame is the scene frame md is evaluated at, 1 when it has no scene.
func frame(md blend.Modifier) float64 {
	if md.Scene == nil {
		return 1
	}
	return md.Scene.Frame
}

// fps is the scene's frame rate, 24 when it has no scene.
func fps(md blend.Modifier) float64 {
	if md.Scene == nil || md.Scene.FPS <= 0 {
		return 24
	}
	return md.Scene.FPS
}

// groupWeights returns each vertex's weight in o's vertex group name, inverted when asked; a vertex outside the group weighs 0. It is nil, every vertex taking the modifier in full, when name is empty or names no group.
func groupWeights(o *blend.Object, m *blend.Mesh, name string, invert bool) []float64 {
	groups := o.VertexGroups
	if len(m.VertexGroups) > 0 {
		groups = m.VertexGroups
	}
	g := slices.Index(groups, name)
	if name == "" || g < 0 {
		return nil
	}
	out := make([]float64, len(m.Positions))
	for v := range out {
		if v < len(m.Weights) {
			for _, w := range m.Weights[v] {
				if w.Group == g {
					out[v] = float64(w.Weight)
				}
			}
		}
		if invert {
			out[v] = 1 - out[v]
		}
	}
	return out
}

func f64(p [3]float32) [3]float64 { return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])} }

func f32(p [3]float64) [3]float32 { return [3]float32{float32(p[0]), float32(p[1]), float32(p[2])} }
