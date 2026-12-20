package cmdm

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/mergeart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/mergegame"
)

// MergesetCommand draws a merge game's item art in NSGo Game's mergegame terms and writes its chains and generators.
var MergesetCommand = &clikit.Command{
	Name:    "mergeset",
	Args:    "",
	Summary: "Draw the item art of a merge-2 game (as Merge Mansion and Travel Town play it) in NSGo Game's mergegame terms: per chain a ladder of tiers whose icons grow in size, detail and value, from built-in plant, coin, gem, potion and star themes; a generator per chain level that drops the chain's low tiers; and optional order-board and crate frames, in flat or pixel style, packed into a TexturePacker atlas sprite.LoadAtlas reads with frames named by tier ID; write the chains and generators YAML mergegame.Parse and mergegame.ParseGenerators read; and draw a sample board filled by tapping the generators",
	Define:  mergesetDefine,
}

type mergesetTier struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Value int    `json:"value"`
}

type mergesetChain struct {
	mergeart.Chain
	Items []mergesetTier `json:"items"`
}

type mergesetGenerator struct {
	Name     string   `json:"name"`
	Chain    string   `json:"chain"`
	Level    int      `json:"level"`
	Energy   int      `json:"energy"`
	Charges  int      `json:"charges"`
	Recharge string   `json:"recharge"`
	Outputs  []string `json:"outputs"`
}

type mergesetResult struct {
	clikit.Result
	Style          string              `json:"style,omitempty"`
	Size           int                 `json:"size,omitempty"`
	Image          string              `json:"image,omitempty"`
	Atlas          string              `json:"atlas,omitempty"`
	ChainsYAML     string              `json:"chainsYaml,omitempty"`
	GeneratorsYAML string              `json:"generatorsYaml,omitempty"`
	Width          int                 `json:"width,omitempty"`
	Height         int                 `json:"height,omitempty"`
	Frames         int                 `json:"frames"`
	Chains         []mergesetChain     `json:"chains"`
	Generators     []mergesetGenerator `json:"generators"`
	Extras         []string            `json:"extras"`
	Preview        string              `json:"preview,omitempty"`
}

func mergesetDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, name, chains, extras, style, preview string
		tiers, levels, energy, charges            int
		size, columns                             int
		recharge                                  time.Duration
		seed                                      uint64
		asJSON                                    bool
	)
	fs.StringVar(&out, "o", "mergeset", "`dir` to write the sheet <name>.png, its TexturePacker atlas <name>.json, the chains <name>.merge.yaml and the generators <name>.generators.yaml to")
	fs.StringVar(&name, "name", "mergeset", "base `name` of the files written to -o")
	fs.StringVar(&chains, "chains", "plant,coin,gem", "comma-separated `chains`, each id[=theme][:tiers]: a theme of "+strings.Join(mergeart.ThemeIDs(), ", ")+", or another id drawn in one with =theme, such as herb=plant:6")
	fs.IntVar(&tiers, "tiers", 5, fmt.Sprintf("`tiers` of a chain without :tiers, %d to %d", mergeart.MinTiers, mergeart.MaxTiers))
	fs.IntVar(&levels, "gen-levels", 2, fmt.Sprintf("`levels` of each chain's generator, a chain <chain>_gen whose levels merge up; 0 draws none, else %d to %d", mergeart.MinTiers, mergeart.MaxGeneratorLevels))
	fs.IntVar(&energy, "energy", 1, "`energy` a generator tap spends, 0 or more")
	fs.IntVar(&charges, "charges", 12, "`taps` a level-1 generator holds when full, at least 1; level k holds k times as many")
	fs.DurationVar(&recharge, "recharge", 2*time.Minute, "`time` a generator takes to regain a charge, a positive whole number of seconds")
	fs.StringVar(&extras, "extras", "", "comma-separated extra `frames` to draw: "+strings.Join(mergeart.Extras, ", ")+" (an order board's card and a crate over unopened cells)")
	fs.StringVar(&style, "style", string(mergeart.StyleFlat), "drawing `style`: flat (antialiased, shaded, glossy) or pixel (hard-edged pixel art on a grid a quarter of -size)")
	fs.IntVar(&size, "size", 64, "frame width and height in `pixels`, 16 to 256")
	fs.IntVar(&columns, "columns", 0, "frames a `row` of the sheet (default a square grid)")
	fs.Uint64Var(&seed, "seed", 1, "random `seed` of the preview board's generator taps; the same flags and seed write the same bytes")
	fs.StringVar(&preview, "preview", "", fmt.Sprintf("write a `PNG` of a sample board: each chain's level-1 generator tapped %d times with mergegame's Board.Tap", mergeart.PreviewTaps))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("mergeset takes no arguments; name the chains with -chains")
		}
		if !slices.Contains(mergeart.Styles, mergeart.Style(style)) {
			return clikit.Usagef("-style must be flat or pixel, got %q", style)
		}
		switch {
		case name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == "..":
			return clikit.Usagef("-name must be a plain file name, got %q", name)
		case tiers < mergeart.MinTiers || tiers > mergeart.MaxTiers:
			return clikit.Usagef("-tiers must be %d to %d, got %d; mergegame needs at least %d tiers in a chain", mergeart.MinTiers, mergeart.MaxTiers, tiers, mergeart.MinTiers)
		case levels != 0 && (levels < mergeart.MinTiers || levels > mergeart.MaxGeneratorLevels):
			return clikit.Usagef("-gen-levels must be 0 or %d to %d, got %d; a generator is a mergegame chain, which needs at least %d tiers", mergeart.MinTiers, mergeart.MaxGeneratorLevels, levels, mergeart.MinTiers)
		case energy < 0:
			return clikit.Usagef("-energy must be 0 or more, got %d", energy)
		case charges < 1:
			return clikit.Usagef("-charges must be at least 1, got %d", charges)
		case recharge <= 0 || recharge%time.Second != 0:
			return clikit.Usagef("-recharge must be a positive whole number of seconds, such as 2m, got %s", recharge)
		case size < 16 || size > 256:
			return clikit.Usagef("-size must be 16 to 256 pixels, got %d", size)
		case columns < 0:
			return clikit.Usagef("-columns must be 0 or more, got %d", columns)
		case preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png"):
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		case preview != "" && levels == 0:
			return clikit.Usagef("-preview taps the generators, which -gen-levels 0 leaves out")
		}
		cs, err := mergeart.ParseChains(chains, tiers)
		if err != nil {
			return clikit.Usagef("-chains: %v", err)
		}
		var ex []string
		if extras != "" {
			for e := range strings.SplitSeq(extras, ",") {
				e = strings.TrimSpace(e)
				if !slices.Contains(mergeart.Extras, e) {
					return clikit.Usagef("-extras takes %s, got %q", strings.Join(mergeart.Extras, ", "), e)
				}
				if slices.Contains(ex, e) {
					return clikit.Usagef("-extras lists %q twice", e)
				}
				ex = append(ex, e)
			}
		}

		set, err := mergeart.Build(mergeart.Options{Chains: cs, Style: mergeart.Style(style), Size: size, GeneratorLevels: levels, Extras: ex})
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		sheet, meta, err := set.Sheet(name+".png", columns)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		chainsData, err := mergegame.Encode(set.ChainsDocument())
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		gens, hasGens := set.GeneratorsDocument(mergeart.GeneratorOptions{Energy: energy, Charges: charges, Recharge: recharge})
		var gensData []byte
		if hasGens {
			if gensData, err = mergegame.EncodeGenerators(gens); err != nil {
				return clikit.Usagef("%v", err)
			}
		}

		doc := mergesetResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "mergeset", Diagnostics: []diag.Diagnostic{}},
			Chains: []mergesetChain{}, Generators: []mergesetGenerator{}, Extras: []string{},
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		doc.Image, doc.Atlas, doc.ChainsYAML = filepath.Join(out, name+".png"), filepath.Join(out, name+".json"), filepath.Join(out, name+".merge.yaml")
		if err := mediaexr.WritePNG(doc.Image, sheet); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.Atlas, meta); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.ChainsYAML, chainsData); err != nil {
			return err
		}
		if hasGens {
			doc.GeneratorsYAML = filepath.Join(out, name+".generators.yaml")
			if err := mediaexr.WriteFile(doc.GeneratorsYAML, gensData); err != nil {
				return err
			}
		}
		doc.Style, doc.Size, doc.Width, doc.Height, doc.Frames = style, size, sheet.Rect.Dx(), sheet.Rect.Dy(), len(set.Frames)
		for _, c := range cs {
			mc := mergesetChain{Chain: c}
			for _, f := range set.Frames {
				if f.Kind == mergeart.KindTier && f.Chain == c.ID {
					mc.Items = append(mc.Items, mergesetTier{Name: f.Name, Label: f.Label, Value: f.Value})
				}
			}
			doc.Chains = append(doc.Chains, mc)
		}
		level := map[string]int{}
		for _, f := range set.Frames {
			if f.Kind == mergeart.KindGenerator {
				level[f.Name] = f.Tier
			}
		}
		for _, g := range gens.Generators {
			mg := mergesetGenerator{Name: g.Item.Tier, Chain: g.Item.Chain, Level: level[g.Item.Tier], Energy: g.Energy, Charges: g.Charges, Recharge: g.Recharge.String()}
			for _, o := range g.Outputs {
				mg.Outputs = append(mg.Outputs, o.Item.Tier)
			}
			doc.Generators = append(doc.Generators, mg)
		}
		doc.Extras = append(doc.Extras, ex...)

		if preview != "" {
			b, err := mergeart.SampleBoard(set, gens, seed)
			if err != nil {
				return err
			}
			img, missing, err := mergeart.Preview(b, set)
			if err != nil {
				return clikit.Usagef("-preview: %v", err)
			}
			if len(missing) > 0 {
				return fmt.Errorf("-preview: no frame for %s", strings.Join(missing, ", "))
			}
			if dir := filepath.Dir(preview); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(preview, img); err != nil {
				return err
			}
			doc.Preview = preview
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { mergesetText(w, &doc) })
	}
}

func mergesetText(w io.Writer, doc *mergesetResult) {
	var cs []string
	tiers := 0
	for _, c := range doc.Chains {
		cs = append(cs, fmt.Sprintf("%s (%s) %d tiers", c.ID, c.Theme, c.Tiers))
		tiers += c.Tiers
	}
	fmt.Fprintf(w, "%d chains (%s), %s style, %d pixels: %d tiers, %d generators, %d extras, %d frames -> %s, %s\n",
		len(doc.Chains), strings.Join(cs, ", "), doc.Style, doc.Size, tiers, len(doc.Generators), len(doc.Extras), doc.Frames, doc.Image, doc.Atlas)
	fmt.Fprintf(w, "mergegame data: %s", doc.ChainsYAML)
	if doc.GeneratorsYAML != "" {
		fmt.Fprintf(w, ", %s", doc.GeneratorsYAML)
	}
	fmt.Fprintln(w)
	if doc.Preview != "" {
		fmt.Fprintf(w, "preview: %s\n", doc.Preview)
	}
}
