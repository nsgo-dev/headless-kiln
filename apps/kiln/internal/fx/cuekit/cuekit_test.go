package cuekit

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cues"
	"github.com/nsgo-dev/nsgo-game/pkg/cues/cuefx"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// build builds f into dir and writes its files, as kiln cues does.
func build(t *testing.T, f *File, dir, manifest string) *Result {
	t.Helper()
	out := filepath.Join(dir, "game.cues.yaml")
	res, err := Build(f, Options{Manifest: manifest, Out: out})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data == nil {
		return res
	}
	for _, a := range res.Assets {
		if err := os.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(a.Path, a.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(out, res.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	return res
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Severity+" "+d.Code+" "+d.Object)
	}
	return out
}

// TestActionPack writes the action pack, which NSGo Game's cues.Parse reads back to the same bytes and whose every particle and sound file resolves under the cue file's directory.
func TestActionPack(t *testing.T) {
	dir := t.TempDir()
	res := build(t, &File{Version: FormatVersion, Preset: PackAction}, dir, "")
	if len(res.Diags) != 0 || res.Data == nil {
		t.Fatalf("diagnostics %v", codes(res.Diags))
	}
	set, err := cues.Parse(res.Data)
	if err != nil {
		t.Fatalf("%v\n%s", err, res.Data)
	}
	again, err := cues.Encode(set)
	if err != nil || !bytes.Equal(again, res.Data) {
		t.Fatalf("Encode(Parse) differs (%v):\n%s\n%s", err, res.Data, again)
	}
	var tags []string
	for _, c := range set.Cues {
		tags = append(tags, c.Tag)
		if !c.Once || c.WhileActive {
			t.Errorf("%s: once %v whileActive %v", c.Tag, c.Once, c.WhileActive)
		}
	}
	if want := []string{"cue.hit", "cue.crit", "cue.heal", "cue.pickup", "cue.death", "cue.levelup"}; !slices.Equal(tags, want) {
		t.Fatalf("tags %v, want %v", tags, want)
	}
	hit := set.Cues[0]
	if hit.Particles == nil || hit.Particles.File != "particles/cue.hit.particles.yaml" || hit.Sound == nil || hit.Sound.File != "sounds/cue.hit.wav" || hit.Shake == nil || hit.Shake.Amplitude != 2 || hit.Flash == nil || hit.Flash.Color != "#ffffff" || time.Duration(hit.Flash.Duration) != 80*time.Millisecond || hit.Animation != "hurt" {
		t.Errorf("cue.hit %+v", hit)
	}
	if p := set.Cues[3]; p.Shake != nil || p.Flash != nil || p.Animation != "" {
		t.Errorf("cue.pickup has more than particles and sound: %+v", p)
	}
	// Every file the cue file names is under its directory, and the params file beside each WAV renders it again.
	fsys := os.DirFS(dir)
	for _, c := range set.Cues {
		for _, f := range []string{c.Particles.File, c.Sound.File} {
			if _, err := fs.Stat(fsys, f); err != nil {
				t.Errorf("%s: %v", c.Tag, err)
			}
		}
	}
	if _, err := Verify(dir, filepath.Join(dir, "game.cues.yaml")); err != nil {
		t.Fatal(err)
	}
	params, err := os.ReadFile(filepath.Join(dir, "sounds", "cue.hit.json"))
	if err != nil {
		t.Fatal(err)
	}
	snd, err := mediasfx.DecodeSound(params)
	if err != nil || snd.Preset != "hit" {
		t.Fatalf("params %v %+v", err, snd)
	}
	for _, r := range res.Cues {
		if f := r.Flash; f != nil && !f.Pass {
			t.Errorf("%s flash fails: %+v", r.Tag, f)
		}
		if s := r.Shake; s != nil && (!s.Comfortable || s.Peak <= 0 || s.Peak > s.Amplitude*1.5) {
			t.Errorf("%s shake %+v", r.Tag, s)
		}
	}
}

// TestFireThroughRunner fires the action pack's tags on NSGo Game's cuefx runner, loading files from the output directory as a game would, and checks each tag starts exactly its parts.
func TestFireThroughRunner(t *testing.T) {
	dir := t.TempDir()
	build(t, &File{Version: FormatVersion, Preset: PackAction}, dir, "")
	data, err := os.ReadFile(filepath.Join(dir, "game.cues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	set, err := cues.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	r, err := cuefx.NewRunner(set, cuefx.Config{
		FS:        os.DirFS(dir),
		OnError:   func(ev cues.Event, err error) { t.Errorf("%s: %v", ev.Tag, err) },
		PlaySound: func(s cues.Sound, ev cues.Event) func() { got = append(got, ev.Tag+" sound "+s.File); return nil },
		OnShake:   func(s cues.Shake, ev cues.Event) { got = append(got, ev.Tag+" shake") },
		OnFlash: func(f cues.Flash, c core.Color, ev cues.Event) {
			got = append(got, ev.Tag+" flash "+f.Color)
		},
		OnAnimation: func(state string, ev cues.Event) { got = append(got, ev.Tag+" animation "+state) },
	})
	if err != nil {
		t.Fatal(err)
	}
	fire := func(tag string, step uint64) {
		r.Dispatch(cues.Event{Tag: tag, Target: "hero", Instance: "1", Kind: cues.EventExecuted, Step: step})
	}
	fire("cue.hit", 1)
	if st := r.PoolStats(); st.OneShots != 1 {
		t.Errorf("cue.hit started %d one-shot emitters, want 1", st.OneShots)
	}
	if _, a, ok := r.FlashState("hero"); !ok || a <= 0 {
		t.Error("cue.hit's flash is not tinting the target")
	}
	r.Update(100 * time.Millisecond)
	if _, _, ok := r.FlashState("hero"); ok {
		t.Error("cue.hit's 80ms flash still tints the target after 100ms")
	}
	live := 0
	r.ForEachEmitter(func(e *particles.Emitter) { live += e.Count() })
	if live == 0 {
		t.Error("cue.hit's sparks emitted no particles")
	}
	if x, y := r.ShakeOffset(); x == 0 && y == 0 {
		t.Error("cue.hit's shake is not moving the camera")
	}
	fire("cue.pickup", 2)
	fire("cue.hit", 1) // a replayed event, as after a rollback, fires nothing
	want := []string{"cue.hit sound sounds/cue.hit.wav", "cue.hit shake", "cue.hit flash #ffffff", "cue.hit animation hurt", "cue.pickup sound sounds/cue.pickup.wav"}
	if !slices.Equal(got, want) {
		t.Errorf("handlers\n%q\nwant\n%q", got, want)
	}
}

// TestWhileActive holds a burning cue between EventAdded and EventRemoved: its looping emitter and sound run until removed.
func TestWhileActive(t *testing.T) {
	dir := t.TempDir()
	f := &File{Version: FormatVersion, Cues: []Cue{{Tag: "cue.status.burning", WhileActive: true, Particles: &Particles{Preset: scenevfx.EmitterPresetFire, Scale: 0.4}, Sound: &Sound{Preset: "explosion", Loop: true}, Animation: "burning"}}}
	res := build(t, f, dir, "")
	if res.Data == nil {
		t.Fatalf("diagnostics %v", codes(res.Diags))
	}
	if !strings.Contains(string(res.Data), "whileActive: true") || strings.Contains(string(res.Data), "once:") || !strings.Contains(string(res.Data), "loop: true") {
		t.Fatalf("cue file:\n%s", res.Data)
	}
	set, err := Verify(dir, filepath.Join(dir, "game.cues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	stopped := 0
	r, err := cuefx.NewRunner(set, cuefx.Config{FS: os.DirFS(dir), PlaySound: func(cues.Sound, cues.Event) func() { return func() { stopped++ } }})
	if err != nil {
		t.Fatal(err)
	}
	r.Dispatch(cues.Event{Tag: "cue.status.burning", Target: "hero", Kind: cues.EventAdded, Step: 1})
	r.Update(time.Second)
	if st := r.PoolStats(); st.Active != 1 {
		t.Fatalf("active emitters %d, want 1", st.Active)
	}
	r.Dispatch(cues.Event{Tag: "cue.status.burning", Target: "hero", Kind: cues.EventRemoved, Step: 2})
	if st := r.PoolStats(); st.Active != 0 || stopped != 1 {
		t.Errorf("after removal: %+v, sound stopped %d times", st, stopped)
	}
}

// TestDeterministic builds the same manifest twice into different directories: the cue file and every asset are the same bytes.
func TestDeterministic(t *testing.T) {
	f := &File{Version: FormatVersion, Preset: PackAction}
	a, b := build(t, f, t.TempDir(), ""), build(t, f, t.TempDir(), "")
	if !bytes.Equal(a.Data, b.Data) || len(a.Assets) != len(b.Assets) || len(a.Assets) != 18 {
		t.Fatalf("cue files differ or %d and %d assets", len(a.Assets), len(b.Assets))
	}
	for i := range a.Assets {
		if filepath.Base(a.Assets[i].Path) != filepath.Base(b.Assets[i].Path) || !bytes.Equal(a.Assets[i].Data, b.Assets[i].Data) {
			t.Errorf("asset %s differs", a.Assets[i].Path)
		}
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if !bytes.Equal(ja, jb) {
		t.Error("the reports differ")
	}
}

// TestSources converts a kiln emitter .json and renders a kiln sfx params file, copies a .particles.yaml and a clip from outside the root, and names a clip under the root where it lies.
func TestSources(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	em, err := scenevfx.BuildEmitter(scenevfx.EmitterSpec{Preset: scenevfx.EmitterPresetSmoke, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	emJSON, _ := json.Marshal(em.Definition)
	write := func(d, name string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(d, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "smoke.json", emJSON)
	pr, _ := mediasfx.LookupPreset("laser")
	params, _ := mediasfx.Sound{Version: mediasfx.SoundVersion, Preset: "laser", SampleRate: 22050, Bits: 8, Params: mediasfx.Generate(pr, 5)}.Encode()
	write(src, "laser.json", params)
	write(src, "spark.particles.yaml", []byte("version: 1\nrate: 20\nmaxParticles: 32\n"))
	write(src, "boom.ogg", []byte("OggS"))
	write(dir, "audio/step.wav", []byte("RIFF"))
	manifest := filepath.Join(src, "game.cuekit.yaml")
	f := &File{Version: FormatVersion, Cues: []Cue{
		{Tag: "cue.smoke", Particles: &Particles{File: "smoke.json"}, Sound: &Sound{File: "laser.json"}},
		{Tag: "cue.spark", Particles: &Particles{File: "spark.particles.yaml", Attach: "weapon", Offset: &Offset{Y: -4}}, Sound: &Sound{File: "boom.ogg"}},
		{Tag: "cue.step", Sound: &Sound{File: filepath.Join(dir, "audio", "step.wav")}},
	}}
	res := build(t, f, dir, manifest)
	if res.Data == nil || len(res.Diags) != 0 {
		t.Fatalf("diagnostics %v", codes(res.Diags))
	}
	kinds := map[string]string{}
	for _, c := range res.Cues {
		if c.Particles != nil {
			kinds[c.Tag+" particles"] = c.Particles.Kind + " " + c.Particles.File
		}
		kinds[c.Tag+" sound"] = c.Sound.Kind + " " + c.Sound.File
	}
	want := map[string]string{
		"cue.smoke particles": "emitter particles/cue.smoke.particles.yaml", "cue.smoke sound": "params sounds/cue.smoke.wav",
		"cue.spark particles": "copy particles/cue.spark.particles.yaml", "cue.spark sound": "copy sounds/cue.spark.ogg",
		"cue.step sound": "inplace audio/step.wav",
	}
	for k, v := range want {
		if kinds[k] != v {
			t.Errorf("%s: %q, want %q", k, kinds[k], v)
		}
	}
	if _, err := Verify(dir, filepath.Join(dir, "game.cues.yaml")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.Data), "attach: weapon") {
		t.Errorf("cue file:\n%s", res.Data)
	}
	if n := res.Cues[0].Particles.Notes; len(n) == 0 {
		t.Error("the converted emitter has no notes on what 2D drops")
	}
}

// TestDiagnostics covers each code: a missing source, a tag with no cue, a flash that breaks the threshold and a shake over the comfort limit.
func TestDiagnostics(t *testing.T) {
	amp := 20.0
	f := &File{Version: FormatVersion, Events: []string{"cue.hit", "cue.block"}, Cues: []Cue{
		{Tag: "cue.hit", Shake: &Shake{Amplitude: &amp, Duration: "900ms"}, Flash: &Flash{Preset: "hit-flash"}},
		{Tag: "cue.empty"},
	}}
	res := build(t, f, t.TempDir(), "")
	want := []string{"warning cue-shake-strong cue.hit", "warning cue-unmapped-tag cue.empty", "warning cue-unmapped-tag cue.block"}
	if got := codes(res.Diags); !slices.Equal(got, want) {
		t.Fatalf("diagnostics %q, want %q", got, want)
	}
	if res.Data == nil || !slices.Equal(res.Unmapped, []string{"cue.empty", "cue.block"}) || !strings.Contains(res.Diags[0].Message, "over -max-shake 12") || !strings.Contains(res.Diags[0].Message, "lasts 900ms") {
		t.Errorf("result %+v %v", res.Unmapped, res.Diags)
	}

	// A white flash six times a second over the whole screen fails, as does a red one at four; at twice a second, or over a fifth of the screen, white passes.
	f = &File{Version: FormatVersion, Cues: []Cue{
		{Tag: "cue.strobe", Flash: &Flash{Preset: "hit-flash", Rate: 6}},
		{Tag: "cue.red", Flash: &Flash{Color: "#ff0000", Duration: "100ms", Rate: 4}},
		{Tag: "cue.calm", Flash: &Flash{Preset: "hit-flash", Rate: 2}},
		{Tag: "cue.small", Flash: &Flash{Preset: "hit-flash", Rate: 6, Coverage: 0.2}},
		{Tag: "cue.gone", Particles: &Particles{File: "nowhere.json"}},
	}}
	res = build(t, f, t.TempDir(), filepath.Join(t.TempDir(), "x.cuekit.yaml"))
	want = []string{"error cue-missing-source cue.gone", "error cue-flash-hazard cue.strobe", "error cue-flash-hazard cue.red"}
	got := codes(res.Diags)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("diagnostics %q, want %q", got, want)
	}
	if res.Data != nil || res.Assets != nil {
		t.Error("a failing build still has a cue file")
	}
	pass := map[string]bool{}
	for _, c := range res.Cues {
		pass[c.Tag] = c.Flash.Pass
		if c.Tag == "cue.strobe" && (c.Flash.MaxFlashes < 4 || len(c.Flash.Windows) == 0) {
			t.Errorf("strobe %+v", c.Flash)
		}
	}
	if pass["cue.strobe"] || pass["cue.red"] || !pass["cue.calm"] || !pass["cue.small"] {
		t.Errorf("flash verdicts %v", pass)
	}
}

// TestParse refuses manifests the format does not allow, naming the field.
func TestParse(t *testing.T) {
	if _, err := Parse("ok.cuekit.yaml", []byte(example)); err != nil {
		t.Fatalf("the example: %v", err)
	}
	for _, tc := range []struct{ name, yaml, want string }{
		{"unknown key", "version: 1\npreset: action\ncolour: red\n", "colour"},
		{"version", "version: 2\npreset: action\n", "version"},
		{"no cues", "version: 1\n", "no cues"},
		{"pack", "version: 1\npreset: rpg\n", "no preset pack"},
		{"tag", "version: 1\ncues:\n  - {tag: 1hit, animation: hurt}\n", "dotted"},
		{"twice", "version: 1\ncues:\n  - {tag: a, animation: x}\n  - {tag: a, animation: y}\n", "two cues"},
		{"both", "version: 1\ncues:\n  - tag: a\n    particles: {preset: sparks, file: a.json}\n", "one of preset and file"},
		{"emitter preset", "version: 1\ncues:\n  - tag: a\n    particles: {preset: lava}\n", "no emitter preset"},
		{"sfx preset", "version: 1\ncues:\n  - tag: a\n    sound: {preset: moo}\n", "no sfx preset"},
		{"shake", "version: 1\ncues:\n  - tag: a\n    shake: {duration: 1s}\n", "amplitude and duration"},
		{"flash color", "version: 1\ncues:\n  - tag: a\n    flash: {color: mauve, duration: 1s}\n", "not a colour"},
		{"flash rate", "version: 1\ncues:\n  - tag: a\n    flash: {preset: gold, rate: 100}\n", "rate"},
		{"duration", "version: 1\ncues:\n  - tag: a\n    flash: {preset: gold, duration: 20s}\n", "at most"},
		{"neither", "version: 1\ncues:\n  - {tag: a, once: false, animation: x}\n", "neither once nor while active"},
	} {
		_, err := Parse("bad.cuekit.yaml", []byte(tc.yaml))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

// TestSheet draws the action pack's contact sheet: a row per cue, with particles drawn in each particle cell.
func TestSheet(t *testing.T) {
	dir := t.TempDir()
	res := build(t, &File{Version: FormatVersion, Preset: PackAction}, dir, "")
	set, err := Verify(dir, filepath.Join(dir, "game.cues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := Sheet(set, res, dir)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != labelW+particlesW+flashW2+shakeW || b.Dy() != sheetHeader+6*sheetRow {
		t.Fatalf("sheet is %v", b)
	}
	for i := range set.Cues {
		lit := 0
		y0 := sheetHeader + i*sheetRow
		for y := y0 + 2; y < y0+sheetRow-2; y++ {
			for x := labelW + 2; x < labelW+particlesW-2; x++ {
				if c := img.NRGBAAt(x, y); c != cellBG {
					lit++
				}
			}
		}
		if lit < 20 {
			t.Errorf("%s: %d particle pixels", set.Cues[i].Tag, lit)
		}
	}
	again, _ := Sheet(set, res, dir)
	if !bytes.Equal(img.Pix, again.Pix) {
		t.Error("the sheet differs between runs")
	}
}

// TestOnceKeepsRate fires a one-shot cue whose fire preset has a rate and no burst: the cue file states the emission window, and NSGo Game's runner keeps emitting at the rate through it and stops after it, rather than emitting one burst.
func TestOnceKeepsRate(t *testing.T) {
	dir := t.TempDir()
	build(t, &File{Version: FormatVersion, Cues: []Cue{{Tag: "cue.flame", Particles: &Particles{Preset: "fire", Emit: "300ms"}}}}, dir, "")
	data, err := os.ReadFile(filepath.Join(dir, "game.cues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	set, err := cues.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if p := set.Cues[0].Particles; p == nil || time.Duration(p.Duration) != 300*time.Millisecond {
		t.Fatalf("cue particles %+v, want a 300ms emission window", p)
	}
	r, err := cuefx.NewRunner(set, cuefx.Config{FS: os.DirFS(dir), OnError: func(ev cues.Event, err error) { t.Errorf("%s: %v", ev.Tag, err) }})
	if err != nil {
		t.Fatal(err)
	}
	r.Dispatch(cues.Event{Tag: "cue.flame", Target: "hero", Instance: "1", Kind: cues.EventExecuted, Step: 1})
	count := func() int {
		n := 0
		r.ForEachEmitter(func(e *particles.Emitter) { n += e.Count() })
		return n
	}
	var at []int
	for range 3 {
		for range 6 {
			r.Update(time.Second / 60)
		}
		at = append(at, count())
	}
	// The fire preset emits 85 a second and its particles live at least 0.6 s, so the count grows by about 8 each 0.1 s while it emits.
	if at[0] < 4 || at[1] < at[0]+4 || at[2] < at[1]+4 {
		t.Fatalf("live particles after 0.1, 0.2 and 0.3 s: %v, want the rate to keep emitting", at)
	}
	for range 18 {
		r.Update(time.Second / 60)
	}
	if n := count(); n > at[2]+4 {
		t.Errorf("%d particles at 0.6 s after %d at 0.3 s: the emitter kept emitting past its window", n, at[2])
	}
}
