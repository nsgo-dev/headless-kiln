package blendhair

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestExplode leaves the mesh of an object with no particle system before its Explode modifier as it is, as Blender does, and reports the modifier on an object that emits particles before it, since the file keeps neither the face each particle came from nor its state at birth.
func TestExplode(t *testing.T) {
	m := &blend.Mesh{Positions: [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, FaceOffsets: []int32{0, 3}, CornerVerts: []int32{0, 1, 2}}
	boom := blend.Modifier{Name: "Explode", Kind: "explode", Viewport: true}
	plain := &blend.Object{Modifiers: []blend.Modifier{boom, {Name: "Later", Kind: "particlesystem", Viewport: true}}}
	if got, err := explode(plain, m, boom); err != nil || got != m {
		t.Errorf("no particle system before it: %v, %v; want the mesh as it is", got, err)
	}
	emitting := &blend.Object{Modifiers: []blend.Modifier{{Name: "Sparks", Kind: "particlesystem", Viewport: true}, boom}}
	if _, err := explode(emitting, m, boom); err == nil || !strings.Contains(err.Error(), "keeps neither") {
		t.Errorf("after a particle system: %v, want an error saying what the file does not keep", err)
	}
}
