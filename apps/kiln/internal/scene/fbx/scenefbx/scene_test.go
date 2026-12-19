package scenefbx

import (
	"testing"
)

func TestPointerPath(t *testing.T) {
	v := map[string]any{
		"layers": []any{map[string]any{"objects": []any{map[string]any{"id": "a", "a/b": 1}}}},
	}
	tests := map[string]string{
		"":                             "",
		"/layers":                      "layers",
		"/layers/0/objects/0/id":       "layers[0].objects[0].id",
		"/layers/0/objects/0/a~1b":     "layers[0].objects[0].a/b",
		"/layers/0/objects/5/children": "layers[0].objects[5].children",
		"/missing/3":                   "missing[3]",
	}
	for ptr, want := range tests {
		if got := PointerPath(v, ptr); got != want {
			t.Errorf("pointerPath(%q) = %q, want %q", ptr, got, want)
		}
	}
}
