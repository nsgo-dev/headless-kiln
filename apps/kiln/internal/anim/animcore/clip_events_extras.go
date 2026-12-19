package animcore

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Clip events live where NSGo Game reads them: the animation's glTF extras, as "events": [{"time": seconds, "name": ..., "payload"?: ..., "data"?: {...}}]. anim3d.ClipFromGLTF also reads "nsgo_events", so retiming moves both keys and a rewrite folds them into "events".
var cevxEventKeys = []string{"events", "nsgo_events"}

const CevxTimeEps = 1e-6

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
	Obj  map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	Name string                     `json:"-" yaml:"-" xml:"-"`
	Time float64                    `json:"-" yaml:"-" xml:"-"`
}

func (e cevxEvent) Payload() string {
	var p string
	_ = json.Unmarshal(e.Obj["payload"], &p)
	return p
}

// cevxParseExtras splits an animation's extras into the object and its clip events; extras that are absent or not an object yield an empty object only when no events need to be written.
func CevxParseExtras(raw json.RawMessage) (map[string]json.RawMessage, []cevxEvent, error) {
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
			e.key, e.Obj = key, it
			if err := json.Unmarshal(it["name"], &e.Name); err != nil {
				return nil, nil, fmt.Errorf("extras.%s[%d].name: %w", key, i, err)
			}
			if err := json.Unmarshal(it["time"], &e.Time); err != nil {
				return nil, nil, fmt.Errorf("extras.%s[%d].time: %w", key, i, err)
			}
			events = append(events, e)
		}
	}
	return obj, events, nil
}

// cevxWriteExtras stores events back under their keys in obj and returns the extras to write, nil when nothing is left.
func cevxWriteExtras(obj map[string]json.RawMessage, events []cevxEvent) (json.RawMessage, error) {
	CevxSort(events)
	for _, key := range cevxEventKeys {
		var items []map[string]json.RawMessage
		for _, e := range events {
			if e.key != key {
				continue
			}
			t, err := json.Marshal(R6(e.Time))
			if err != nil {
				return nil, err
			}
			e.Obj["time"] = t
			items = append(items, e.Obj)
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

func CevxSort(events []cevxEvent) {
	slices.SortStableFunc(events, func(a, b cevxEvent) int {
		return cmp.Or(cmp.Compare(a.Time, b.Time), strings.Compare(a.Name, b.Name))
	})
}

// asliceEventSource maps the clip events of one source animation onto a rewritten clip's timeline; Map returning false drops the event.
type AsliceEventSource struct {
	Anim int
	Map  func(t float64) (float64, bool)
}

// cevxRetimeExtras returns base extras whose clip events are replaced by those of sources mapped onto the new timeline, so edits that move keys move the markers with them.
func CevxRetimeExtras(base json.RawMessage, animations []map[string]json.RawMessage, sources []AsliceEventSource) (json.RawMessage, error) {
	obj, _, err := CevxParseExtras(base)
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
		_, events, err := CevxParseExtras(animations[src.Anim]["extras"])
		if err != nil {
			return nil, fmt.Errorf("animation %d: %w", src.Anim, err)
		}
		for _, e := range events {
			t, ok := src.Map(e.Time)
			if !ok {
				continue
			}
			if slices.ContainsFunc(out, func(o cevxEvent) bool {
				return o.key == e.key && o.Name == e.Name && math.Abs(o.Time-t) <= CevxTimeEps && o.Payload() == e.Payload()
			}) {
				continue
			}
			e.Obj = cloneRawMap(e.Obj)
			e.Time = max(0, t)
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
func CevxWindow(start, end, offset float64) func(float64) (float64, bool) {
	return func(t float64) (float64, bool) {
		if t < start-CevxTimeEps || t > end+CevxTimeEps {
			return 0, false
		}
		return min(max(t, start), end) - offset, true
	}
}

// cevxSplitWindow is cevxWindow for one range of a split: an event on the range's end that another range starts at belongs to that later range, so a marker on a cut fires once, at the start of the clip that follows it.
func CevxSplitWindow(starts []float64, start, end, offset float64) func(float64) (float64, bool) {
	win := CevxWindow(start, end, offset)
	shared := slices.ContainsFunc(starts, func(s float64) bool { return math.Abs(s-end) <= CevxTimeEps })
	return func(t float64) (float64, bool) {
		if shared && t >= end-CevxTimeEps {
			return 0, false
		}
		return win(t)
	}
}

// cevxPhaseEvents maps the events of looping animation ai of length dur, whose output at t samples the source at t+shift, around the loop; a marker on the seam (0 or dur) lands at dur-shift. A shift of a whole number of loops moves nothing and returns nil, so the extras stay as written.
func CevxPhaseEvents(ai int, shift, dur float64) []AsliceEventSource {
	if dur <= CevxTimeEps {
		return nil
	}
	s := math.Mod(shift, dur)
	if math.Abs(s) <= CevxTimeEps || math.Abs(math.Abs(s)-dur) <= CevxTimeEps {
		return nil
	}
	return []AsliceEventSource{{Anim: ai, Map: func(t float64) (float64, bool) {
		r := math.Mod(t-s, dur)
		if r < 0 {
			r += dur
		}
		if dur-r <= CevxTimeEps {
			r = 0
		}
		return r, true
	}}}
}

// cevxContactSpans returns the [first, last] frame index of each planted stretch of one foot.
func CevxContactSpans(pos [][3]float64, times []float64, heightTol, speedTol float64) [][2]int {
	spans, _ := CevxContactSpansGround(pos, times, heightTol, speedTol)
	return spans
}

// cevxContactSpansGround is cevxContactSpans that also returns the ground's horizontal velocity (x, z) the planted foot moves with, zero for a clip that travels and the treadmill speed for one walked in place.
func CevxContactSpansGround(pos [][3]float64, times []float64, heightTol, speedTol float64) ([][2]int, [2]float64) {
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
