package clidraw

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var AsepriteCommand = &cliassemble2.Command{
	Name:    "aseprite",
	OutExts: []string{".json", ".aseprite", ".ase"},
	Args:    "import <file.aseprite> | export <atlas.json>",
	Summary: "Pack an Aseprite file's frames, tags and slices into a sprite atlas, or write a sprite atlas back as an Aseprite file",
	Define:  defineAseprite,
}

var asepriteFlags = map[string][]string{
	"import": {"o", "sheet", "layers", "split-layers", "atlas-format", "trim", "pow2", "pivot", "states", "states-map", "states-sim", "scene"},
	"export": {"o", "sheet"},
}

type AsepriteImportResult struct {
	clicore.JSONResult
	Operation   string   `json:"operation"`
	Input       string   `json:"input"`
	Atlas       string   `json:"atlas"`
	AtlasFormat string   `json:"atlasFormat"`
	Sheet       string   `json:"sheet"`
	Mode        string   `json:"mode"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	Frames      int      `json:"frames"`
	Layers      []string `json:"layers"`
	Tags        []string `json:"tags,omitempty"`
	Slices      []string `json:"slices,omitempty"`
	// States is what -states wrote.
	States *AsepriteStatesResult `json:"states,omitempty"`
	// Scene is what -scene wrote.
	Scene *AsepriteSceneResult `json:"scene,omitempty"`
}

type AsepriteExportResult struct {
	clicore.JSONResult
	Operation string   `json:"operation"`
	Atlas     string   `json:"atlas"`
	Sheet     string   `json:"sheet"`
	Output    string   `json:"output"`
	Bytes     int      `json:"bytes"`
	Width     int      `json:"width"`
	Height    int      `json:"height"`
	Frames    int      `json:"frames"`
	Linked    int      `json:"linked"`
	Tags      []string `json:"tags,omitempty"`
	Slices    []string `json:"slices,omitempty"`
}

func defineAseprite(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, sheet, layers, atlasFormat, pivotArg string
		states, statesMap, scene                  string
		split, trim, pot, statesSim, asJSON       bool
	)
	fs.StringVar(&out, "o", "", "import: atlas JSON `file` (default <file>.json); export: .aseprite file (default <atlas>.aseprite)")
	fs.StringVar(&sheet, "sheet", "", "import: sheet PNG `file` to write (default <atlas>.png); export: sheet to read (default the image the atlas names)")
	fs.StringVar(&layers, "layers", "visible", "import: layers to draw: visible (as Aseprite shows the file), all (hidden ones too), or comma-separated layer and group `names`")
	fs.BoolVar(&split, "split-layers", false, "import: pack each drawn layer's frames on their own, named <file>_<layer>_<NNNN>, instead of one composite per frame")
	fs.StringVar(&atlasFormat, "atlas-format", spritesheet.FormatTexturePacker, "import: atlas JSON `format`: texturepacker (TexturePacker JSON Hash with Aseprite's meta.frameTags, slices and layers), which NSGo Game's sprite.LoadAtlas and most engines read, or kiln")
	fs.BoolVar(&trim, "trim", true, "import: crop each frame to its opaque pixels and pack the frames, keeping their place in the canvas")
	fs.BoolVar(&pot, "pow2", false, "import: round the sheet's sides up to powers of two")
	fs.StringVar(&pivotArg, "pivot", "0.5,1", "import: every frame's `anchor` as x,y fractions of the canvas from its top left, y down")
	fs.StringVar(&states, "states", "", "import: also write an NSGo Game 2D animation state machine `file` (<name>.states.yaml) with one state per tag, mapped by its name to a role such as idle, walk, run, jump, fall, land, attack, hurt, die, crouch, dash or climb, and gameplay transitions between them, and each tag's clip as <name>_<tag>.animation.yaml beside it")
	fs.StringVar(&statesMap, "states-map", "", "import: a *.statesmap.yaml `file` overriding -states' tag roles, entry, loops and speed thresholds (kiln spec statesmap)")
	fs.StringVar(&scene, "scene", "", "import: also write an NSGo Game 2D scene `file` (<name>.scene.yaml) with one object whose sprite shows the atlas and whose animator component plays the -states machine from its entry state; the scene, the atlas and the state machine must be in one project")
	fs.BoolVar(&statesSim, "states-sim", false, "import: play a scripted run of walking, running, jumping, attacking, damage, crouching, dashing, climbing and death through the -states machine headless, and report the states it visits and any it cannot leave")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("aseprite requires a subcommand: import or export")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := asepriteFlags[op]
		if !ok {
			return clicore.Usagef("unknown aseprite subcommand %q (want import or export)", args[0])
		}
		var misused error
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) && misused == nil {
				misused = clicore.Usagef("-%s is not used by aseprite %s", f.Name, op)
			}
		})
		if misused != nil {
			return misused
		}
		if len(args) != 2 {
			return clicore.Usagef("aseprite %s takes one file, got %d arguments", op, len(args)-1)
		}
		in := args[1]
		if op == "export" {
			return asepriteExport(a, in, out, sheet, asJSON)
		}

		if atlasFormat != spritesheet.FormatTexturePacker && atlasFormat != spritesheet.FormatKiln {
			return clicore.Usagef("-atlas-format must be texturepacker or kiln, got %q", atlasFormat)
		}
		smap, err := checkStatesFlags(states, statesMap, statesSim, split)
		if err != nil {
			return err
		}
		pivot, err := parseSpritePivot(pivotArg)
		if err != nil || pivot == nil {
			return clicore.Usagef("-pivot: want x,y fractions from 0 to 1 such as 0.5,1, got %q", pivotArg)
		}
		opts := spritesheet.AsepriteOptions{SplitLayers: split, Trim: trim, POT: pot, PivotX: pivot[0], PivotY: pivot[1]}
		switch strings.TrimSpace(layers) {
		case "visible", "":
		case "all":
			opts.AllLayers = true
		default:
			if opts.Layers, err = climesh.ParseListFlag("-layers", layers); err != nil {
				return err
			}
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".json"
		}
		if sheet == "" {
			sheet = strings.TrimSuffix(out, filepath.Ext(out)) + ".png"
		}
		if err := checkSceneFlag(scene, states, out, atlasFormat); err != nil {
			return err
		}
		for _, p := range []string{out, sheet, states, scene} {
			if p == "" {
				continue
			}
			if filepath.Clean(p) == filepath.Clean(in) {
				return clicore.Usagef("%s would overwrite the Aseprite file; name another output", p)
			}
		}
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		f, err := aseprite.Decode(data)
		if err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		opts.Image = atlasRelPath(out, sheet)
		opts.Name = strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		at, img, err := spritesheet.FromAseprite(f, opts)
		if err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		doc := AsepriteImportResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "aseprite"}, Operation: op, Input: in, Atlas: out, AtlasFormat: atlasFormat, Sheet: sheet, Mode: f.Mode.String(), Width: f.Width, Height: f.Height, Frames: len(at.Frames)}
		draw, err := spritesheet.AsepriteDrawn(f, opts)
		if err != nil {
			return err
		}
		for i, l := range f.Layers {
			if draw[i] {
				doc.Layers = append(doc.Layers, l.Name)
			}
		}
		for _, t := range at.Tags {
			doc.Tags = append(doc.Tags, t.Name)
		}
		for _, s := range at.Slices {
			doc.Slices = append(doc.Slices, s.Name)
		}
		if err := climesh.WritePNGFile(sheet, img); err != nil {
			return err
		}
		js, err := spritesheet.Encode(at, atlasFormat)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, append(js, '\n')); err != nil {
			return err
		}
		if states != "" {
			if doc.States, err = writeAsepriteStates(in, states, at, smap, statesSim); err != nil {
				return err
			}
			doc.Diagnostics = doc.States.Diagnostics
		}
		if scene != "" {
			if doc.Scene, err = writeAsepriteScene(scene, out, opts.Name, at, doc.States); err != nil {
				return err
			}
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%d frames of %dx%d (%s) from layers %s, %d tags, %d slices\n  %s\n  %s\n", doc.Frames, f.Width, f.Height, doc.Mode, strings.Join(doc.Layers, ", "), len(doc.Tags), len(doc.Slices), out, sheet)
			if doc.States != nil {
				fmt.Fprint(w, statesSummary(doc.States))
			}
			if doc.Scene != nil {
				fmt.Fprintf(w, "  %s: %s plays %s from %s\n", doc.Scene.File, doc.Scene.Object, doc.Scene.States, doc.Scene.Frame)
			}
		})
	}
}

func asepriteExport(a *cliassemble2.App, atlasPath, out, sheet string, asJSON bool) error {
	data, err := os.ReadFile(atlasPath)
	if err != nil {
		return err
	}
	at, err := spritesheet.DecodeAtlas(data)
	if err != nil {
		return fmt.Errorf("%s: %w", atlasPath, err)
	}
	if sheet == "" {
		if at.Image == "" {
			return clicore.Usagef("%s names no image; give the sheet with -sheet", atlasPath)
		}
		sheet = filepath.Join(filepath.Dir(atlasPath), filepath.FromSlash(at.Image))
	}
	if out == "" {
		out = strings.TrimSuffix(atlasPath, filepath.Ext(atlasPath)) + ".aseprite"
	}
	src, err := clibakemaps.ReadImage(sheet)
	if err != nil {
		return err
	}
	f, err := spritesheet.ToAseprite(at, toNRGBA(src))
	if err != nil {
		return fmt.Errorf("%s: %w", atlasPath, err)
	}
	enc, err := aseprite.Encode(f)
	if err != nil {
		return fmt.Errorf("%s: %w", atlasPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, enc); err != nil {
		return err
	}
	doc := AsepriteExportResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "aseprite"}, Operation: "export", Atlas: atlasPath, Sheet: sheet, Output: out, Bytes: len(enc), Width: f.Width, Height: f.Height, Frames: len(f.Frames)}
	for _, fr := range f.Frames {
		for _, c := range fr.Cels {
			if c.Link >= 0 {
				doc.Linked++
			}
		}
	}
	for _, t := range f.Tags {
		doc.Tags = append(doc.Tags, t.Name)
	}
	for _, s := range f.Slices {
		doc.Slices = append(doc.Slices, s.Name)
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "%d frames of %dx%d (%d linked), %d tags, %d slices\n  %s\n", doc.Frames, doc.Width, doc.Height, doc.Linked, len(doc.Tags), len(doc.Slices), out)
	})
}

// toNRGBA returns img's pixels non-premultiplied, from the origin, without converting an image that already is.
func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}
