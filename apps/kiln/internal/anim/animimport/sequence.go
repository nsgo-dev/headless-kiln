package animimport

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Sequence is a cutscene as an engine cinematic: its cameras sampled one by one, which of them is live over which span, the scene objects each track drives and the signal markers, for EncodeSequence to write as a Godot scene, a Unity clip or an Unreal Level Sequence.
type Sequence struct {
	// Name is the clip the export wrote the cutscene as, and what the sequence is called.
	Name string
	// Model is the base name of the model file beside the sequence, which holds the clip's object animation.
	Model string
	// FPS is the rate the cameras are keyed at; Duration is the cutscene's length in seconds.
	FPS      int
	Duration float64
	// Cameras are the perspective camera tracks as SampleCameras samples them.
	Cameras []scenecore.ExportCamera
	Cuts    []CameraCut
	// Bindings are the tracks that drive scene objects, in file order.
	Bindings []SequenceBinding
	// Events are the cutscene's signal markers, nested cutscenes' included, as the exported clip carries them.
	Events []anim3d.ClipEvent
}

// CameraCut is the span in seconds over which the camera named Camera holds the view.
type CameraCut struct {
	Camera string  `json:"camera"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
}

// SequenceBinding is a cutscene track and the scene objects it drives, which the exported model names its nodes after.
type SequenceBinding struct {
	Track   string   `json:"track"`
	Kind    string   `json:"kind"`
	Objects []string `json:"objects"`
}

// Sequence samples the cutscene's cameras at fps as SampleCameras does and finds its camera cuts and object bindings; the caller fills in Name, Model and Events, which come from the exported clip. It returns, as SampleCameras does, the orthographic camera tracks it leaves out, and no cut is written for the spans they hold.
func (c *Clip) Sequence(fps int, o CameraOptions) (Sequence, []string, error) {
	cams, dropped, err := c.SampleCameras(fps, o)
	if err != nil {
		return Sequence{}, nil, err
	}
	kept := map[string]bool{}
	for _, cam := range cams {
		kept[cam.Name] = true
	}
	return Sequence{
		Name:     o.Clip,
		FPS:      fps,
		Duration: c.Length().Seconds(),
		Cameras:  cams,
		Cuts:     cameraCuts(c.Cutscene, c.Length(), kept),
		Bindings: sequenceBindings(c.Cutscene),
	}, dropped, nil
}

// cameraCuts is which camera track holds the view over [0, length], as NSGo Game's player resolves camera tracks: in file order, each from the start of its first clip that poses the camera, so the last track to have started wins. A shake clip only shakes the pose another clip gives, so it starts no track. Spans held by the scene's own camera, before any track starts, or by a track not in kept are left out.
func cameraCuts(cs cutscene.Cutscene, length time.Duration, kept map[string]bool) []CameraCut {
	if length <= 0 {
		return nil
	}
	type start struct {
		at    time.Duration
		label string
	}
	var starts []start
	bounds := []time.Duration{0, length}
	for ti, tr := range cs.Tracks {
		if tr.Kind != cutscene.TrackCamera {
			continue
		}
		i := slices.IndexFunc(tr.Clips, func(cl cutscene.Clip) bool { return cl.Action != cutscene.ActionShake })
		if i < 0 || time.Duration(tr.Clips[i].Start) >= length {
			continue
		}
		at := time.Duration(tr.Clips[i].Start)
		starts = append(starts, start{at, trackLabel(tr, ti)})
		bounds = append(bounds, at)
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	live := func(t time.Duration) string {
		label := ""
		for _, s := range starts {
			if s.at <= t {
				label = s.label
			}
		}
		return label
	}
	var cuts []CameraCut
	for i := 0; i+1 < len(bounds); i++ {
		a, b := bounds[i], bounds[i+1]
		label := live(a)
		if label == "" || !kept[label] {
			continue
		}
		if n := len(cuts); n > 0 && cuts[n-1].Camera == label && cuts[n-1].End == a.Seconds() {
			cuts[n-1].End = b.Seconds()
			continue
		}
		cuts = append(cuts, CameraCut{Camera: label, Start: a.Seconds(), End: b.Seconds()})
	}
	return cuts
}

// sequenceBindings is each track that drives scene objects with the objects it names, in file order: camera, dialogue, sound, music and signal tracks drive none.
func sequenceBindings(cs cutscene.Cutscene) []SequenceBinding {
	var out []SequenceBinding
	for ti, tr := range cs.Tracks {
		switch tr.Kind {
		case cutscene.TrackCamera, cutscene.TrackDialogue, cutscene.TrackSound, cutscene.TrackMusic, cutscene.TrackSignal:
			continue
		}
		var objs []string
		for _, id := range slices.Concat([]string{tr.Target, tr.Upper, tr.Lower, tr.End}, tr.Chain, []string{tr.Root, tr.Tip, tr.Object}) {
			if id != "" && !slices.Contains(objs, id) {
				objs = append(objs, id)
			}
		}
		if len(objs) == 0 {
			continue
		}
		out = append(out, SequenceBinding{Track: trackLabel(tr, ti), Kind: string(tr.Kind), Objects: objs})
	}
	return out
}

// SequenceFile is one file EncodeSequence writes, named relative to the model's directory.
type SequenceFile struct {
	Name string
	Data []byte
}

// SequenceFileNames are the files EncodeSequence writes for engine beside the model of stem, the first of them the one the engine opens.
func SequenceFileNames(stem, engine string) []string {
	base := stem + ".sequence"
	switch engine {
	case EngineGodot:
		return []string{base + ".tscn"}
	case EngineUnity:
		return []string{base + ".anim", base + ".unity.json", base + ".unity.cs"}
	case EngineUnreal:
		return []string{base + ".unreal.json", base + ".unreal.py"}
	}
	return nil
}

// EncodeSequence writes seq for engine beside the model of stem: a Godot scene, a Unity animation clip with its description and editor script, or an Unreal description with the editor script that builds a Level Sequence from it. The output depends only on its inputs.
func EncodeSequence(engine string, seq Sequence, stem string) ([]SequenceFile, error) {
	names := SequenceFileNames(stem, engine)
	if names == nil {
		return nil, fmt.Errorf("sequence: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
	}
	if seq.FPS <= 0 {
		return nil, fmt.Errorf("sequence: fps must be positive, got %d", seq.FPS)
	}
	for _, cam := range seq.Cameras {
		if len(cam.Times) != len(cam.Keys) || len(cam.Keys) == 0 {
			return nil, fmt.Errorf("sequence: camera %q has %d keys at %d times", cam.Name, len(cam.Keys), len(cam.Times))
		}
	}
	nodes := seqNodeNames(seq.Cameras)
	switch engine {
	case EngineGodot:
		return []SequenceFile{{names[0], encodeGodotSequence(seq, nodes)}}, nil
	case EngineUnity:
		data, err := encodeUnitySequenceJSON(seq, nodes, names[0])
		if err != nil {
			return nil, err
		}
		return []SequenceFile{{names[0], encodeUnitySequenceClip(seq, nodes)}, {names[1], data}, {names[2], unitySequenceScript(seq, stem, names[0], names[1])}}, nil
	}
	data, err := encodeUnrealSequenceJSON(seq, nodes)
	if err != nil {
		return nil, err
	}
	return []SequenceFile{{names[0], data}, {names[1], slices.Clone(unrealSequenceScript)}}, nil
}

// seqNodeNames names each camera's engine object after its track label, with what no engine allows in a node name replaced by _ and a repeat numbered.
func seqNodeNames(cams []scenecore.ExportCamera) map[string]string {
	out := map[string]string{}
	used := map[string]bool{}
	for _, cam := range cams {
		b := []byte(cam.Name)
		for i, ch := range b {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_' || ch == '-') {
				b[i] = '_'
			}
		}
		name := string(b)
		if name == "" {
			name = "camera"
		}
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s_%d", string(b), n)
		}
		used[name] = true
		out[cam.Name] = name
	}
	return out
}

// seqQuat is a rotation in float64, so the frame changes below round the same on every architecture.
type seqQuat struct{ X, Y, Z, W float64 }

func seqQ(q math3d.Quat) seqQuat {
	return seqQuat{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
}

// rotate is v turned by q.
func (q seqQuat) Rotate(v [3]float64) [3]float64 {
	// t = 2 q.xyz × v; v' = v + w t + q.xyz × t
	tx := 2 * (q.Y*v[2] - q.Z*v[1])
	ty := 2 * (q.Z*v[0] - q.X*v[2])
	tz := 2 * (q.X*v[1] - q.Y*v[0])
	return [3]float64{
		v[0] + q.W*tx + q.Y*tz - q.Z*ty,
		v[1] + q.W*ty + q.Z*tx - q.X*tz,
		v[2] + q.W*tz + q.X*ty - q.Y*tx,
	}
}

// unityCameraRot is the Unity rotation of a camera NSGo Game turns by q: X mirrored, as Unity's FBX and glTF importers mirror it, which takes (x, y, z, w) to (x, -y, -z, w), then half a turn about the camera's own Y, since a Unity camera looks down +Z where NSGo Game's looks down -Z.
func unityCameraRot(q seqQuat) seqQuat { return seqQuat{q.Z, q.W, q.X, q.Y} }

// unrealCameraRot is the Unreal rotator, pitch, yaw and roll in degrees, of a camera NSGo Game turns by q: its forward (-Z) and up (+Y) with Y and Z swapped, as Unreal's FBX and glTF importers map axes, give the rotator whose X axis is the forward and Z axis the up (FRotationMatrix).
func unrealCameraRot(q seqQuat) (pitch, yaw, roll float64) {
	f := q.Rotate([3]float64{0, 0, -1})
	u := q.Rotate([3]float64{0, 1, 0})
	f[1], f[2] = f[2], f[1]
	u[1], u[2] = u[2], u[1]
	yaw = math.Atan2(f[1], f[0])
	pitch = math.Atan2(f[2], math.Hypot(f[0], f[1]))
	sy, cy := math.Sincos(yaw)
	sp, cp := math.Sincos(pitch)
	right := -sy*u[0] + cy*u[1]
	up := -sp*cy*u[0] - sp*sy*u[1] + cp*u[2]
	roll = math.Atan2(right, up)
	return pitch * 180 / math.Pi, yaw * 180 / math.Pi, roll * 180 / math.Pi
}

// unwrapDegrees is a moved by whole turns to lie within half a turn of prev, so a key never spins the long way round from the one before.
func unwrapDegrees(a, prev float64) float64 {
	return a - 360*math.Round((a-prev)/360)
}
