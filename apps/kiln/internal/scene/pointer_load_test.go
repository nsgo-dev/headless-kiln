package scene

import (
	"bytes"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestSplitPointerChannels checks that splitting a matanim GLB leaves a file gltf.Load accepts with the node channel and every accessor in place, returns the pointer channels with their keys, and leaves a file without them as it is.
func TestSplitPointerChannels(t *testing.T) {
	plain := pointerFixtureGLB(t)
	if out, refs := splitPointerChannels(plain, true); refs != nil || !bytes.Equal(out, plain) || &out[0] != &plain[0] {
		t.Fatalf("a file without pointer channels came back changed (%d refs)", len(refs))
	}
	glb, _, err := WritePointerAnimationGLB(plain, "Walk", []PointerTrack{
		{Target: mustTarget(t, "material:Rune.emissiveStrength"), Interpolation: "LINEAR", Times: []float32{0, 2}, Values: []float32{1, 5}},
		{Target: mustTarget(t, "camera:Cam.yfov"), Interpolation: "STEP", Times: []float32{0, 1}, Values: []float32{0.8, 0.4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// nsgo-game#4033 is fixed: gltf.Load accepts pointer channels, so the split below is the remaining workaround to drop.
	if _, err := gltf.Load(glb, nil); err != nil {
		t.Fatalf("gltf.Load rejects pointer channels again (nsgo-game#4033): %v", err)
	}
	out, refs := splitPointerChannels(glb, true)
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("split file does not load: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 1 || doc.Animations[0].Channels[0].Path != gltf.PathTranslation {
		t.Fatalf("animations %+v, want Walk with its translation channel", doc.Animations)
	}
	chans := loadPointerChannels(doc, refs)
	want := []PointerChannel{
		{Clip: "Walk", Pointer: "/materials/0/extensions/KHR_materials_emissive_strength/emissiveStrength", Interpolation: "LINEAR", Times: []float32{0, 2}, Values: []float32{1, 5}, Width: 1},
		{Clip: "Walk", Pointer: "/cameras/0/perspective/yfov", Interpolation: "STEP", Times: []float32{0, 1}, Values: []float32{0.8, 0.4}, Width: 1},
	}
	if !reflect.DeepEqual(chans, want) {
		t.Fatalf("channels %+v\nwant %+v", chans, want)
	}
	if v := samplePointer(chans[0], 0.5); v[0] != 2 {
		t.Errorf("LINEAR at 0.5s = %v, want 2", v)
	}
	if v := samplePointer(chans[1], 0.99); v[0] != 0.8 {
		t.Errorf("STEP at 0.99s = %v, want 0.8", v)
	}

	// A scene of the model loads with one note; the same scene of the plain model has none.
	for _, c := range []struct {
		data  []byte
		notes int
	}{{glb, 1}, {plain, 0}} {
		fsys := fstest.MapFS{"m.glb": {Data: c.data}}
		sc, ds, err := LoadBytes("s.scene.yaml", []byte("version: 4\nname: s\nlayers:\n  - name: main\n    objects:\n      - id: m\n        model: m.glb\n"), LoadOptions{FS: fsys, SkipAutoLightmaps: true})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load: %v %+v", err, ds)
		}
		n := 0
		for _, d := range ds {
			if d.Code == diag.CodeModelDroppedContent && bytes.Contains([]byte(d.Message), []byte("KHR_animation_pointer")) {
				n++
			}
		}
		if n != c.notes || len(sc.PointerChannels("m")) != 2*c.notes {
			t.Errorf("%d notes and %d channels, want %d notes", n, len(sc.PointerChannels("m")), c.notes)
		}
	}
}
