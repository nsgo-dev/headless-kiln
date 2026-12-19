package animimport

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/importsettings"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
)

func imstClips() ImportSettings {
	return ImportSettings{Clips: []EngineClip{
		{Name: "walk", Duration: 1, Import: &animcore.ClipImport{Loop: true, Interpolation: "LINEAR"}},
		{Name: "die", Duration: 2, Import: &animcore.ClipImport{Interpolation: "LINEAR"}},
	}}
}

// An events fragment, which has no analysis, keeps the flags clip events -export has always written.
func TestUnityEventsFlagsUnchanged(t *testing.T) {
	raw, err := EncodeEngineEvents(EngineUnity, []EngineClip{{Name: "idle", Duration: 1}}, EngineEventsOptions{Model: "a.glb", FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	want := "      wrapMode: 0\n      orientationOffsetY: 0\n      level: 0\n      cycleOffset: 0\n      loop: 0\n      hasAdditiveReferencePose: 0\n      loopTime: 0\n      loopBlend: 0\n      loopBlendOrientation: 0\n      loopBlendPositionY: 0\n      loopBlendPositionXZ: 0\n      keepOriginalOrientation: 0\n      keepOriginalPositionY: 1\n      keepOriginalPositionXZ: 0\n      heightFromFeet: 0\n      mirror: 0\n"
	if !strings.Contains(string(raw), want) || strings.Contains(string(raw), "humanDescription") || !strings.HasPrefix(string(raw), "# Kiln clip events for a.glb") {
		t.Fatalf("events fragment changed:\n%s", raw)
	}
}

func TestGodotImportMergeKeepsGodotsSettings(t *testing.T) {
	existing := `[remap]

importer="scene"
importer_type="PackedScene"
uid="uid://b7x"
path="res://.godot/imported/hero.glb-abc.scn"

[deps]

source_file="res://hero.glb"

[params]

nodes/root_type=""
import_script/path="res://mine.gd"
_subresources={
"animations": {
"walk": {
"save_to_file/enabled": true,
"save_to_file/path": "res://walk, \"fast\".res",
"settings/loop_mode": 0
}
},
"nodes": {
"PATH:Skeleton3D": {
"retarget/bone_map": Object(BoneMap,"resource_local_to_scene":false)
}
}
}
gltf/embedded_image_handling=1
`
	got, err := EncodeGodotImport([]byte(existing), imstClips(), "res://hero.import.gd")
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, keep := range []string{`uid="uid://b7x"`, "[deps]", `nodes/root_type=""`, `import_script/path="res://mine.gd"`, `"save_to_file/path": "res://walk, \"fast\".res"`, `"retarget/bone_map": Object(BoneMap,"resource_local_to_scene":false)`, "gltf/embedded_image_handling=1"} {
		if !strings.Contains(text, keep) {
			t.Errorf("merge lost %s:\n%s", keep, text)
		}
	}
	if !strings.Contains(text, "\"settings/loop_mode\": 1\n}") || !strings.Contains(text, "\"die\": {\n\"settings/loop_mode\": 0\n}") || strings.Contains(text, "hero.import.gd") {
		t.Fatalf("merge did not set the loops, or replaced the project's own import script:\n%s", text)
	}
	again, err := EncodeGodotImport(got, imstClips(), "res://hero.import.gd")
	if err != nil || string(again) != text {
		t.Fatalf("a second merge changed the file (%v):\n%s", err, again)
	}
	if _, err := EncodeGodotImport([]byte("[params]\n_subresources={\n\"animations\": {\n"), imstClips(), ""); err == nil {
		t.Errorf("an unclosed _subresources merged")
	}
}

func TestApplyNSGoImportSettingsKeepsSlicesAndNames(t *testing.T) {
	yes := true
	f := &importsettings.File{Version: importsettings.MinVersion, Model: &importsettings.Model{
		Scale: 0.01,
		Clips: []importsettings.ModelClip{
			{From: "die", Name: "death", Loop: &yes},
			{From: "walk", Slices: []importsettings.ModelSlice{{Name: "step", Start: 0, End: 10}}},
		},
	}}
	s := imstClips()
	s.Clips = append(s.Clips, EngineClip{Name: "run", Import: &animcore.ClipImport{Loop: true}})
	ApplyNSGoImportSettings(f, s)
	raw, err := importsettings.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	back, err := importsettings.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	c := back.Model.Clips
	if back.Model.Scale != 0.01 || len(c) != 3 || c[0].Name != "death" || *c[0].Loop || c[1].Loop != nil || len(c[1].Slices) != 1 || c[2].From != "run" || !*c[2].Loop {
		t.Fatalf("clips %+v", c)
	}
}

func TestUnityHumanName(t *testing.T) {
	for slot, want := range map[string]string{"hips": "Hips", "upper_chest": "UpperChest", "toe_r": "RightToes", "pinky_distal_l": "Left Little Distal", "thumb_proximal_r": "Right Thumb Proximal"} {
		if got := unityHumanName(slot); got != want {
			t.Errorf("%s: %q, want %q", slot, got, want)
		}
	}
}
