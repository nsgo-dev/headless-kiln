package animrootmotion

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// cevxSetAnimationExtras replaces animations[ai].extras in the GLB's JSON chunk, dropping it for nil, and keeps the BIN chunk as it is.
func CevxSetAnimationExtras(glb []byte, ai int, extras json.RawMessage) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &root); err != nil {
		return nil, err
	}
	var animations []map[string]json.RawMessage
	if err := json.Unmarshal(root["animations"], &animations); err != nil {
		return nil, fmt.Errorf("animations: %w", err)
	}
	if ai < 0 || ai >= len(animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	if extras == nil {
		delete(animations[ai], "extras")
	} else {
		animations[ai]["extras"] = extras
	}
	raw, err := json.Marshal(animations)
	if err != nil {
		return nil, err
	}
	root["animations"] = raw
	jb, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	return packGLBBytes(jb, bin), nil
}

// DetectFootContacts samples clip ai at fps and returns each foot's planted stretches: frames within heightTol of the foot's lowest point whose horizontal speed, measured against the ground, is under speedTol; zero tolerances use a tenth of the foot's vertical travel and 8% of its peak horizontal speed. The ground's speed is the median horizontal velocity of the foot's low frames, so a clip that travels and one walked in place both read a planted foot as still. Onset marks a stretch that starts a step rather than continuing one from the clip's start; a loop's step that lands on its last frame is reported at 0.
func DetectFootContacts(doc *gltf.Document, ai int, feet []string, fps, heightTol, speedTol float64) ([]animcore.AnimFootContact, error) {
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	if len(feet) == 0 {
		mj, err := ResolveMotionRigJoints(doc, nil)
		if err != nil {
			return nil, fmt.Errorf("%w; name the foot joints with -feet", err)
		}
		feet = []string{mj.Rig.BoneName(mj.LeftFoot), mj.Rig.BoneName(mj.RightFoot)}
	}
	clip := &doc.Animations[ai]
	nodes, err := animcore.AtrjResolveTrackedNodes(doc, clip, feet)
	if err != nil {
		return nil, err
	}
	dur := animcore.AtrmAnimDuration(*clip)
	if dur <= 0 {
		return nil, errors.New("the clip has no length")
	}
	times := animcore.AtrjSampleTimes(dur, fps)
	pos := make([][][3]float64, len(nodes))
	for i := range pos {
		pos[i] = make([][3]float64, len(times))
	}
	rest := animcore.AtrjSnapshotRest(doc)
	defer animcore.AtrjRestoreRest(doc, rest)
	for fi, t := range times {
		animcore.AtrjRestoreRest(doc, rest)
		clip.Apply(doc, float32(t))
		if err := doc.ComputeWorldMatrices(); err != nil {
			return nil, fmt.Errorf("pose at %gs: %w", animcore.R6(t), err)
		}
		for i, n := range nodes {
			m := doc.Nodes[n].WorldMatrix
			pos[i][fi] = [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
		}
	}

	var out []animcore.AnimFootContact
	for i, n := range nodes {
		name := animcore.AtrjNodeName(doc, n)
		marker := "footstep_" + name
		if other, left := animclipedit.MirrorName(name); other != "" {
			marker = "footstep_r"
			if left {
				marker = "footstep_l"
			}
		}
		spans := animcore.CevxContactSpans(pos[i], times, heightTol, speedTol)
		last := len(times) - 1
		if n := len(spans); n > 0 && spans[0][0] == 0 && spans[n-1][1] < last && math.Abs(pos[i][last][1]-pos[i][0][1]) < 1e-3 {
			// The clip starts on the foot and ends as it comes down, still moving into the last frame: that is the step on the loop seam.
			spans = append(spans, [2]int{last, last})
		}
		for _, sp := range spans {
			c := animcore.AnimFootContact{Foot: name, Marker: marker, Start: animcore.R6(times[sp[0]]), End: animcore.R6(times[sp[1]]), Onset: sp[0] > 0}
			if c.Onset && sp[0] == last && spans[0][0] == 0 {
				// The step lands on the loop seam, so it fires at the start.
				c.Start = 0
			}
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b animcore.AnimFootContact) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), strings.Compare(a.Marker, b.Marker))
	})
	return out, nil
}
