package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/soundscape"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// soundscapeLevel is a closed 8 x 3 x 6 m room with two wall torches half a metre apart, which are empties, and a fountain block.
const soundscapeLevel = `version: 4
name: hall
layers:
  - name: main
    objects:
      - {id: floor, mesh: box, x: 4, "y": -0.1, posZ: 3, scaleX: 8.4, scaleY: 0.2, scaleZ: 6.4}
      - {id: ceiling, mesh: box, x: 4, "y": 3.1, posZ: 3, scaleX: 8.4, scaleY: 0.2, scaleZ: 6.4}
      - {id: west, mesh: box, x: -0.1, "y": 1.5, posZ: 3, scaleX: 0.2, scaleY: 3, scaleZ: 6.4}
      - {id: east, mesh: box, x: 8.1, "y": 1.5, posZ: 3, scaleX: 0.2, scaleY: 3, scaleZ: 6.4}
      - {id: north, mesh: box, x: 4, "y": 1.5, posZ: 6.1, scaleX: 8.4, scaleY: 3, scaleZ: 0.2}
      - {id: south, mesh: box, x: 4, "y": 1.5, posZ: -0.1, scaleX: 8.4, scaleY: 3, scaleZ: 0.2}
      - {id: torch_1, x: 0.3, "y": 2, posZ: 3}
      - {id: torch_2, x: 0.3, "y": 2, posZ: 3.5}
      - {id: fountain, mesh: box, x: 6, "y": 0.3, posZ: 4, scaleX: 1, scaleY: 0.6, scaleZ: 1}
`

func runSoundscape(t *testing.T, args ...string) clipose.SoundscapeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"soundscape"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln soundscape %v: exit %d, stderr %s, stdout %s", args, code, stderr.String(), stdout.String())
	}
	var res clipose.SoundscapeResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	if !res.OK || res.Soundscape == nil {
		t.Fatalf("kiln soundscape %v: %s", args, stdout.String())
	}
	return res
}

func TestSoundscapeCLIScene(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hall.scene.yaml")
	if err := os.WriteFile(path, []byte(soundscapeLevel), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runSoundscape(t, path, "-write-scene")
	ss := res.Soundscape
	if res.Scene != path || res.Object != soundscape.HolderID || !ss.Enclosed || ss.Rooms != 1 {
		t.Fatalf("result %+v %+v", res, ss)
	}
	byKind := map[string][]soundscape.Emitter{}
	for _, e := range ss.Emitters {
		key := e.Kind
		if e.Rule != "" {
			key = e.Rule
		}
		byKind[key] = append(byKind[key], e)
	}
	if b := byKind[soundscape.KindRoom]; len(b) != 1 || b[0].Size != "medium" || b[0].Far <= b[0].Near {
		t.Errorf("room beds %+v", b)
	}
	if f := byKind["fire"]; len(f) != 1 || !reflect.DeepEqual(f[0].Sources, []string{"torch_1", "torch_2"}) || f[0].Position != [3]float64{0.3, 2, 3.25} {
		t.Errorf("fire %+v, want one emitter between the torches", f)
	}
	if w := byKind["water"]; len(w) != 1 || !reflect.DeepEqual(w[0].Sources, []string{"fountain"}) {
		t.Errorf("water %+v", w)
	}
	if len(ss.Emitters) != 3 {
		t.Errorf("%d emitters, want 3: %+v", len(ss.Emitters), ss.Emitters)
	}

	// The scene loads with the emitters as sound emitters, and a second run finds the same and writes the same file.
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sc, ds, err := climesh.LoadProjectScene(path, "", "")
	if err != nil || len(ds) > 0 {
		t.Fatalf("reload: %v %+v", err, ds)
	}
	var emitters []*sceneformat.ObjectDoc
	for li := range sc.Doc.Layers {
		sceneformat.WalkObjects(sc.Doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if o.Sound != nil {
				emitters = append(emitters, o)
			}
			return true
		})
	}
	if len(emitters) != 3 || !slices.ContainsFunc(emitters, func(o *sceneformat.ObjectDoc) bool {
		return o.ID == "soundscape_fire_1" && o.Sound.Loop && o.Sound.Autoplay && o.Sound.Sound == "audio/ambience/fire.sound.yaml" && slices.Contains(o.Groups, "soundscape-fire")
	}) {
		t.Errorf("scene emitters %+v", emitters)
	}
	again := runSoundscape(t, path, "-write-scene")
	if !reflect.DeepEqual(again.Soundscape, ss) {
		t.Errorf("a second run found %+v, want %+v", again.Soundscape, ss)
	}
	if second, err := os.ReadFile(path); err != nil || !bytes.Equal(first, second) {
		t.Errorf("a second run rewrote the scene differently: %v\n%s\n---\n%s", err, first, second)
	}
}

func TestSoundscapeCLIRules(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"soundscape", "-print-rules"}, nil, &out, &stderr); code != clicore.ExitOK {
		t.Fatalf("-print-rules: exit %d, %s", code, stderr.String())
	}
	if _, err := soundscape.ParseRules(out.Bytes()); err != nil {
		t.Fatalf("printed rules do not parse: %v\n%s", err, out.String())
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "hall.scene.yaml")
	if err := os.WriteFile(path, []byte(soundscapeLevel), 0o644); err != nil {
		t.Fatal(err)
	}
	rules := filepath.Join(dir, "rules.yaml")
	if err := os.WriteFile(rules, []byte(`version: 1
beds:
  volume: 1
sources:
  - name: torch
    category: fire
    sound: sfx/torch.sound.yaml
    objects: ["torch_*"]
    near: 0.5
    far: 4
    volume: 0.6
    spacing: 0.2
`), 0o644); err != nil {
		t.Fatal(err)
	}
	res := runSoundscape(t, path, "-rules", rules)
	if res.Rules != rules || res.Scene != "" || len(res.Soundscape.Emitters) != 2 {
		t.Fatalf("%+v %+v", res, res.Soundscape)
	}
	for _, e := range res.Soundscape.Emitters {
		if e.Rule != "torch" || e.Category != "fire" || e.Sound != "sfx/torch.sound.yaml" || e.Far != 4 || len(e.Sources) != 1 {
			t.Errorf("%+v", e)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != soundscapeLevel {
		t.Error("without -write-scene the scene changed")
	}

	if err := os.WriteFile(rules, []byte("version: 1\nbeds: {volume: 1}\nsources: [{name: x, sound: a.yaml, near: 1, far: 2, volume: 1, spacing: 1}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"soundscape", path, "-rules", rules}, nil, &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), "objects, materials or surfaces") {
		t.Errorf("a rule matching nothing: exit %d, %s", code, stderr.String())
	}
}
