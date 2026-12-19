package scenefbx

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// PointerChannel is a KHR_animation_pointer channel of a model's clip, as gltf.Load reads it (gltf.PointerChannel) with the clip it belongs to. NSGo Game loads these channels but does not play them on a built scene, so PointerPlayer does.
type PointerChannel struct {
	// Clip is the name of the glTF animation the channel belongs to, and Anim its index.
	Clip string
	Anim int
	// Pointer is the JSON pointer the channel animates, such as /materials/0/emissiveFactor.
	Pointer string
	// Interpolation is LINEAR, STEP or CUBICSPLINE.
	Interpolation string
	// Times are the key times in seconds.
	Times []float32
	// Values holds Width floats per key, three times that for CUBICSPLINE (in-tangent, value, out-tangent).
	Values []float32
	Width  int
}

// pointerChannels returns the KHR_animation_pointer channels of every clip of doc, in file order. A clip without a name is called #<index>.
func PointerChannels(doc *gltf.Document) []PointerChannel {
	var out []PointerChannel
	for ai, a := range doc.Animations {
		name := a.Name
		if name == "" {
			name = fmt.Sprintf("#%d", ai)
		}
		for _, pc := range a.Pointers {
			out = append(out, PointerChannel{Clip: name, Anim: ai, Pointer: pc.Pointer, Interpolation: string(pc.Interpolation), Times: pc.Times, Values: pc.Values, Width: pc.Stride})
		}
	}
	return out
}

// Duration is the time of the channel's last key.
func (c PointerChannel) Duration() time.Duration {
	if len(c.Times) == 0 {
		return 0
	}
	return time.Duration(float64(c.Times[len(c.Times)-1]) * float64(time.Second))
}

// pointerMessage notes that kiln plays played of the n KHR_animation_pointer channels of model, fewer than all of them.
func PointerMessage(model string, n, played int) string {
	msg := fmt.Sprintf("model %q has %s, which NSGo Game does not play on a built scene", model, Plural(n, "KHR_animation_pointer channel", "KHR_animation_pointer channels"))
	if played > 0 {
		return msg + fmt.Sprintf("; kiln plays %d of them when a cutscene plays their clip (material factors, the base color texture's offset and scale, light intensity and color and camera yfov)", played)
	}
	return msg + "; kiln plays only material factors, the base color texture's offset and scale, light intensity and color and camera yfov, which a cutscene playing their clip on the model's object would animate"
}
