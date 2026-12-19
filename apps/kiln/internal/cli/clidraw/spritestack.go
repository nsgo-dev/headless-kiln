package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/game2d/spritestack"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var SpritestackCommand = &cliassemble2.Command{
	Name:    "spritestack",
	Args:    "<model.glb|scene.yaml|model.vox>",
	Summary: "Slice a model into the top-down layers of a stacked sprite (pseudo-3D drawn layer by layer, bottom to top) with a sidecar, a Godot 4 scene and a GameMaker draw snippet",
	Define:  defineSpritestack,
}

type SpritestackResult struct {
	clicore.JSONResult
	Input       string `json:"input"`
	File        string `json:"file,omitempty"`
	Sidecar     string `json:"sidecar,omitempty"`
	GodotScript string `json:"godotScript,omitempty"`
	GodotScene  string `json:"godotScene,omitempty"`
	Preview     string `json:"preview,omitempty"`
	// Source is mesh, for a model or scene sliced at the asked resolution, or vox, for a .vox file sliced voxel by voxel.
	Source         string    `json:"source,omitempty"`
	Layers         int       `json:"layers"`
	LayerWidth     int       `json:"layerWidth"`
	LayerHeight    int       `json:"layerHeight"`
	Columns        int       `json:"columns"`
	Rows           int       `json:"rows"`
	Voxels         int       `json:"voxels"`
	PixelsPerMetre float64   `json:"pixelsPerMetre"`
	SliceHeight    float64   `json:"sliceHeight"`
	Step           float64   `json:"step"`
	PreviewAngles  []float64 `json:"previewAngles,omitempty"`
	GOARCH         string    `json:"goarch"`
}

func defineSpritestack(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, resPath, anglesArg string
		width, layers, columns  int
		previewScale            int
		ppm, layerHeight, step  float64
		preview, asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output layer sheet PNG `file` (default out/<name>-stack.png); writes the sidecar <out>.json, the Godot script <out>.gd and scene <out>.tscn beside it")
	fs.IntVar(&width, "size", spritestack.DefaultWidth, fmt.Sprintf("layer width in `pixels` along the model's longer horizontal side (1-%d)", spritestack.MaxSide))
	fs.Float64Var(&ppm, "ppm", 0, "pixels per metre `N` instead of -size")
	fs.IntVar(&layers, "layers", 0, fmt.Sprintf("`N` layers the model's height is cut into (1-%d; default one pixel's size each)", spritestack.MaxLayers))
	fs.Float64Var(&layerHeight, "layer-height", 0, "height of a layer in `metres` instead of -layers")
	fs.Float64Var(&step, "step", 1, "`pixels` each layer is drawn above the one below, recorded in the sidecar and drawn by the Godot script, the GameMaker snippet and -preview")
	fs.IntVar(&columns, "columns", 0, "layers per sheet row `N` (0 lays every layer in one strip)")
	fs.StringVar(&resPath, "res-path", "res://", "Godot `directory` the sheet and script sit in, as the scene references them")
	fs.BoolVar(&preview, "preview", false, "also draw the stack at each -preview-angles as a game draws it, side by side, into <out>-preview.png")
	fs.StringVar(&anglesArg, "preview-angles", "0,45,90,135,180,225,270,315", "comma-separated `degrees` -preview turns the stack to, clockwise on screen")
	fs.IntVar(&previewScale, "preview-scale", 4, "screen `pixels` per layer pixel in -preview (1-16)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("spritestack takes one model, scene or .vox file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		in := args[0]
		isVox := strings.EqualFold(filepath.Ext(in), ".vox")
		switch {
		case isVox && (set["size"] || set["ppm"] || set["layers"] || set["layer-height"]):
			return clicore.Usagef("a .vox file slices one voxel to a pixel and one voxel layer to a layer; -size, -ppm, -layers and -layer-height apply to meshes")
		case set["size"] && set["ppm"]:
			return clicore.Usagef("-size and -ppm both set the scale; pass one")
		case set["layers"] && set["layer-height"]:
			return clicore.Usagef("-layers and -layer-height both set the layers; pass one")
		case !(step >= 0) || math.IsInf(step, 0):
			return clicore.Usagef("-step must be zero or more pixels, got %v", step)
		case columns < 0:
			return clicore.Usagef("-columns must be zero or more, got %d", columns)
		case previewScale < 1 || previewScale > 16:
			return clicore.Usagef("-preview-scale must be from 1 to 16, got %d", previewScale)
		}
		if !set["size"] {
			width = 0
		}
		var angles []float64
		if preview {
			for s := range strings.SplitSeq(anglesArg, ",") {
				v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
					return clicore.Usagef("-preview-angles takes comma-separated degrees, got %q", anglesArg)
				}
				angles = append(angles, v)
			}
		}

		stem := clicore.SceneBase(in)
		if out == "" {
			out = filepath.Join("out", stem+"-stack.png")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o expects a .png output path, got %q", out)
		}
		base := strings.TrimSuffix(out, filepath.Ext(out))
		doc := SpritestackResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spritestack", Diagnostics: []diag.Diagnostic{}}, Input: in, GOARCH: runtime.GOARCH}

		var st *spritestack.Stack
		if isVox {
			data, err := os.ReadFile(in)
			if err != nil {
				return err
			}
			if st, err = spritestack.FromVox(data); err != nil {
				return err
			}
		} else {
			rin, err := cliassemble2.LoadRenderInputs(in, &clicore.Common{Size: clicore.Size{W: 64, H: 64}})
			if err != nil {
				return err
			}
			if rin.Ds != nil {
				doc.Diagnostics = rin.Ds
			}
			if diag.HasErrors(rin.Ds) || rin.Sc == nil || rin.Sc.Built == nil {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			st, err = spritestack.FromBuilt(rin.Sc.Built, spritestack.Options{PPM: ppm, Width: width, Layers: layers, LayerHeight: layerHeight})
			var ue *spritestack.UsageError
			if errors.As(err, &ue) {
				return clicore.Usagef("%s", ue.Msg)
			}
			if err != nil {
				return err
			}
		}

		files := spritestack.Files{Image: filepath.Base(out), GodotScript: filepath.Base(base) + ".gd", GodotScene: filepath.Base(base) + ".tscn", ResPath: resPath}
		sc := st.Sidecar(columns, step, files)
		data, err := sc.Encode()
		if err != nil {
			return err
		}
		if err := climesh.WritePNGFile(out, st.Sheet(columns)); err != nil {
			return err
		}
		doc.File, doc.Sidecar, doc.GodotScript, doc.GodotScene = out, base+".json", base+".gd", base+".tscn"
		if err := mediaexr.WriteFile(doc.Sidecar, data); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.GodotScript, spritestack.GodotScript(sc)); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.GodotScene, spritestack.GodotScene(godotNodeName(stem), resPath, files.GodotScript, files.Image)); err != nil {
			return err
		}
		if preview {
			doc.Preview = base + "-preview.png"
			doc.PreviewAngles = angles
			if err := climesh.WritePNGFile(doc.Preview, st.Preview(angles, step, previewScale)); err != nil {
				return err
			}
		}
		doc.Source, doc.Layers, doc.LayerWidth, doc.LayerHeight = st.Source, len(st.Layers), st.W, st.H
		doc.Columns, doc.Rows = sc.Columns, sc.Rows
		doc.Voxels, doc.PixelsPerMetre, doc.SliceHeight, doc.Step = st.Voxels, sc.PixelsPerMetre, sc.SliceHeight, step
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s: %d layers of %dx%d (%d voxels, %v px/m, %v m a layer)\n", out, doc.Layers, doc.LayerWidth, doc.LayerHeight, doc.Voxels, doc.PixelsPerMetre, doc.SliceHeight)
			for _, p := range []string{doc.Sidecar, doc.GodotScript, doc.GodotScene, doc.Preview} {
				if p != "" {
					fmt.Fprintf(w, "  %s\n", p)
				}
			}
		})
	}
}

// godotNodeName is name without the characters Godot refuses in node names.
func godotNodeName(name string) string {
	r := strings.NewReplacer(".", "_", ":", "_", "@", "_", "/", "_", "\"", "_", "%", "_")
	if n := r.Replace(name); n != "" {
		return n
	}
	return "SpriteStack"
}
