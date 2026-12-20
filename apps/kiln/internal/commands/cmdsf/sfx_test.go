package cmdsf

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func runSfx(t *testing.T, args ...string) sfxResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"sfx"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("sfx %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc sfxResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSfxEndToEnd(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")

	// Variants of a preset: the base and two seeded mutations, each with its params file.
	doc := runSfx(t, "laser", "-o", out, "-seed", "7", "-variants", "3")
	if len(doc.Files) != 3 {
		t.Fatalf("files = %d, want 3", len(doc.Files))
	}
	var wavs [][]byte
	for i, f := range doc.Files {
		if want := "laser-" + string(rune('1'+i)); f.Name != want || f.Variant != i+1 || f.Preset != "laser" {
			t.Errorf("file %d: %+v", i, f)
		}
		if f.WAV != filepath.Join(out, f.Name+".wav") || f.Params != filepath.Join(out, f.Name+".json") {
			t.Errorf("%s: paths %s, %s", f.Name, f.WAV, f.Params)
		}
		if f.PeakDBFS == nil || *f.PeakDBFS < -30 || f.LUFS == nil || f.TruePeakDBTP == nil || f.Seconds <= 0 || f.SampleRate != 44100 || f.Bits != 16 {
			t.Errorf("%s: %+v", f.Name, f)
		}
		back, err := audioconv.ReadWAVFile(f.WAV)
		if err != nil {
			t.Fatal(err)
		}
		if back.Frames() != f.Frames || back.SampleRate != 44100 || back.Channels != 1 {
			t.Errorf("%s: file has %d frames at %d Hz, report says %d", f.Name, back.Frames(), back.SampleRate, f.Frames)
		}
		wavs = append(wavs, read(t, f.WAV))
	}
	if bytes.Equal(wavs[0], wavs[1]) || bytes.Equal(wavs[1], wavs[2]) {
		t.Error("variants render the same bytes")
	}

	// Each params file renders its WAV again byte for byte, and writes the same params file.
	again := filepath.Join(dir, "again")
	re := runSfx(t, doc.Files[1].Params, "-o", again)
	if len(re.Files) != 1 || re.Files[0].Name != "laser-2" || re.Files[0].Preset != "laser" {
		t.Fatalf("re-render: %+v", re.Files)
	}
	if !bytes.Equal(read(t, re.Files[0].WAV), wavs[1]) {
		t.Error("the params file renders different bytes")
	}
	if !bytes.Equal(read(t, re.Files[0].Params), read(t, doc.Files[1].Params)) {
		t.Error("re-rendering writes a different params file")
	}

	// The same seed writes the same bytes; another seed does not.
	same := runSfx(t, "laser", "-o", filepath.Join(dir, "same"), "-seed", "7", "-variants", "3")
	for i := range same.Files {
		if !bytes.Equal(read(t, same.Files[i].WAV), wavs[i]) {
			t.Errorf("seed 7 variant %d differs between runs", i+1)
		}
	}
	other := runSfx(t, "laser", "-o", filepath.Join(dir, "other"), "-seed", "8")
	if bytes.Equal(read(t, other.Files[0].WAV), wavs[0]) {
		t.Error("seeds 7 and 8 write the same laser")
	}

	// An audio sprite of normalized 8-bit variants at 22.05 kHz.
	sprite := filepath.Join(dir, "web", "coins.wav")
	doc = runSfx(t, "coin", "-o", filepath.Join(dir, "coins"), "-variants", "4", "-lufs", "-16", "-bits", "8", "-rate", "22050", "-sprite", sprite, "-gap", "0.1s")
	if doc.Sprite == nil || doc.Sprite.GapFrames != 2205 || len(doc.Files) != 4 {
		t.Fatalf("sprite = %+v, files %d", doc.Sprite, len(doc.Files))
	}
	frames := 3 * 2205 // the gaps
	for i, f := range doc.Files {
		if f.Preset != "pickup" || f.Name != "coin-"+string(rune('1'+i)) || f.Bits != 8 || f.SampleRate != 22050 {
			t.Errorf("%+v", f)
		}
		// 8-bit dither adds noise of about -48 dBFS, which moves the loudness of these short sounds a little.
		if f.LUFS == nil || math.Abs(*f.LUFS+16) > 0.7 {
			t.Errorf("%s: %v LUFS, want -16", f.Name, f.LUFS)
		}
		if f.SpriteStartFrame == nil || *f.SpriteStartFrame != sumFrames(doc.Files[:i])+i*2205 {
			t.Errorf("%s: sprite start %v", f.Name, f.SpriteStartFrame)
		}
		frames += f.Frames
		data := read(t, f.WAV)
		if bits := binary.LittleEndian.Uint16(data[34:36]); bits != 8 {
			t.Errorf("%s: %d bits", f.Name, bits)
		}
	}
	if doc.Sprite.Frames != frames {
		t.Errorf("sprite has %d frames, want %d", doc.Sprite.Frames, frames)
	}
	packed, err := audioconv.ReadWAVFile(sprite)
	if err != nil {
		t.Fatal(err)
	}
	first, err := audioconv.ReadWAVFile(doc.Files[0].WAV)
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range first.Samples {
		if packed.Samples[i] != v {
			t.Fatalf("sprite sample %d is %v, coin-1 has %v", i, packed.Samples[i], v)
		}
	}
	var howler struct {
		Src    []string             `json:"src"`
		Sprite map[string][]float64 `json:"sprite"`
	}
	if err := json.Unmarshal(read(t, doc.Sprite.Howler), &howler); err != nil {
		t.Fatal(err)
	}
	if len(howler.Sprite) != 4 || howler.Src[0] != "coins.wav" {
		t.Errorf("howler = %+v", howler)
	}
	for _, p := range []string{doc.Sprite.Manifest, doc.Sprite.Phaser} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
	// The normalized 8-bit params file renders the same bytes.
	re = runSfx(t, doc.Files[2].Params, "-o", filepath.Join(dir, "coins-again"))
	if !bytes.Equal(read(t, re.Files[0].WAV), read(t, doc.Files[2].WAV)) {
		t.Error("the normalized 8-bit params file renders different bytes")
	}

	// mutate: one mutation of a params file, named after it.
	doc = runSfx(t, "mutate", filepath.Join(out, "laser-1.json"), "-o", filepath.Join(dir, "mut"), "-seed", "3", "-mutate", "0.2")
	if doc.Files[0].Name != "laser-1-mutant" || bytes.Equal(read(t, doc.Files[0].WAV), wavs[0]) {
		t.Errorf("mutate: %+v", doc.Files[0])
	}
	if bytes.Equal(read(t, doc.Files[0].Params), read(t, filepath.Join(out, "laser-1.json"))) {
		t.Error("mutate kept the parameters")
	}

	// Every preset and alias renders, and the text summary names the files.
	for _, name := range []string{"pickup", "shoot", "explosion", "powerup", "hurt", "jump", "select", "random"} {
		var o, e bytes.Buffer
		if code := Run([]string{"sfx", name, "-o", filepath.Join(dir, "all"), "-name", "x-" + name}, bytes.NewReader(nil), &o, &e); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", name, code, e.String())
		}
		if !strings.Contains(o.String(), filepath.Join(dir, "all", "x-"+name+".wav")) {
			t.Errorf("%s: summary %q", name, o.String())
		}
	}
}

func sumFrames(files []sfxFile) int {
	n := 0
	for _, f := range files {
		n += f.Frames
	}
	return n
}

func TestSfxUsageErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version": 1, "sampleRate": 44100, "bits": 16, "params": {"wave": "square"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"whistle"}, "no preset"},
		{nil, "sfx takes one preset"},
		{[]string{"laser", "jump"}, "sfx takes one preset"},
		{[]string{"mutate"}, "mutate takes the params file"},
		{[]string{"laser", "-variants", "0"}, "-variants"},
		{[]string{"laser", "-bits", "12"}, "bits is 12"},
		{[]string{"laser", "-rate", "100"}, "sampleRate is 100"},
		{[]string{"laser", "-mutate", "0"}, "-mutate"},
		{[]string{"laser", "-lufs", "5"}, "lufs is 5"},
		{[]string{"laser", "-name", "a/b"}, "-name"},
		{[]string{"laser", "-sprite", "x.ogg"}, "-sprite"},
		{[]string{bad}, "is missing"},
		{[]string{"laser", "-spatial", "1,25"}, "-spatial needs a cue"},
		{[]string{"laser", "-variants", "2", "-cue=false", "-spatial", "1,25"}, "-spatial needs a cue"},
		{[]string{"laser", "-variants", "2", "-spatial", "5,1"}, "near,far"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append(append([]string{"sfx"}, c.args...), "-o", dir, "-json"), bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", c.args, code, ExitUsage)
		}
		var doc sfxResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.OK || !strings.Contains(doc.Error, c.want) {
			t.Errorf("%v: %s, want an error mentioning %q", c.args, out.String(), c.want)
		}
	}
}

func TestSfxImportSidecar(t *testing.T) {
	out := t.TempDir()
	sprite := filepath.Join(out, "web", "lasers.wav")
	doc := runSfx(t, "laser", "-variants", "2", "-lufs", "-16", "-rate", "22050", "-sprite", sprite, "-o", out, "-import-sidecar", "nsgo")
	wavs := []string{doc.Files[0].WAV, doc.Files[1].WAV, sprite}
	if len(doc.ImportSidecars) != len(wavs) {
		t.Fatalf("sidecars %v, want one for each of %v", doc.ImportSidecars, wavs)
	}
	for i, w := range wavs {
		if doc.ImportSidecars[i] != w+importsettings.Suffix {
			t.Fatalf("sidecar %s, want beside %s", doc.ImportSidecars[i], w)
		}
		f, err := importsettings.Parse(read(t, doc.ImportSidecars[i]))
		if err != nil {
			t.Fatal(err)
		}
		buf, err := audioconv.ReadWAVFile(w)
		if err != nil {
			t.Fatal(err)
		}
		au := f.Audio
		if au == nil || au.Format != "" || au.Loop != nil || au.Rate != 22050 || au.Channels != 1 || au.RMSDB != nil || au.PeakDB == nil || math.Abs(*au.PeakDB-buf.PeakDBFS()) > 0.001 {
			t.Fatalf("%s: audio %+v, peak %g", w, au, buf.PeakDBFS())
		}
	}

	// Without -lufs the level is the synthesizer's, which the target's normalization may change.
	doc = runSfx(t, "jump", "-o", out, "-import-sidecar", "nsgo")
	f, err := importsettings.Parse(read(t, doc.ImportSidecars[0]))
	if err != nil {
		t.Fatal(err)
	}
	if f.Audio == nil || f.Audio.PeakDB != nil || f.Audio.Rate != 44100 {
		t.Fatalf("audio %+v", f.Audio)
	}
}
