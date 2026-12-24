package cmda

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// writeTestWAV writes interleaved samples as a WAV of the given format: 1 (PCM) at 24 bits, at the scale of 8388607 some tools write, or 3 (IEEE float) at 32 bits, which audioconv reads but does not write.
func writeTestWAV(t *testing.T, path string, rate, channels, format, bits int, samples []float64) {
	t.Helper()
	bps := bits / 8
	var data bytes.Buffer
	for _, s := range samples {
		switch {
		case format == 3:
			binary.Write(&data, binary.LittleEndian, math.Float32bits(float32(s)))
		case bits == 24:
			v := int32(math.Round(s * 8388607))
			data.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16)})
		default:
			t.Fatalf("unsupported test format %d/%d", format, bits)
		}
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+data.Len()))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(format))
	binary.Write(&b, binary.LittleEndian, uint16(channels))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*channels*bps))
	binary.Write(&b, binary.LittleEndian, uint16(channels*bps))
	binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(data.Len()))
	b.Write(data.Bytes())
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// audiopackFixtures writes a 24-bit stereo one-shot with silence around it, a 16-bit mono click and a float stereo hum to dir.
func audiopackFixtures(t *testing.T, dir string) {
	t.Helper()
	const rate = 48000
	var jump []float64
	for i := range int(0.9 * rate) {
		v := 0.0
		if x := float64(i)/rate - 0.2; x >= 0 && x < 0.4 {
			v = 0.3 * math.Sin(2*math.Pi*(300+600*x)*x) * math.Exp(-4*x)
		}
		jump = append(jump, v, 0.8*v)
	}
	writeTestWAV(t, filepath.Join(dir, "jump.wav"), rate, 2, 1, 24, jump)

	var hum []float64
	for i := range 71697 {
		x := float64(i) / rate
		hum = append(hum, 0.2*math.Sin(2*math.Pi*110*x)+0.05*math.Sin(2*math.Pi*331*x), 0.2*math.Sin(2*math.Pi*110*x+0.1))
	}
	writeTestWAV(t, filepath.Join(dir, "hum.wav"), rate, 2, 3, 32, hum)

	click := &audioconv.Buffer{SampleRate: 44100, Channels: 1, Samples: make([]float64, 44100/4)}
	for i := 2000; i < 2400; i++ {
		click.Samples[i] = 0.7 * math.Sin(2*math.Pi*2500*float64(i)/44100)
	}
	if err := audioconv.WriteWAVFile(filepath.Join(dir, "click.wav"), click); err != nil {
		t.Fatal(err)
	}
}

func runAudiopack(t *testing.T, args ...string) audiopackResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"audiopack"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("audiopack %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc audiopackResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func TestAudiopackEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	audiopackFixtures(t, in)

	// One-shots: normalized, trimmed, mono at 44.1 kHz.
	sfx := filepath.Join(dir, "sfx")
	oneShots := []string{filepath.Join(in, "jump.wav"), filepath.Join(in, "click.wav"), "-o", sfx, "-lufs", "-16", "-true-peak", "-1", "-trim", "-60dB", "-mono", "-rate", "44100"}
	doc := runAudiopack(t, oneShots...)
	if len(doc.Clips) != 2 {
		t.Fatalf("clips = %d, want 2", len(doc.Clips))
	}
	for _, c := range doc.Clips {
		if c.LUFSAfter == nil || math.Abs(*c.LUFSAfter+16) > 0.5 || c.TruePeakAfter == nil || *c.TruePeakAfter > -1 {
			t.Errorf("%s: after %v LUFS, %v dBTP, want -16 +- 0.5 and at most -1", c.Name, c.LUFSAfter, c.TruePeakAfter)
		}
		if c.SampleRate != 44100 || c.Channels != 1 || c.TrimmedStartMs == nil || *c.TrimmedStartMs <= 0 || !c.Dithered {
			t.Errorf("%s: %+v", c.Name, c)
		}
		back, err := audioconv.ReadWAVFile(c.Output)
		if err != nil {
			t.Fatal(err)
		}
		if back.Frames() != c.Frames || back.SampleRate != 44100 || back.Loop != nil {
			t.Errorf("%s: file has %d frames at %d Hz, loop %v; report says %d", c.Name, back.Frames(), back.SampleRate, back.Loop, c.Frames)
		}
	}
	if jump := doc.Clips[0]; jump.Name != "jump" || jump.InputChannels != 2 || jump.InputSampleRate != 48000 || *jump.TrimmedStartMs < 180 || *jump.TrimmedEndMs < 250 {
		t.Errorf("jump: %+v", jump)
	}

	// A loop: crossfaded, written with its smpl loop.
	loops := filepath.Join(dir, "loops")
	doc = runAudiopack(t, filepath.Join(in, "hum.wav"), "-o", loops, "-loop", "crossfade:50ms", "-mono", "-rate", "44100", "-lufs", "-20")
	hum := doc.Clips[0]
	if hum.Loop == nil || hum.Loop.StartFrame != 0 || hum.Loop.EndFrame != hum.Frames || !hum.Loop.ZeroCrossing || hum.Loop.CrossfadeMs < 49 || hum.Loop.CrossfadeMs > 51 {
		t.Fatalf("hum loop = %+v", hum.Loop)
	}
	// At 16 bits the typical value is dither noise, which a two-frame measure follows only roughly.
	if *hum.Loop.SeamAfterDB > *hum.Loop.SeamTypicalDB+10 || *hum.Loop.SeamAfterDB > *hum.Loop.SeamBeforeDB-30 {
		t.Errorf("hum seam %v -> %v dB (typical %v)", *hum.Loop.SeamBeforeDB, *hum.Loop.SeamAfterDB, *hum.Loop.SeamTypicalDB)
	}
	back, err := audioconv.ReadWAVFile(hum.Output)
	if err != nil {
		t.Fatal(err)
	}
	if back.Loop == nil || back.Loop.Start != 0 || back.Loop.End != hum.Frames {
		t.Errorf("hum.wav smpl loop = %v, want 0..%d", back.Loop, hum.Frames)
	}

	// The sprite of the finished clips: nothing changes them, so each sits in the sprite sample for sample.
	sprite := filepath.Join(dir, "web", "sfx.wav")
	doc = runAudiopack(t, sfx, filepath.Join(loops, "hum.wav"), "-sprite", sprite, "-gap", "0.25s")
	if doc.Sprite == nil || doc.Sprite.GapFrames != 11025 || len(doc.Clips) != 3 {
		t.Fatalf("sprite = %+v, clips %d", doc.Sprite, len(doc.Clips))
	}
	packed, err := audioconv.ReadWAVFile(sprite)
	if err != nil {
		t.Fatal(err)
	}
	var howler struct {
		Src    []string         `json:"src"`
		Sprite map[string][]any `json:"sprite"`
	}
	data, err := os.ReadFile(doc.Sprite.Howler)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &howler); err != nil {
		t.Fatal(err)
	}
	if howler.Src[0] != "sfx.wav" {
		t.Errorf("howler src = %v", howler.Src)
	}
	at := 0
	for i, c := range doc.Clips {
		if c.Dithered {
			t.Errorf("%s was dithered again", c.Name)
		}
		if c.SpriteStartFrame == nil || *c.SpriteStartFrame != at {
			t.Errorf("%s starts at %v, want %d", c.Name, c.SpriteStartFrame, at)
		}
		clip, err := audioconv.ReadWAVFile(c.Input)
		if err != nil {
			t.Fatal(err)
		}
		for j, s := range clip.Samples {
			if packed.Samples[at+j] != s {
				t.Fatalf("%s sample %d is %v in the sprite, %v in its file", c.Name, j, packed.Samples[at+j], s)
			}
		}
		h := howler.Sprite[c.Name]
		if f := int(math.Round(h[0].(float64) * 44.1)); f != at {
			t.Errorf("howler %s offset is frame %d, want %d", c.Name, f, at)
		}
		if loops := len(h) == 3; loops != (c.Name == "hum") {
			t.Errorf("howler %s = %v", c.Name, h)
		}
		at += c.Frames
		if i < len(doc.Clips)-1 {
			at += doc.Sprite.GapFrames
		}
	}
	if at != packed.Frames() {
		t.Errorf("clips and gaps add to %d frames, sprite has %d", at, packed.Frames())
	}
	for _, p := range []string{doc.Sprite.Manifest, doc.Sprite.Phaser} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}

	// Determinism: the same run writes the same bytes.
	again := filepath.Join(dir, "sfx2")
	oneShots[3] = again
	runAudiopack(t, oneShots...)
	for _, name := range []string{"jump.wav", "click.wav"} {
		a, _ := os.ReadFile(filepath.Join(sfx, name))
		b, _ := os.ReadFile(filepath.Join(again, name))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between two runs", name)
		}
	}
}

func TestAudiopackUsage(t *testing.T) {
	dir := t.TempDir()
	audiopackFixtures(t, dir)
	mp3 := filepath.Join(dir, "music.mp3")
	if err := os.WriteFile(mp3, []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{filepath.Join(dir, "jump.wav")},
		{mp3, "-o", dir + "/out"},
		{filepath.Join(dir, "jump.wav"), "-o", dir + "/out", "-loop", "pingpong"},
		{filepath.Join(dir, "jump.wav"), "-o", dir + "/out", "-trim", "loud"},
		{filepath.Join(dir, "jump.wav"), "-o", dir + "/out", "-lufs", "3"},
		{filepath.Join(dir, "jump.wav"), "-o", dir},
		{filepath.Join(dir, "jump.wav"), filepath.Join(dir, "click.wav"), "-sprite", dir + "/s.wav"},
		{filepath.Join(dir, "jump.wav"), "-o", dir + "/out", "-import-sidecar", "unity"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"audiopack"}, args...), bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Errorf("audiopack %v exited %d, want %d: %s", args, code, ExitUsage, errBuf.String())
		}
	}
}

// TestAudiopackOggAndSurround checks that audiopack reads Ogg Vorbis and folds a 5.1 WAV down to stereo, both of which NSGo Game's audioconv decodes.
func TestAudiopackOggAndSurround(t *testing.T) {
	dir := t.TempDir()
	const rate, frames = 48000, 24000
	surround := &audioconv.Buffer{SampleRate: rate, Channels: 6, ChannelMask: 0x3f, Samples: make([]float64, 6*frames)}
	for i := range frames {
		for c := range 6 {
			surround.Samples[6*i+c] = 0.5 * math.Sin(2*math.Pi*float64(220*(c+1))*float64(i)/rate)
		}
	}
	wav := filepath.Join(dir, "room.wav")
	if err := audioconv.WriteWAVFile(wav, surround); err != nil {
		t.Fatal(err)
	}
	doc := runAudiopack(t, "testdata/chime.ogg", wav, "-lufs", "-18", "-o", filepath.Join(dir, "out"))
	if len(doc.Clips) != 2 {
		t.Fatalf("%d clips", len(doc.Clips))
	}
	for _, c := range doc.Clips {
		buf, err := audioconv.ReadWAVFile(c.Output)
		if err != nil {
			t.Fatal(err)
		}
		if buf.Channels != 2 || c.Channels != 2 || c.LUFSAfter == nil || math.Abs(*c.LUFSAfter+18) > 0.5 {
			t.Errorf("%s: %d channels (report %d), %v LUFS", c.Name, buf.Channels, c.Channels, c.LUFSAfter)
		}
	}
	if c := doc.Clips[0]; c.Name != "chime" || c.InputChannels != 2 || c.InputSampleRate != 22050 {
		t.Errorf("chime read as %+v", c)
	}
	if c := doc.Clips[1]; c.Name != "room" || c.InputChannels != 6 || !slices.ContainsFunc(c.Notes, func(n string) bool { return strings.HasPrefix(n, "folded 6 channels down to 2") }) {
		t.Errorf("5.1 clip %+v", c)
	}
}

func TestAudiopackImportSidecar(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	audiopackFixtures(t, in)
	out := filepath.Join(dir, "out")
	loop := runAudiopack(t, filepath.Join(in, "hum.wav"), "-loop", "crossfade:50ms", "-lufs", "-20", "-o", out, "-import-sidecar", "nsgo")
	shot := runAudiopack(t, filepath.Join(in, "click.wav"), "-o", out, "-import-sidecar", "nsgo")
	if len(loop.ImportSidecars) != 1 || len(shot.ImportSidecars) != 1 {
		t.Fatalf("sidecars %v %v", loop.ImportSidecars, shot.ImportSidecars)
	}

	c := loop.Clips[0]
	au := audioSidecar(t, loop.ImportSidecars[0], c.Output)
	wav, err := audioconv.ReadWAVFile(c.Output)
	if err != nil {
		t.Fatal(err)
	}
	if wav.Loop == nil || c.Loop == nil || au.Loop == nil || au.Loop.Start != wav.Loop.Start || au.Loop.End != wav.Loop.End || au.Loop.Start != c.Loop.StartFrame || au.Loop.End != c.Loop.EndFrame {
		t.Fatalf("sidecar loop %+v, smpl %+v, report %+v", au.Loop, wav.Loop, c.Loop)
	}
	if au.Format != "wav" || au.Rate != 48000 || au.Channels != 2 || au.RMSDB != nil || au.PeakDB == nil || math.Abs(*au.PeakDB-wav.PeakDBFS()) > 0.001 {
		t.Fatalf("loop sidecar %+v, peak %g", au, wav.PeakDBFS())
	}

	au = audioSidecar(t, shot.ImportSidecars[0], shot.Clips[0].Output)
	if au.Format != "" || au.Loop != nil || au.Rate != 44100 || au.Channels != 1 || au.PeakDB != nil || au.RMSDB != nil {
		t.Fatalf("one-shot sidecar %+v without a level of Kiln's", au)
	}
}

// audioSidecar parses the sidecar at path with NSGo Game's importsettings, checking it sits beside wav.
func audioSidecar(t *testing.T, path, wav string) *importsettings.Audio {
	t.Helper()
	if path != wav+importsettings.Suffix {
		t.Fatalf("sidecar %s, want beside %s", path, wav)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := importsettings.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Audio == nil || len(f.Sections()) != 1 {
		t.Fatalf("%s holds %v, want audio only:\n%s", path, f.Sections(), data)
	}
	return f.Audio
}
