// Package mediaachieve is the engine of kiln icon -achievement: store presets for achievement and trophy icons, the manifest of achievements it reads, the unlocked, locked and hidden variants it draws around a framed item and the contact sheet of a set.
package mediaachieve

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Image formats an icon is written in.
const (
	FormatPNG = "png"
	FormatJPG = "jpg"
)

// Variants of one achievement's icon.
const (
	VariantUnlocked = "unlocked"
	VariantLocked   = "locked"
)

// Size is one output icon's width and height in pixels.
type Size struct{ W, H int }

func (s Size) String() string { return strconv.Itoa(s.W) + "x" + strconv.Itoa(s.H) }

// Edge is the side of the largest square the icon holds.
func (s Size) Edge() int { return min(s.W, s.H) }

// Preset is a store's sizes, formats and file naming for achievement icons.
type Preset struct {
	Name  string
	Sizes []Size
	// Formats are the formats the store accepts, the first the default.
	Formats []string
	// Unlocked and Locked name a variant's file, {id} standing for the achievement's id, without the extension.
	Unlocked, Locked string
	// Square requires square sizes.
	Square bool
	// MinEdge is the smallest side the store accepts, 0 for any.
	MinEdge int
	// SizeSuffix always appends _<W>x<H> to the names; otherwise only a run of more than one size does.
	SizeSuffix bool
}

// Platform preset names.
const (
	PresetSteam       = "steam"
	PresetXbox        = "xbox"
	PresetPlayStation = "playstation"
	PresetGeneric     = "generic"
)

// PresetNames lists the presets in the order the docs give them.
var PresetNames = []string{PresetSteam, PresetXbox, PresetPlayStation, PresetGeneric}

var presets = map[string]Preset{
	// Steamworks "Step by Step: Achievements": square 256x256 PNG (JPG accepted, as small as 64x64), one achieved and one unachieved icon, bulk-uploaded files named <API name>_ACHIEVED / _UNACHIEVED.
	PresetSteam: {Name: PresetSteam, Sizes: []Size{{256, 256}}, Formats: []string{FormatPNG, FormatJPG}, Unlocked: "{id}_ACHIEVED", Locked: "{id}_UNACHIEVED", Square: true, MinEdge: 64},
	// Partner Center and the xbox achievement-image command: one 1920x1080 PNG per achievement; the locked file is for the game's own UI.
	PresetXbox: {Name: PresetXbox, Sizes: []Size{{1920, 1080}}, Formats: []string{FormatPNG}, Unlocked: "{id}", Locked: "{id}_locked"},
	// Sony keeps trophy requirements in its partner portal; 240x240 PNG is the size of the TROPnnn.PNG icons in PS4 trophy packs.
	PresetPlayStation: {Name: PresetPlayStation, Sizes: []Size{{240, 240}}, Formats: []string{FormatPNG}, Unlocked: "{id}", Locked: "{id}_locked", Square: true},
	PresetGeneric:     {Name: PresetGeneric, Sizes: []Size{{256, 256}, {128, 128}, {64, 64}}, Formats: []string{FormatPNG, FormatJPG}, Unlocked: "{id}_unlocked", Locked: "{id}_locked", SizeSuffix: true},
}

// LookupPreset returns the preset named name.
func LookupPreset(name string) (Preset, error) {
	p, ok := presets[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Preset{}, fmt.Errorf("must be %s, got %q", strings.Join(PresetNames, ", "), name)
	}
	p.Sizes = slices.Clone(p.Sizes)
	return p, nil
}

// MaxEdge bounds an icon's sides.
const MaxEdge = 4096

// ParseSizes reads a comma-separated list of sizes, each N (square) or WxH.
func ParseSizes(s string) ([]Size, error) {
	var out []Size
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		ws, hs, wh := strings.Cut(strings.ToLower(part), "x")
		w, errW := strconv.Atoi(ws)
		h, errH := w, error(nil)
		if wh {
			h, errH = strconv.Atoi(hs)
		}
		if errW != nil || errH != nil || w < 16 || h < 16 || w > MaxEdge || h > MaxEdge {
			return nil, fmt.Errorf("size %q must be N or WxH with sides from 16 to %d", part, MaxEdge)
		}
		sz := Size{w, h}
		if slices.Contains(out, sz) {
			return nil, fmt.Errorf("size %s is listed twice", sz)
		}
		out = append(out, sz)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("lists no size")
	}
	return out, nil
}

// CheckSizes reports a size the preset's store refuses.
func (p Preset) CheckSizes(sizes []Size) error {
	for _, s := range sizes {
		if p.Square && s.W != s.H {
			return fmt.Errorf("%s icons are square, got %s", p.Name, s)
		}
		if s.W < p.MinEdge || s.H < p.MinEdge {
			return fmt.Errorf("%s icons are at least %dx%d, got %s", p.Name, p.MinEdge, p.MinEdge, s)
		}
	}
	return nil
}

// CheckFormat returns the format to write: the preset's default for "", else f when the store accepts it.
func (p Preset) CheckFormat(f string) (string, error) {
	f = strings.ToLower(strings.TrimSpace(f))
	switch f {
	case "":
		return p.Formats[0], nil
	case "jpeg":
		f = FormatJPG
	}
	if !slices.Contains(p.Formats, f) {
		return "", fmt.Errorf("%s accepts %s, got %q", p.Name, strings.Join(p.Formats, " or "), f)
	}
	return f, nil
}

// FileName is the file of an achievement's variant at size, given how many sizes the run writes.
func (p Preset) FileName(id, variant string, size Size, sizes int, format string) string {
	pattern := p.Unlocked
	if variant == VariantLocked {
		pattern = p.Locked
	}
	name := strings.ReplaceAll(pattern, "{id}", id)
	if p.SizeSuffix || sizes > 1 {
		name += "_" + size.String()
	}
	return name + "." + format
}

// Output is achievements.json, which kiln icon -achievement writes beside the icons it lists.
type Output struct {
	Platform     string        `json:"platform"`
	Format       string        `json:"format"`
	Locked       string        `json:"locked"`
	LockGlyph    bool          `json:"lockGlyph,omitempty"`
	Sizes        []string      `json:"sizes"`
	Achievements []OutputEntry `json:"achievements"`
	// Sheet is the contact sheet's path as -sheet gave it.
	Sheet  string `json:"sheet,omitempty"`
	GOARCH string `json:"goarch"`
}

// OutputEntry is one achievement's files.
type OutputEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Rarity string `json:"rarity"`
	Frame  string `json:"frame"`
	// Source is the manifest's model, scene or image path, empty for hidden art drawn as the placeholder.
	Source string       `json:"source,omitempty"`
	Files  []OutputFile `json:"files"`
}

// OutputFile is one written icon, File relative to the output directory.
type OutputFile struct {
	Variant string `json:"variant"`
	File    string `json:"file"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// Placeholder marks the hidden placeholder.
	Placeholder bool   `json:"placeholder,omitempty"`
	PixelHash   string `json:"pixelHash"`
}
