package mediaaudioprep

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// ImportSidecarUsage describes the -import-sidecar flag of the commands that write WAV files.
const ImportSidecarUsage = "comma-separated `engines` to write import settings for beside each WAV written: nsgo (<file>.wav.import.yaml, NSGo Game's audio section with the file's rate, channels and smpl loop, wav as the format of a looping file so its target keeps the loop, and the measured sample peak as peakDB when the command set the level)"

// ParseImportSidecar reads the value of the flag named name, a comma-separated list of engines of which only nsgo writes audio import settings, and reports whether nsgo is in it.
func ParseImportSidecar(name, value string) (bool, error) {
	if value == "" {
		return false, nil
	}
	nsgo := false
	for _, e := range strings.Split(value, ",") {
		if e = strings.TrimSpace(e); e != "nsgo" {
			return false, fmt.Errorf("-%s: no audio import settings for engine %q; the engines are nsgo", name, e)
		}
		nsgo = true
	}
	return nsgo, nil
}

// ImportAudio returns NSGo Game's audio import settings for buf as NSGo Game decodes the file it was written to: its rate and channels, its loop with wav as the format, since NSGo Game's AAC and MP3 outputs carry no loop points and its audio target drops a loop read from the source's smpl chunk without a word when it converts to them (assetbuild checks the format against the sidecar's loop only, https://github.com/nsgo-dev/nsgo-game/issues/4248), and with leveled set the sample peak as peakDB, so the target's own normalization keeps the level Kiln set instead of replacing it. Kiln's loudness is integrated LUFS (K-weighted and gated), which no fixed offset turns into the unweighted RMS dBFS rmsDB means, so the peak, which normalizing to it leaves unchanged, is what is written. A silent buffer gets no peakDB.
func ImportAudio(buf *audioconv.Buffer, leveled bool) *importsettings.Audio {
	au := &importsettings.Audio{Rate: buf.SampleRate, Channels: buf.Channels}
	if l := buf.Loop; l != nil {
		au.Format = "wav"
		au.Loop = &importsettings.Loop{Start: l.Start, End: l.End}
	}
	if leveled {
		if p := buf.PeakDBFS(); !math.IsInf(p, 0) && !math.IsNaN(p) {
			// Rounding down keeps a target's normalization from raising the peak.
			v := math.Floor(p*1000) / 1000
			au.PeakDB = &v
		}
	}
	return au
}

// WriteImportSidecar reads the WAV at path back as NSGo Game decodes it and writes its audio settings (ImportAudio) into the file's import sidecar. It replaces the rate, channels and loop and, with leveled set, the level, setting peakDB and clearing rmsDB; a loop sets the format to wav. Every other setting already in the sidecar, such as a bitrate or a credit, is kept. It returns the sidecar's path.
func WriteImportSidecar(path string, leveled bool) (string, error) {
	buf, err := audioconv.ReadWAVFile(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	au := ImportAudio(buf, leveled)
	return importsidecar.Update(path, func(f *importsettings.File) {
		if f.Audio == nil {
			f.Audio = &importsettings.Audio{}
		}
		a := f.Audio
		a.Rate, a.Channels, a.Loop = au.Rate, au.Channels, au.Loop
		if au.Format != "" {
			a.Format = au.Format
		}
		if au.PeakDB != nil {
			a.PeakDB, a.RMSDB = au.PeakDB, nil
		}
	})
}
