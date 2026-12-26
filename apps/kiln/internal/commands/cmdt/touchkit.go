package cmdt

import (
	"flag"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/touchkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// TouchkitCommand draws on-screen touch controls and writes the NSGo Game touch layout that places them.
var TouchkitCommand = &clikit.Command{
	Name:    "touchkit",
	Args:    "[layout.touch.yaml]",
	Summary: "Draw a mobile game's on-screen touch controls, as Unity's On-Screen Stick and Button, Godot's TouchScreenButton and Unreal's Touch Interface give them: stick bases and knobs, d-pads, action buttons with letters or icons and a pause button, idle and pressed, packed into one atlas per scale, with the NSGo Game touch layout (*.touch.yaml) that places them, checked by placing it with NSGo Game's TouchControls for touch targets under 44 points, overlapping controls and controls outside the safe area, and a preview of the screen",
	Define:  touchkitDefine,
}

// TouchkitResult is touchkit's -json document.
type TouchkitResult struct {
	clikit.Result
	Input     string                    `json:"input,omitempty"`
	Preset    string                    `json:"preset,omitempty"`
	Controls  string                    `json:"controls,omitempty"`
	Layout    string                    `json:"layout,omitempty"`
	Preview   string                    `json:"preview,omitempty"`
	Atlases   []TouchkitAtlas           `json:"atlases,omitempty"`
	Placement *touchkit.Placement       `json:"placement,omitempty"`
	Regions   []touchkit.ControlRegions `json:"regions,omitempty"`
	Sprites   []touchkit.Sprite         `json:"sprites,omitempty"`
}

// TouchkitAtlas is one written atlas.
type TouchkitAtlas struct {
	Scale  int    `json:"scale"`
	Image  string `json:"image"`
	JSON   string `json:"json"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func touchkitDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset, controls, outDir, name, reference, safe, screen, style, fg, bg, accent, scales string
		maxScale, idleAlpha, previewScale                                                      float64
		idleAfter                                                                              time.Duration
		mirrored, asJSON                                                                       bool
	)
	fs.StringVar(&preset, "layout", touchkit.PresetAction, "starter `layout`: twin-stick (a move stick and an aim stick), platformer (a d-pad, jump and attack) or action (a move stick and four lettered buttons)")
	fs.StringVar(&controls, "controls", "", "comma-separated `controls` instead of -layout, each stick, dpad, button or pause with :id and, on a button, =glyph (one to three letters or an icon: "+strings.Join(touchkit.Icons, ", ")+"), such as stick:move,button:jump=A,button:fire=fire,pause")
	fs.StringVar(&outDir, "out-dir", "touchkit", "`directory` to write the layout, atlases and preview into")
	fs.StringVar(&name, "name", "", "base `name` of the files (default the -layout, or the layout file's name)")
	fs.StringVar(&reference, "reference", fmt.Sprintf("%dx%d", touchkit.DefaultReferenceWidth, touchkit.DefaultReferenceHeight), "reference screen `WxH` in points that the layout's sizes and offsets are written for, a landscape phone's by default")
	fs.StringVar(&safe, "safe", "47,0,47,21", "safe-area `insets` in points, one for every edge or left,top,right,bottom, that the controls are checked inside on the reference screen (default a notched phone's in landscape)")
	fs.StringVar(&screen, "screen", "", "preview screen `WxH` in points, placed as NSGo Game places the layout on it (default -reference)")
	fs.Float64Var(&previewScale, "preview-scale", 2, "preview `pixels` a point, from 1 to 4")
	fs.BoolVar(&mirrored, "mirrored", false, "write the layout mirrored, every control swapped between left and right, for left-handed play")
	fs.DurationVar(&idleAfter, "idle-after", touchkit.DefaultIdleAfter, "how long the controls stay opaque after the last touch before fading, the layout's idleAfter; 0 never fades them")
	fs.Float64Var(&idleAlpha, "idle-alpha", touchkit.DefaultIdleAlpha, "`opacity` from 0 to 1 the idle controls fade to, the layout's idleAlpha")
	fs.Float64Var(&maxScale, "max-scale", touchkit.DefaultMaxScale, "most the layout grows on a screen larger than -reference, such as a tablet's, the layout's maxScale; 0 leaves it uncapped")
	fs.StringVar(&style, "style", touchkit.StyleGlass, "`style`: "+strings.Join(touchkit.Styles, ", "))
	fs.StringVar(&fg, "fg", touchkitColor(touchkit.DefaultFG), "glyph and rim `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&bg, "bg-color", touchkitColor(touchkit.DefaultBG), "body `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&accent, "accent", touchkitColor(touchkit.DefaultAccent), "pressed `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&scales, "scale", "1,2,3", "comma-separated atlas `scales`, pixels a point, from 1 to "+strconv.Itoa(touchkit.MaxScale))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if len(args) > 1 {
			return clikit.Usagef("touchkit takes at most one touch layout, got %d arguments", len(args))
		}
		input0 := ""
		if len(args) == 1 {
			input0 = args[0]
			for _, f := range []string{"layout", "controls", "reference", "mirrored", "idle-after", "idle-alpha", "max-scale"} {
				if set[f] {
					return clikit.Usagef("-%s writes a new layout; it does not apply to the layout %s", f, input0)
				}
			}
		}
		if set["layout"] && set["controls"] {
			return clikit.Usagef("give -layout or -controls, not both")
		}
		ref, err := touchkit.ParseSize(reference)
		if err != nil {
			return clikit.Usagef("-reference: %v", err)
		}
		insets, err := touchkit.ParseInsets(safe)
		if err != nil {
			return clikit.Usagef("-safe: %v", err)
		}
		if !(previewScale >= 1 && previewScale <= 4) {
			return clikit.Usagef("-preview-scale must lie in 1..4, got %g", previewScale)
		}
		if idleAfter < 0 {
			return clikit.Usagef("-idle-after must not be negative, got %v", idleAfter)
		}
		if !(idleAlpha >= 0 && idleAlpha <= 1) {
			return clikit.Usagef("-idle-alpha must lie in 0..1, got %g", idleAlpha)
		}
		if !(maxScale >= 0 && maxScale <= 10) {
			return clikit.Usagef("-max-scale must lie in 0..10, got %g", maxScale)
		}
		opts := touchkit.DrawOptions{Style: strings.ToLower(style)}
		if !slices.Contains(touchkit.Styles, opts.Style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(touchkit.Styles, ", "), style)
		}
		for _, c := range []struct {
			flag, val string
			dst       *color.NRGBA
		}{{"fg", fg, &opts.FG}, {"bg-color", bg, &opts.BG}, {"accent", accent, &opts.Accent}} {
			if *c.dst, err = touchkit.ParseColor(c.val); err != nil {
				return clikit.Usagef("-%s: %v", c.flag, err)
			}
		}
		for part := range strings.SplitSeq(scales, ",") {
			sc, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || sc < 1 || sc > touchkit.MaxScale {
				return clikit.Usagef("-scale wants integers from 1 to %d, got %q", touchkit.MaxScale, scales)
			}
			for _, have := range opts.Scales {
				if have == sc {
					return clikit.Usagef("-scale lists %d twice", sc)
				}
			}
			opts.Scales = append(opts.Scales, sc)
		}

		doc := TouchkitResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "touchkit"}, Input: input0}
		var layout input.TouchLayout
		if input0 != "" {
			data, err := os.ReadFile(input0)
			if err != nil {
				return err
			}
			if layout, err = input.ParseTouchLayout(data); err != nil {
				d, ok := diag.FromLoadErr(loaderr.WithFile(err, input0), diag.StageParse)
				if !ok {
					return err
				}
				doc.Diagnostics = []diag.Diagnostic{d}
				return a.FinishReport(asJSON, &doc, &doc.Result, nil)
			}
			if name == "" {
				name = strings.TrimSuffix(strings.TrimSuffix(filepath.Base(input0), filepath.Ext(input0)), ".touch")
			}
		} else {
			list := controls
			if list == "" {
				var ok bool
				if list, ok = touchkit.PresetControls(preset); !ok {
					return clikit.Usagef("-layout must be one of %s, got %q", strings.Join(touchkit.Presets, ", "), preset)
				}
				doc.Preset = preset
				if name == "" {
					name = preset
				}
			}
			doc.Controls = list
			items, err := touchkit.ParseControls(list)
			if err != nil {
				return clikit.Usagef("-controls: %v", err)
			}
			layout, err = touchkit.Layout(items, touchkit.LayoutOptions{Reference: ref, MaxScale: maxScale, IdleAfter: idleAfter, IdleAlpha: idleAlpha, Mirrored: mirrored})
			if err != nil {
				return clikit.Usagef("-controls: %v", err)
			}
			if name == "" {
				name = "touchkit"
			}
		}
		if strings.ContainsAny(name, `/\`) {
			return clikit.Usagef("-name is a file name, not a path: %q", name)
		}
		screenSize := layout.Reference
		if screen != "" {
			if screenSize, err = touchkit.ParseSize(screen); err != nil {
				return clikit.Usagef("-screen: %v", err)
			}
		}

		kit, err := touchkit.Generate(layout, opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		// The layout's skins name the sharpest atlas; every scale's measures its regions in the same points.
		top := 1
		for _, at := range kit.Atlases {
			top = max(top, at.Scale)
		}
		layout = kit.SkinLayout(touchkit.Stem(name, top) + ".json")
		data, err := input.EncodeTouchLayout(layout)
		if err != nil {
			return err
		}
		placed, ds, err := touchkit.Check(layout, insets)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		layoutFile := name + ".touch.yaml"
		layoutPath := filepath.Join(outDir, layoutFile)
		for i := range ds {
			ds[i].File = layoutPath
			ds[i].Locate(data)
		}
		doc.Diagnostics, doc.Placement = ds, placed
		doc.Regions, doc.Sprites = kit.Regions, kit.Sprites
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(layoutPath, data); err != nil {
			return err
		}
		doc.Layout = layoutPath
		for i := range kit.Atlases {
			at := &kit.Atlases[i]
			stem := touchkit.Stem(name, at.Scale)
			png, err := touchkit.EncodePNG(at.Image)
			if err != nil {
				return err
			}
			meta, err := kit.AtlasJSON(at, stem+".png", layoutFile)
			if err != nil {
				return err
			}
			ta := TouchkitAtlas{Scale: at.Scale, Image: filepath.Join(outDir, stem+".png"), JSON: filepath.Join(outDir, stem+".json"), Width: at.Image.Rect.Dx(), Height: at.Image.Rect.Dy()}
			if err := mediaexr.WriteFile(ta.Image, png); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(ta.JSON, meta); err != nil {
				return err
			}
			doc.Atlases = append(doc.Atlases, ta)
		}
		view := placed
		if screenSize != layout.Reference {
			if view, err = touchkit.Place(layout, screenSize, insets); err != nil {
				return err
			}
		}
		doc.Preview = filepath.Join(outDir, name+"-preview.png")
		if err := mediaexr.WritePNG(doc.Preview, kit.Preview(view, previewScale)); err != nil {
			return err
		}

		inputs := []string{}
		if input0 != "" {
			inputs = append(inputs, input0)
		}
		run := &clireport.Run{Command: "touchkit", Inputs: inputs, Findings: clireport.Diagnostics(ds)}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { touchkitText(w, &doc) })
	}
}

// touchkitText writes the summary and every placed control.
func touchkitText(w io.Writer, doc *TouchkitResult) {
	p := doc.Placement
	fmt.Fprintf(w, "touchkit: %d controls on %gx%g points, safe area scale %.3f, %d sprites\n", len(p.Controls), p.Screen.Width, p.Screen.Height, p.Scale, len(doc.Sprites))
	for _, c := range p.Controls {
		fmt.Fprintf(w, "  %s %q at %.0f,%.0f %.0fx%.0f\n", c.Kind, c.ID, c.Frame.X, c.Frame.Y, c.Frame.W, c.Frame.H)
	}
	fmt.Fprintf(w, "layout -> %s\n", doc.Layout)
	for _, at := range doc.Atlases {
		fmt.Fprintf(w, "atlas %dx -> %s (%dx%d)\n", at.Scale, at.Image, at.Width, at.Height)
	}
	fmt.Fprintf(w, "preview -> %s\n", doc.Preview)
}

func touchkitColor(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
