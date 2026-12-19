package animimport

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// The sync marker each foot's plant is named after, the same in every engine so clips of one group line up by name.
const (
	SyncMarkerLeft  = "foot_plant_l"
	SyncMarkerRight = "foot_plant_r"
)

// unrealSyncTrack is the notify track Unreal's sync markers sit on.
const UnrealSyncTrack = "Sync"

// ClipSync is a locomotion clip's foot-plant sync markers and the sync group it blends in phase with.
type ClipSync struct {
	// Group names the sync group, empty for none.
	Group string
	// Period is the mean length in seconds of one gait cycle, the clip's length over its cycles.
	Period  float64
	Markers []SyncMarker
}

// SyncMarker is one foot plant: its time in seconds from the clip's start and its phase in the gait cycle, in [0, 1) with the left plant at 0.
type SyncMarker struct {
	Name  string
	Time  float64
	Phase float64
}

// DetectSyncMarkers finds the foot plants of animation ai as clip events -auto-footsteps does, on feet or the rig's left and right feet, and returns them as sync markers; nil when no foot plants, as in an idle.
func DetectSyncMarkers(doc *gltf.Document, ai, fps int, bm *anim3d.BoneMap, feet []string) (*ClipSync, error) {
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation index %d out of range", ai)
	}
	events, _, _, err := clipEventFootsteps(doc, ai, fps, bm, feet)
	if err != nil {
		return nil, err
	}
	var left, right []float64
	for _, e := range events {
		switch e.Name {
		case "footstep_l":
			left = append(left, float64(e.Time))
		case "footstep_r":
			right = append(right, float64(e.Time))
		}
	}
	return SyncFromPlants(animcore.AtrmAnimDuration(doc.Animations[ai]), left, right), nil
}

// syncFromPlants phases the plants of a looping clip of dur seconds: each cycle runs from a left plant to the next, the last wrapping round to the first, and a plant's phase is how far through its cycle it falls. When the left foot never plants, the clip holds one cycle per right plant, each starting half a cycle before it.
func SyncFromPlants(dur float64, left, right []float64) *ClipSync {
	cycles := max(len(left), len(right))
	if cycles == 0 || dur <= 0 {
		return nil
	}
	left, right = slices.Sorted(slices.Values(left)), slices.Sorted(slices.Values(right))
	s := &ClipSync{Period: animcore.R6(dur / float64(cycles))}
	phase := func(t float64) float64 {
		var u float64
		if len(left) == 0 {
			u = (t-right[0])/s.Period + 0.5
		} else {
			k := len(left) - 1
			prev, next := left[k]-dur, left[0]
			if i, _ := slices.BinarySearch(left, t+1e-9); i > 0 {
				prev, next = left[i-1], left[0]+dur
				if i < len(left) {
					next = left[i]
				}
			}
			if next-prev <= 0 {
				return 0
			}
			u = (t - prev) / (next - prev)
		}
		p := animcore.R6(u - math.Floor(u))
		if p >= 1 {
			p = 0
		}
		return p
	}
	add := func(name string, ts []float64) {
		for _, t := range ts {
			s.Markers = append(s.Markers, SyncMarker{Name: name, Time: animcore.R6(t), Phase: phase(t)})
		}
	}
	add(SyncMarkerLeft, left)
	add(SyncMarkerRight, right)
	slices.SortStableFunc(s.Markers, func(a, b SyncMarker) int {
		if a.Time != b.Time {
			if a.Time < b.Time {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return s
}

// unitySyncEvents are c's events with each sync marker as an AnimationEvent of its name carrying its phase as the float parameter and the sync group as the string one, in time order; Unity has no sync markers, and its blend trees match clips by normalized time.
func unitySyncEvents(c EngineClip) []anim3d.ClipEvent {
	if c.Sync == nil || len(c.Sync.Markers) == 0 {
		return c.Events
	}
	events := slices.Clone(c.Events)
	for _, m := range c.Sync.Markers {
		events = append(events, anim3d.ClipEvent{Time: float32(m.Time), Name: m.Name, Payload: c.Sync.Group, Data: map[string]any{"float": m.Phase}})
	}
	slices.SortStableFunc(events, func(a, b anim3d.ClipEvent) int {
		if a.Time != b.Time {
			if a.Time < b.Time {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return events
}

// godotSyncMetadata writes c's sync group, cycle length and markers as the Animation's metadata, which a script reads with get_meta; Godot's blend nodes have no sync markers of their own.
func godotSyncMetadata(b *strings.Builder, c EngineClip) {
	if c.Sync == nil {
		return
	}
	if c.Sync.Group != "" {
		fmt.Fprintf(b, "metadata/sync_group = %s\n", godotStr(c.Sync.Group))
	}
	fmt.Fprintf(b, "metadata/sync_period = %s\n", godotFloat(c.Sync.Period))
	parts := make([]string, len(c.Sync.Markers))
	for i, m := range c.Sync.Markers {
		parts[i] = fmt.Sprintf("{\"name\": %s, \"phase\": %s, \"time\": %s}", godotStr(m.Name), godotFloat(m.Phase), godotFloat(m.Time))
	}
	fmt.Fprintf(b, "metadata/sync_markers = [%s]\n", strings.Join(parts, ", "))
}
