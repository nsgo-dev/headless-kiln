package scenecore3

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FindModelClip returns the embedded clip of b that selector names: the first of that name in model ID order, an unnamed one as animation<N>, else the one at that 0-based index in the same order.
func FindModelClip(b *scenemodel.Built, selector string) (*scenemodel.Model, *gltf.Animation, bool) {
	clips, names := modelClips(b)
	if i := animclipsel.Find(names, selector); i >= 0 {
		return clips[i].model, clips[i].anim, true
	}
	return nil, nil, false
}

// ResolveClip returns the name of the clip FindModelClip finds for selector, for code that goes on by name; selector itself when it finds none, or one whose name finds another.
func ResolveClip(b *scenemodel.Built, selector string) string {
	_, names := modelClips(b)
	if i := animclipsel.Find(names, selector); i >= 0 && animclipsel.Find(names, names[i]) == i {
		return names[i]
	}
	return selector
}

type modelClip struct {
	model *scenemodel.Model
	anim  *gltf.Animation
}

func modelClips(b *scenemodel.Built) (clips []modelClip, names []string) {
	if b == nil {
		return nil, nil
	}
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for ai := range m.Doc.Animations {
			a := &m.Doc.Animations[ai]
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			clips, names = append(clips, modelClip{m, a}), append(names, name)
		}
	}
	return clips, names
}

// collectAllNodes returns every unique scene3d.Node reachable from b's objects, layers, drawables, skins and models, in deterministic root-first order.
func CollectAllNodes(b *scenemodel.Built) []*scene3d.Node {
	if b == nil {
		return nil
	}
	var roots []*scene3d.Node
	seenRoot := map[*scene3d.Node]bool{}
	addRoot := func(n *scene3d.Node) {
		if n == nil {
			return
		}
		for n.Parent() != nil {
			n = n.Parent()
		}
		if !seenRoot[n] {
			seenRoot[n] = true
			roots = append(roots, n)
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		addRoot(d.Node)
		if d.Skin != nil {
			for _, j := range d.Skin.Joints {
				addRoot(j)
			}
		}
	}
	for _, sk := range b.Skins {
		if sk != nil {
			for _, j := range sk.Joints {
				addRoot(j)
			}
		}
	}
	objIDs := make([]string, 0, len(b.Objects))
	for id := range b.Objects {
		objIDs = append(objIDs, id)
	}
	slices.Sort(objIDs)
	for _, id := range objIDs {
		addRoot(b.Objects[id])
	}
	layerIDs := make([]string, 0, len(b.Layers))
	for id := range b.Layers {
		layerIDs = append(layerIDs, id)
	}
	slices.Sort(layerIDs)
	for _, id := range layerIDs {
		addRoot(b.Layers[id])
	}
	modelIDs := make([]string, 0, len(b.Models))
	for id := range b.Models {
		modelIDs = append(modelIDs, id)
	}
	slices.Sort(modelIDs)
	for _, id := range modelIDs {
		if m := b.Models[id]; m != nil {
			for _, n := range m.Nodes {
				addRoot(n)
			}
		}
	}

	var out []*scene3d.Node
	seen := map[*scene3d.Node]bool{}
	for _, r := range roots {
		r.Walk(func(n *scene3d.Node) bool {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
			return true
		})
	}
	return out
}

func DrawableLabel(d *scenemodel.Drawable) string {
	if d.Node != nil && d.Node.Name != "" {
		return d.Node.Name
	}
	return d.Object
}
