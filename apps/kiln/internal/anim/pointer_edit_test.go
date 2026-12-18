package anim

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// TestPointerSpansLeavePlainRepackUnchanged checks that the pointer spans and drops the edits pass to asliceRepackGLB change nothing in a GLB without pointer channels.
func TestPointerSpansLeavePlainRepackUnchanged(t *testing.T) {
	for _, cubic := range []bool{false, true} {
		glb := arevBuildTestGLB(t, cubic, true)
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		build := func(ptrs []pointerSpan, drop string) []byte {
			var entries []asliceAnimEntry
			for ai, a := range doc.Animations {
				c := asliceExtractClip(a)
				entries = append(entries, asliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Pointers: ptrs, DropPointers: drop})
			}
			out, notes, err := asliceRepackGLBNotes(glb, entries)
			if err != nil || len(notes) != 0 {
				t.Fatalf("repack: %v %v", err, notes)
			}
			return out
		}
		want := build(nil, "")
		for _, got := range [][]byte{
			build([]pointerSpan{{Anim: 0, From: 0.25, To: 0.75, Scale: -2, At: 1}}, ""),
			build(pointerCycleSpans(0, 1, 0.25), ""),
			build(nil, "animstagger"),
		} {
			if !bytes.Equal(got, want) {
				t.Fatalf("cubic=%v: repack with pointer spans differs from the repack without", cubic)
			}
		}
	}
}

func TestPointerTargetExists(t *testing.T) {
	doc := map[string]json.RawMessage{
		"materials":  json.RawMessage(`[{"name":"a"}]`),
		"extensions": json.RawMessage(`{"KHR_lights_punctual":{"lights":[{"intensity":1}]}}`),
	}
	for ptr, want := range map[string]bool{
		"/materials/0/emissiveFactor":                       true,
		"/materials/0/pbrMetallicRoughness/baseColorFactor": true,
		"/materials/1/emissiveFactor":                       false,
		"/extensions/KHR_lights_punctual/lights/0/color":    true,
		"/extensions/KHR_lights_punctual/lights/2/color":    false,
		"/cameras/0/perspective/yfov":                       false,
	} {
		if got := pointerTargetExists(doc, ptr); got != want {
			t.Errorf("%s: %v, want %v", ptr, got, want)
		}
	}
}
