package cmda

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabuses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"go.yaml.in/yaml/v3"
)

type audiopackDuck struct {
	Bus       string  `json:"bus"`
	By        string  `json:"by"`
	Amount    float32 `json:"amount"`
	AttackMs  int64   `json:"attackMs"`
	ReleaseMs int64   `json:"releaseMs"`
}

// audiopackBuses is the report of -buses. Reverbs are the auxiliary reverb buses -acoustics added, which the sound zones of kiln acoustics -engine nsgo send to.
type audiopackBuses struct {
	File    string                 `json:"file"`
	Buses   []mediabuses.BusReport `json:"buses"`
	Duck    []audiopackDuck        `json:"duck"`
	Reverbs []mediabuses.ReverbBus `json:"reverbs,omitempty"`
	Notes   []string               `json:"notes,omitempty"`
}

// busFlags are audiopack's -buses flags.
type busFlags struct {
	out       string
	acoustics string
	room      string
}

func defineBusFlags(fset *flag.FlagSet) *busFlags {
	b := &busFlags{}
	fset.StringVar(&b.out, "buses", "", "also write the audio section of an NSGo Game game.yaml to this `file` (.yaml): a bus per group of clips (music, effects, voice, ambience, ui, from their folder or file name prefix) with a volume that sets the groups at fixed levels from their measured loudness, music and ambience ducked under voice, and the bus of each clip's .sound.yaml in -o")
	fset.StringVar(&b.acoustics, "acoustics", "", "with -buses, add the auxiliary reverb buses the sound zones of kiln acoustics -engine nsgo send to, from this kiln acoustics `report` (<level>.acoustics.json): one fully wet reverb bus, reverb, when the rooms share a room class, else reverb_small, reverb_medium and reverb_large, each fitted to its largest room's RT60")
	fset.StringVar(&b.room, "acoustics-room", "", "instead of a bus per room class, add one reverb bus, reverb, fitted to this `room` of -acoustics")
	return b
}

// startBuses checks the -buses flags and reads the -acoustics report; it returns nil when -buses is off.
func startBuses(b *busFlags) (*mediabuses.Options, error) {
	if b.out == "" {
		switch {
		case b.acoustics != "":
			return nil, clikit.Usagef("-acoustics needs -buses")
		case b.room != "":
			return nil, clikit.Usagef("-acoustics-room needs -buses")
		}
		return nil, nil
	}
	if ext := strings.ToLower(filepath.Ext(b.out)); ext != ".yaml" && ext != ".yml" {
		return nil, clikit.Usagef("-buses must end in .yaml, got %q", b.out)
	}
	o := &mediabuses.Options{Room: b.room}
	if b.room != "" && b.acoustics == "" {
		return nil, clikit.Usagef("-acoustics-room needs -acoustics")
	}
	if b.acoustics != "" {
		data, err := os.ReadFile(b.acoustics)
		if err != nil {
			return nil, err
		}
		if o.Acoustics, err = mediabuses.ReadAcoustics(b.acoustics, data); err != nil {
			return nil, clikit.Usagef("-acoustics: %v", err)
		}
		if _, err := o.Acoustics.Pick(b.room); err != nil {
			return nil, clikit.Usagef("-acoustics-room: %v", err)
		}
	}
	return o, nil
}

// writeBuses lays out the buses of doc's clips, writes them to out after checking them with NSGo Game's parser, and sets the bus of each clip's .sound.yaml in outDir.
func writeBuses(doc *audiopackResult, clips []mediabuses.Clip, o *mediabuses.Options, out, outDir string) error {
	l, err := mediabuses.Build(clips, *o)
	if err != nil {
		return clikit.Usagef("-acoustics: %v", err)
	}
	data, err := mediabuses.Encode(&l.Audio)
	if err != nil {
		return err
	}
	// The file must load as NSGo Game loads game.yaml.
	if _, err := mediabuses.Check(data); err != nil {
		return fmt.Errorf("%s: the written audio section does not load: %w", out, err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFileAtomic(out, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
		return err
	}
	sum := &audiopackBuses{File: out, Buses: l.Buses, Duck: []audiopackDuck{}, Reverbs: l.Reverbs, Notes: l.Notes}
	if sum.Buses == nil {
		sum.Buses = []mediabuses.BusReport{}
	}
	for _, d := range l.Audio.Duck {
		sum.Duck = append(sum.Duck, audiopackDuck{Bus: d.Bus, By: d.By, Amount: d.Amount, AttackMs: d.Attack.Milliseconds(), ReleaseMs: d.Release.Milliseconds()})
	}
	doc.Buses = sum
	for _, d := range l.Diagnostics {
		if d.File == "" {
			d.File = out
			d.Locate(data)
		}
		doc.Diagnostics = append(doc.Diagnostics, d)
	}
	for i := range doc.Clips {
		c := &doc.Clips[i]
		bus, ok := l.Assign[c.Name]
		if !ok {
			continue
		}
		c.Bus, c.BusRule = bus, l.Rules[c.Name]
		if outDir == "" {
			continue
		}
		p := filepath.Join(outDir, c.Name+".sound.yaml")
		set, note, err := setSoundFileBus(p, bus)
		if err != nil {
			return err
		}
		if set {
			c.SoundFile = p
		}
		if note != "" {
			c.Notes = append(c.Notes, note)
		}
	}
	return nil
}

// setSoundFileBus sets the bus of the sound resource at path, when there is one, keeping every other key, its order and its comments. note says when it replaced another bus.
func setSoundFileBus(path, bus string) (set bool, note string, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	cur, err := resource.ParseAs[*resource.Sound](data)
	if err != nil {
		return false, "", fmt.Errorf("%s: %w; fix or delete it so -buses can set its bus", path, err)
	}
	if cur.Bus != "" && cur.Bus != bus {
		note = fmt.Sprintf("%s played on bus %q and now plays on %q", path, cur.Bus, bus)
	}
	next, err := setSoundBus(data, bus)
	if err != nil {
		return false, "", fmt.Errorf("%s: %w", path, err)
	}
	if _, err := resource.ParseAs[*resource.Sound](next); err != nil {
		return false, "", fmt.Errorf("%s: the sound resource with its bus set does not load: %w", path, err)
	}
	if !bytes.Equal(next, data) {
		if err := mediaexr.WriteFileAtomic(path, func(w io.Writer) error { _, err := w.Write(next); return err }); err != nil {
			return false, "", err
		}
	}
	return true, note, nil
}

// setSoundBus sets the bus key of the sound resource data, placing a new one after name, else after version, as NSGo Game orders a sound's keys.
func setSoundBus(data []byte, bus string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("want a mapping")
	}
	doc := root.Content[0]
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: bus}
	at := 0
	for i := 0; i+1 < len(doc.Content); i += 2 {
		switch doc.Content[i].Value {
		case "bus":
			doc.Content[i+1] = value
			return encodeYAML(&root)
		case "name", "version":
			at = i + 2
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "bus"}
	doc.Content = append(doc.Content[:at], append([]*yaml.Node{key, value}, doc.Content[at:]...)...)
	return encodeYAML(&root)
}

// busesSummary writes the text lines of -buses.
func busesSummary(w io.Writer, b *audiopackBuses) {
	var parts []string
	for _, r := range b.Buses {
		s := r.Name
		if r.Volume != nil {
			s += fmt.Sprintf(" %g (%+.1f dB)", *r.Volume, *r.VolumeDB)
		}
		parts = append(parts, fmt.Sprintf("%s, %d clips", s, r.Clips))
	}
	fmt.Fprintf(w, "buses: %s", strings.Join(parts, "; "))
	for _, d := range b.Duck {
		fmt.Fprintf(w, "; %s ducked %g under %s", d.Bus, d.Amount, d.By)
	}
	for _, r := range b.Reverbs {
		fmt.Fprintf(w, "; %s reverb roomSize %g damping %g for room %q (RT60 %.2f s, reverb %.2f s)", r.Name, r.Fit.RoomSize, r.Fit.Damping, r.Fit.Room, r.Fit.RT60[1], r.Fit.Decay[1])
	}
	fmt.Fprintf(w, " -> %s\n", b.File)
	for _, n := range b.Notes {
		fmt.Fprintf(w, "buses: %s\n", n)
	}
}
