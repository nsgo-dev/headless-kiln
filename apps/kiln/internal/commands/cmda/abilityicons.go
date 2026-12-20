package cmda

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/abilityart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/ability"
	"github.com/nsgo-dev/nsgo-game/pkg/stats"
)

// AbilityiconsCommand draws ability and status-effect icons with their states and writes them as an NSGo Game ability set and stats effects.
var AbilityiconsCommand = &clikit.Command{
	Name:    "abilityicons",
	Args:    "<spec.yaml>",
	Summary: "Draw a game's ability and status-effect icons from a YAML spec, as action bars and buff rows show them: each ability's glyph (sword, shield, flame, frost, bolt, heal, poison, haste, slow, stun or shield-break) in its element's colours in a round, square or hex frame, with a cooldown sweep, a gray disabled state and a blue not-enough-resource tint, and each status with a buff or debuff border that doubles as its duration ring and a stack-count badge, packed into a TexturePacker atlas sprite.LoadAtlas reads with frames named by ability ID; and write the abilities as an NSGo Game ability set ability.Parse reads and the statuses as stats effects stats.Parse reads",
	Define:  abilityiconsDefine,
}

type abilityiconsAbility struct {
	ID      string   `json:"id"`
	Name    string   `json:"name,omitempty"`
	Element string   `json:"element"`
	Glyph   string   `json:"glyph"`
	Frames  []string `json:"frames"`
}

type abilityiconsStatus struct {
	ID        string  `json:"id"`
	Name      string  `json:"name,omitempty"`
	Kind      string  `json:"kind"`
	Element   string  `json:"element"`
	Glyph     string  `json:"glyph"`
	Steps     int     `json:"steps"`
	MaxStacks int     `json:"maxStacks"`
	Stacks    int     `json:"stacks"`
	Remaining float64 `json:"remaining"`
	Tag       string  `json:"tag"`
	Frame     string  `json:"frame"`
}

type abilityiconsResult struct {
	clikit.Result
	Spec          string                `json:"spec"`
	Size          int                   `json:"size,omitempty"`
	Frame         string                `json:"frame,omitempty"`
	Image         string                `json:"image,omitempty"`
	Atlas         string                `json:"atlas,omitempty"`
	AbilitiesYAML string                `json:"abilitiesYaml,omitempty"`
	StatsYAML     string                `json:"statsYaml,omitempty"`
	IconsDir      string                `json:"iconsDir,omitempty"`
	Width         int                   `json:"width,omitempty"`
	Height        int                   `json:"height,omitempty"`
	Frames        int                   `json:"frames"`
	Abilities     []abilityiconsAbility `json:"abilities"`
	Statuses      []abilityiconsStatus  `json:"statuses"`
}

func abilityiconsDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, name, frame        string
		size, columns, stepRate int
		cooldown                float64
		icons, asJSON           bool
	)
	fs.StringVar(&out, "o", "abilityicons", "`dir` to write the sheet <name>.png, its TexturePacker atlas <name>.json, the ability set <name>.abilities.yaml and the status effects <name>.stats.yaml to")
	fs.StringVar(&name, "name", "abilityicons", "base `name` of the files written to -o")
	fs.IntVar(&size, "size", 64, "icon width and height in `pixels`: 32, 48, 64 or 128")
	fs.StringVar(&frame, "frame", abilityart.FrameSquare, "icon frame `shape`: round, square (with rounded corners) or hex")
	fs.Float64Var(&cooldown, "cooldown", 0.6, "`fraction` of its cooldown an ability's cooldown frame shows left, above 0 and below 1")
	fs.IntVar(&stepRate, "step-rate", 60, "fixed `steps` a second a status's duration is written in, as its stats effect's steps")
	fs.IntVar(&columns, "columns", 0, "frames a `row` of the sheet (default one row per ability, the statuses after)")
	fs.BoolVar(&icons, "icons", false, "also write each frame as <name>/<frame>.png in -o")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("abilityicons takes one spec file, got %d arguments", len(args))
		}
		switch {
		case name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == "..":
			return clikit.Usagef("-name must be a plain file name, got %q", name)
		case !slices.Contains(abilityart.Sizes, size):
			return clikit.Usagef("-size must be 32, 48, 64 or 128, got %d", size)
		case !slices.Contains(abilityart.Frames, frame):
			return clikit.Usagef("-frame must be round, square or hex, got %q", frame)
		case !(cooldown > 0 && cooldown < 1):
			return clikit.Usagef("-cooldown must be above 0 and below 1, got %v", cooldown)
		case stepRate < 1 || stepRate > 1000:
			return clikit.Usagef("-step-rate must be 1 to 1000, got %d", stepRate)
		case columns < 0:
			return clikit.Usagef("-columns must be 0 or more, got %d", columns)
		}
		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		spec, err := abilityart.ParseSpec(data)
		if err != nil {
			return clikit.Usagef("%s: %v", args[0], err)
		}
		set, err := abilityart.Build(spec, abilityart.Options{Size: size, Frame: frame, Cooldown: cooldown, StepRate: stepRate})
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		sheet, meta, err := set.Sheet(name+".png", columns)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		var abilitiesData, statsData []byte
		if len(spec.Abilities) > 0 {
			if abilitiesData, err = ability.Encode(set.AbilitySet()); err != nil {
				return err
			}
			if _, err := ability.Parse(abilitiesData); err != nil {
				return fmt.Errorf("the ability set does not parse back: %w", err)
			}
		}
		sf, hasStats := set.StatsFile()
		if hasStats {
			if statsData, err = stats.Encode(sf); err != nil {
				return err
			}
			if _, err := stats.Parse(statsData); err != nil {
				return fmt.Errorf("the status effects do not parse back: %w", err)
			}
		}

		doc := abilityiconsResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "abilityicons", Diagnostics: []diag.Diagnostic{}},
			Spec:   args[0], Size: size, Frame: frame, Frames: len(set.Frames),
			Abilities: []abilityiconsAbility{}, Statuses: []abilityiconsStatus{},
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		doc.Image, doc.Atlas = filepath.Join(out, name+".png"), filepath.Join(out, name+".json")
		if err := mediaexr.WritePNG(doc.Image, sheet); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.Atlas, meta); err != nil {
			return err
		}
		if abilitiesData != nil {
			doc.AbilitiesYAML = filepath.Join(out, name+".abilities.yaml")
			if err := mediaexr.WriteFile(doc.AbilitiesYAML, abilitiesData); err != nil {
				return err
			}
		}
		if hasStats {
			doc.StatsYAML = filepath.Join(out, name+".stats.yaml")
			if err := mediaexr.WriteFile(doc.StatsYAML, statsData); err != nil {
				return err
			}
		}
		if icons {
			doc.IconsDir = filepath.Join(out, name)
			if err := os.MkdirAll(doc.IconsDir, 0o755); err != nil {
				return err
			}
			for _, f := range set.Frames {
				if err := mediaexr.WritePNG(filepath.Join(doc.IconsDir, f.Name+".png"), f.Image); err != nil {
					return err
				}
			}
		}
		doc.Width, doc.Height = sheet.Rect.Dx(), sheet.Rect.Dy()
		for i := range spec.Abilities {
			ab := &spec.Abilities[i]
			r := abilityiconsAbility{ID: ab.ID, Name: ab.Name, Element: ab.Element, Glyph: ab.Glyph}
			for _, st := range abilityart.AbilityStates(ab) {
				r.Frames = append(r.Frames, abilityart.FrameName(ab.ID, st))
			}
			doc.Abilities = append(doc.Abilities, r)
		}
		for i := range spec.Statuses {
			st := &spec.Statuses[i]
			doc.Statuses = append(doc.Statuses, abilityiconsStatus{
				ID: st.ID, Name: st.Name, Kind: st.Kind, Element: st.Element, Glyph: st.Glyph,
				Steps: abilityart.Steps(st.Duration, stepRate), MaxStacks: st.MaxStacks, Stacks: st.Stacks, Remaining: *st.Remaining,
				Tag: abilityart.StatusTag(st), Frame: abilityart.FrameName(st.ID, st.Kind),
			})
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { abilityiconsText(w, &doc) })
	}
}

func abilityiconsText(w io.Writer, doc *abilityiconsResult) {
	fmt.Fprintf(w, "%d abilities, %d statuses, %s frame, %d pixels: %d frames -> %s, %s\n", len(doc.Abilities), len(doc.Statuses), doc.Frame, doc.Size, doc.Frames, doc.Image, doc.Atlas)
	var files []string
	for _, f := range []string{doc.AbilitiesYAML, doc.StatsYAML} {
		if f != "" {
			files = append(files, f)
		}
	}
	if len(files) > 0 {
		fmt.Fprintf(w, "NSGo Game data: %s\n", strings.Join(files, ", "))
	}
	if doc.IconsDir != "" {
		fmt.Fprintf(w, "icons: %s\n", doc.IconsDir)
	}
}
