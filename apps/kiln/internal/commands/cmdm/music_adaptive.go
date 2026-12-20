package cmdm

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediamusic"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

type musicAdaptiveArgs struct {
	o                              mediamusic.Options
	levels, sync, assetDir, outDir string
	name                           string
	lufs                           float64
	midi, nsgo, asJSON             bool
}

// adaptiveLevel is a level as -json reports it: its stems as the music resource names them, and the channels they play.
type adaptiveLevel struct {
	Name      string   `json:"name"`
	Intensity float64  `json:"intensity"`
	Channels  []string `json:"channels"`
	Stems     []string `json:"stems"`
	MIDI      string   `json:"midi,omitempty"`
}

type adaptiveStinger struct {
	Name    string  `json:"name"`
	Bars    int     `json:"bars"`
	Frames  int     `json:"frames"`
	Seconds float64 `json:"seconds"`
	Source  string  `json:"source"`
	Next    string  `json:"next"`
}

type adaptiveDoc struct {
	Sync        string            `json:"sync"`
	BarFrames   int               `json:"barFrames"`
	Levels      []adaptiveLevel   `json:"levels"`
	Stingers    []adaptiveStinger `json:"stingers"`
	Transitions int               `json:"transitions"`
}

// musicAdaptive writes kiln music -adaptive's levels, stingers and music resource.
func musicAdaptive(a *clikit.IO, p musicAdaptiveArgs) error {
	names := strings.Split(p.levels, ",")
	if err := mediamusic.CheckLevels(names); err != nil {
		return clikit.Usagef("-%v", err)
	}
	if p.sync != mediamusic.SyncBar && p.sync != mediamusic.SyncBeat {
		return clikit.Usagef("-sync must be bar or beat, got %q", p.sync)
	}
	if p.assetDir != "" && (!fs.ValidPath(p.assetDir) || p.assetDir == ".") {
		return clikit.Usagef("-asset-dir must be a slash-separated path under the project root, got %q", p.assetDir)
	}
	if err := os.MkdirAll(p.outDir, 0o755); err != nil {
		return err
	}

	ad := mediamusic.ComposeAdaptive(p.o, names, p.sync)
	levels := make([]mediamusic.Rendered, len(ad.Levels))
	stingers := make([]mediamusic.Rendered, len(ad.Stingers))
	var peak float64
	for i, lv := range ad.Levels {
		r, err := lv.Song.Render()
		if err != nil {
			return err
		}
		levels[i] = r
		peak = max(peak, mediaaudioprep.TruePeak(lv.Song.Buffer(r.Mix)))
	}
	for i, st := range ad.Stingers {
		r, err := st.Song.Render()
		if err != nil {
			return err
		}
		stingers[i] = r
		peak = max(peak, mediaaudioprep.TruePeak(oneShot(st.Song, r.Mix)))
	}
	// One gain for every file, so the levels keep their loudness relative to each other: the highest level at -lufs, unless a level's or stinger's true peak would pass the ceiling. No limiter touches the files, so every seam stays sample-exact.
	top := len(ad.Levels) - 1
	topMix := ad.Levels[top].Song.Buffer(levels[top].Mix)
	loud := mediaaudioprep.IntegratedLoudness(topMix)
	gainDB := 0.0
	if p.lufs != 0 {
		gainDB = p.lufs - loud
	}
	doc := musicResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "music", Diagnostics: []diag.Diagnostic{}}, Summary: ad.Base.Summary(), Seed: p.o.Seed}
	if ceil := musicCeilingDBTP - mediaaudioprep.DB(peak); peak > 0 && gainDB > ceil {
		doc.Notes = append(doc.Notes, fmt.Sprintf("the levels' and stingers' true peak lowered the gain by %.2f dB to keep them under the %g dBTP ceiling", gainDB-ceil, musicCeilingDBTP))
		gainDB = ceil
	}
	gain := mediaaudioprep.FromDB(gainDB)
	if v := loud + gainDB; !math.IsInf(v, 0) && !math.IsNaN(v) {
		l := math.Round(v*100) / 100
		doc.LUFS = &l
	}
	if peak > 0 {
		tp := math.Round((mediaaudioprep.DB(peak)+gainDB)*100) / 100
		doc.TruePeak = &tp
	}

	scaled := func(x []float64) []float64 {
		y := make([]float64, len(x))
		for i, v := range x {
			y[i] = v * gain
		}
		return y
	}
	writeWAV := func(file string, buf *audioconv.Buffer) error {
		var wav bytes.Buffer
		if err := audioconv.EncodeWAV(&wav, buf); err != nil {
			return err
		}
		f := filepath.Join(p.outDir, file)
		if err := mediaexr.WriteFile(f, wav.Bytes()); err != nil {
			return err
		}
		return doc.writeImportSidecar(p.nsgo, f, p.lufs != 0)
	}
	asset := func(file string) string { return path.Join(p.assetDir, file) }
	stemFile := func(owner, ch int) string {
		return p.name + "-" + ad.Levels[owner].Name + "-" + mediamusic.ChannelNames[ch] + ".wav"
	}
	stingerFile := func(i int) string { return p.name + "-" + ad.Stingers[i].Name + ".wav" }

	ar := &adaptiveDoc{Sync: p.sync, BarFrames: ad.Base.FrameAt(mediamusic.StepsPerBar)}
	doc.Files.Stems = map[string]string{}
	for i, lv := range ad.Levels {
		rl := adaptiveLevel{Name: lv.Name, Intensity: math.Round(lv.Intensity*1e4) / 1e4}
		for ch, owner := range lv.Owner {
			if owner < 0 {
				continue
			}
			f := stemFile(owner, ch)
			if owner == i {
				// A stem's smpl loop spans the whole file, the loop NSGo Game plays.
				if err := writeWAV(f, lv.Song.Buffer(scaled(levels[i].Stems[ch]))); err != nil {
					return err
				}
				doc.Files.Stems[lv.Name+"/"+mediamusic.ChannelNames[ch]] = filepath.Join(p.outDir, f)
			}
			rl.Channels = append(rl.Channels, mediamusic.ChannelNames[ch])
			rl.Stems = append(rl.Stems, asset(f))
		}
		if p.midi {
			rl.MIDI = filepath.Join(p.outDir, p.name+"-"+lv.Name+".mid")
			if err := mediaexr.WriteFile(rl.MIDI, lv.Song.MIDI()); err != nil {
				return err
			}
		}
		ar.Levels = append(ar.Levels, rl)
	}
	for i, st := range ad.Stingers {
		if err := writeWAV(stingerFile(i), oneShot(st.Song, scaled(stingers[i].Mix))); err != nil {
			return err
		}
		ar.Stingers = append(ar.Stingers, adaptiveStinger{Name: st.Name, Bars: st.Song.Bars, Frames: st.Song.Frames, Seconds: math.Round(float64(st.Song.Frames)/float64(st.Song.Rate)*1e6) / 1e6, Source: asset(stingerFile(i)), Next: st.Next})
	}

	m := ad.Music(p.name, func(owner, ch int) string { return asset(stemFile(owner, ch)) }, func(i int) string { return asset(stingerFile(i)) })
	data, err := resource.Encode(m)
	if err != nil {
		return err
	}
	ar.Transitions = len(m.Transitions)
	doc.Files.Music = filepath.Join(p.outDir, p.name+".music.yaml")
	if err := mediaexr.WriteFile(doc.Files.Music, data); err != nil {
		return err
	}
	if data, err = ad.Base.BeatMap(p.name); err != nil {
		return err
	}
	doc.Files.BeatMap = filepath.Join(p.outDir, p.name+".beatmap.yaml")
	if err := mediaexr.WriteFile(doc.Files.BeatMap, data); err != nil {
		return err
	}
	doc.Adaptive = ar

	return a.FinishReport(p.asJSON, &doc, &doc.Result, func(w io.Writer) {
		fmt.Fprintf(w, "%s: %s %s at %g bpm, %d bars a level, transitions on the %s\n", doc.Mood, doc.Key, doc.Scale, doc.BPM, doc.Bars, p.sync)
		for _, l := range ar.Levels {
			fmt.Fprintf(w, "level %s (%g): %s\n", l.Name, l.Intensity, strings.Join(l.Channels, " "))
		}
		for _, s := range ar.Stingers {
			bars := "1 bar"
			if s.Bars != 1 {
				bars = fmt.Sprintf("%d bars", s.Bars)
			}
			fmt.Fprintf(w, "stinger %s: %s, then %s\n", s.Name, bars, s.Next)
		}
		fmt.Fprintln(w, "wrote", doc.Files.Music)
		fmt.Fprintln(w, "wrote", doc.Files.BeatMap)
		fmt.Fprintf(w, "wrote %d stems and %d stingers to %s\n", len(doc.Files.Stems), len(ar.Stingers), p.outDir)
		if len(doc.ImportSidecars) > 0 {
			fmt.Fprintf(w, "wrote %d import sidecars beside them\n", len(doc.ImportSidecars))
		}
		for _, n := range doc.Notes {
			fmt.Fprintln(w, "note:", n)
		}
	})
}

// oneShot returns a stinger's samples as a mono buffer without a loop.
func oneShot(s *mediamusic.Song, samples []float64) *audioconv.Buffer {
	return &audioconv.Buffer{SampleRate: s.Rate, Channels: 1, Samples: samples}
}
