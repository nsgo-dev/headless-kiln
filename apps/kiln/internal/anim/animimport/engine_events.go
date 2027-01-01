package animimport

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Engines that clip events and float curves can be written for.
const (
	EngineUnity  = "unity"
	EngineUnreal = "unreal"
	EngineGodot  = "godot"
)

// Engines lists the engine names in the order help text gives them.
var Engines = []string{EngineUnity, EngineUnreal, EngineGodot}

// EngineClip is one clip's events and float curves, with times in seconds from the clip's start.
type EngineClip struct {
	Name     string
	Duration float64
	Events   []anim3d.ClipEvent
	Curves   []EngineCurve
	// Import is the clip's loop and root motion analysis, which import settings write; nil keeps each engine's defaults.
	Import *animcore.ClipImport
	// Loop is whether the clip repeats when there is no Import to say so, nil when it is not known.
	Loop *bool
	// Sync is the clip's foot-plant sync markers and sync group, nil for none.
	Sync *ClipSync
}

// EngineCurve is a float curve sampled at Times seconds.
type EngineCurve struct {
	Name   string
	Times  []float64
	Values []float64
}

// EngineEventsOptions describes the model a sidecar belongs to.
type EngineEventsOptions struct {
	// Model is the model file's base name, which the Unity fragment and Unreal sidecar name.
	Model string
	// FPS is the frame rate of the model's clips, which Unity's clip frame range counts in.
	FPS float64
}

// EngineEventsExt is the file extension of each engine's sidecar.
func EngineEventsExt(engine string) string {
	switch engine {
	case EngineUnity:
		return ".yaml"
	case EngineUnreal:
		return ".json"
	case EngineGodot:
		return ".tres"
	}
	return ""
}

//go:embed engine_events_unreal.py
var unrealImportScript []byte

// UnrealImportScript is the editor Python script that applies an Unreal sidecar to imported animation sequences; it reads the .json with its own stem.
func UnrealImportScript() []byte { return slices.Clone(unrealImportScript) }

// EngineClipsFromGLTF returns every clip of doc with the events its extras carry, in file order.
func EngineClipsFromGLTF(doc *gltf.Document) ([]EngineClip, error) {
	clips := make([]EngineClip, 0, len(doc.Animations))
	for i, a := range doc.Animations {
		_, evs, err := animcore.CevxParseExtras(a.Extras)
		if err != nil {
			return nil, fmt.Errorf("clip %q: %w", a.Name, err)
		}
		c := EngineClip{Name: a.Name, Duration: animcore.AtrmAnimDuration(a)}
		if c.Name == "" {
			c.Name = fmt.Sprintf("animation_%d", i)
		}
		for _, e := range evs {
			ev := anim3d.ClipEvent{Time: float32(e.Time), Name: e.Name, Payload: e.Payload()}
			if raw, ok := e.Obj["data"]; ok {
				if err := json.Unmarshal(raw, &ev.Data); err != nil {
					return nil, fmt.Errorf("clip %q event %q data: %w", c.Name, e.Name, err)
				}
			}
			c.Events = append(c.Events, ev)
		}
		clips = append(clips, c)
	}
	return clips, nil
}

// GLTFFrameRate is the key rate of doc's first sampled channel, rounded to whole frames per second, 0 without one.
func GLTFFrameRate(doc *gltf.Document) float64 {
	for _, a := range doc.Animations {
		for _, ch := range a.Channels {
			if len(ch.Times) >= 2 {
				if dt := float64(ch.Times[1]) - float64(ch.Times[0]); dt > 0 {
					return math.Round(1 / dt)
				}
			}
		}
	}
	return 0
}

// EngineClipsFromAnimations returns the clips an export writes, with their events.
func EngineClipsFromAnimations(anims []scenemodel.GLBAnimation) []EngineClip {
	clips := make([]EngineClip, 0, len(anims))
	for _, a := range anims {
		c := EngineClip{Name: a.Name, Events: slices.Clone(a.Events)}
		if n := len(a.Times); n > 0 {
			c.Duration = float64(a.Times[n-1])
		}
		clips = append(clips, c)
	}
	return clips
}

// AttachRootMotionCurves adds the per-frame root velocity, ground speed and yaw rate of each manifest, as rootmotion -curve writes it, and the distance-matching curves it carries, to the clip it names.
func AttachRootMotionCurves(clips []EngineClip, manifests []animrootmotion.RootMotionCurveManifest) error {
	for _, m := range manifests {
		i := slices.IndexFunc(clips, func(c EngineClip) bool { return c.Name == m.Clip })
		if i < 0 {
			names := make([]string, len(clips))
			for k, c := range clips {
				names[k] = c.Name
			}
			return fmt.Errorf("root motion curves name clip %q, which the model does not have (it has %s)", m.Clip, strings.Join(names, ", "))
		}
		start := 0.0
		if len(m.Samples) > 0 {
			start = m.Samples[0].Time
		}
		curves := []EngineCurve{{Name: "root_velocity_x"}, {Name: "root_velocity_z"}, {Name: "root_speed_xz"}, {Name: "root_yaw_rate"}}
		for _, s := range m.Samples {
			t := s.Time - start
			for k, v := range []float64{s.Vel[0], s.Vel[2], s.SpeedXZ, s.YawRateDegPerSec} {
				curves[k].Times = append(curves[k].Times, t)
				curves[k].Values = append(curves[k].Values, v)
			}
		}
		// The distance-matching curves a manifest carries go with them, under the names an engine's distance matching looks up.
		for _, mc := range []struct {
			name string
			at   func(animrootmotion.RootMotionSample) *float64
		}{
			{"distance_to_stop", func(s animrootmotion.RootMotionSample) *float64 { return s.DistanceToStop }},
			{"distance_from_start", func(s animrootmotion.RootMotionSample) *float64 { return s.DistanceFromStart }},
			{"remaining_turn", func(s animrootmotion.RootMotionSample) *float64 { return s.RemainingTurnDeg }},
		} {
			if len(m.Samples) == 0 || mc.at(m.Samples[0]) == nil {
				continue
			}
			c := EngineCurve{Name: mc.name}
			for _, s := range m.Samples {
				if v := mc.at(s); v != nil {
					c.Times, c.Values = append(c.Times, s.Time-start), append(c.Values, *v)
				}
			}
			curves = append(curves, c)
		}
		clips[i].Curves = slices.DeleteFunc(clips[i].Curves, func(c EngineCurve) bool {
			return slices.ContainsFunc(curves, func(n EngineCurve) bool { return n.Name == c.Name })
		})
		clips[i].Curves = append(clips[i].Curves, curves...)
	}
	return nil
}

// EncodeEngineEvents writes clips' events and curves in the import format of engine: a Unity ModelImporter fragment, an Unreal sidecar JSON, or a Godot AnimationLibrary resource. The output depends only on its inputs.
func EncodeEngineEvents(engine string, clips []EngineClip, o EngineEventsOptions) ([]byte, error) {
	clips, err := normalizeEngineClips(clips)
	if err != nil {
		return nil, err
	}
	switch engine {
	case EngineUnity:
		return encodeUnity(clips, o, nil), nil
	case EngineUnreal:
		return encodeUnrealSidecar(clips, o, "", false)
	case EngineGodot:
		return encodeGodotEvents(clips), nil
	}
	return nil, fmt.Errorf("unknown engine %q: want %s", engine, strings.Join(Engines, ", "))
}

// normalizeEngineClips is a copy of clips with each event's data in JSON's types and the events in time order.
func normalizeEngineClips(clips []EngineClip) ([]EngineClip, error) {
	clips = slices.Clone(clips)
	for i := range clips {
		clips[i].Events = slices.Clone(clips[i].Events)
		for k, e := range clips[i].Events {
			if len(e.Data) == 0 {
				continue
			}
			// A round trip through JSON gives every number one type, float64, as data read from a file has.
			raw, err := json.Marshal(e.Data)
			if err != nil {
				return nil, fmt.Errorf("clip %q event %q data: %w", clips[i].Name, e.Name, err)
			}
			clips[i].Events[k].Data = nil
			if err := json.Unmarshal(raw, &clips[i].Events[k].Data); err != nil {
				return nil, err
			}
		}
		slices.SortStableFunc(clips[i].Events, func(a, b anim3d.ClipEvent) int {
			if a.Time != b.Time {
				if a.Time < b.Time {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Name, b.Name)
		})
	}
	return clips, nil
}

// engf formats v rounded to a micro-unit without an exponent, which every format here reads.
func engf(v float64) string {
	v = animcore.R6(v)
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// engNorm is t as a fraction of dur, the time Unity's import settings store.
func engNorm(t, dur float64) float64 {
	if dur <= 0 {
		return 0
	}
	return min(1, max(0, t/dur))
}

func engNumber(data map[string]any, key string) (float64, bool) {
	v, ok := data[key].(float64)
	return v, ok && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// Unity: a ModelImporter fragment whose clipAnimations entries carry the events and curves. The field names and their order follow what Unity writes into a model's .meta (ClipAnimationInfo serializedVersion 16, AnimationEvent, ClipAnimationInfoCurve).

const unityBodyMask = "01000000010000000100000001000000010000000100000001000000010000000100000001000000010000000100000001000000"

var unityPlain = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_ ./()-]*$`)

// unityStr quotes s the way YAML needs when it is not a plain scalar.
func unityStr(s string) string {
	if unityPlain.MatchString(s) && !strings.HasSuffix(s, " ") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// unityEventParams maps an event's payload and data onto AnimationEvent's string, float and int parameters.
func unityEventParams(e anim3d.ClipEvent) (str string, f float64, i int64) {
	str = e.Payload
	if s, ok := e.Data["string"].(string); ok && str == "" {
		str = s
	}
	f, _ = engNumber(e.Data, "float")
	if v, ok := engNumber(e.Data, "int"); ok {
		i = int64(v)
	}
	return str, f, i
}

// encodeUnity writes clips as a ModelImporter fragment; with s, an import settings one that also carries the clips' loop and root motion flags, the file scale and the avatar.
func encodeUnity(clips []EngineClip, o EngineEventsOptions, s *ImportSettings) []byte {
	var b strings.Builder
	if o.Model != "" {
		if s != nil {
			fmt.Fprintf(&b, "# Kiln import settings for %s: merge these fields into the ModelImporter section of %s.meta.\n", o.Model, o.Model)
		} else {
			fmt.Fprintf(&b, "# Kiln clip events for %s: merge animations.clipAnimations into the ModelImporter section of %s.meta.\n", o.Model, o.Model)
		}
	}
	b.WriteString("ModelImporter:\n  animations:\n")
	writeUnityClips(&b, clips, o)
	if s != nil {
		writeUnityHuman(&b, s)
	}
	return []byte(b.String())
}

func writeUnityClips(b *strings.Builder, clips []EngineClip, o EngineEventsOptions) {
	if len(clips) == 0 {
		b.WriteString("    clipAnimations: []\n")
		return
	}
	b.WriteString("    clipAnimations:\n")
	fps := o.FPS
	if fps <= 0 {
		fps = 30
	}
	for _, c := range clips {
		fmt.Fprintf(b, "    - serializedVersion: 16\n")
		fmt.Fprintf(b, "      name: %s\n", unityStr(c.Name))
		fmt.Fprintf(b, "      takeName: %s\n", unityStr(c.Name))
		b.WriteString("      internalID: 0\n      firstFrame: 0\n")
		fmt.Fprintf(b, "      lastFrame: %s\n", engf(c.Duration*fps))
		b.WriteString("      wrapMode: 0\n      orientationOffsetY: 0\n      level: 0\n")
		b.WriteString(unityClipFlags(c))
		b.WriteString("      heightFromFeet: 0\n      mirror: 0\n")
		fmt.Fprintf(b, "      bodyMask: %s\n", unityBodyMask)
		if len(c.Curves) == 0 {
			b.WriteString("      curves: []\n")
		} else {
			b.WriteString("      curves:\n")
			for _, cv := range c.Curves {
				fmt.Fprintf(b, "      - name: %s\n        curve:\n          serializedVersion: 2\n          m_Curve:\n", unityStr(cv.Name))
				u := make([]float64, len(cv.Times))
				for k, t := range cv.Times {
					u[k] = engNorm(t, c.Duration)
				}
				for k := range cv.Times {
					in, out := unitySlope(u, cv.Values, k-1, k), unitySlope(u, cv.Values, k, k+1)
					fmt.Fprintf(b, "          - serializedVersion: 3\n            time: %s\n            value: %s\n            inSlope: %s\n            outSlope: %s\n            tangentMode: 0\n            weightedMode: 0\n            inWeight: 0.33333334\n            outWeight: 0.33333334\n", engf(u[k]), engf(cv.Values[k]), engf(in), engf(out))
				}
				b.WriteString("          m_PreInfinity: 2\n          m_PostInfinity: 2\n          m_RotationOrder: 4\n")
			}
		}
		if events := unitySyncEvents(c); len(events) == 0 {
			b.WriteString("      events: []\n")
		} else {
			b.WriteString("      events:\n")
			for _, e := range events {
				str, f, i := unityEventParams(e)
				data := "''"
				if str != "" {
					data = unityStr(str)
				}
				fmt.Fprintf(b, "      - time: %s\n        functionName: %s\n        data: %s\n        objectReferenceParameter: {instanceID: 0}\n        floatParameter: %s\n        intParameter: %d\n        messageOptions: 0\n", engf(engNorm(float64(e.Time), c.Duration)), unityStr(e.Name), data, engf(f), i)
			}
		}
		b.WriteString("      transformMask: []\n      maskType: 3\n      maskSource: {instanceID: 0}\n      additiveReferencePoseFrame: 0\n")
	}
}

// unitySlope is the slope of the line from key a to key b, 0 when either is outside the curve, so a key's tangents trace linear interpolation.
func unitySlope(u, v []float64, a, b int) float64 {
	if a < 0 || b >= len(u) || u[b] <= u[a] {
		return 0
	}
	return (v[b] - v[a]) / (u[b] - u[a])
}

// Unreal: a JSON sidecar the editor script beside it applies with unreal.AnimationLibrary.

const unrealDefaultTrack = "Events"

type unrealSidecar struct {
	Format    string           `json:"format"`
	Version   int              `json:"version"`
	Model     string           `json:"model,omitempty"`
	Sequences []unrealSequence `json:"sequences"`
}

type unrealSequence struct {
	Name     string         `json:"name"`
	Length   json.Number    `json:"length"`
	Notifies []unrealNotify `json:"notifies"`
	Curves   []unrealCurve  `json:"curves"`
	// SyncGroup and SyncMarkers are the clip's foot-plant sync markers, which the script adds as AnimSequence sync markers; the group is informational, as Unreal sets it on the graph's sequence players.
	SyncGroup   string             `json:"sync_group,omitempty"`
	SyncMarkers []unrealSyncMarker `json:"sync_markers,omitempty"`
	// The import settings the script sets as AnimSequence editor properties; an events sidecar leaves them out.
	Loop               *bool  `json:"loop,omitempty"`
	EnableRootMotion   *bool  `json:"enable_root_motion,omitempty"`
	RootMotionRootLock string `json:"root_motion_root_lock,omitempty"`
	ForceRootLock      *bool  `json:"force_root_lock,omitempty"`
	Interpolation      string `json:"interpolation,omitempty"`
}

type unrealNotify struct {
	Name    string         `json:"name"`
	Time    json.Number    `json:"time"`
	Track   string         `json:"track"`
	Payload string         `json:"payload,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

type unrealSyncMarker struct {
	Name  string      `json:"name"`
	Time  json.Number `json:"time"`
	Track string      `json:"track"`
	Phase json.Number `json:"phase"`
}

type unrealCurve struct {
	Name   string        `json:"name"`
	Times  []json.Number `json:"times"`
	Values []json.Number `json:"values"`
}

// encodeUnrealSidecar writes the sidecar the editor script applies: each clip's notifies and curves, and with settings its loop, root motion and interpolation, for every clip that has any.
func encodeUnrealSidecar(clips []EngineClip, o EngineEventsOptions, rootBone string, settings bool) ([]byte, error) {
	doc := unrealSidecar{Format: "kiln-unreal-anim-events", Version: 1, Model: o.Model, Sequences: []unrealSequence{}}
	for _, c := range clips {
		withImport := settings && c.Import != nil
		if len(c.Events) == 0 && len(c.Curves) == 0 && !withImport && c.Sync == nil {
			continue
		}
		s := unrealSequence{Name: c.Name, Length: json.Number(engf(c.Duration)), Notifies: []unrealNotify{}, Curves: []unrealCurve{}}
		if !withImport {
			s.Loop = c.Loop
		}
		if withImport {
			loop := c.Import.Loop
			enable, force := unrealRootMotion(c.Import, rootBone)
			s.Loop, s.EnableRootMotion, s.ForceRootLock = &loop, &enable, &force
			s.RootMotionRootLock, s.Interpolation = "ANIM_FIRST_FRAME", c.Import.Interpolation
		}
		for _, e := range c.Events {
			track := unrealDefaultTrack
			if t, ok := e.Data["track"].(string); ok && t != "" {
				track = t
			}
			s.Notifies = append(s.Notifies, unrealNotify{Name: e.Name, Time: json.Number(engf(float64(e.Time))), Track: track, Payload: e.Payload, Data: e.Data})
		}
		for _, cv := range c.Curves {
			uc := unrealCurve{Name: cv.Name, Times: []json.Number{}, Values: []json.Number{}}
			for k := range cv.Times {
				uc.Times = append(uc.Times, json.Number(engf(cv.Times[k])))
				uc.Values = append(uc.Values, json.Number(engf(cv.Values[k])))
			}
			s.Curves = append(s.Curves, uc)
		}
		if c.Sync != nil {
			s.SyncGroup = c.Sync.Group
			for _, m := range c.Sync.Markers {
				s.SyncMarkers = append(s.SyncMarkers, unrealSyncMarker{Name: m.Name, Time: json.Number(engf(m.Time)), Track: UnrealSyncTrack, Phase: json.Number(engf(m.Phase))})
			}
		}
		doc.Sequences = append(doc.Sequences, s)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// Godot: an AnimationLibrary resource (text format 3, Godot 4) with one animation per clip: a method track on the AnimationPlayer's root node calling each event by name, and a value track per curve into the root's metadata.

// godotStr is s as a Godot text-resource string literal.
func godotStr(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	return `"` + r.Replace(s) + `"`
}

// godotFloat is v as a float literal, with a decimal point so a value track keys floats.
func godotFloat(v float64) string {
	s := engf(v)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// godotVariant writes a JSON value as a Godot Variant literal, with dictionary keys sorted.
func godotVariant(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		// JSON does not tell 3 from 3.0, so a whole number reads as the int a script most likely wants.
		return engf(x)
	case string:
		return godotStr(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = godotVariant(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = godotStr(k) + ": " + godotVariant(x[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return godotStr(fmt.Sprint(v))
}

func godotTimes(ts []float64) string {
	parts := make([]string, len(ts))
	for i, t := range ts {
		parts[i] = engf(t)
	}
	return "PackedFloat32Array(" + strings.Join(parts, ", ") + ")"
}

func godotOnes(n int) string {
	return "PackedFloat32Array(" + strings.TrimSuffix(strings.Repeat("1, ", n), ", ") + ")"
}

func godotTrack(b *strings.Builder, i int, kind, path string) {
	fmt.Fprintf(b, "tracks/%d/type = %s\ntracks/%d/imported = false\ntracks/%d/enabled = true\ntracks/%d/path = NodePath(%s)\ntracks/%d/interp = 1\ntracks/%d/loop_wrap = true\n", i, godotStr(kind), i, i, i, godotStr(path), i, i)
}

func encodeGodotEvents(clips []EngineClip) []byte {
	var kept []EngineClip
	for _, c := range clips {
		if len(c.Events) > 0 || len(c.Curves) > 0 || c.Sync != nil {
			kept = append(kept, c)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[gd_resource type=\"AnimationLibrary\" load_steps=%d format=3]\n\n", len(kept)+1)
	for ci, c := range kept {
		fmt.Fprintf(&b, "[sub_resource type=\"Animation\" id=\"Animation_%d\"]\nresource_name = %s\nlength = %s\n", ci, godotStr(c.Name), godotFloat(c.Duration))
		if c.Loop != nil && *c.Loop {
			b.WriteString("loop_mode = 1\n")
		}
		track := 0
		if len(c.Events) > 0 {
			godotTrack(&b, track, "method", ".")
			times := make([]float64, len(c.Events))
			values := make([]string, len(c.Events))
			for i, e := range c.Events {
				times[i] = float64(e.Time)
				var args []string
				if e.Payload != "" || len(e.Data) > 0 {
					args = append(args, godotStr(e.Payload))
				}
				if len(e.Data) > 0 {
					args = append(args, godotVariant(e.Data))
				}
				values[i] = fmt.Sprintf("{\n\"args\": [%s],\n\"method\": &%s\n}", strings.Join(args, ", "), godotStr(e.Name))
			}
			fmt.Fprintf(&b, "tracks/%d/keys = {\n\"times\": %s,\n\"transitions\": %s,\n\"values\": [%s]\n}\n", track, godotTimes(times), godotOnes(len(times)), strings.Join(values, ", "))
			track++
		}
		for _, cv := range c.Curves {
			godotTrack(&b, track, "value", ".:metadata/"+cv.Name)
			values := make([]string, len(cv.Values))
			for i, v := range cv.Values {
				values[i] = godotFloat(v)
			}
			fmt.Fprintf(&b, "tracks/%d/keys = {\n\"times\": %s,\n\"transitions\": %s,\n\"update\": 0,\n\"values\": [%s]\n}\n", track, godotTimes(cv.Times), godotOnes(len(cv.Times)), strings.Join(values, ", "))
			track++
		}
		godotSyncMetadata(&b, c)
		b.WriteString("\n")
	}
	b.WriteString("[resource]\n")
	if len(kept) == 0 {
		b.WriteString("_data = {}\n")
		return []byte(b.String())
	}
	entries := make([]string, len(kept))
	for ci, c := range kept {
		entries[ci] = fmt.Sprintf("%s: SubResource(\"Animation_%d\")", godotStr(c.Name), ci)
	}
	fmt.Fprintf(&b, "_data = {\n%s\n}\n", strings.Join(entries, ",\n"))
	return []byte(b.String())
}
