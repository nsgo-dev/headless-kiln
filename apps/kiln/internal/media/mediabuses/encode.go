package mediabuses

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"go.yaml.in/yaml/v3"
)

// Header heads the written file: NSGo Game reads buses, their volumes and effects, and ducking only from game.yaml's audio section, which File.ConfigureMixer applies.
const Header = "# The audio section of an NSGo Game game.yaml, written by kiln audiopack -buses: put it in game.yaml in place of its audio section.\n"

// fragment is the file -buses writes: game.yaml's audio section and nothing else.
type fragment struct {
	Audio *project.Audio `yaml:"audio"`
}

// Encode writes a as the audio section of a game.yaml, in 2-space YAML with the fields in NSGo Game's order.
func Encode(a *project.Audio) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(Header)
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(fragment{Audio: a}); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// checkProject is the least game.yaml NSGo Game's parser accepts, which Check puts the audio section under.
const checkProject = "version: 2\nname: kiln audiopack\nid: dev.nsgo.kiln.audiopack\nappVersion: '1'\nwindow: {width: 1, height: 1}\n"

// Check parses data, an audio section as Encode writes it, as NSGo Game parses game.yaml: strictly, refusing unknown keys and values out of range. It returns the project file holding the section.
func Check(data []byte) (*project.File, error) {
	var top map[string]yaml.Node
	if err := yaml.Unmarshal(data, &top); err != nil {
		return nil, err
	}
	for k := range top {
		if k != "audio" {
			return nil, fmt.Errorf("key %q is not part of game.yaml's audio section", k)
		}
	}
	if _, ok := top["audio"]; !ok {
		return nil, errors.New("no audio section")
	}
	return project.Parse(append([]byte(checkProject), data...))
}
