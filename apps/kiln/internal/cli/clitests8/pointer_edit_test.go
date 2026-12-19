package clitests8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// readPointerChannels returns the KHR_animation_pointer channels of the GLB at path by pointer.
func readPointerChannels(t *testing.T, path string) map[string]scenefbx.PointerChannel {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	chans, err := scenefbx.PointerChannelsGLB(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	out := map[string]scenefbx.PointerChannel{}
	for _, c := range chans {
		out[c.Pointer] = c
	}
	return out
}

func nearAll(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-5 {
			return false
		}
	}
	return true
}

// TestAnimEditsRetimePointerChannels checks that matanim output goes through animtrim, animspeed and animreverse with its pointer keys moved as the node keys move, and that inspect loads each result with its pointer note.
func TestAnimEditsRetimePointerChannels(t *testing.T) {
	dir := t.TempDir()
	lit := clitest4.PointerTestGLB(t, dir)
	const (
		emissive  = "/materials/0/extensions/KHR_materials_emissive_strength/emissiveStrength"
		intensity = "/extensions/KHR_lights_punctual/lights/0/intensity"
		yfov      = "/cameras/0/perspective/yfov"
	)
	type keys struct{ times, values []float32 }
	for _, c := range []struct {
		args []string
		want map[string]keys
	}{
		// The window cuts between keys, so each channel gains its values at 0.25s and 0.75s.
		{[]string{"animtrim", "-start", "0.25", "-end", "0.75"}, map[string]keys{
			emissive: {[]float32{0, 0.5}, []float32{1, 3}}, intensity: {[]float32{0, 0.5}, []float32{4, 2}}, yfov: {[]float32{0, 0.5}, []float32{0.7, 0.5}},
		}},
		{[]string{"animspeed", "-speed", "2"}, map[string]keys{
			emissive: {[]float32{0, 0.5}, []float32{0, 4}}, intensity: {[]float32{0, 0.5}, []float32{5, 1}}, yfov: {[]float32{0, 0.5}, []float32{0.8, 0.4}},
		}},
		{[]string{"animreverse"}, map[string]keys{
			emissive: {[]float32{0, 1}, []float32{4, 0}}, intensity: {[]float32{0, 1}, []float32{1, 5}}, yfov: {[]float32{0, 1}, []float32{0.4, 0.8}},
		}},
	} {
		out := filepath.Join(dir, c.args[0]+".glb")
		args := append(append([]string{c.args[0], lit}, c.args[1:]...), "-o", out)
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s\n%s", c.args[0], code, stdout, stderr)
		}
		got := readPointerChannels(t, out)
		if len(got) != len(c.want) {
			t.Fatalf("%s: pointer channels %+v, want %d", c.args[0], got, len(c.want))
		}
		for ptr, w := range c.want {
			g := got[ptr]
			if g.Clip != "Idle" || !nearAll(g.Times, w.times) || !nearAll(g.Values, w.values) {
				t.Errorf("%s: %s keys %v = %v, want %v = %v", c.args[0], ptr, g.Times, g.Values, w.times, w.values)
			}
		}
		code, stdout, stderr := clitest1.RunCapture(t, "inspect", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("inspect %s: exit %d\n%s\n%s", c.args[0], code, stdout, stderr)
		}
		var doc struct {
			Diagnostics []diag.Diagnostic `json:"diagnostics"`
		}
		clitest1.DecodeOne(t, stdout, &doc)
		if got := clitest2.PointerDiags(doc.Diagnostics); len(got) != 1 || !strings.Contains(got[0].Message, "3 KHR_animation_pointer channels") {
			t.Errorf("inspect %s: pointer notes %+v, want one for 3 channels", c.args[0], got)
		}
	}
}

// TestAnimEditsPlainGLBUnchanged checks that animtrim, animspeed and animreverse add no pointer data to a GLB without pointer channels; TestPointerSpansLeavePlainRepackUnchanged in internal/anim holds the repack to the same bytes.
func TestAnimEditsPlainGLBUnchanged(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "rune.glb")
	clitest2.MatanimTestGLB(t, plain)
	for _, args := range [][]string{{"animtrim", "-start", "0.25", "-end", "0.75"}, {"animspeed", "-speed", "2"}, {"animreverse"}} {
		out := filepath.Join(dir, args[0]+".glb")
		if code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{args[0], plain}, args[1:]...), "-o", out)...); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s\n%s", args[0], code, stdout, stderr)
		}
		edited, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(edited, []byte("KHR_animation_pointer")) {
			t.Errorf("%s: plain output mentions KHR_animation_pointer", args[0])
		}
	}
}

// addNodeChannel gives the first animation of the GLB at path a second translation channel on node, sharing the first channel's sampler.
func addNodeChannel(t *testing.T, path string, node int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	var doc map[string]any
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	a := doc["animations"].([]any)[0].(map[string]any)
	a["channels"] = append(a["channels"].([]any), map[string]any{"sampler": 0, "target": map[string]any{"node": node, "path": "translation"}})
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	bin := data[20+n:]
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(20+len(js)+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(js)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(append(out, js...), bin...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAnimStaggerDropsPointerChannels checks the warning of an edit that cannot retime pointer channels: animstagger delays node tracks by rank, which no pointer channel has, so it drops them with a warning and writes a file that loads.
func TestAnimStaggerDropsPointerChannels(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rune.glb")
	clitest2.MatanimTestGLB(t, in)
	addNodeChannel(t, in, 1)
	lit := filepath.Join(dir, "lit.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "matanim", in, "-clip", "Idle", "-o", lit, "-key", "material:Rune.emissiveStrength = 0:0; 1:4"); code != clicore.ExitOK {
		t.Fatalf("matanim: %d %s %s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "staggered.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "animstagger", lit, "-step", "0.1", "-order", "index", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animstagger: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc struct {
		NodesStaggered int               `json:"nodesStaggered"`
		Diagnostics    []diag.Diagnostic `json:"diagnostics"`
	}
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.NodesStaggered == 0 {
		t.Fatalf("animstagger staggered no node: %s", stdout)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Severity != diag.Warning || doc.Diagnostics[0].Code != diag.CodeModelDroppedContent ||
		!strings.Contains(doc.Diagnostics[0].Message, `clip "Idle" drops 1 KHR_animation_pointer channel, which animstagger does not retime`) {
		t.Fatalf("diagnostics %+v, want one warning for Idle's dropped channel", doc.Diagnostics)
	}
	if got := readPointerChannels(t, out); len(got) != 0 {
		t.Errorf("staggered output keeps pointer channels %+v", got)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "inspect", out); code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d\n%s\n%s", code, stdout, stderr)
	}
	// Without -json the warning goes to stderr.
	if code, _, stderr := clitest1.RunCapture(t, "animstagger", lit, "-step", "0.1", "-order", "index", "-o", out); code != clicore.ExitOK || !strings.Contains(stderr, "animstagger does not retime") {
		t.Errorf("animstagger text: exit %d, stderr %q", code, stderr)
	}
}
