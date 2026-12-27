package clitests1

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// animMergeBefore is testdata/anim-merge/before.json: what animclip, animaudit and animstrip made of rig.glb and broken.glb, recorded from the last build that had them.
type animMergeBefore struct {
	Edits map[string]struct {
		Old   string          `json:"old"`
		Clips []animMergeClip `json:"clips"`
	} `json:"edits"`
	Reports map[string]map[string]any `json:"reports"`
}

type animMergeClip struct {
	Name     string             `json:"name"`
	Events   map[string]float64 `json:"events"`
	Channels []struct {
		Node          int       `json:"node"`
		Path          string    `json:"path"`
		Interpolation string    `json:"interpolation"`
		Times         []float64 `json:"times"`
		Values        []float64 `json:"values"`
	} `json:"channels"`
}

func readAnimMergeBefore(t *testing.T) animMergeBefore {
	t.Helper()
	raw, err := os.ReadFile("testdata/anim-merge/before.json")
	if err != nil {
		t.Fatal(err)
	}
	var before animMergeBefore
	if err := json.Unmarshal(raw, &before); err != nil {
		t.Fatal(err)
	}
	return before
}

// TestMergedAnimEdits runs, for each edit animclip and animstrip made, the commands their messages name, and holds the clips, events and keys to the ones recorded. animclip made rotation keys unit length and the others leave them as they are, so rotations compare as rotations, except where animquatfix is part of the chain.
func TestMergedAnimEdits(t *testing.T) {
	before := readAnimMergeBefore(t)
	chains := map[string][][]string{
		"trim":           {{"animtrim", "-clip", "walk", "-start", "0.1", "-end", "0.7"}},
		"trim start":     {{"animtrim", "-clip", "walk", "-start", "0.1"}},
		"speed":          {{"animspeed", "-clip", "walk", "-speed", "2"}},
		"reverse":        {{"animreverse", "-clip", "walk"}},
		"split":          {{"animsplit", "-clip", "walk", "-ranges", "a:0-0.5,b:0.5-1"}},
		"split append":   {{"animsplit", "-clip", "walk", "-ranges", "a:0-0.5", "-append"}},
		"rename":         {{"animrename", "-clip-map", "idle=stand"}},
		"rename unnamed": {{"animrename", "-clip-map", "2=nod"}},
		"trim speed reverse rename": {
			{"animtrim", "-clip", "walk", "-start", "0.1", "-end", "0.7"},
			{"animspeed", "-clip", "walk", "-speed", "2"},
			{"animreverse", "-clip", "walk"},
			{"animrename", "-clip-map", "walk=back"},
		},
		"split speed reverse": {
			{"animsplit", "-clip", "walk", "-ranges", "a:0-0.5,b:0.5-1"},
			{"animspeed", "-clip", "a", "-speed", "0.5"},
			{"animspeed", "-clip", "b", "-speed", "0.5"},
			{"animreverse", "-clip", "a"},
			{"animreverse", "-clip", "b"},
		},
		"keep clips":       {{"animcopy", "-clips", "walk,2"}},
		"drop clips":       {{"animcopy", "-exclude", "walk"}},
		"strip defaults":   {{"animquatfix"}, {"animfilter", "-collapse-constant", "-allow-empty"}},
		"strip keep scale": {{"animcopy", "-clips", "walk,idle"}, {"animquatfix"}, {"animfilter", "-collapse-constant", "-allow-empty", "-channels", "rotation,weights"}},
	}
	if len(chains) != len(before.Edits) {
		t.Errorf("%d chains for %d recorded edits", len(chains), len(before.Edits))
	}
	for name, chain := range chains {
		t.Run(name, func(t *testing.T) {
			old, ok := before.Edits[name]
			if !ok {
				t.Fatal("no recorded edit")
			}
			in := "testdata/anim-merge/rig.glb"
			unit := false
			for i, args := range chain {
				out := filepath.Join(t.TempDir(), fmt.Sprintf("%d.glb", i))
				if code, stdout, stderr := clitest1.RunCapture(t, append([]string{args[0], in, "-o", out}, args[1:]...)...); code != clicore.ExitOK {
					t.Fatalf("kiln %v: exit %d\n%s%s", args, code, stdout, stderr)
				}
				in = out
				unit = unit || args[0] == "animquatfix"
			}
			raw, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Animations) != len(old.Clips) {
				t.Fatalf("%d clips, kiln %s wrote %d", len(doc.Animations), old.Old, len(old.Clips))
			}
			for ci, want := range old.Clips {
				got := doc.Animations[ci]
				if got.Name != want.Name || len(got.Channels) != len(want.Channels) {
					t.Errorf("clip %d is %q with %d channels, kiln %s wrote %q with %d", ci, got.Name, len(got.Channels), old.Old, want.Name, len(want.Channels))
					continue
				}
				if want.Name != "" {
					events := clitest1.CevrEvents(t, in, want.Name)
					if len(events) != len(want.Events) {
						t.Errorf("clip %q has events %v, want %v", want.Name, events, want.Events)
					}
					for ev, at := range want.Events {
						clitest1.CevrNear(t, want.Name+" "+ev, events[ev], at)
					}
				}
				for i, wc := range want.Channels {
					gc := got.Channels[i]
					what := fmt.Sprintf("clip %q channel %d (%s of node %d)", want.Name, i, wc.Path, wc.Node)
					interp := string(gc.Interpolation)
					if interp == "" {
						interp = "LINEAR"
					}
					if gc.TargetNode != wc.Node || string(gc.Path) != wc.Path || interp != wc.Interpolation {
						t.Errorf("%s: got %s of node %d, %s, want %s", what, gc.Path, gc.TargetNode, interp, wc.Interpolation)
						continue
					}
					values := gc.Values
					if wc.Path == "rotation" && !unit {
						values, wc.Values = asUnitRotations(values), asUnitRotations(wc.Values)
					}
					if !nearKeys(gc.Times, wc.Times) || !nearKeys(values, wc.Values) {
						t.Errorf("%s: keys %v %v, kiln %s wrote %v %v", what, gc.Times, values, old.Old, wc.Times, wc.Values)
					}
				}
			}
		})
	}
}

// asUnitRotations returns the rotation keys v with unit length and w not negative, so equal rotations have equal keys.
func asUnitRotations[F float32 | float64](v []F) []F {
	out := make([]F, len(v))
	for i := 0; i+3 < len(v); i += 4 {
		var sum float64
		for _, c := range v[i : i+4] {
			sum += float64(c) * float64(c)
		}
		n := math.Copysign(math.Sqrt(sum), float64(v[i+3]))
		for j := range 4 {
			out[i+j] = F(float64(v[i+j]) / n)
		}
	}
	return out
}

func nearKeys(got []float32, want []float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if math.Abs(float64(got[i])-want[i]) > 1e-5 {
			return false
		}
	}
	return true
}

// TestMergedAnimReports holds animstat to every number and issue that animstat, animaudit and animclip -list printed for the same models, under the names the messages of the removed commands give.
func TestMergedAnimReports(t *testing.T) {
	before := readAnimMergeBefore(t)
	run := func(wantCode int, args ...string) map[string]any {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"animstat"}, args...), "-json")...)
		if code != wantCode {
			t.Fatalf("kiln animstat %v: exit %d, want %d\n%s%s", args, code, wantCode, stdout, stderr)
		}
		doc := map[string]any{}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	// same compares the fields of old, renamed by names, whose empty values are fields the merge gave up.
	var same func(what string, got, old map[string]any, names map[string]string)
	same = func(what string, got, old map[string]any, names map[string]string) {
		t.Helper()
		for field, want := range old {
			to, ok := names[field]
			if !ok {
				to = field
			} else if to == "" {
				continue
			}
			switch want := want.(type) {
			case []any:
				list, _ := got[to].([]any)
				if len(list) != len(want) {
					t.Errorf("%s %s has %d entries, want %d", what, to, len(list), len(want))
					continue
				}
				for i, w := range want {
					w, isMap := w.(map[string]any)
					if !isMap {
						if fmt.Sprint(list) != fmt.Sprint(want) {
							t.Errorf("%s %s is %v, want %v", what, to, list, want)
						}
						break
					}
					g := list[i].(map[string]any)
					for _, clip := range []string{"name", "clip"} { // the third clip has no name, for which animstat prints its index
						if w[clip] == "" {
							w[clip] = "#2"
						}
					}
					same(fmt.Sprintf("%s %s[%d]", what, to, i), g, w, names)
				}
			case float64:
				if g, ok := got[to].(float64); !ok || math.Abs(g-want) > 1e-5 {
					t.Errorf("%s %s is %v, want %v", what, to, got[to], want)
				}
			default:
				if got[to] != want {
					t.Errorf("%s %s is %v, want %v", what, to, got[to], want)
				}
			}
		}
	}
	rig, broken := "testdata/anim-merge/rig.glb", "testdata/anim-merge/broken.glb"
	same("animstat", run(clicore.ExitOK, rig), before.Reports["stat"], nil)
	same("animclip -list", run(clicore.ExitOK, rig), before.Reports["list"], map[string]string{
		"command": "", "inputClips": "clipCount", "outputClips": "clipCount", "duration": "durationSec", "keyframes": "maxChannelKeyframes",
	})
	audit := map[string]string{
		"command": "", "startTime": "startSec", "endTime": "endSec", "duration": "durationSec", "animatedNodes": "activeNodes", "loopMaxPosErr": "loopPosError", "loopMaxRotErrDeg": "loopRotErrorDeg", "message": "",
	}
	same("animaudit", run(clicore.ExitOK, rig, "-check-loop", "-warn-channel-keyframes", "5"), before.Reports["audit"], audit)

	// animaudit read a file the glTF loader refuses and exited 0; animstat reports the same on it, adds the loader's error and fails.
	doc := run(clicore.ExitFailed, broken, "-check-loop")
	issues, _ := doc["issues"].([]any)
	if len(issues) == 0 || issues[len(issues)-1].(map[string]any)["code"] != "invalid_gltf" {
		t.Fatalf("animstat %s does not end its issues with the loader's error: %v", broken, issues)
	}
	doc["issues"] = issues[:len(issues)-1]
	audit["ok"] = ""
	same("animaudit of a broken file", doc, before.Reports["audit broken"], audit)
}

// TestMergedAnimNames checks that the removed commands and flags exit 2 and name what replaces them.
func TestMergedAnimNames(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"animclip", "a.glb", "-list"}, []string{"kiln animtrim", "kiln animspeed -speed", "kiln animreverse", "kiln animsplit -ranges", "kiln animrename -clip-map", "kiln animstat", "chain"}},
		{[]string{"animaudit", "a.glb"}, []string{"kiln animstat", "-warn-channel-keyframes"}},
		{[]string{"animstrip", "a.glb", "-drop-scale", "-o", "b.glb"}, []string{"kiln animfilter", "-collapse-constant -allow-empty", "-channels translation,rotation,weights", "kiln animcopy -clips and -exclude", "kiln animquatfix"}},
		{[]string{"animblend", "a.glb", "-clip-a", "walk", "-weight", "0.5", "-o", "b.glb"}, []string{"kiln clip layer", "-mask-children=false", "kiln animconcat"}},
		{[]string{"animadd", "a.glb", "-mode", "apply", "-o", "b.glb"}, []string{"kiln clip layer", "-add-ref delta"}},
		{[]string{"animadd", "a.glb", "-add-clip", "delta", "-o", "b.glb"}, []string{"kiln clip layer", "-add-ref delta"}},
		{[]string{"soundbake", "a.glb", "-sound", "a.wav"}, []string{"kiln audiobake", "-signal band", "-low-hz"}},
		{[]string{"clip", "mirror", "a.glb", "-clip", "walk"}, []string{"kiln animmirror", "-from-rest"}},
		{[]string{"clip", "loop", "a.glb", "-clip", "walk", "-blend", "0.2"}, []string{"kiln animloop", "-mode stride"}},
		{[]string{"clip", "join", "a.glb", "-clip", "walk", "-next", "run"}, []string{"kiln animconcat", "-anchor hips"}},
		{[]string{"clip", "curve", "a.glb", "-clip", "walk", "-step", "2"}, []string{"kiln fcurve", "stepped:step=N"}},
	} {
		code, _, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", tc.args, code, clicore.ExitUsage)
		}
		for _, want := range tc.want {
			if !strings.Contains(stderr, want) {
				t.Errorf("kiln %v does not name %q:\n%s", tc.args, want, stderr)
			}
		}
	}
}
