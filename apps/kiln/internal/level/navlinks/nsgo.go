package navlinks

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Group tags every object Apply writes, so a later run replaces them.
const Group = "kiln_navlinks"

// RootID is the object that holds the link objects.
const RootID = "navlinks"

// Objects is the navlinks object holding one child per link: each stands at its link's start, and its nav_link component reaches to the end from there, so moving or instancing the object carries both endpoints (sceneformat.NavLinkComponent). Its userData is the link type and its linkID kiln's link id.
func Objects(set *scenelighting.NavLinkSet, snapRadius float64) sceneformat.ObjectDoc {
	root := sceneformat.ObjectDoc{ID: RootID, Groups: []string{Group}}
	for _, l := range set.Links {
		k := KindOf(l.Type)
		root.Children = append(root.Children, sceneformat.ObjectDoc{
			ID:     Name(l),
			Groups: []string{Group},
			X:      float32(round6(l.Start[0])), Y: float32(round6(l.Start[1])), PosZ: float32(round6(l.Start[2])),
			Components: map[string]any{sceneformat.NavLinkComponentName: map[string]any{
				"endX":          round6(l.End[0] - l.Start[0]),
				"endY":          round6(l.End[1] - l.Start[1]),
				"endZ":          round6(l.End[2] - l.Start[2]),
				"radius":        round6(snapRadius),
				"bidirectional": l.Bidirectional,
				"cost":          Cost(l),
				"area":          int(k.NSGoArea),
				"flags":         int(k.NSGoFlags),
				"linkID":        l.ID,
				"userData":      string(l.Type),
			}},
		})
	}
	return root
}

// NSGoScene is an NSGo Game 3D scene of the links, with a level object drawing opt.Level (a model, or a scene it instances) when there is one, so `game navmesh` bakes the level's geometry and its links together; its navMesh names <stem>.navmesh.yaml beside it.
func NSGoScene(set *scenelighting.NavLinkSet, opt Options) ([]byte, error) {
	doc := &sceneformat.SceneDoc{Version: 4, Name: opt.Stem + "_navlinks", NavMesh: opt.Stem + ".navmesh.yaml", Layers: []sceneformat.LayerDoc{{Name: "world"}}}
	if opt.Level != "" {
		lvl := sceneformat.ObjectDoc{ID: "level"}
		if opt.LevelIsScene {
			lvl.Scene = opt.Level
		} else {
			lvl.Model = opt.Level
		}
		doc.Layers[0].Objects = append(doc.Layers[0].Objects, lvl)
	}
	if err := Apply(doc, set, opt.SnapRadius); err != nil {
		return nil, err
	}
	return Encode(doc, len(set.Links))
}

func tagged(o *sceneformat.ObjectDoc) bool { return slices.Contains(o.Groups, Group) }

// Prune removes the objects an earlier Apply wrote, wherever they stand, and reports how many it removed.
func Prune(doc *sceneformat.SceneDoc) int {
	n := 0
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if tagged(&o) {
				n++
				continue
			}
			o.Children = prune(o.Children)
			out = append(out, o)
		}
		return out
	}
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
	return n
}

// Apply removes an earlier run's link objects from doc and adds set's to its first world-space layer.
func Apply(doc *sceneformat.SceneDoc, set *scenelighting.NavLinkSet, snapRadius float64) error {
	if doc == nil || set == nil {
		return errors.New("navlink: nil scene or link set")
	}
	Prune(doc)
	root := Objects(set, snapRadius)
	ids := map[string]bool{}
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			ids[o.ID] = true
			return true
		})
	}
	if ids[root.ID] {
		return fmt.Errorf("navlink: the scene already has an object %q that is not tagged %s", root.ID, Group)
	}
	for _, c := range root.Children {
		if ids[c.ID] {
			return fmt.Errorf("navlink: the scene already has an object %q that is not tagged %s", c.ID, Group)
		}
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		l.Objects = append(l.Objects, root)
		return nil
	}
	return errors.New("navlink: the scene has no world-space layer")
}

// Encode encodes doc and checks that it parses back and that NSGo Game reads want nav_link components from it.
func Encode(doc *sceneformat.SceneDoc, want int) ([]byte, error) {
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("navlink: encode scene: %w", err)
	}
	parsed, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: doc.Name})
	if err != nil {
		return nil, fmt.Errorf("navlink: the written scene does not parse: %w", err)
	}
	links, err := sceneformat.ExtractNavLinks3D(parsed)
	if err != nil {
		return nil, fmt.Errorf("navlink: NSGo Game cannot read the written links: %w", err)
	}
	if len(links) < want {
		return nil, fmt.Errorf("navlink: NSGo Game reads %d links from the written scene, want %d", len(links), want)
	}
	return data, nil
}
