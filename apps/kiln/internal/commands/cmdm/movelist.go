package cmdm

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/movelist"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
)

// MovelistCommand turns a fighting game's move list in numpad notation into an NSGo Game move set and a command-list sheet.
var MovelistCommand = &clikit.Command{
	Name:    "movelist",
	Args:    "<file.movelist.yaml|file.txt>",
	Summary: "Turn a fighting game's move list in numpad notation (236P, 623K, 41236HS, charge [4]6P, dash 66, chords P+K, target combos) into an NSGo Game fighting.MoveSet its Recognizer runs, mirrored for the side a fighter faces, and a command-list sheet PNG of direction arrows and buttons in kiln prompts' styles, cross-checking the moves against kiln framedata's clips with JUnit or SARIF reports for CI",
	Define:  movelistDefine,
}

// MovelistResult is kiln movelist -json's document.
type MovelistResult struct {
	clikit.Result
	Input     string `json:"input"`
	Output    string `json:"output,omitempty"`
	Sheet     string `json:"sheet,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Framedata string `json:"framedata,omitempty"`
	// Buttons are the button labels in the move set's bit order, with the actions they are read from.
	Buttons []MovelistButton `json:"buttons"`
	Moves   []MovelistMove   `json:"moves"`
	Combos  []fighting.Combo `json:"combos"`
}

// MovelistButton is one button: its label in the notation and its NSGo Game action.
type MovelistButton struct {
	Label  string `json:"label"`
	Action string `json:"action"`
}

// MovelistMove is one move as written and as NSGo Game's fighting.Move holds it, with its frame data under -framedata.
type MovelistMove struct {
	Name        string           `json:"name"`
	Input       string           `json:"input"`
	Clip        string           `json:"clip"`
	Motion      []string         `json:"motion,omitempty"`
	Window      int              `json:"window,omitempty"`
	Charge      *fighting.Charge `json:"charge,omitempty"`
	Press       []string         `json:"press,omitempty"`
	PressAll    bool             `json:"pressAll,omitempty"`
	PressWindow int              `json:"pressWindow,omitempty"`
	Buffer      int              `json:"buffer,omitempty"`
	Priority    int              `json:"priority"`
	Frames      *movelist.Frames `json:"frames,omitempty"`
}

func movelistDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, sheetPath, style, title, fdPath string
		size                                 int
		asJSON                               bool
	)
	fs.StringVar(&out, "o", "", "NSGo Game move set YAML `file` (default the list's name with .moves.yaml)")
	fs.StringVar(&sheetPath, "sheet", "", "command-list sheet PNG `file` (default the list's name with .movelist.png)")
	fs.IntVar(&size, "size", movelist.DefaultSize, fmt.Sprintf("height of a direction or button glyph on the sheet in `pixels` (%d-%d)", movelist.MinSize, movelist.MaxSize))
	fs.StringVar(&style, "style", inputprompts.StyleFlat, "glyph `style`: "+strings.Join(inputprompts.Styles, ", ")+", as kiln prompts draws them")
	fs.StringVar(&title, "title", "", "sheet `title` (default the list's name, none for a text list)")
	fs.StringVar(&fdPath, "framedata", "", "kiln framedata JSON `file` to cross-check: a move with no clip and a clip with no move are warnings")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if len(args) != 1 {
			return clikit.Usagef("movelist takes one move list file, got %d arguments", len(args))
		}
		in := args[0]
		ext := strings.ToLower(filepath.Ext(in))
		if ext != ".yaml" && ext != ".yml" && ext != ".txt" {
			return clikit.Usagef("%q must be a .movelist.yaml or a .txt move list", in)
		}
		opts := movelist.SheetOptions{Size: size, Style: strings.ToLower(style)}
		if err := opts.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		stem := strings.TrimSuffix(strings.TrimSuffix(in, filepath.Ext(in)), ".movelist")
		if out == "" {
			out = stem + ".moves.yaml"
		}
		if sheetPath == "" {
			sheetPath = stem + ".movelist.png"
		}
		switch {
		case !strings.HasSuffix(strings.ToLower(out), ".yaml"):
			return clikit.Usagef("-o must end in .yaml, got %q", out)
		case !strings.EqualFold(filepath.Ext(sheetPath), ".png"):
			return clikit.Usagef("-sheet must end in .png, got %q", sheetPath)
		case filepath.Clean(out) == filepath.Clean(in):
			return clikit.Usagef("-o %q would overwrite the move list", out)
		case fdPath != "" && !strings.EqualFold(filepath.Ext(fdPath), ".json"):
			return clikit.Usagef("-framedata must be the .json report kiln framedata writes, got %q", fdPath)
		}

		doc := MovelistResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "movelist", Diagnostics: []diag.Diagnostic{}}, Input: in, Framedata: fdPath, Buttons: []MovelistButton{}, Moves: []MovelistMove{}, Combos: []fighting.Combo{}}
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		yamlFile := ext != ".txt"
		fail := func(err error) error {
			d, ok := diag.FromLoadErr(err, diag.StageParse)
			if !ok {
				d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: in, Message: err.Error()}
			}
			if d.File == "" {
				d.File = in
			}
			if yamlFile {
				d.Locate(data)
			}
			doc.Diagnostics = append(doc.Diagnostics, d)
			return finishMovelist(a, report, asJSON, &doc)
		}
		list, err := movelist.Parse(in, data, yamlFile)
		if err != nil {
			return fail(err)
		}
		set, err := list.MoveSet()
		if err != nil {
			return fail(err)
		}
		encoded, set, err := movelist.Encode(set)
		if err != nil {
			return err
		}
		var fdData []byte
		var frames []*movelist.Frames
		if fdPath != "" {
			if fdData, err = os.ReadFile(fdPath); err != nil {
				return err
			}
			rep, err := movelist.ReadFramedata(fdData)
			if err != nil {
				return clikit.Usagef("-framedata %s: %v", fdPath, err)
			}
			var ds []diag.Diagnostic
			frames, ds = list.CrossCheck(rep, in, data, fdPath, fdData)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
		}
		doc.Diagnostics = append(doc.Diagnostics, list.Shadowed(set, in, data)...)

		if title == "" {
			title = list.Name
		}
		opts.Title = title
		img, err := list.Sheet(opts)
		if err != nil {
			return err
		}
		for _, p := range []string{out, sheetPath} {
			if dir := filepath.Dir(p); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(sheetPath, img); err != nil {
			return err
		}
		doc.Output, doc.Sheet, doc.Width, doc.Height = out, sheetPath, img.Rect.Dx(), img.Rect.Dy()
		for _, b := range list.ButtonLabels() {
			doc.Buttons = append(doc.Buttons, MovelistButton{Label: b, Action: list.Action(b)})
		}
		for i, m := range set.Moves {
			lm := &list.Moves[i]
			mm := MovelistMove{Name: m.Name, Input: lm.Notation().String(), Clip: lm.ClipName(), Motion: m.Motion, Window: m.Window, Charge: m.Charge, Press: m.Press, PressAll: m.PressAll, PressWindow: m.PressWindow, Buffer: m.Buffer, Priority: m.Priority}
			if frames != nil {
				mm.Frames = frames[i]
			}
			doc.Moves = append(doc.Moves, mm)
		}
		doc.Combos = append(doc.Combos, set.Combos...)
		return finishMovelist(a, report, asJSON, &doc)
	}
}

func finishMovelist(a *clikit.IO, report *clireport.Flags, asJSON bool, doc *MovelistResult) error {
	diag.Sort(doc.Diagnostics)
	inputs := []string{doc.Input}
	if doc.Framedata != "" {
		inputs = append(inputs, doc.Framedata)
	}
	run := &clireport.Run{Command: "movelist", Inputs: inputs, Findings: clireport.Diagnostics(doc.Diagnostics)}
	stdout := a.Stdout
	if err := report.Write(stdout, run); err != nil {
		return err
	}
	a.Stdout = report.Stdout(stdout, a.Stderr)
	return a.FinishReport(asJSON, doc, &doc.Result, func(w io.Writer) {
		if doc.Output == "" {
			return
		}
		fmt.Fprintf(w, "%d move(s), %d combo(s) -> %s\n", len(doc.Moves), len(doc.Combos), doc.Output)
		fmt.Fprintf(w, "sheet -> %s (%dx%d)\n", doc.Sheet, doc.Width, doc.Height)
		if doc.Framedata != "" {
			n := 0
			for _, m := range doc.Moves {
				if m.Frames != nil {
					n++
				}
			}
			fmt.Fprintf(w, "frame data: %d of %d move(s) matched in %s\n", n, len(doc.Moves), doc.Framedata)
		}
	})
}
