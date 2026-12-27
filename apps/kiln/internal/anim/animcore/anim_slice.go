package animcore

import (
	"encoding/json"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type AsliceChannel struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
	Stride        int
}

type AsliceClip struct {
	Name     string
	Channels []AsliceChannel
}

type AsliceAnimEntry struct {
	KeepIndex  int
	ExtrasFrom int
	New        *AsliceClip
	// Events, when set, replaces the clip events in the copied extras with those of each source mapped onto New's timeline.
	Events []AsliceEventSource
	// MirrorEvents swaps the sides the copied extras' clip events name, for a clip mirrored left to right.
	MirrorEvents bool
	// Extras, when ExtrasFrom is negative, is written as the clip's extras: a clip brought in from another file keeps its own.
	Extras json.RawMessage
	// Pointers places the KHR_animation_pointer channels of each source on New's timeline. Without it New keeps those of ExtrasFrom unchanged, except that an entry with Events or DropPointers drops them.
	Pointers []PointerSpan
	// DropPointers names the edit that changes New's timing in a way its pointer channels cannot follow, so they are dropped with a note.
	DropPointers string
}

func AsliceAnimDuration(a gltf.Animation) float64 {
	var dur float64
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}
