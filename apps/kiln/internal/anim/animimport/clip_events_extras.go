package animimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// SetClipEventsGLB replaces the clip events of animation ai in glb with events, folding any "nsgo_events" into "events" and keeping the clip's other extras, its keys and every other part of the file as they are.
func SetClipEventsGLB(glb []byte, ai int, events []scenecore2.GLBClipEvent) ([]byte, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, err
	}
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	raw := doc.Animations[ai].Extras
	obj, _, err := animcore.CevxParseExtras(raw)
	if err != nil {
		return nil, err
	}
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] != '{' && !bytes.Equal(t, []byte("null")) {
		return nil, fmt.Errorf("clip %q has extras that are not a JSON object, so events cannot be stored beside them", doc.Animations[ai].Name)
	}
	delete(obj, "nsgo_events")
	delete(obj, "events")
	if len(events) > 0 {
		sorted := slices.Clone(events)
		animcore.SortGLBClipEvents(sorted)
		list, err := json.Marshal(sorted)
		if err != nil {
			return nil, err
		}
		obj["events"] = list
	}
	var extras json.RawMessage
	if len(obj) > 0 {
		if extras, err = json.Marshal(obj); err != nil {
			return nil, err
		}
	}
	out, err := animrootmotion.CevxSetAnimationExtras(glb, ai, extras)
	if err != nil {
		return nil, err
	}
	check, err := modelfile.Load(out, nil)
	if err == nil {
		_, err = anim3d.ClipFromGLTF(check, ai)
	}
	if err != nil {
		return nil, fmt.Errorf("verify output: %w", err)
	}
	return out, nil
}
