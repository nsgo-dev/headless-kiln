package animcore

import (
	"encoding/json"
	"testing"
)

// TestMirrorSide swaps the side an event names in whole words, keeping their case, inside nested data too, and leaves words that only contain a side alone.
func TestMirrorSide(t *testing.T) {
	for in, want := range map[string]string{
		"left": "right", "Right": "Left", "LEFT": "RIGHT", "hit_l": "hit_r", "footR": "footL", "LeftHand": "RightHand",
		"step.left.heel": "step.right.heel", "cleft": "cleft", "hit": "hit", "": "", "r2": "l2", "URL": "URL",
	} {
		if got := MirrorSide(in); got != want {
			t.Errorf("MirrorSide(%q) = %q, want %q", in, got, want)
		}
	}
	data := map[string]any{"side": "left", "hands": []any{"hand_l", 2.0}, "foot": map[string]any{"name": "Right"}}
	got := MirrorSideValue(data).(map[string]any)
	if got["side"] != "right" || got["hands"].([]any)[0] != "hand_r" || got["hands"].([]any)[1] != 2.0 || got["foot"].(map[string]any)["name"] != "Left" || data["side"] != "left" {
		t.Errorf("MirrorSideValue = %v, want the sides swapped in a copy", got)
	}
}

// TestCevxMirrorExtras swaps the sides a clip's events name in both keys Kiln reads, keeps the other fields and number digits, and returns extras without a side as they were.
func TestCevxMirrorExtras(t *testing.T) {
	in := json.RawMessage(`{"loop":true,"events":[{"time":0.10,"name":"foot_left"},{"time":0.6,"name":"step","payload":"R","data":{"bone":"LeftFoot","force":1.50}}],"nsgo_events":[{"time":0.2,"name":"hit_r"}]}`)
	got, err := CevxMirrorExtras(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"events":[{"name":"foot_right","time":0.10},{"data":{"bone":"RightFoot","force":1.50},"name":"step","payload":"L","time":0.6}],"loop":true,"nsgo_events":[{"name":"hit_l","time":0.2}]}`
	if string(got) != want {
		t.Errorf("mirrored extras = %s\nwant %s", got, want)
	}
	for _, same := range []string{"", `{"loop":true}`, `{"events":[{"time":0.1,"name":"jump"}]}`} {
		if got, err := CevxMirrorExtras(json.RawMessage(same)); err != nil || string(got) != same {
			t.Errorf("extras %q became %q, %v; want them unchanged", same, got, err)
		}
	}
}
