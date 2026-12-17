package anim

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// loadGLB is gltf.Load for the GLBs the anim edits read and write, which may carry the KHR_animation_pointer channels kiln matanim writes: NSGo Game refuses those (https://github.com/nsgo-dev/nsgo-game/issues/4033), so they are set aside first and asliceRepackGLB carries them over. A GLB without them loads as it is. Use gltf.Load again once NSGo Game loads these channels.
func loadGLB(glb []byte) (*gltf.Document, error) {
	return gltf.Load(scene.StripPointerGLB(glb), nil)
}

// pointerSpan places the pointer channel keys of source animation Anim in [From, To] at At+Scale*(t-From) on a rewritten clip's timeline; a negative Scale reverses them.
type pointerSpan struct {
	Anim            int
	From, To, Scale float64
	At              float64
}

// asliceSourcePointers reads the pointer channels of the input GLB once, the first time a rewritten clip asks for them.
type asliceSourcePointers struct {
	read   bool
	byAnim map[int][]scene.PointerChannel
}

func (p *asliceSourcePointers) of(glb []byte, ai int) ([]scene.PointerChannel, error) {
	if !p.read {
		p.read = true
		_, chans, err := scene.SplitPointerGLB(glb)
		if err != nil {
			return nil, err
		}
		for _, c := range chans {
			if p.byAnim == nil {
				p.byAnim = map[int][]scene.PointerChannel{}
			}
			p.byAnim[c.Anim] = append(p.byAnim[c.Anim], c)
		}
	}
	return p.byAnim[ai], nil
}

// forEntry returns the pointer channels the rewritten clip of entry carries, and a note when it drops any.
func (p *asliceSourcePointers) forEntry(glb []byte, doc map[string]json.RawMessage, entry asliceAnimEntry) ([]scene.PointerChannel, string, error) {
	var sources []int
	switch {
	case entry.Pointers != nil:
		for _, sp := range entry.Pointers {
			sources = append(sources, sp.Anim)
		}
	case entry.Events != nil:
		for _, ev := range entry.Events {
			sources = append(sources, ev.Anim)
		}
	case entry.ExtrasFrom >= 0:
		sources = []int{entry.ExtrasFrom}
	}
	var src []scene.PointerChannel
	for _, ai := range slices.Compact(slices.Sorted(slices.Values(sources))) {
		chans, err := p.of(glb, ai)
		if err != nil {
			return nil, "", err
		}
		src = append(src, chans...)
	}
	if len(src) == 0 {
		return nil, "", nil
	}
	name := entry.New.Name
	if name == "" {
		name = src[0].Clip
	}
	if entry.DropPointers != "" || (entry.Pointers == nil && entry.Events != nil) {
		edit := entry.DropPointers
		if edit == "" {
			edit = "this edit"
		}
		return nil, fmt.Sprintf("clip %q drops %s, which %s does not retime (nsgo-game#4033)", name, pointerCount(len(src)), edit), nil
	}
	var out []scene.PointerChannel
	if entry.Pointers == nil {
		out = slices.Clone(src)
	} else {
		for _, sp := range entry.Pointers {
			for _, c := range p.byAnim[sp.Anim] {
				rc, ok := c.Retime(sp.From, sp.To, sp.Scale, sp.At)
				if !ok {
					continue
				}
				i := slices.IndexFunc(out, func(o scene.PointerChannel) bool { return o.Pointer == rc.Pointer })
				switch {
				case i < 0:
					out = append(out, rc)
				case out[i].Interpolation == rc.Interpolation && out[i].Width == rc.Width:
					out[i] = mergePointerKeys(out[i], rc)
				}
			}
		}
	}
	var missing []string
	out = slices.DeleteFunc(out, func(c scene.PointerChannel) bool {
		if pointerTargetExists(doc, c.Pointer) {
			return false
		}
		missing = append(missing, c.Pointer)
		return true
	})
	if len(missing) > 0 {
		return out, fmt.Sprintf("clip %q drops the KHR_animation_pointer channels of %s, whose targets no longer exist", name, strings.Join(missing, ", ")), nil
	}
	return out, "", nil
}

func pointerCount(n int) string {
	if n == 1 {
		return "1 KHR_animation_pointer channel"
	}
	return fmt.Sprintf("%d KHR_animation_pointer channels", n)
}

// mergePointerKeys hands a channel over from a to b, a later span of the same pointer: a's keys before b's first key, then b's.
func mergePointerKeys(a, b scene.PointerChannel) scene.PointerChannel {
	kw := len(a.Values) / max(1, len(a.Times))
	n := 0
	for n < len(a.Times) && a.Times[n] < b.Times[0]-1e-6 {
		n++
	}
	out := a
	out.Times = append(slices.Clone(a.Times[:n]), b.Times...)
	out.Values = append(slices.Clone(a.Values[:n*kw]), b.Values...)
	return out
}

// pointerTargetExists reports whether every array index the JSON pointer passes through is in the document, so a channel whose material, node, light or camera an edit removed is dropped. Object members may be absent, as glTF leaves defaults out.
func pointerTargetExists(doc map[string]json.RawMessage, ptr string) bool {
	tokens := strings.Split(strings.TrimPrefix(ptr, "/"), "/")
	if len(tokens) == 0 {
		return false
	}
	raw, ok := doc[pointerToken(tokens[0])]
	if !ok {
		return false
	}
	for _, tok := range tokens[1:] {
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) == nil {
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(arr) {
				return false
			}
			raw = arr[i]
			continue
		}
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			return true
		}
		if raw, ok = obj[pointerToken(tok)]; !ok {
			return true
		}
	}
	return true
}

func pointerToken(tok string) string {
	return strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
}

func pointerChannelJSON(sampler int, ptr string) any {
	type ext struct {
		Pointer string `json:"pointer"`
	}
	type target struct {
		Path       string         `json:"path"`
		Extensions map[string]ext `json:"extensions"`
	}
	return struct {
		Sampler int    `json:"sampler"`
		Target  target `json:"target"`
	}{sampler, target{"pointer", map[string]ext{"KHR_animation_pointer": {ptr}}}}
}

// pointerSpanMap is the span of source ai in [from, to] placed by f, an edit's affine clip event retime, cut where f would place keys before zero.
func pointerSpanMap(ai int, from, to float64, f func(float64) (float64, bool)) pointerSpan {
	at, _ := f(from)
	next, _ := f(from + 1)
	scale := next - at
	if scale > 0 && at < 0 {
		from -= at / scale
		at = 0
	}
	return pointerSpan{Anim: ai, From: from, To: to, Scale: scale, At: at}
}

// pointerCycleSpans are the spans of source ai, a loop of length d, started shift seconds in: the keys from shift on lead and those before it follow.
func pointerCycleSpans(ai int, d, shift float64) []pointerSpan {
	if d <= 0 {
		return []pointerSpan{{Anim: ai, To: d, Scale: 1}}
	}
	shift -= d * math.Floor(shift/d)
	spans := []pointerSpan{{Anim: ai, From: shift, To: d, Scale: 1}}
	if shift > pointerEps {
		spans = append(spans, pointerSpan{Anim: ai, From: 0, To: shift, Scale: 1, At: d - shift})
	}
	return spans
}

const pointerEps = 1e-6

// marshalWithPointers marshals a rewritten animation's samplers and channels followed by those of the pointer channels pcs, whose keys timeAcc and addFloat write into the BIN chunk. Without pointer channels it marshals the node ones alone.
func marshalWithPointers[S, C any](samplers []S, channels []C, pcs []scene.PointerChannel, timeAcc func([]float32) int, addFloat func([]float32, string, int, bool) int) (json.RawMessage, json.RawMessage) {
	if len(pcs) == 0 {
		s, _ := json.Marshal(samplers)
		c, _ := json.Marshal(channels)
		return s, c
	}
	type sampler struct {
		Input         int    `json:"input"`
		Output        int    `json:"output"`
		Interpolation string `json:"interpolation"`
	}
	allS := make([]any, 0, len(samplers)+len(pcs))
	for _, s := range samplers {
		allS = append(allS, s)
	}
	allC := make([]any, 0, len(channels)+len(pcs))
	for _, c := range channels {
		allC = append(allC, c)
	}
	for _, pc := range pcs {
		typ := [...]string{1: "SCALAR", 2: "VEC2", 3: "VEC3", 4: "VEC4"}[pc.Width]
		allS = append(allS, sampler{Input: timeAcc(pc.Times), Output: addFloat(pc.Values, typ, pc.Width, false), Interpolation: pc.Interpolation})
		allC = append(allC, pointerChannelJSON(len(allS)-1, pc.Pointer))
	}
	s, _ := json.Marshal(allS)
	c, _ := json.Marshal(allC)
	return s, c
}

// reversePointerSpan turns a forward span about d, the last key time of the clip it places keys on, as asliceReverseClip turns the node keys; pointer keys past d have no place.
func reversePointerSpan(sp pointerSpan, d float64) pointerSpan {
	sp.To = min(sp.To, sp.From+(d-sp.At)/sp.Scale)
	sp.Scale, sp.At = -sp.Scale, d-sp.At
	return sp
}
