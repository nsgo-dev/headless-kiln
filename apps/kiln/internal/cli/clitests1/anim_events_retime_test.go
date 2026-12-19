package clitests1

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// aevrExtras returns the raw extras of clip in path as written, nil when it has none.
func aevrExtras(t *testing.T, path, clip string) json.RawMessage {
	t.Helper()
	glb, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var root struct {
		Animations []struct {
			Name   string          `json:"name"`
			Extras json.RawMessage `json:"extras"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &root); err != nil {
		t.Fatal(err)
	}
	for _, a := range root.Animations {
		if a.Name == clip {
			return a.Extras
		}
	}
	t.Fatalf("%s has no clip %q", path, clip)
	return nil
}

// aevrMarked returns a rig whose walk clip (1.0333 s) carries events a, b and c at 0.2, 0.5 and 0.9 s and whose idle clip (4 s) carries i at 1 s.
func aevrMarked(t *testing.T) (dir, marked string, dur float64) {
	t.Helper()
	dir = clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	clitest3.ClipRun(t, dir, "idle")
	rig := filepath.Join(dir, "rig.glb")
	marked = filepath.Join(dir, "marked.glb")
	r := clitest3.CevrEdit(t, "-clip", "walk", "-clear", "-add", "0.2:a,0.5:b,0.9:c", "-o", marked, rig)
	clitest3.CevrEdit(t, "-clip", "idle", "-clear", "-add", "1:i", "-o", marked, marked)
	return dir, marked, r.Events.Duration
}

func aevrRun(t *testing.T, args ...string) {
	t.Helper()
	if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
		t.Fatalf("%v: exit %d\n%s", args, code, stderr)
	}
}

func TestAnimEditsRetimeClipEvents(t *testing.T) {
	dir, marked, dur := aevrMarked(t)
	out := func(name string) string { return filepath.Join(dir, name+".glb") }

	// animextract -zero-start needs a clip whose keys start late: animcrop -rebase-zero=false leaves walk on 0.3..0.8.
	late := out("late")
	aevrRun(t, "animcrop", marked, "-clip", "walk", "-start", "0.3", "-end", "0.8", "-rebase-zero=false", "-o", late)

	type want map[string][]float64
	for _, tc := range []struct {
		name string
		args []string
		clip string
		want want
	}{
		{"crop", []string{"animcrop", marked, "-clip", "walk", "-start", "0.3", "-end", "0.8", "-rebase-zero=false"}, "walk", want{"b": {0.5}}},
		{"crop-rebase", []string{"animcrop", marked, "-clip", "walk", "-start", "0.3", "-end", "0.8"}, "walk", want{"b": {0.2}}},
		// A marker on a cut goes to the clip that starts there.
		{"split-first", []string{"animsplit", marked, "-clip", "walk", "-ranges", "s1:0-0.5,s2:0.5-1", "-zero-start=false"}, "s1", want{"a": {0.2}}},
		{"split-second", []string{"animsplit", marked, "-clip", "walk", "-ranges", "s1:0-0.5,s2:0.5-1", "-zero-start=false"}, "s2", want{"b": {0.5}, "c": {0.9}}},
		{"split-zero", []string{"animsplit", marked, "-clip", "walk", "-ranges", "s1:0-0.5,s2:0.5-1"}, "s2", want{"b": {0}, "c": {0.4}}},
		{"clip-trim-speed", []string{"animclip", marked, "-clip", "walk", "-start", "0.1", "-end", "0.6", "-speed", "2"}, "walk", want{"a": {0.05}, "b": {0.2}}},
		{"clip-trim-speed-reverse", []string{"animclip", marked, "-clip", "walk", "-start", "0.1", "-end", "0.6", "-speed", "2", "-reverse"}, "walk", want{"a": {0.2}, "b": {0.05}}},
		{"clip-split", []string{"animclip", marked, "-clip", "walk", "-split", "x:0-0.5,y:0.5-1"}, "y", want{"b": {0}, "c": {0.4}}},
		{"loop-cycles", []string{"animloop", marked, "-clip", "walk", "-cycles", "2"}, "walk", want{"a": {0.2, dur + 0.2}, "b": {0.5, dur + 0.5}, "c": {0.9, dur + 0.9}}},
		{"offset", []string{"animoffset", marked, "-clip", "walk", "-shift-sec", "0.3"}, "walk", want{"a": {dur - 0.1}, "b": {0.2}, "c": {0.6}}},
		{"phase", []string{"animphase", marked, "-clip", "walk", "-shift-sec", "0.3"}, "walk", want{"a": {dur - 0.1}, "b": {0.2}, "c": {0.6}}},
		{"phase-variants", []string{"animphase", marked, "-clip", "walk", "-variants", "2"}, "walk_p1", want{"a": {dur/2 + 0.2}, "b": {dur/2 + 0.5}, "c": {0.9 - dur/2}}},
		{"blend-crossfade", []string{"animblend", marked, "-clip-a", "walk", "-clip-b", "idle", "-blend-sec", "0.2", "-name", "x"}, "x", want{"a": {0.2}, "b": {0.5}, "c": {0.9}, "i": {dur - 0.2 + 1}}},
		{"blend-mix", []string{"animblend", marked, "-mode", "mix", "-clip-a", "walk", "-clip-b", "idle", "-name", "x"}, "x", want{"a": {0.2}, "b": {0.5}, "c": {0.9}}},
		{"add-apply", []string{"animadd", marked, "-mode", "apply", "-base-clip", "walk", "-add-clip", "idle", "-name", "x"}, "x", want{"a": {0.2}, "b": {0.5}, "c": {0.9}}},
		{"add-extract", []string{"animadd", marked, "-mode", "extract", "-base-clip", "walk", "-name", "x"}, "x", want{}},
		{"extract-zero", []string{"animextract", late, "-clip", "walk", "-zero-start"}, "walk", want{"b": {0.2}}},
		{"extract-zero-strip", []string{"animextract", late, "-clip", "walk", "-zero-start", "-strip-meshes"}, "walk", want{"b": {0.2}}},
		{"pose", []string{"animpose", marked, "-clip", "walk", "-mode", "clip", "-name", "x"}, "x", want{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := out(tc.name)
			aevrRun(t, append(tc.args, "-o", o)...)
			got := clitest1.CevrEvents(t, o, tc.clip)
			if len(got) != len(tc.want) {
				t.Fatalf("events %v, want %v", got, tc.want)
			}
			for name, times := range tc.want {
				clitest1.CevrNear(t, name, got[name], times...)
			}
		})
	}

	t.Run("merge", func(t *testing.T) {
		o := out("merge")
		aevrRun(t, "animmerge", filepath.Join(dir, "rig.glb"), "-anim", marked, "-o", o)
		// The base keeps its own walk, so the merged one is renamed after the file.
		if a, b := aevrExtras(t, marked, "walk"), aevrExtras(t, o, "marked"); !bytes.Equal(a, b) {
			t.Fatalf("animmerge extras %s, want %s", b, a)
		}
		if a, b := aevrExtras(t, marked, "idle"), aevrExtras(t, o, "idle_2"); !bytes.Equal(a, b) {
			t.Fatalf("animmerge idle extras %s, want %s", b, a)
		}
	})
}

// Edits that keep a clip's timeline leave its events, and the rest of its extras, byte for byte as they were.
func TestAnimEditsKeepClipEventsWhenTimingHolds(t *testing.T) {
	dir, marked, _ := aevrMarked(t)
	want := aevrExtras(t, marked, "walk")
	if len(want) == 0 {
		t.Fatal("marked clip has no extras")
	}
	for _, args := range [][]string{
		{"animresample", "-clip", "walk"},
		{"animresamp", "-clip", "walk"},
		{"animbake", "-clip", "walk"},
		{"animdecimate", "-clip", "walk"},
		{"animdedup", "-clip", "walk"},
		{"animsnap", "-clip", "walk"},
		{"animsmooth", "-clip", "walk"},
		{"animloopfix", "-clip", "walk"},
		{"animstagger", "-clip", "walk"},
		{"animloop", "-clip", "walk"},
		{"animquatfix", "-clip", "walk"},
		{"animscale", "-clip", "walk"},
		{"animmirror", "-clip", "walk"},
		{"animrootmotion", "-clip", "walk"},
		{"animfilter", "-clip", "walk"},
		{"animclip", "-clip", "walk", "-rename", "walk"},
		{"animoffset", "-clip", "walk", "-shift-sec", "0"},
	} {
		t.Run(args[0], func(t *testing.T) {
			o := filepath.Join(dir, args[0]+".glb")
			aevrRun(t, append(append([]string{args[0], marked}, args[1:]...), "-o", o)...)
			if got := aevrExtras(t, o, "walk"); !bytes.Equal(got, want) {
				t.Fatalf("extras %s, want %s", got, want)
			}
		})
	}
}
