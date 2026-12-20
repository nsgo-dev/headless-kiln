package mediastoreshots

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaappicon"
	"go.yaml.in/yaml/v3"
)

// Defaults of a captions file.
const (
	DefaultBackground = "#1d2638,#0b0e14"
	DefaultColor      = "#ffffff"
	DefaultSubColor   = "#c9d1e0"
)

// captionsFile is the YAML a captions file holds: defaults for every shot, then one entry per frame in order.
type captionsFile struct {
	Background    string        `yaml:"background"`
	Device        *bool         `yaml:"device"`
	Color         string        `yaml:"color"`
	SubtitleColor string        `yaml:"subtitleColor"`
	Shots         []captionShot `yaml:"shots"`
}

type captionShot struct {
	ID            string `yaml:"id"`
	Caption       string `yaml:"caption"`
	Subtitle      string `yaml:"subtitle"`
	Background    string `yaml:"background"`
	Device        *bool  `yaml:"device"`
	Color         string `yaml:"color"`
	SubtitleColor string `yaml:"subtitleColor"`
}

// Shot is how one frame is laid out: its caption and subtitle, the background behind it, the text colours and whether a device bezel frames it.
type Shot struct {
	// ID names the shot in the manifest and keys its strings in a -strings table as <id>.caption and <id>.subtitle.
	ID                string
	Caption, Subtitle string
	// BackgroundSpec is the background as written, and Background its parsed form.
	BackgroundSpec  string
	Background      mediaappicon.Background
	Color, SubColor color.RGBA
	Device          bool
}

// shotID is what a shot id may be: it keys a string table.
var shotID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// DefaultShots lays n frames out without captions: the default background, with a device bezel.
func DefaultShots(n int) ([]Shot, error) {
	return parseShots(captionsFile{Shots: make([]captionShot, n)}, "")
}

// ParseCaptions reads a captions file; a relative background image path is read from dir, the file's directory.
func ParseCaptions(data []byte, dir string) ([]Shot, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f captionsFile
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the captions file is empty")
		}
		return nil, err
	}
	if len(f.Shots) == 0 {
		return nil, errors.New("the captions file lists no shots")
	}
	return parseShots(f, dir)
}

func parseShots(f captionsFile, dir string) ([]Shot, error) {
	pick := func(v, def string) string {
		if strings.TrimSpace(v) != "" {
			return v
		}
		return def
	}
	device := true
	if f.Device != nil {
		device = *f.Device
	}
	seen := map[string]bool{}
	out := make([]Shot, 0, len(f.Shots))
	for i, s := range f.Shots {
		sh := Shot{ID: strings.TrimSpace(s.ID), Caption: strings.TrimSpace(s.Caption), Subtitle: strings.TrimSpace(s.Subtitle), Device: device}
		if sh.ID == "" {
			sh.ID = fmt.Sprintf("shot%d", i+1)
		}
		if !shotID.MatchString(sh.ID) {
			return nil, fmt.Errorf("shot %d: id %q must be letters, digits, '.', '_' and '-'", i+1, sh.ID)
		}
		if seen[sh.ID] {
			return nil, fmt.Errorf("shot %d: id %q is used twice", i+1, sh.ID)
		}
		seen[sh.ID] = true
		if s.Device != nil {
			sh.Device = *s.Device
		}
		sh.BackgroundSpec = pick(s.Background, pick(f.Background, DefaultBackground))
		bgPath := sh.BackgroundSpec
		if !strings.HasPrefix(strings.TrimSpace(bgPath), "#") && dir != "" && !filepath.IsAbs(bgPath) {
			bgPath = filepath.Join(dir, bgPath)
		}
		bg, err := mediaappicon.ParseBackground(bgPath)
		if err != nil {
			return nil, fmt.Errorf("shot %s: background: %w", sh.ID, err)
		}
		if bg.Kind == mediaappicon.None {
			return nil, fmt.Errorf("shot %s: background: store screenshots are opaque: use a colour, a gradient or an image", sh.ID)
		}
		sh.Background = bg
		var cerr error
		if sh.Color, cerr = parseColor(pick(s.Color, pick(f.Color, DefaultColor))); cerr != nil {
			return nil, fmt.Errorf("shot %s: color: %w", sh.ID, cerr)
		}
		if sh.SubColor, cerr = parseColor(pick(s.SubtitleColor, pick(f.SubtitleColor, DefaultSubColor))); cerr != nil {
			return nil, fmt.Errorf("shot %s: subtitleColor: %w", sh.ID, cerr)
		}
		out = append(out, sh)
	}
	return out, nil
}

// parseColor reads a #rrggbb colour as ParseBackground does.
func parseColor(s string) (color.RGBA, error) {
	if !strings.HasPrefix(strings.TrimSpace(s), "#") || strings.Contains(s, ",") {
		return color.RGBA{}, fmt.Errorf("%q is not a #rrggbb colour", s)
	}
	bg, err := mediaappicon.ParseBackground(s)
	if err != nil {
		return color.RGBA{}, err
	}
	return bg.Top, nil
}

// StringKeys are the string table keys of a shot's caption and subtitle.
func StringKeys(id string) (caption, subtitle string) { return id + ".caption", id + ".subtitle" }
