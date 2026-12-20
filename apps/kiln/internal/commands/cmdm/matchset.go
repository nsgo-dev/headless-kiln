package cmdm

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/match3art"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/match3"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// MatchsetCommand draws a match-3 game's tile art in NSGo Game's match3 terms and play-tests its levels.
var MatchsetCommand = &clikit.Command{
	Name:    "matchset",
	Args:    "",
	Summary: "Draw the tile art of a match-3 game in NSGo Game's match3 terms, as Candy Crush-style art packs and Match-3 Kit generators do: a piece per colour with its own silhouette, line, area and colour-bomb specials, bring-down items, jelly, ice, chain and crate blockers at each hit-point stage, pop and hint animations, in flat or pixel style, packed into a TexturePacker atlas sprite.LoadAtlas reads with frames named as level layouts name the pieces; check the colours stay apart under protanopia, deuteranopia and tritanopia with NSGo Game's a11y simulation; play-test a level with match3.Simulate for its win rate and moves left against difficulty bounds; and draw a sample board, with JUnit or SARIF reports for CI",
	Define:  matchsetDefine,
}

type matchsetPiece struct {
	Name  string       `json:"name"`
	Piece match3.Piece `json:"piece"`
}

type matchsetBlocker struct {
	Name     string             `json:"name"`
	Kind     match3.BlockerKind `json:"kind"`
	HP       int                `json:"hp"`
	Underlay bool               `json:"underlay"`
}

type matchsetAnimation struct {
	match3art.Animation
	Frames   int `json:"frames"`
	Duration int `json:"durationMs"`
}

type matchsetVision struct {
	Threshold  float64                  `json:"threshold"`
	Closest    []match3art.VisionReport `json:"closest"`
	Confusable []match3art.Confusion    `json:"confusable"`
}

type matchsetLevel struct {
	File string `json:"file"`
	*match3art.PlayReport
	MinWin float64 `json:"minWin"`
	MaxWin float64 `json:"maxWin"`
}

type matchsetResult struct {
	clikit.Result
	Style      string              `json:"style,omitempty"`
	Size       int                 `json:"size,omitempty"`
	Colors     []match3art.Color   `json:"colors"`
	Image      string              `json:"image,omitempty"`
	Atlas      string              `json:"atlas,omitempty"`
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	Frames     int                 `json:"frames"`
	Pieces     []matchsetPiece     `json:"pieces"`
	Blockers   []matchsetBlocker   `json:"blockers"`
	Animations []matchsetAnimation `json:"animations"`
	Vision     *matchsetVision     `json:"vision,omitempty"`
	Level      *matchsetLevel      `json:"level,omitempty"`
	Preview    string              `json:"preview,omitempty"`
	NoFrame    []string            `json:"noFrame,omitempty"`
}

func matchsetDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, palette, style, levelPath, policy, preview string
		colors, size, hp, popFrames, hintFrames         int
		popMS, hintMS, columns, trials                  int
		threshold, minWin, maxWin                       float64
		seed                                            uint64
		asJSON                                          bool
	)
	fs.StringVar(&out, "o", "matchset", "`dir` to write the sheet matchset.png and its TexturePacker atlas matchset.json to")
	fs.IntVar(&colors, "colors", 6, fmt.Sprintf("piece colours, 3 to %d, taken in order from %s, each with its own silhouette (default the level's)", match3art.MaxColors, strings.Join(match3art.ColorNames(), ", ")))
	fs.StringVar(&palette, "palette", "", "comma-separated `colours` #rrggbb or name=#rrggbb in place of the built-in ones, one per colour, each keeping its colour's silhouette")
	fs.StringVar(&style, "style", string(match3art.StyleFlat), "drawing `style`: flat (antialiased, shaded, glossy) or pixel (hard-edged pixel art on a grid a quarter of -size)")
	fs.IntVar(&size, "size", 64, "frame width and height in `pixels`, 16 to 256")
	fs.IntVar(&hp, "hp", match3art.DefaultStages, fmt.Sprintf("hit-point `stages` drawn of each blocker kind, 1 to %d, more where the level's blockers start higher", match3art.MaxStages))
	fs.IntVar(&popFrames, "pop-frames", 6, "`frames` of each piece's pop (clear) animation, which plays once; 0 draws none")
	fs.IntVar(&hintFrames, "hint-frames", 8, "`frames` of each piece's hint (selected) pulse, which loops; 0 draws none")
	fs.IntVar(&popMS, "pop-ms", 40, "`milliseconds` each pop frame shows")
	fs.IntVar(&hintMS, "hint-ms", 70, "`milliseconds` each hint frame shows")
	fs.IntVar(&columns, "columns", 0, "frames a `row` of the sheet (default a square grid)")
	fs.Float64Var(&threshold, "threshold", 40, "smallest a11y.ColorDistance (sRGB, 0 to 441) two colours may have after a11y.Simulate under normal vision, protanopia, deuteranopia or tritanopia; closer pairs are matchset-colors-confusable")
	fs.StringVar(&levelPath, "level", "", "match3 level YAML `file` to draw the colours of, play-test and preview")
	fs.IntVar(&trials, "trials", 100, "with -level, playthroughs to simulate")
	fs.StringVar(&policy, "policy", "goal", "with -level, how the simulated player picks a swap: "+strings.Join(match3art.PolicyNames(), ", ")+" (match3's PolicyGoalFirst, PolicyBestScore and PolicyRandom)")
	fs.Float64Var(&minWin, "min-win", 0.2, "with -level, the lowest win `rate` (0 to 1) before matchset-level-too-hard")
	fs.Float64Var(&maxWin, "max-win", 0.95, "with -level, the highest win `rate` (0 to 1) before matchset-level-too-easy")
	fs.Uint64Var(&seed, "seed", 1, "random `seed` of the play-test and the preview board's fill; the same flags and seed write the same bytes")
	fs.StringVar(&preview, "preview", "", "write a `PNG` of a board drawn with the set, the level's or a sample 8x8 one, with the hint's two pieces mid-pulse")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) > 0 {
			return clikit.Usagef("matchset takes no arguments; name a level with -level")
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if !slices.Contains(match3art.Styles, match3art.Style(style)) {
			return clikit.Usagef("-style must be flat or pixel, got %q", style)
		}
		switch {
		case size < 16 || size > 256:
			return clikit.Usagef("-size must be 16 to 256 pixels, got %d", size)
		case hp < 1 || hp > match3art.MaxStages:
			return clikit.Usagef("-hp must be 1 to %d, got %d", match3art.MaxStages, hp)
		case popFrames == 1 || popFrames < 0 || popFrames > 32 || hintFrames == 1 || hintFrames < 0 || hintFrames > 32:
			return clikit.Usagef("-pop-frames and -hint-frames must be 0 or 2 to 32, got %d and %d", popFrames, hintFrames)
		case popMS < 1 || hintMS < 1:
			return clikit.Usagef("-pop-ms and -hint-ms must be at least 1")
		case columns < 0:
			return clikit.Usagef("-columns must be 0 or more, got %d", columns)
		case !(threshold >= 0 && threshold <= 442):
			return clikit.Usagef("-threshold must be 0 to 442, got %g", threshold)
		case preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png"):
			return clikit.Usagef("-preview must end in .png, got %q", preview)
		}
		if levelPath == "" {
			for _, f := range []string{"trials", "policy", "min-win", "max-win"} {
				if set[f] {
					return clikit.Usagef("-%s applies to -level only", f)
				}
			}
		} else {
			if set["colors"] {
				return clikit.Usagef("-colors comes from the level's colors with -level")
			}
			if _, ok := match3art.Policies[policy]; !ok {
				return clikit.Usagef("-policy must be one of %s, got %q", strings.Join(match3art.PolicyNames(), ", "), policy)
			}
			if trials < 1 || trials > 100000 {
				return clikit.Usagef("-trials must be 1 to 100000, got %d", trials)
			}
			if !(minWin >= 0 && maxWin <= 1 && minWin <= maxWin) {
				return clikit.Usagef("-min-win and -max-win must be rates from 0 to 1 with -min-win at most -max-win, got %g and %g", minWin, maxWin)
			}
		}

		doc := matchsetResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "matchset", Diagnostics: []diag.Diagnostic{}},
			Colors: []match3art.Color{}, Pieces: []matchsetPiece{}, Blockers: []matchsetBlocker{}, Animations: []matchsetAnimation{},
		}
		var (
			level    *match3.Level
			data     []byte
			palColor []match3art.Color
			err      error
		)
		if levelPath != "" {
			if data, err = os.ReadFile(levelPath); err != nil {
				return err
			}
			l, err := match3.ParseLevelWith(data, levelPath)
			if err != nil {
				d, ok := diag.FromLoadErr(err, diag.StageParse)
				if !ok {
					d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, Message: err.Error()}
				}
				d.File = levelPath
				doc.Diagnostics = append(doc.Diagnostics, d)
				return finishMatchset(a, report, asJSON, &doc, levelPath)
			}
			level = &l
			if palColor, err = match3art.NamedColors(l.Colors); err != nil {
				return clikit.Usagef("-level %s: %v; NSGo Game's match3 sets no upper bound, but each colour needs a silhouette of its own", levelPath, err)
			}
		} else if palColor, err = match3art.DefaultColors(colors); err != nil {
			return clikit.Usagef("-colors: %v", err)
		}
		if palette != "" {
			entries, err := colora11y.ParsePalette(palette)
			if err != nil {
				return clikit.Usagef("-palette: %v", err)
			}
			if level != nil {
				for i, e := range entries {
					if e.Name != "" && i < len(level.Colors) && e.Name != level.Colors[i] {
						return clikit.Usagef("-palette entry %d is named %q, but the level's colour %d is %q; name it so or leave the name out", i+1, e.Name, i+1, level.Colors[i])
					}
				}
			}
			if palColor, err = match3art.WithPalette(palColor, entries); err != nil {
				return clikit.Usagef("-palette: %v", err)
			}
		}
		doc.Colors = palColor

		stages := map[match3.BlockerKind]int{}
		for _, k := range match3art.BlockerKinds {
			stages[k] = hp
		}
		if level != nil {
			for _, b := range level.Blockers {
				stages[b.Kind] = min(max(stages[b.Kind], b.HP), match3art.MaxStages)
			}
		}
		art, err := match3art.Build(match3art.Options{
			Colors: palColor, Style: match3art.Style(style), Size: size, Stages: stages,
			PopFrames: popFrames, HintFrames: hintFrames, PopMS: popMS, HintMS: hintMS,
		})
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		sheet, meta, err := art.Sheet("matchset.png", columns)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		doc.Image, doc.Atlas = filepath.Join(out, "matchset.png"), filepath.Join(out, "matchset.json")
		if err := mediaexr.WritePNG(doc.Image, sheet); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.Atlas, meta); err != nil {
			return err
		}
		doc.Style, doc.Size, doc.Width, doc.Height, doc.Frames = style, size, sheet.Rect.Dx(), sheet.Rect.Dy(), len(art.Frames)
		for _, f := range art.Frames {
			switch {
			case f.Animation != "":
			case f.Piece != nil:
				doc.Pieces = append(doc.Pieces, matchsetPiece{Name: f.Name, Piece: *f.Piece})
			default:
				doc.Blockers = append(doc.Blockers, matchsetBlocker{Name: f.Name, Kind: f.Blocker, HP: f.HP, Underlay: match3art.Underlay(f.Blocker)})
			}
		}
		for _, an := range art.Animations {
			doc.Animations = append(doc.Animations, matchsetAnimation{Animation: an, Frames: an.To - an.From + 1, Duration: art.Frames[an.From].Duration})
		}

		closest, confused := match3art.Distinguish(palColor, threshold)
		doc.Vision = &matchsetVision{Threshold: threshold, Closest: closest, Confusable: confused}
		if confused == nil {
			doc.Vision.Confusable = []match3art.Confusion{}
		}
		for _, c := range confused {
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeMatchsetColorsConfusable, Stage: diag.StageInspect}
			d.Message = fmt.Sprintf("colours %q and %q are %g apart under %s, below -threshold %g", c.A, c.B, c.Distance, c.Vision, threshold)
			if c.ShapesDiffer {
				d.Message += fmt.Sprintf("; their silhouettes (%s and %s) still tell them apart", c.ShapeA, c.ShapeB)
			}
			d.Fix = "move one colour's lightness or hue away from the other with -palette, such as a lighter or bluer one"
			if level != nil {
				d.File, d.Field = levelPath, fmt.Sprintf("colors[%d]", c.BID-1)
				d.Locate(data)
			}
			doc.Diagnostics = append(doc.Diagnostics, d)
		}

		if level != nil {
			rep, err := match3art.Playtest(*level, match3art.PlayOptions{Trials: trials, Seed: seed, Policy: policy})
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			doc.Level = &matchsetLevel{File: levelPath, PlayReport: rep, MinWin: minWin, MaxWin: maxWin}
			doc.Diagnostics = append(doc.Diagnostics, matchsetDifficulty(rep, minWin, maxWin, levelPath, data)...)
		}

		if preview != "" {
			l := match3art.SampleLevel(palColor, seed)
			if level != nil {
				l = *level
			}
			b, err := match3.NewBoard(l, random.New(seed))
			if err != nil {
				return err
			}
			img, missing, err := match3art.Preview(b, art, size, hintFrames > 0)
			if err != nil {
				return clikit.Usagef("-preview: %v", err)
			}
			if dir := filepath.Dir(preview); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(preview, img); err != nil {
				return err
			}
			doc.Preview, doc.NoFrame = preview, missing
		}
		return finishMatchset(a, report, asJSON, &doc, levelPath)
	}
}

// matchsetDifficulty returns a too-hard or too-easy finding when the win rate is outside the bounds, at the level's moves.
func matchsetDifficulty(r *match3art.PlayReport, minWin, maxWin float64, path string, data []byte) []diag.Diagnostic {
	how := fmt.Sprintf("%d of %d simulated playthroughs won (policy %s, seed %d), with %g%% mean goal progress", r.Wins, r.Trials, r.Policy, r.Seed, round2(100*r.MeanGoalProgress))
	d := diag.Diagnostic{Severity: diag.Error, Stage: diag.StageInspect, File: path, Field: "moves"}
	switch {
	case r.WinRate < minWin:
		d.Code = diag.CodeMatchsetLevelTooHard
		d.Message = fmt.Sprintf("win rate %g%% is below -min-win %g%%: %s", round2(100*r.WinRate), round2(100*minWin), how)
		d.Fix = "give more moves or time, lower the goals' targets, take out a colour or some blockers, or lower -min-win"
	case r.WinRate > maxWin:
		d.Code = diag.CodeMatchsetLevelTooEasy
		d.Message = fmt.Sprintf("win rate %g%% is above -max-win %g%%: %s", round2(100*r.WinRate), round2(100*maxWin), how)
		if r.Moves > 0 {
			d.Message += fmt.Sprintf(", and the wins had %g of %d moves left on average", r.MeanMovesLeft, r.Moves)
		}
		d.Fix = "give fewer moves or less time, raise the goals' targets, add a colour or blockers, or raise -max-win"
	default:
		return nil
	}
	if path == "" {
		d.Field = ""
	} else {
		d.Locate(data)
	}
	return []diag.Diagnostic{d}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func finishMatchset(a *clikit.IO, report *clireport.Flags, asJSON bool, doc *matchsetResult, levelPath string) error {
	diag.Sort(doc.Diagnostics)
	inputs := []string{doc.Atlas}
	if levelPath != "" {
		inputs = []string{levelPath}
	}
	run := &clireport.Run{Command: "matchset", Inputs: inputs, Findings: clireport.Diagnostics(doc.Diagnostics)}
	stdout := a.Stdout
	if err := report.Write(stdout, run); err != nil {
		return err
	}
	a.Stdout = report.Stdout(stdout, a.Stderr)
	return a.FinishReport(asJSON, doc, &doc.Result, func(w io.Writer) { matchsetText(w, doc) })
}

func matchsetText(w io.Writer, doc *matchsetResult) {
	if doc.Image == "" {
		return
	}
	var cs []string
	for _, c := range doc.Colors {
		cs = append(cs, fmt.Sprintf("%s %s", c.Name, c.Shape))
	}
	fmt.Fprintf(w, "%d colours (%s), %s style, %d pixels: %d pieces, %d blocker stages, %d animations, %d frames -> %s, %s\n",
		len(doc.Colors), strings.Join(cs, ", "), doc.Style, doc.Size, len(doc.Pieces), len(doc.Blockers), len(doc.Animations), doc.Frames, doc.Image, doc.Atlas)
	if v := doc.Vision; v != nil {
		var parts []string
		for _, c := range v.Closest {
			parts = append(parts, fmt.Sprintf("%s %g (%s/%s)", c.Vision, c.Distance, c.A, c.B))
		}
		fmt.Fprintf(w, "closest colours: %s; threshold %g\n", strings.Join(parts, ", "), v.Threshold)
	}
	if l := doc.Level; l != nil {
		fmt.Fprintf(w, "%s: won %d of %d (%g%%), policy %s, seed %d; %g moves used on average, %g left when won; goal progress %g%%\n",
			l.File, l.Wins, l.Trials, round2(100*l.WinRate), l.Policy, l.Seed, l.MeanMovesUsed, l.MeanMovesLeft, round2(100*l.MeanGoalProgress))
	}
	if doc.Preview != "" {
		fmt.Fprintf(w, "preview: %s\n", doc.Preview)
	}
	if len(doc.NoFrame) > 0 {
		fmt.Fprintf(w, "no frame for %s, which the preview leaves out\n", strings.Join(doc.NoFrame, ", "))
	}
}
