package anim

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Clip events live where NSGo Game reads them: the animation's glTF extras, as "events": [{"time": seconds, "name": ..., "payload"?: ..., "data"?: {...}}]. anim3d.ClipFromGLTF also reads "nsgo_events", so retiming moves both keys and a rewrite folds them into "events".
var cevxEventKeys = []string{"events", "nsgo_events"}

const cevxTimeEps = 1e-6

// AnimFootContact is one stretch a foot spends planted.
type AnimFootContact struct {
	Foot   string  `json:"foot"`
	Marker string  `json:"marker"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Onset  bool    `json:"onset"`
}

// cevxEvent is one clip event as written, keeping fields Kiln does not interpret.
type cevxEvent struct {
	key  string
	obj  map[string]json.RawMessage
	name string
	time float64
}

func (e cevxEvent) payload() string {
	var p string
	_ = json.Unmarshal(e.obj["payload"], &p)
	return p
}

// cevxParseExtras splits an animation's extras into the object and its clip events; extras that are absent or not an object yield an empty object only when no events need to be written.
func cevxParseExtras(raw json.RawMessage) (map[string]json.RawMessage, []cevxEvent, error) {
	obj := map[string]json.RawMessage{}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return obj, nil, nil
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, nil, fmt.Errorf("extras: %w", err)
	}
	var events []cevxEvent
	for _, key := range cevxEventKeys {
		list, ok := obj[key]
		if !ok {
			continue
		}
		var items []map[string]json.RawMessage
		if err := json.Unmarshal(list, &items); err != nil {
			return nil, nil, fmt.Errorf("extras.%s: %w", key, err)
		}
		for i, it := range items {
			var e cevxEvent
			e.key, e.obj = key, it
			if err := json.Unmarshal(it["name"], &e.name); err != nil {
				return nil, nil, fmt.Errorf("extras.%s[%d].name: %w", key, i, err)
			}
			if err := json.Unmarshal(it["time"], &e.time); err != nil {
				return nil, nil, fmt.Errorf("extras.%s[%d].time: %w", key, i, err)
			}
			events = append(events, e)
		}
	}
	return obj, events, nil
}

// cevxWriteExtras stores events back under their keys in obj and returns the extras to write, nil when nothing is left.
func cevxWriteExtras(obj map[string]json.RawMessage, events []cevxEvent) (json.RawMessage, error) {
	cevxSort(events)
	for _, key := range cevxEventKeys {
		var items []map[string]json.RawMessage
		for _, e := range events {
			if e.key != key {
				continue
			}
			t, err := json.Marshal(r6(e.time))
			if err != nil {
				return nil, err
			}
			e.obj["time"] = t
			items = append(items, e.obj)
		}
		if len(items) == 0 {
			delete(obj, key)
			continue
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return nil, err
		}
		obj[key] = raw
	}
	if len(obj) == 0 {
		return nil, nil
	}
	return json.Marshal(obj)
}

func cevxSort(events []cevxEvent) {
	slices.SortStableFunc(events, func(a, b cevxEvent) int {
		return cmp.Or(cmp.Compare(a.time, b.time), strings.Compare(a.name, b.name))
	})
}

// asliceEventSource maps the clip events of one source animation onto a rewritten clip's timeline; Map returning false drops the event.
type asliceEventSource struct {
	Anim int
	Map  func(t float64) (float64, bool)
}

// cevxRetimeExtras returns base extras whose clip events are replaced by those of sources mapped onto the new timeline, so edits that move keys move the markers with them.
func cevxRetimeExtras(base json.RawMessage, animations []map[string]json.RawMessage, sources []asliceEventSource) (json.RawMessage, error) {
	obj, _, err := cevxParseExtras(base)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(base)
	if len(trimmed) > 0 && trimmed[0] != '{' && !bytes.Equal(trimmed, []byte("null")) {
		return base, nil
	}
	var out []cevxEvent
	for _, src := range sources {
		if src.Anim < 0 || src.Anim >= len(animations) {
			continue
		}
		_, events, err := cevxParseExtras(animations[src.Anim]["extras"])
		if err != nil {
			return nil, fmt.Errorf("animation %d: %w", src.Anim, err)
		}
		for _, e := range events {
			t, ok := src.Map(e.time)
			if !ok {
				continue
			}
			if slices.ContainsFunc(out, func(o cevxEvent) bool {
				return o.key == e.key && o.name == e.name && math.Abs(o.time-t) <= cevxTimeEps && o.payload() == e.payload()
			}) {
				continue
			}
			e.obj = cloneRawMap(e.obj)
			e.time = max(0, t)
			out = append(out, e)
		}
	}
	return cevxWriteExtras(obj, out)
}

func cloneRawMap(m map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// cevxWindow maps times in [start, end] to t-offset and drops the rest.
func cevxWindow(start, end, offset float64) func(float64) (float64, bool) {
	return func(t float64) (float64, bool) {
		if t < start-cevxTimeEps || t > end+cevxTimeEps {
			return 0, false
		}
		return min(max(t, start), end) - offset, true
	}
}

// cevxSplitWindow is cevxWindow for one range of a split: an event on the range's end that another range starts at belongs to that later range, so a marker on a cut fires once, at the start of the clip that follows it.
func cevxSplitWindow(starts []float64, start, end, offset float64) func(float64) (float64, bool) {
	win := cevxWindow(start, end, offset)
	shared := slices.ContainsFunc(starts, func(s float64) bool { return math.Abs(s-end) <= cevxTimeEps })
	return func(t float64) (float64, bool) {
		if shared && t >= end-cevxTimeEps {
			return 0, false
		}
		return win(t)
	}
}

// cevxPhaseEvents maps the events of looping animation ai of length dur, whose output at t samples the source at t+shift, around the loop; a marker on the seam (0 or dur) lands at dur-shift. A shift of a whole number of loops moves nothing and returns nil, so the extras stay as written.
func cevxPhaseEvents(ai int, shift, dur float64) []asliceEventSource {
	if dur <= cevxTimeEps {
		return nil
	}
	s := math.Mod(shift, dur)
	if math.Abs(s) <= cevxTimeEps || math.Abs(math.Abs(s)-dur) <= cevxTimeEps {
		return nil
	}
	return []asliceEventSource{{Anim: ai, Map: func(t float64) (float64, bool) {
		r := math.Mod(t-s, dur)
		if r < 0 {
			r += dur
		}
		if dur-r <= cevxTimeEps {
			r = 0
		}
		return r, true
	}}}
}

// SetClipEventsGLB replaces the clip events of animation ai in glb with events, folding any "nsgo_events" into "events" and keeping the clip's other extras, its keys and every other part of the file as they are.
func SetClipEventsGLB(glb []byte, ai int, events []scene.GLBClipEvent) ([]byte, error) {
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, err
	}
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	raw := doc.Animations[ai].Extras
	obj, _, err := cevxParseExtras(raw)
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
		sortGLBClipEvents(sorted)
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
	out, err := cevxSetAnimationExtras(glb, ai, extras)
	if err != nil {
		return nil, err
	}
	check, err := gltf.Load(out, nil)
	if err == nil {
		_, err = anim3d.ClipFromGLTF(check, ai)
	}
	if err != nil {
		return nil, fmt.Errorf("verify output: %w", err)
	}
	return out, nil
}

// cevxSetAnimationExtras replaces animations[ai].extras in the GLB's JSON chunk, dropping it for nil, and keeps the BIN chunk as it is.
func cevxSetAnimationExtras(glb []byte, ai int, extras json.RawMessage) ([]byte, error) {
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
func DetectFootContacts(doc *gltf.Document, ai int, feet []string, fps, heightTol, speedTol float64) ([]AnimFootContact, error) {
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	if len(feet) == 0 {
		mj, err := resolveMotionRigJoints(doc, nil)
		if err != nil {
			return nil, fmt.Errorf("%w; name the foot joints with -feet", err)
		}
		feet = []string{mj.rig.BoneName(mj.leftFoot), mj.rig.BoneName(mj.rightFoot)}
	}
	clip := &doc.Animations[ai]
	nodes, err := atrjResolveTrackedNodes(doc, clip, feet)
	if err != nil {
		return nil, err
	}
	dur := atrmAnimDuration(*clip)
	if dur <= 0 {
		return nil, errors.New("the clip has no length")
	}
	times := atrjSampleTimes(dur, fps)
	pos := make([][][3]float64, len(nodes))
	for i := range pos {
		pos[i] = make([][3]float64, len(times))
	}
	rest := atrjSnapshotRest(doc)
	defer atrjRestoreRest(doc, rest)
	for fi, t := range times {
		atrjRestoreRest(doc, rest)
		clip.Apply(doc, float32(t))
		if err := doc.ComputeWorldMatrices(); err != nil {
			return nil, fmt.Errorf("pose at %gs: %w", r6(t), err)
		}
		for i, n := range nodes {
			m := doc.Nodes[n].WorldMatrix
			pos[i][fi] = [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
		}
	}

	var out []AnimFootContact
	for i, n := range nodes {
		name := atrjNodeName(doc, n)
		marker := "footstep_" + name
		if other, left := mirrorName(name); other != "" {
			marker = "footstep_r"
			if left {
				marker = "footstep_l"
			}
		}
		spans := cevxContactSpans(pos[i], times, heightTol, speedTol)
		last := len(times) - 1
		for _, sp := range spans {
			c := AnimFootContact{Foot: name, Marker: marker, Start: r6(times[sp[0]]), End: r6(times[sp[1]]), Onset: sp[0] > 0}
			if c.Onset && sp[0] == last && spans[0][0] == 0 {
				// The step lands on the loop seam, so it fires at the start.
				c.Start = 0
			}
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b AnimFootContact) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), strings.Compare(a.Marker, b.Marker))
	})
	return out, nil
}

// cevxContactSpans returns the [first, last] frame index of each planted stretch of one foot.
func cevxContactSpans(pos [][3]float64, times []float64, heightTol, speedTol float64) [][2]int {
	spans, _ := cevxContactSpansGround(pos, times, heightTol, speedTol)
	return spans
}

// cevxContactSpansGround is cevxContactSpans that also returns the ground's horizontal velocity (x, z) the planted foot moves with, zero for a clip that travels and the treadmill speed for one walked in place.
func cevxContactSpansGround(pos [][3]float64, times []float64, heightTol, speedTol float64) ([][2]int, [2]float64) {
	n := len(pos)
	if n < 3 {
		return nil, [2]float64{}
	}
	minY, maxY := pos[0][1], pos[0][1]
	for _, p := range pos[1:] {
		minY, maxY = min(minY, p[1]), max(maxY, p[1])
	}
	travel := maxY - minY
	// A foot that never lifts, as in an idle, takes no steps.
	if travel < 1e-3 {
		return nil, [2]float64{}
	}
	if heightTol == 0 {
		heightTol = 0.1 * travel
	}
	vel := make([][3]float64, n)
	var gx, gz []float64
	for k := range n {
		vel[k] = atrjFiniteDiffVelocity(pos, times, k)
		if pos[k][1] <= minY+heightTol {
			gx, gz = append(gx, vel[k][0]), append(gz, vel[k][2])
		}
	}
	groundX, groundZ := cevxMedian(gx), cevxMedian(gz)
	speed := make([]float64, n)
	peak := 0.0
	for k := range n {
		speed[k] = math.Hypot(vel[k][0]-groundX, vel[k][2]-groundZ)
		peak = max(peak, speed[k])
	}
	if speedTol == 0 {
		speedTol = 0.08 * peak
	}
	var spans [][2]int
	for k := 0; k < n; {
		if pos[k][1] > minY+heightTol || speed[k] > speedTol {
			k++
			continue
		}
		s := k
		for k < n && pos[k][1] <= minY+heightTol && speed[k] <= speedTol {
			k++
		}
		spans = append(spans, [2]int{s, k - 1})
	}
	return spans, [2]float64{groundX, groundZ}
}

func cevxMedian(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
