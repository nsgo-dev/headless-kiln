package scene

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestDirShadowRegionCoversPosedGLTFSkin checks that the directional shadow region the inspector predicts covers a glTF-skinned mesh where its joints put it, as scenemodel.Renderer fits the map to the posed bounds of the visible drawables. Built.WorldBounds places a glTF skin by its mesh node instead (https://github.com/nsgo-dev/nsgo-game/issues/3675), which for this fixture is 5 m away from where the skin is drawn.
func TestDirShadowRegionCoversPosedGLTFSkin(t *testing.T) {
	b := gltfSkinnedBuilt()
	sun := scene3d.NewNode("sun")
	sun.SetLocal(math3d.Transform{Rot: math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, -1.2), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	in := &inspector{s: &Scene{Built: b}}
	region, _, ok := in.dirShadowRegion(&scenemodel.Light{Node: sun, Object: "sun"})
	if !ok {
		t.Fatal("no shadow region for a scene with visible drawables")
	}
	const eps = 1e-4
	n := 0
	if err := VisitPositions(b, "", func(p math3d.Vec3) {
		n++
		if p.X < region.Min.X-eps || p.Y < region.Min.Y-eps || p.Z < region.Min.Z-eps || p.X > region.Max.X+eps || p.Y > region.Max.Y+eps || p.Z > region.Max.Z+eps {
			t.Errorf("posed vertex %v lies outside the shadow region %v", p, region)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("the fixture has no visible vertices")
	}
	if wb, ok := b.WorldBounds(); ok && wb.Min.X > region.Max.X {
		t.Logf("Built.WorldBounds %v lies wholly outside the posed region %v, as nsgo-game#3675 describes", wb, region)
	}
}
