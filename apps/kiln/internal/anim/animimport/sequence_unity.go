package animimport

import (
	_ "embed"
	"fmt"
	"math"
	"strings"
)

// Unity: an AnimationClip asset (.anim, the YAML Unity saves clips as) for a root GameObject with one child Camera per camera track, which Unity imports without a package: each camera's local position and rotation, field of view, clip planes and, where Unity 2022.2 and later serialize them on the Camera, focus distance and aperture, Camera.enabled switched at each cut, and the signal markers as AnimationEvents. A Timeline asset was the alternative, but its YAML names the Timeline package's script GUIDs and track bindings that only the editor resolves, so a hand-written one breaks between package versions; a clip keeps to the engine's own serialization. The description (.unity.json) carries what a clip cannot, the bindings, and the editor script builds the cameras, an Animator Controller for the clip and the model with an Animator playing its own clip of the same name.

// unityCurve is one float curve of the clip: attribute of the component classID on the object at path.
type unityCurve struct {
	path, attribute string
	classID         int
	times, values   []float64
	// step holds each value until the next key.
	step bool
}

// unityTransformID and unityCameraID are the class IDs of Transform and Camera.
const (
	unityTransformID = 4
	unityCameraID    = 20
)

// encodeUnitySequenceClip writes seq as a Unity AnimationClip, cameras named by nodes.
func encodeUnitySequenceClip(seq Sequence, nodes map[string]string) []byte {
	var rot, pos, floats []unityCurve
	type quatCurve struct {
		path  string
		times []float64
		q     []seqQuat
	}
	var quats []quatCurve
	type vecCurve struct {
		path  string
		times []float64
		v     [][3]float64
	}
	var vecs []vecCurve
	for _, cam := range seq.Cameras {
		path := nodes[cam.Name]
		n := len(cam.Keys)
		times := make([]float64, n)
		qs := make([]seqQuat, n)
		ps := make([][3]float64, n)
		comp := [4][]float64{}
		pcomp := [3][]float64{}
		fov, near, far, focus := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
		for i, k := range cam.Keys {
			times[i] = float64(cam.Times[i])
			q := unityCameraRot(seqQ(k.Rot))
			qs[i] = q
			ps[i] = [3]float64{-float64(k.Pos.X), float64(k.Pos.Y), float64(k.Pos.Z)}
			for c, v := range []float64{q.X, q.Y, q.Z, q.W} {
				comp[c] = append(comp[c], v)
			}
			for c, v := range ps[i] {
				pcomp[c] = append(pcomp[c], v)
			}
			fov[i], near[i], far[i], focus[i] = k.FOVY*180/math.Pi, k.Near, k.Far, k.FocusDistance
		}
		quats = append(quats, quatCurve{path, times, qs})
		vecs = append(vecs, vecCurve{path, times, ps})
		for c, axis := range []string{"x", "y", "z"} {
			pos = append(pos, unityCurve{path: path, attribute: "m_LocalPosition." + axis, classID: unityTransformID, times: times, values: pcomp[c]})
		}
		for c, axis := range []string{"x", "y", "z", "w"} {
			rot = append(rot, unityCurve{path: path, attribute: "m_LocalRotation." + axis, classID: unityTransformID, times: times, values: comp[c]})
		}
		floats = append(floats,
			unityCurve{path: path, attribute: "field of view", classID: unityCameraID, times: times, values: fov},
			unityCurve{path: path, attribute: "near clip plane", classID: unityCameraID, times: times, values: near},
			unityCurve{path: path, attribute: "far clip plane", classID: unityCameraID, times: times, values: far})
		if cam.Focus {
			floats = append(floats, unityCurve{path: path, attribute: "m_FocusDistance", classID: unityCameraID, times: times, values: focus})
		}
		if cam.FStop > 0 {
			floats = append(floats, unityCurve{path: path, attribute: "m_Aperture", classID: unityCameraID, times: []float64{0}, values: []float64{cam.FStop}, step: true})
		}
		// Camera.enabled is on from each cut the camera starts until the cut ends.
		en := unityCurve{path: path, attribute: "m_Enabled", classID: unityCameraID, step: true}
		set := func(t, v float64) {
			if k := len(en.times); k > 0 && en.times[k-1] == t {
				en.values[k-1] = v
				return
			}
			en.times, en.values = append(en.times, t), append(en.values, v)
		}
		set(0, 0)
		for _, cut := range seq.Cuts {
			if cut.Camera != cam.Name {
				continue
			}
			set(cut.Start, 1)
			if cut.End < seq.Duration {
				set(cut.End, 0)
			}
		}
		floats = append(floats, en)
	}

	var b strings.Builder
	b.WriteString("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n--- !u!74 &7400000\nAnimationClip:\n")
	b.WriteString("  m_ObjectHideFlags: 0\n  m_CorrespondingSourceObject: {fileID: 0}\n  m_PrefabInstance: {fileID: 0}\n  m_PrefabAsset: {fileID: 0}\n")
	fmt.Fprintf(&b, "  m_Name: %s\n", unityStr(seq.Name))
	b.WriteString("  serializedVersion: 7\n  m_Legacy: 0\n  m_Compressed: 0\n  m_UseHighQualityCurve: 1\n")
	if len(quats) == 0 {
		b.WriteString("  m_RotationCurves: []\n")
	} else {
		b.WriteString("  m_RotationCurves:\n")
		for _, qc := range quats {
			b.WriteString("  - curve:\n      serializedVersion: 2\n      m_Curve:\n")
			for i := range qc.times {
				in := seqSlopeQ(qc.times, qc.q, i-1, i)
				out := seqSlopeQ(qc.times, qc.q, i, i+1)
				fmt.Fprintf(&b, "      - serializedVersion: 3\n        time: %s\n        value: %s\n        inSlope: %s\n        outSlope: %s\n        tangentMode: 0\n        weightedMode: 0\n        inWeight: %s\n        outWeight: %s\n", engf(qc.times[i]), unityQuat(qc.q[i]), unityQuat(in), unityQuat(out), unityThirds4, unityThirds4)
			}
			fmt.Fprintf(&b, "      m_PreInfinity: 2\n      m_PostInfinity: 2\n      m_RotationOrder: 4\n    path: %s\n", unityStr(qc.path))
		}
	}
	b.WriteString("  m_CompressedRotationCurves: []\n  m_EulerCurves: []\n")
	if len(vecs) == 0 {
		b.WriteString("  m_PositionCurves: []\n")
	} else {
		b.WriteString("  m_PositionCurves:\n")
		for _, vc := range vecs {
			b.WriteString("  - curve:\n      serializedVersion: 2\n      m_Curve:\n")
			for i := range vc.times {
				in := seqSlopeV(vc.times, vc.v, i-1, i)
				out := seqSlopeV(vc.times, vc.v, i, i+1)
				fmt.Fprintf(&b, "      - serializedVersion: 3\n        time: %s\n        value: %s\n        inSlope: %s\n        outSlope: %s\n        tangentMode: 0\n        weightedMode: 0\n        inWeight: %s\n        outWeight: %s\n", engf(vc.times[i]), unityVec(vc.v[i]), unityVec(in), unityVec(out), unityThirds3, unityThirds3)
			}
			fmt.Fprintf(&b, "      m_PreInfinity: 2\n      m_PostInfinity: 2\n      m_RotationOrder: 4\n    path: %s\n", unityStr(vc.path))
		}
	}
	b.WriteString("  m_ScaleCurves: []\n")
	writeUnityFloatCurves(&b, "m_FloatCurves", floats)
	b.WriteString("  m_PPtrCurves: []\n")
	fmt.Fprintf(&b, "  m_SampleRate: %d\n  m_WrapMode: 0\n", seq.FPS)
	b.WriteString("  m_Bounds:\n    m_Center: {x: 0, y: 0, z: 0}\n    m_Extent: {x: 0, y: 0, z: 0}\n")
	b.WriteString("  m_ClipBindingConstant:\n    genericBindings: []\n    pptrCurveMapping: []\n")
	b.WriteString("  m_AnimationClipSettings:\n    serializedVersion: 2\n    m_AdditiveReferencePoseClip: {fileID: 0}\n    m_AdditiveReferencePoseTime: 0\n    m_StartTime: 0\n")
	fmt.Fprintf(&b, "    m_StopTime: %s\n", engf(seq.Duration))
	b.WriteString("    m_OrientationOffsetY: 0\n    m_Level: 0\n    m_CycleOffset: 0\n    m_HasAdditiveReferencePose: 0\n    m_LoopTime: 0\n    m_LoopBlend: 0\n    m_LoopBlendOrientation: 0\n    m_LoopBlendPositionY: 0\n    m_LoopBlendPositionXZ: 0\n    m_KeepOriginalOrientation: 0\n    m_KeepOriginalPositionY: 1\n    m_KeepOriginalPositionXZ: 0\n    m_HeightFromFeet: 0\n    m_Mirror: 0\n")
	// The editor reads a clip's curves from m_EditorCurves, one float curve per component, and rebuilds the runtime curves above from them.
	editor := append(append(pos, rot...), floats...)
	writeUnityFloatCurves(&b, "m_EditorCurves", editor)
	b.WriteString("  m_EulerEditorCurves: []\n  m_HasGenericRootTransform: 0\n  m_HasMotionFloatCurves: 0\n")
	if len(seq.Events) == 0 {
		b.WriteString("  m_Events: []\n")
	} else {
		b.WriteString("  m_Events:\n")
		for _, e := range seq.Events {
			str, f, i := unityEventParams(e)
			data := "''"
			if str != "" {
				data = unityStr(str)
			}
			fmt.Fprintf(&b, "  - time: %s\n    functionName: %s\n    data: %s\n    objectReferenceParameter: {fileID: 0}\n    floatParameter: %s\n    intParameter: %d\n    messageOptions: 0\n", engf(float64(e.Time)), unityStr(e.Name), data, engf(f), i)
		}
	}
	return []byte(b.String())
}

const (
	unityThirds3 = "{x: 0.33333334, y: 0.33333334, z: 0.33333334}"
	unityThirds4 = "{x: 0.33333334, y: 0.33333334, z: 0.33333334, w: 0.33333334}"
)

func writeUnityFloatCurves(b *strings.Builder, field string, curves []unityCurve) {
	if len(curves) == 0 {
		fmt.Fprintf(b, "  %s: []\n", field)
		return
	}
	fmt.Fprintf(b, "  %s:\n", field)
	for _, cv := range curves {
		b.WriteString("  - curve:\n      serializedVersion: 2\n      m_Curve:\n")
		for i := range cv.times {
			in, out, mode := "Infinity", "Infinity", 103
			if !cv.step {
				in, out, mode = engf(seqSlope(cv.times, cv.values, i-1, i)), engf(seqSlope(cv.times, cv.values, i, i+1)), 0
			}
			fmt.Fprintf(b, "      - serializedVersion: 3\n        time: %s\n        value: %s\n        inSlope: %s\n        outSlope: %s\n        tangentMode: %d\n        weightedMode: 0\n        inWeight: 0.33333334\n        outWeight: 0.33333334\n", engf(cv.times[i]), engf(cv.values[i]), in, out, mode)
		}
		fmt.Fprintf(b, "      m_PreInfinity: 2\n      m_PostInfinity: 2\n      m_RotationOrder: 4\n    attribute: %s\n    path: %s\n    classID: %d\n    script: {fileID: 0}\n    flags: 0\n", unityStr(cv.attribute), unityStr(cv.path), cv.classID)
	}
}

// seqSlope is the slope from key a to key b of a curve, 0 when either is outside it, so the tangents trace straight lines between the samples.
func seqSlope(times, values []float64, a, b int) float64 {
	if a < 0 || b >= len(times) || times[b] <= times[a] {
		return 0
	}
	return (values[b] - values[a]) / (times[b] - times[a])
}

func seqSlopeQ(times []float64, q []seqQuat, a, b int) seqQuat {
	if a < 0 || b >= len(times) || times[b] <= times[a] {
		return seqQuat{}
	}
	dt := times[b] - times[a]
	return seqQuat{(q[b].X - q[a].X) / dt, (q[b].Y - q[a].Y) / dt, (q[b].Z - q[a].Z) / dt, (q[b].W - q[a].W) / dt}
}

func seqSlopeV(times []float64, v [][3]float64, a, b int) [3]float64 {
	if a < 0 || b >= len(times) || times[b] <= times[a] {
		return [3]float64{}
	}
	dt := times[b] - times[a]
	return [3]float64{(v[b][0] - v[a][0]) / dt, (v[b][1] - v[a][1]) / dt, (v[b][2] - v[a][2]) / dt}
}

func unityQuat(q seqQuat) string {
	return fmt.Sprintf("{x: %s, y: %s, z: %s, w: %s}", engf(q.X), engf(q.Y), engf(q.Z), engf(q.W))
}

func unityVec(v [3]float64) string {
	return fmt.Sprintf("{x: %s, y: %s, z: %s}", engf(v[0]), engf(v[1]), engf(v[2]))
}

// unitySequenceCamera is a camera in the Unity description: its object under the sequence root, its track and its film gate and aperture, which the editor script sets on the Camera.
type unitySequenceCamera struct {
	Name   string     `json:"name"`
	Track  string     `json:"track"`
	Sensor [2]float64 `json:"sensor"`
	FStop  float64    `json:"fstop,omitempty"`
}

type unitySequenceDoc struct {
	Sequence string                `json:"sequence"`
	Model    string                `json:"model,omitempty"`
	Clip     string                `json:"clip"`
	Anim     string                `json:"anim"`
	FPS      int                   `json:"fps"`
	Duration float64               `json:"duration"`
	Axes     string                `json:"axes"`
	Cameras  []unitySequenceCamera `json:"cameras"`
	Cuts     []CameraCut           `json:"cuts"`
	Bindings []SequenceBinding     `json:"bindings"`
	Events   []seqEvent            `json:"events"`
}

// seqEvent is a signal marker in a description.
type seqEvent struct {
	Time    float64        `json:"time"`
	Name    string         `json:"name"`
	Payload string         `json:"payload,omitempty"`
	Args    map[string]any `json:"args,omitempty"`
}

func seqEvents(seq Sequence) []seqEvent {
	out := make([]seqEvent, 0, len(seq.Events))
	for _, e := range seq.Events {
		out = append(out, seqEvent{Time: jr6(float64(e.Time)), Name: e.Name, Payload: e.Payload, Args: e.Data})
	}
	return out
}

// seqCuts are seq's cuts naming the cameras by their engine objects.
func seqCuts(seq Sequence, nodes map[string]string) []CameraCut {
	out := make([]CameraCut, 0, len(seq.Cuts))
	for _, c := range seq.Cuts {
		out = append(out, CameraCut{Camera: nodes[c.Camera], Start: jr6(c.Start), End: jr6(c.End)})
	}
	return out
}

func encodeUnitySequenceJSON(seq Sequence, nodes map[string]string, anim string) ([]byte, error) {
	doc := unitySequenceDoc{
		Sequence: seq.Name, Model: seq.Model, Clip: seq.Name, Anim: anim, FPS: seq.FPS, Duration: jr6(seq.Duration),
		Axes:     "Unity, left-handed Y up, metres: X mirrored as Unity's FBX and glTF importers mirror it; cameras look down +Z",
		Cuts:     seqCuts(seq, nodes),
		Bindings: append([]SequenceBinding{}, seq.Bindings...),
		Events:   seqEvents(seq),
	}
	for _, cam := range seq.Cameras {
		doc.Cameras = append(doc.Cameras, unitySequenceCamera{Name: nodes[cam.Name], Track: cam.Name, Sensor: [2]float64{jr6(cam.FilmWidth), jr6(cam.FilmHeight)}, FStop: jr6(cam.FStop)})
	}
	if doc.Cameras == nil {
		doc.Cameras = []unitySequenceCamera{}
	}
	return seqJSON(doc)
}

//go:embed sequence_unity.cs
var unitySequenceTemplate string

// unitySequenceScript is the editor script for the sequence of stem, its class and menu item named after it so several sequences can sit in one project.
func unitySequenceScript(seq Sequence, stem, anim, jsonName string) []byte {
	class := "KilnSequence_" + strings.TrimSuffix(seqRootName(stem), "_sequence")
	class = strings.ReplaceAll(class, "-", "_")
	return []byte(strings.NewReplacer("__NAME__", stem, "__CLASS__", class, "__ANIM__", anim, "__JSON__", jsonName).Replace(unitySequenceTemplate))
}
