package scenecore3

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestFindModelClip finds a scene's clips by name, else by 0-based index over its models in ID order, and ResolveClip gives each one's name.
func TestFindModelClip(t *testing.T) {
	model := func(names ...string) *scenemodel.Model {
		doc := &gltf.Document{}
		for _, n := range names {
			doc.Animations = append(doc.Animations, gltf.Animation{Name: n})
		}
		return &scenemodel.Model{Doc: doc}
	}
	b := &scenemodel.Built{Models: map[string]*scenemodel.Model{"b": model("run", "0"), "a": model("walk", ""), "c": model("walk")}}
	for _, tc := range []struct {
		selector, name string
		model          string
		index          int
	}{
		{"walk", "walk", "a", 0},
		{"1", "animation1", "a", 1},
		{"2", "run", "b", 0},
		{"0", "0", "b", 1},
		// The name of the last clip is the first one's too, so it stays an index.
		{"4", "4", "c", 0},
	} {
		m, a, ok := FindModelClip(b, tc.selector)
		if !ok || m != b.Models[tc.model] || a != &m.Doc.Animations[tc.index] {
			t.Errorf("FindModelClip(%q) found %v %v", tc.selector, a, ok)
		}
		if got := ResolveClip(b, tc.selector); got != tc.name {
			t.Errorf("ResolveClip(%q) = %q, want %q", tc.selector, got, tc.name)
		}
	}
	if _, _, ok := FindModelClip(b, "5"); ok || ResolveClip(b, "jump") != "jump" {
		t.Error("a selector of no clip was resolved")
	}
}
