package mediaaudioprep

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func TestWriteImportSidecarKeepsOtherSettings(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "rain.wav")
	buf := &audioconv.Buffer{SampleRate: 22050, Channels: 2, Samples: make([]float64, 2*4000), Loop: &audioconv.Loop{Start: 100, End: 3900}}
	for i := range buf.Samples {
		buf.Samples[i] = 0.25 * math.Sin(float64(i)/7)
	}
	if err := audioconv.WriteWAVFile(wav, buf); err != nil {
		t.Fatal(err)
	}
	rms := -20.0
	old, err := importsettings.Encode(&importsettings.File{Version: importsettings.MinVersion, Audio: &importsettings.Audio{Format: "mp3", Bitrate: 96, RMSDB: &rms}, Credit: &importsettings.Credit{Author: "Rain Maker", License: "CC0-1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wav+importsettings.Suffix, old, 0o644); err != nil {
		t.Fatal(err)
	}

	// Without a level of Kiln's, the sidecar's own normalization stays.
	p, err := WriteImportSidecar(wav, false)
	if err != nil {
		t.Fatal(err)
	}
	f := parseSidecar(t, p)
	au := f.Audio
	if au.Format != "wav" || au.Rate != 22050 || au.Channels != 2 || au.Bitrate != 96 || au.Loop == nil || *au.Loop != (importsettings.Loop{Start: 100, End: 3900}) {
		t.Fatalf("audio %+v loop %+v", au, au.Loop)
	}
	if au.PeakDB != nil || au.RMSDB == nil || *au.RMSDB != rms {
		t.Fatalf("peakDB %v rmsDB %v, want the sidecar's rmsDB kept", au.PeakDB, au.RMSDB)
	}
	if f.Credit == nil || f.Credit.Author != "Rain Maker" || f.Credit.License != "CC0-1.0" {
		t.Fatalf("credit %+v", f.Credit)
	}

	// With one, peakDB replaces rmsDB, and the target normalizing to it leaves the file as it was.
	if _, err := WriteImportSidecar(wav, true); err != nil {
		t.Fatal(err)
	}
	au = parseSidecar(t, p).Audio
	dec, err := audioconv.ReadWAVFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	if au.RMSDB != nil || au.PeakDB == nil || *au.PeakDB > dec.PeakDBFS() || dec.PeakDBFS()-*au.PeakDB > 0.001 {
		t.Fatalf("peakDB %v rmsDB %v, want the decoded peak %g", au.PeakDB, au.RMSDB, dec.PeakDBFS())
	}
	out, err := audioconv.Process(dec, audioconv.Options{PeakDBFS: au.PeakDB})
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range out.Samples {
		if math.Abs(s-dec.Samples[i]) > 1e-4 {
			t.Fatalf("sample %d: %g after normalizing to peakDB, %g before", i, s, dec.Samples[i])
		}
	}
}

func TestImportAudioOneShot(t *testing.T) {
	au := ImportAudio(&audioconv.Buffer{SampleRate: 44100, Channels: 1, Samples: make([]float64, 64)}, true)
	if au.Format != "" || au.Loop != nil || au.PeakDB != nil || au.RMSDB != nil || au.Rate != 44100 || au.Channels != 1 {
		t.Fatalf("silent one-shot %+v", au)
	}
	for _, tc := range []struct {
		in   string
		nsgo bool
		ok   bool
	}{{"", false, true}, {"nsgo", true, true}, {"nsgo, nsgo", true, true}, {"unity", false, false}, {"nsgo,", false, false}} {
		nsgo, err := ParseImportSidecar("import-sidecar", tc.in)
		if nsgo != tc.nsgo || (err == nil) != tc.ok {
			t.Errorf("ParseImportSidecar(%q) = %v, %v", tc.in, nsgo, err)
		}
	}
}

func parseSidecar(t *testing.T, path string) *importsettings.File {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := importsettings.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Audio == nil {
		t.Fatalf("%s has no audio section:\n%s", path, data)
	}
	return f
}
