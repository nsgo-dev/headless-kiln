package animclipedit

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestPointerSpansLeavePlainRepackUnchanged checks that the pointer spans and drops the edits pass to asliceRepackGLB change nothing in a GLB without pointer channels.
func TestPointerSpansLeavePlainRepackUnchanged(t *testing.T) {
	for _, cubic := range []bool{false, true} {
		glb := arevBuildTestGLB(t, cubic, true)
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		build := func(ptrs []animcore.PointerSpan, drop string) []byte {
			var entries []animcore.AsliceAnimEntry
			for ai, a := range doc.Animations {
				c := animslice.AsliceExtractClip(a)
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Pointers: ptrs, DropPointers: drop})
			}
			out, notes, err := animslice.AsliceRepackGLBNotes(glb, entries)
			if err != nil || len(notes) != 0 {
				t.Fatalf("repack: %v %v", err, notes)
			}
			return out
		}
		want := build(nil, "")
		for _, got := range [][]byte{
			build([]animcore.PointerSpan{{Anim: 0, From: 0.25, To: 0.75, Scale: -2, At: 1}}, ""),
			build(animcore.PointerCycleSpans(0, 1, 0.25), ""),
			build(nil, "animstagger"),
		} {
			if !bytes.Equal(got, want) {
				t.Fatalf("cubic=%v: repack with pointer spans differs from the repack without", cubic)
			}
		}
	}
}
