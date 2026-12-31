package sceneclothedit1

import (
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// modelLoaders is how many models ownModelVertices loads at once, as many as scenemodel.Build does.
const modelLoaders = 4

// ownModelVertices loads the models of doc and gives every primitive of each its own vertex and index slices. NSGo Game hands one slice to all primitives that read the same accessor, which exporters write for parts with equal data, while kiln's tools change a part's vertices in place: without this, moving the UVs of one part would move those of another. A model that does not load is left for the build to report.
func (s *Scene) ownModelVertices(doc *sceneformat.SceneDoc) {
	seen := map[string]bool{"": true}
	slots := make(chan struct{}, modelLoaders)
	var wg sync.WaitGroup
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if seen[o.Model] {
			return
		}
		seen[o.Model] = true
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if d, err := s.Assets.Model(path); err == nil {
				ownVertices(d)
			}
		}(o.Model)
	})
	wg.Wait()
}

// ownVertices copies each vertex or index slice of d's primitives that an earlier primitive or attribute holds too. Morph target deltas stay shared, as tools replace them whole.
func ownVertices(d *gltf.Document) {
	held := make(map[any]bool)
	for mi := range d.Meshes {
		for pi := range d.Meshes[mi].Primitives {
			p := &d.Meshes[mi].Primitives[pi]
			own(held, &p.Positions)
			own(held, &p.Normals)
			own(held, &p.Tangents)
			own(held, &p.Indices)
			own(held, &p.TexCoords0)
			own(held, &p.TexCoords1)
			ownSets(held, p.TexCoords, p.TexCoords0, p.TexCoords1)
			own(held, &p.Colors0)
			ownSets(held, p.Colors, p.Colors0)
			own(held, &p.Joints0)
			ownSets(held, p.Joints, p.Joints0)
			own(held, &p.Weights0)
			ownSets(held, p.Weights, p.Weights0)
			for name, c := range p.Custom {
				own(held, &c.Data)
				p.Custom[name] = c
			}
		}
	}
}

// own replaces *s with a copy when held has it, and adds it to held otherwise.
func own[T any](held map[any]bool, s *[]T) {
	if len(*s) == 0 {
		return
	}
	if held[&(*s)[0]] {
		*s = slices.Clone(*s)
	}
	held[&(*s)[0]] = true
}

// ownSets gives the first of sets the slices of the single-set fields, which gltf.Primitive documents as the same, and owns the rest.
func ownSets[T any](held map[any]bool, sets [][]T, fields ...[]T) {
	for i := range sets {
		if i < len(fields) {
			sets[i] = fields[i]
		} else {
			own(held, &sets[i])
		}
	}
}
