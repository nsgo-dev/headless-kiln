package animimport

import (
	"bytes"
	_ "embed"
	"encoding/json"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// Unreal: a description (.unreal.json) in Unreal's axes and units and the editor Python script (.unreal.py) that builds a Level Sequence from it with the Sequencer scripting API, which ships enabled with the editor: a spawnable CineCameraActor per camera track with its filmback, keyed transform, focal length, manual focus distance and aperture, a Camera Cut track, a possessable binding for each level actor named after an object a track drives, and the signal markers as marked frames. Event tracks are left out because their endpoints are Director Blueprint functions a script cannot author.

type unrealSequenceKey struct {
	Time          float64    `json:"time"`
	Location      [3]float64 `json:"location"`
	Rotation      [3]float64 `json:"rotation"`
	FocalLength   float64    `json:"focalLength"`
	FocusDistance float64    `json:"focusDistance,omitempty"`
}

type unrealSequenceCamera struct {
	Name     string              `json:"name"`
	Track    string              `json:"track"`
	Filmback [2]float64          `json:"filmback"`
	FStop    float64             `json:"fstop,omitempty"`
	Focus    bool                `json:"focus"`
	Keys     []unrealSequenceKey `json:"keys"`
}

type unrealSequenceDoc struct {
	Sequence string                 `json:"sequence"`
	Model    string                 `json:"model,omitempty"`
	FPS      int                    `json:"fps"`
	Duration float64                `json:"duration"`
	Axes     string                 `json:"axes"`
	Cameras  []unrealSequenceCamera `json:"cameras"`
	Cuts     []CameraCut            `json:"cuts"`
	Bindings []SequenceBinding      `json:"bindings"`
	Events   []seqEvent             `json:"events"`
}

// encodeUnrealSequenceJSON writes seq in Unreal's frame: Y and Z swapped and centimetres, as Unreal's FBX and glTF importers map a model, rotations as pitch, yaw and roll in degrees unwrapped from key to key, and focus distances in centimetres.
func encodeUnrealSequenceJSON(seq Sequence, nodes map[string]string) ([]byte, error) {
	doc := unrealSequenceDoc{
		Sequence: seq.Name, Model: seq.Model, FPS: seq.FPS, Duration: jr6(seq.Duration),
		Axes:     "Unreal, left-handed Z up, centimetres: Y and Z swapped as Unreal's FBX and glTF importers map them; rotation is pitch, yaw, roll in degrees",
		Cameras:  []unrealSequenceCamera{},
		Cuts:     seqCuts(seq, nodes),
		Bindings: append([]SequenceBinding{}, seq.Bindings...),
		Events:   seqEvents(seq),
	}
	for _, cam := range seq.Cameras {
		uc := unrealSequenceCamera{Name: nodes[cam.Name], Track: cam.Name, Filmback: [2]float64{jr6(cam.FilmWidth), jr6(cam.FilmHeight)}, FStop: jr6(cam.FStop), Focus: cam.Focus}
		var prev [3]float64
		for i, k := range cam.Keys {
			p, y, r := unrealCameraRot(seqQ(k.Rot))
			if i > 0 {
				p, y, r = unwrapDegrees(p, prev[0]), unwrapDegrees(y, prev[1]), unwrapDegrees(r, prev[2])
			}
			prev = [3]float64{p, y, r}
			key := unrealSequenceKey{
				Time:        jr6(float64(cam.Times[i])),
				Location:    [3]float64{jr6(float64(k.Pos.X) * 100), jr6(float64(k.Pos.Z) * 100), jr6(float64(k.Pos.Y) * 100)},
				Rotation:    [3]float64{jr6(p), jr6(y), jr6(r)},
				FocalLength: jr6(k.FocalLength),
			}
			if cam.Focus {
				key.FocusDistance = jr6(k.FocusDistance * 100)
			}
			uc.Keys = append(uc.Keys, key)
		}
		doc.Cameras = append(doc.Cameras, uc)
	}
	return seqJSON(doc)
}

// jr6 is v rounded to a micro-unit as JSON writes it, without a negative zero.
func jr6(v float64) float64 { return animcore.R6(v) + 0 }

// seqJSON encodes v indented, without HTML escaping, with a trailing newline.
func seqJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

//go:embed sequence_unreal.py
var unrealSequenceScript []byte
