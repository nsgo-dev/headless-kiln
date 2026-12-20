package mediaengine

import (
	"bytes"
	"errors"
	"fmt"
	"math"

	"go.yaml.in/yaml/v3"
)

// ManifestVersion is the version of the manifest kiln enginesound writes.
const ManifestVersion = 1

// Load names of the manifest.
const (
	LoadOn  = "on"
	LoadOff = "off"
)

// CurveEqualPower is the crossfade curve the manifest recommends: neighbours' gains are cos and sin of the fade position times pi/2, so their summed power stays constant.
const CurveEqualPower = "equal-power"

// Manifest describes a loop set: the engine, every loop and the RPM ranges a game crossfades neighbouring loops over. NSGo Game has no RPM-layered sound or blend container format, so this is Kiln's own: https://github.com/nsgo-dev/nsgo-game/issues/4143
type Manifest struct {
	Version    int            `yaml:"version" json:"version"`
	Engine     ManifestEngine `yaml:"engine" json:"engine"`
	SampleRate int            `yaml:"sampleRate" json:"sampleRate"`
	Curve      string         `yaml:"curve" json:"curve"`
	Loops      []ManifestLoop `yaml:"loops" json:"loops"`
	Crossfades []ManifestFade `yaml:"crossfades" json:"crossfades"`
}

// ManifestEngine is the engine the set was built from.
type ManifestEngine struct {
	Preset    string  `yaml:"preset" json:"preset"`
	Electric  bool    `yaml:"electric,omitempty" json:"electric,omitempty"`
	Cylinders int     `yaml:"cylinders" json:"cylinders"`
	Strokes   int     `yaml:"strokes" json:"strokes"`
	IdleRPM   float64 `yaml:"idleRpm" json:"idleRpm"`
	MaxRPM    float64 `yaml:"maxRpm" json:"maxRpm"`
	Seed      uint64  `yaml:"seed" json:"seed"`
}

// ManifestLoop is one loop: its file, the RPM it was built at and the RPM range it plays over, with the playback rates at that range's ends.
type ManifestLoop struct {
	File     string  `yaml:"file" json:"file"`
	Load     string  `yaml:"load" json:"load"`
	StepRPM  int     `yaml:"stepRpm" json:"stepRpm"`
	RPM      float64 `yaml:"rpm" json:"rpm"`
	Frames   int     `yaml:"frames" json:"frames"`
	Seconds  float64 `yaml:"seconds" json:"seconds"`
	Cycles   int     `yaml:"cycles" json:"cycles"`
	Firings  int     `yaml:"firings" json:"firings"`
	FiringHz float64 `yaml:"firingHz" json:"firingHz"`
	MinRPM   float64 `yaml:"minRpm" json:"minRpm"`
	MaxRPM   float64 `yaml:"maxRpm" json:"maxRpm"`
	MinRate  float64 `yaml:"minRate" json:"minRate"`
	MaxRate  float64 `yaml:"maxRate" json:"maxRate"`
}

// ManifestFade is the RPM range over which From fades out and To fades in.
type ManifestFade struct {
	Load     string  `yaml:"load" json:"load"`
	From     string  `yaml:"from" json:"from"`
	To       string  `yaml:"to" json:"to"`
	StartRPM float64 `yaml:"startRpm" json:"startRpm"`
	EndRPM   float64 `yaml:"endRpm" json:"endRpm"`
}

// LoopFile names a loop's WAV: <name>-<load>-<step rpm>.wav, the rpm zero-padded to five digits so the files sort by RPM.
func LoopFile(name string, l Loop) string {
	return fmt.Sprintf("%s-%s-%05d.wav", name, loadName(l.OnLoad), l.StepRPM)
}

func loadName(on bool) string {
	if on {
		return LoadOn
	}
	return LoadOff
}

// BuildManifest describes loops, as Synthesize returned them for o, whose files LoopFile named after name. Neighbours of one load crossfade over the middle o.Crossfade of their pitch interval, centred on its geometric mean; the lowest loop plays down to IdleRPM and the highest up to MaxRPM.
func BuildManifest(o Options, name string, loops []Loop) Manifest {
	e := o.Engine
	m := Manifest{
		Version:    ManifestVersion,
		Engine:     ManifestEngine{Preset: e.Name, Electric: e.Electric, Cylinders: e.Cylinders, Strokes: e.Strokes, IdleRPM: e.IdleRPM, MaxRPM: e.MaxRPM, Seed: o.Seed},
		SampleRate: o.Rate,
		Curve:      CurveEqualPower,
		Loops:      []ManifestLoop{},
		Crossfades: []ManifestFade{},
	}
	for start := 0; start < len(loops); {
		end := start
		for end < len(loops) && loops[end].OnLoad == loops[start].OnLoad {
			end++
		}
		group := loops[start:end]
		lo, hi := make([]float64, len(group)), make([]float64, len(group))
		lo[0], hi[len(group)-1] = e.IdleRPM, e.MaxRPM
		for i := 0; i+1 < len(group); i++ {
			q := group[i+1].RPM / group[i].RPM
			s := group[i].RPM * math.Pow(q, (1-o.Crossfade)/2)
			t := group[i].RPM * math.Pow(q, (1+o.Crossfade)/2)
			hi[i], lo[i+1] = t, s
			m.Crossfades = append(m.Crossfades, ManifestFade{Load: loadName(group[i].OnLoad), From: LoopFile(name, group[i]), To: LoopFile(name, group[i+1]), StartRPM: round(s, 1), EndRPM: round(t, 1)})
		}
		for i, l := range group {
			m.Loops = append(m.Loops, ManifestLoop{
				File: LoopFile(name, l), Load: loadName(l.OnLoad), StepRPM: l.StepRPM, RPM: round(l.RPM, 3),
				Frames: l.Frames(), Seconds: round(float64(l.Frames())/float64(o.Rate), 6), Cycles: l.Cycles, Firings: l.Firings, FiringHz: round(l.FiringHz, 4),
				MinRPM: round(lo[i], 1), MaxRPM: round(hi[i], 1), MinRate: round(lo[i]/l.RPM, 4), MaxRate: round(hi[i]/l.RPM, 4),
			})
		}
		start = end
	}
	return m
}

func round(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

// Encode writes m as YAML.
func (m Manifest) Encode() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("# Engine loop set written by kiln enginesound. Play each loop at rate rpm/<rpm> between minRpm and maxRpm and crossfade neighbours over each crossfade's startRpm..endRpm with an equal-power curve; blend the on and off loads of one rpm by throttle.\n")
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// DecodeManifest reads a manifest strictly: unknown keys and other versions are errors.
func DecodeManifest(data []byte) (Manifest, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, err
	}
	if m.Version != ManifestVersion {
		return Manifest{}, fmt.Errorf("engine manifest version %d, want %d", m.Version, ManifestVersion)
	}
	if len(m.Loops) == 0 {
		return Manifest{}, errors.New("engine manifest lists no loops")
	}
	if m.Crossfades == nil {
		m.Crossfades = []ManifestFade{}
	}
	return m, nil
}
