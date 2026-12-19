package animimport

import (
	"fmt"
	"math"
	"strings"
)

// Godot: a Godot 4 scene (text format 3) that instances the model and holds a Camera3D per camera track and an AnimationPlayer whose one animation keys the cameras' position, rotation, fov, near and far, switches Camera3D.current at each cut, plays the model's own clip through an animation playback track and calls the signal markers through a method track. Godot shares NSGo Game's axes, metres and -Z camera, so the keys go in unchanged. Godot's focus is not a distance on a non-physical camera, and CameraAttributesPhysical would replace fov with one worked out from its own sensor and change exposure, so the focus distance is keyed into metadata/focus_distance and the f-stop set as metadata/fstop for a project's script to use.

// encodeGodotSequence writes seq as a Godot scene, cameras named by nodes.
func encodeGodotSequence(seq Sequence, nodes map[string]string) []byte {
	var b strings.Builder
	hasModel := seq.Model != ""
	steps := 3
	if hasModel {
		steps++
	}
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n\n", steps)
	if hasModel {
		fmt.Fprintf(&b, "[ext_resource type=\"PackedScene\" path=%s id=\"1_model\"]\n\n", godotStr(seq.Model))
	}
	fmt.Fprintf(&b, "[sub_resource type=\"Animation\" id=\"Animation_sequence\"]\nresource_name = %s\nlength = %s\n", godotStr(seq.Name), godotFloat(seq.Duration))
	track := 0
	for _, cam := range seq.Cameras {
		node := nodes[cam.Name]
		n := len(cam.Keys)
		pos := make([]string, 0, 5*n)
		rot := make([]string, 0, 6*n)
		times := make([]float64, n)
		fov, near, far, focus := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
		for i, k := range cam.Keys {
			t := float64(cam.Times[i])
			times[i] = t
			pos = append(pos, engf(t), "1", engf(float64(k.Pos.X)), engf(float64(k.Pos.Y)), engf(float64(k.Pos.Z)))
			q := seqQ(k.Rot)
			rot = append(rot, engf(t), "1", engf(q.X), engf(q.Y), engf(q.Z), engf(q.W))
			fov[i] = godotFloat(k.FOVY * 180 / math.Pi)
			near[i], far[i], focus[i] = godotFloat(k.Near), godotFloat(k.Far), godotFloat(k.FocusDistance)
		}
		godotTrack(&b, track, "position_3d", node)
		fmt.Fprintf(&b, "tracks/%d/keys = PackedFloat32Array(%s)\n", track, strings.Join(pos, ", "))
		track++
		godotTrack(&b, track, "rotation_3d", node)
		fmt.Fprintf(&b, "tracks/%d/keys = PackedFloat32Array(%s)\n", track, strings.Join(rot, ", "))
		track++
		props := []struct {
			name   string
			values []string
		}{{"fov", fov}, {"near", near}, {"far", far}}
		if cam.Focus {
			props = append(props, struct {
				name   string
				values []string
			}{"metadata/focus_distance", focus})
		}
		for _, p := range props {
			godotTrack(&b, track, "value", node+":"+p.name)
			godotValueKeys(&b, track, times, p.values, 0)
			track++
		}
	}
	// One discrete track per camera turns it current at each cut it starts and off when its cut ends.
	for _, cam := range seq.Cameras {
		var times []float64
		var values []string
		set := func(t float64, on bool) {
			if n := len(times); n > 0 && times[n-1] == t {
				values[n-1] = fmt.Sprint(on)
				return
			}
			times, values = append(times, t), append(values, fmt.Sprint(on))
		}
		set(0, false)
		for _, cut := range seq.Cuts {
			if cut.Camera != cam.Name {
				continue
			}
			set(cut.Start, true)
			if cut.End < seq.Duration {
				set(cut.End, false)
			}
		}
		godotTrack(&b, track, "value", nodes[cam.Name]+":current")
		godotValueKeys(&b, track, times, values, 1)
		track++
	}
	if hasModel {
		godotTrack(&b, track, "animation", "Model/AnimationPlayer")
		fmt.Fprintf(&b, "tracks/%d/keys = {\n\"clips\": PackedStringArray(%s),\n\"times\": PackedFloat32Array(0)\n}\n", track, godotStr(seq.Name))
		track++
	}
	if len(seq.Events) > 0 {
		godotTrack(&b, track, "method", ".")
		times := make([]float64, len(seq.Events))
		values := make([]string, len(seq.Events))
		for i, e := range seq.Events {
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
	}
	b.WriteString("\n[sub_resource type=\"AnimationLibrary\" id=\"AnimationLibrary_sequence\"]\n")
	fmt.Fprintf(&b, "_data = {\n%s: SubResource(\"Animation_sequence\")\n}\n\n", godotStr(seq.Name))

	fmt.Fprintf(&b, "[node name=%s type=\"Node3D\"]\n", godotStr(seqRootName(seq.Name)))
	if hasModel {
		b.WriteString("\n[node name=\"Model\" parent=\".\" instance=ExtResource(\"1_model\")]\n")
	}
	for _, cam := range seq.Cameras {
		k := cam.Keys[0]
		fmt.Fprintf(&b, "\n[node name=%s type=\"Camera3D\" parent=\".\"]\n", godotStr(nodes[cam.Name]))
		fmt.Fprintf(&b, "transform = %s\n", godotTransform(seqQ(k.Rot), [3]float64{float64(k.Pos.X), float64(k.Pos.Y), float64(k.Pos.Z)}))
		fmt.Fprintf(&b, "fov = %s\nnear = %s\nfar = %s\n", godotFloat(k.FOVY*180/math.Pi), godotFloat(k.Near), godotFloat(k.Far))
		if cam.FStop > 0 {
			fmt.Fprintf(&b, "metadata/fstop = %s\n", godotFloat(cam.FStop))
		}
		if cam.Focus {
			fmt.Fprintf(&b, "metadata/focus_distance = %s\n", godotFloat(k.FocusDistance))
		}
	}
	b.WriteString("\n[node name=\"SequencePlayer\" type=\"AnimationPlayer\" parent=\".\"]\n")
	b.WriteString("libraries = {\n\"\": SubResource(\"AnimationLibrary_sequence\")\n}\n")
	fmt.Fprintf(&b, "autoplay = %s\n", godotStr(seq.Name))
	return []byte(b.String())
}

// godotValueKeys writes the keys of value track i, update 0 continuous or 1 discrete.
func godotValueKeys(b *strings.Builder, i int, times []float64, values []string, update int) {
	fmt.Fprintf(b, "tracks/%d/keys = {\n\"times\": %s,\n\"transitions\": %s,\n\"update\": %d,\n\"values\": [%s]\n}\n", i, godotTimes(times), godotOnes(len(times)), update, strings.Join(values, ", "))
}

// godotTransform is the Transform3D of rotation q at origin, its basis written row by row as Godot writes it.
func godotTransform(q seqQuat, origin [3]float64) string {
	x := q.Rotate([3]float64{1, 0, 0})
	y := q.Rotate([3]float64{0, 1, 0})
	z := q.Rotate([3]float64{0, 0, 1})
	v := []float64{x[0], y[0], z[0], x[1], y[1], z[1], x[2], y[2], z[2], origin[0], origin[1], origin[2]}
	parts := make([]string, len(v))
	for i, f := range v {
		parts[i] = engf(f)
	}
	return "Transform3D(" + strings.Join(parts, ", ") + ")"
}

// seqRootName is the root node of the sequence of clip name.
func seqRootName(name string) string {
	b := []byte(name)
	for i, ch := range b {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_' || ch == '-') {
			b[i] = '_'
		}
	}
	return string(b) + "_sequence"
}
