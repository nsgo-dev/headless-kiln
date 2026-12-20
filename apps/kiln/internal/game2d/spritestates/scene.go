package spritestates

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
)

// sceneVersion is the NSGo Game scene format version EncodeScene writes, the one kiln spritephysics -engine nsgo writes; sprites and components need no later one.
const sceneVersion = 3

// SceneLayer is the layer EncodeScene puts the sprite object on.
const SceneLayer = "sprites"

// EncodeScene writes an NSGo Game 2D scene named name, as large as frame's untrimmed picture, holding one object id that shows frame of the atlas named atlas, the first frame its entry state plays, and whose built-in animator component plays the state machine at states, a path from the project root, from the machine's entry state.
//
// The object stands at the frame's pivot, so the picture fills the scene, and repeats that pivot as its originX and originY: sceneformat.Build places a scene sprite by the object's origin, not by its atlas frame's pivot (nsgo-game v0.7.0 pkg/sceneformat/build.go:843 and :854-855), and an animator's sprite.frame track swaps only the frame (pkg/animclip/bind.go:57-58), so every frame keeps this origin. Every frame of one Aseprite import shares the canvas and the -pivot, so that is exact (https://github.com/nsgo-dev/nsgo-game/issues/4237).
func EncodeScene(name, id, atlas string, frame sprite.Frame, states string) ([]byte, error) {
	if frame.Width <= 0 || frame.Height <= 0 {
		return nil, fmt.Errorf("frame %q has no size", frame.Name)
	}
	obj := sceneformat.ObjectDoc{
		ID: id, X: frame.PivotX, Y: frame.PivotY,
		OriginX: frame.PivotX, OriginY: frame.PivotY,
		Sprite: &sceneformat.SpriteRef{Atlas: atlas, Frame: frame.Name},
		Components: map[string]any{
			sceneformat.AnimatorComponentName: map[string]any{"states": states},
		},
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneVersion, Name: name,
		VirtualWidth: float32(math.Ceil(float64(frame.Width))), VirtualHeight: float32(math.Ceil(float64(frame.Height))),
		Layers: []sceneformat.LayerDoc{{Name: SceneLayer, Space: sceneformat.SpaceWorld, Objects: []sceneformat.ObjectDoc{obj}}},
	}
	return sceneformat.Encode(doc)
}
