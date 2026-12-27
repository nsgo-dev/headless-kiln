package animcore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// MirrorSide returns s with every word naming a side swapped for the other, keeping its case: left and right, and a lone l or r, where a word is a run of letters split at a lower-to-upper case change, so hit_left, footL and LeftHand are mirrored but cleft is not.
func MirrorSide(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); {
		if !unicode.IsLetter(rs[i]) {
			b.WriteRune(rs[i])
			i++
			continue
		}
		j := i + 1
		for j < len(rs) && unicode.IsLetter(rs[j]) && !(unicode.IsUpper(rs[j]) && unicode.IsLower(rs[j-1])) {
			j++
		}
		w := string(rs[i:j])
		if o, ok := map[string]string{"left": "right", "right": "left", "l": "r", "r": "l"}[strings.ToLower(w)]; ok {
			switch {
			case w == strings.ToUpper(w):
				o = strings.ToUpper(o)
			case unicode.IsUpper(rs[i]):
				o = strings.ToUpper(o[:1]) + o[1:]
			}
			w = o
		}
		b.WriteString(w)
		i = j
	}
	return b.String()
}

// MirrorSideValue returns a copy of an event's JSON data with MirrorSide applied to every string value in it.
func MirrorSideValue(v any) any {
	switch v := v.(type) {
	case string:
		return MirrorSide(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = MirrorSideValue(x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = MirrorSideValue(x)
		}
		return out
	}
	return v
}

// CevxMirrorExtras returns an animation's extras with the sides its clip events name swapped, in their names, payloads and data, so a mirrored clip's left footstep becomes its right one. Extras whose events name no side come back unchanged.
func CevxMirrorExtras(raw json.RawMessage) (json.RawMessage, error) {
	obj, events, err := CevxParseExtras(raw)
	if err != nil || len(events) == 0 {
		return raw, err
	}
	changed := false
	for _, e := range events {
		for _, field := range []string{"name", "payload", "data"} {
			dec := json.NewDecoder(bytes.NewReader(e.Obj[field]))
			// Numbers in the data keep the digits they were written with.
			dec.UseNumber()
			var v any
			if len(e.Obj[field]) == 0 || dec.Decode(&v) != nil {
				continue
			}
			m := MirrorSideValue(v)
			if reflect.DeepEqual(m, v) {
				continue
			}
			if e.Obj[field], err = json.Marshal(m); err != nil {
				return nil, fmt.Errorf("event %q: %w", e.Name, err)
			}
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	// A key's events are in the order the file lists them, and each Obj is written back whole, time included.
	for _, key := range cevxEventKeys {
		var items []map[string]json.RawMessage
		for _, e := range events {
			if e.key == key {
				items = append(items, e.Obj)
			}
		}
		if len(items) == 0 {
			continue
		}
		if obj[key], err = json.Marshal(items); err != nil {
			return nil, err
		}
	}
	return json.Marshal(obj)
}
