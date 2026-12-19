package animclipedit

import (
	"testing"
)

// TestMirrorSide swaps the side an event names in whole words, keeping their case, inside nested data too, and leaves words that only contain a side alone.
func TestMirrorSide(t *testing.T) {
	for in, want := range map[string]string{
		"left": "right", "Right": "Left", "LEFT": "RIGHT", "hit_l": "hit_r", "footR": "footL", "LeftHand": "RightHand",
		"step.left.heel": "step.right.heel", "cleft": "cleft", "hit": "hit", "": "", "r2": "l2", "URL": "URL",
	} {
		if got := mirrorSide(in); got != want {
			t.Errorf("mirrorSide(%q) = %q, want %q", in, got, want)
		}
	}
	data := map[string]any{"side": "left", "hands": []any{"hand_l", 2.0}, "foot": map[string]any{"name": "Right"}}
	got := mirrorSideValue(data).(map[string]any)
	if got["side"] != "right" || got["hands"].([]any)[0] != "hand_r" || got["hands"].([]any)[1] != 2.0 || got["foot"].(map[string]any)["name"] != "Left" || data["side"] != "left" {
		t.Errorf("mirrorSideValue = %v, want the sides swapped in a copy", got)
	}
}
