package sceneclothedit1

import (
	"bytes"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestPointerChannels checks that a matanim GLB loads with its node channel and that its pointer channels are read with their keys, and that a scene of it binds them without a note.
func TestPointerChannels(t *testing.T) {
	plain := pointerFixtureGLB(t)
	if chans, err := scenefbx.PointerChannelsGLB(plain); err != nil || chans != nil {
		t.Fatalf("a file without pointer channels has %d (%v)", len(chans), err)
	}
	glb, _, err := scenecore8.WritePointerAnimationGLB(plain, "Walk", []scenecore4.PointerTrack{
		{Target: mustTarget(t, "material:Rune.emissiveStrength"), Interpolation: "LINEAR", Times: []float32{0, 2}, Values: []float32{1, 5}},
		{Target: mustTarget(t, "camera:Cam.yfov"), Interpolation: "STEP", Times: []float32{0, 1}, Values: []float32{0.8, 0.4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("matanim file does not load: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 1 || doc.Animations[0].Channels[0].Path != gltf.PathTranslation {
		t.Fatalf("animations %+v, want Walk with its translation channel", doc.Animations)
	}
	chans := scenefbx.PointerChannels(doc)
	want := []scenefbx.PointerChannel{
		{Clip: "Walk", Pointer: "/materials/0/extensions/KHR_materials_emissive_strength/emissiveStrength", Interpolation: "LINEAR", Times: []float32{0, 2}, Values: []float32{1, 5}, Width: 1},
		{Clip: "Walk", Pointer: "/cameras/0/perspective/yfov", Interpolation: "STEP", Times: []float32{0, 1}, Values: []float32{0.8, 0.4}, Width: 1},
	}
	if !reflect.DeepEqual(chans, want) {
		t.Fatalf("channels %+v\nwant %+v", chans, want)
	}
	if v := scenefbx.SamplePointer(chans[0], 0.5); v[0] != 2 {
		t.Errorf("LINEAR at 0.5s = %v, want 2", v)
	}
	if v := scenefbx.SamplePointer(chans[1], 0.99); v[0] != 0.8 {
		t.Errorf("STEP at 0.99s = %v, want 0.8", v)
	}

	// Kiln plays both channels, so a scene of the model loads without a note.
	for _, c := range []struct {
		data  []byte
		chans int
	}{{glb, 2}, {plain, 0}} {
		fsys := fstest.MapFS{"m.glb": {Data: c.data}}
		sc, ds, err := LoadBytes("s.scene.yaml", []byte("version: 4\nname: s\nlayers:\n  - name: main\n    objects:\n      - id: m\n        model: m.glb\n"), scenecore2.LoadOptions{FS: fsys, SkipAutoLightmaps: true})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load: %v %+v", err, ds)
		}
		n := 0
		for _, d := range ds {
			if d.Code == diag.CodeModelDroppedContent && bytes.Contains([]byte(d.Message), []byte("KHR_animation_pointer")) {
				n++
			}
		}
		if n != 0 || len(sc.PointerChannels("m")) != c.chans {
			t.Errorf("%d notes and %d channels, want none and %d", n, len(sc.PointerChannels("m")), c.chans)
		}
	}
}
