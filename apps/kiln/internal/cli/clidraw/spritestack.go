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
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritestack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var SpritestackCommand = &cliassemble2.Command{
	Name:    "spritestack",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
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
	// VoxFile is the -vox output and Vox describes it.
	VoxFile string           `json:"voxFile,omitempty"`
	Vox     *voxwrite.Report `json:"vox,omitempty"`
	// Skipped lists the objects left out as the stage (flat floors, ground planes, walls and backdrops) when no -target or -isolate chose what to slice.
	Skipped []string `json:"skipped,omitempty"`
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
		target, isolateStr      string
		hideStr, voxScaleArg    string
		voxOut                  string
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
	fs.IntVar(&columns, "cols", 0, "layers per sheet row `N` (0 lays every layer in one strip)")
	fs.StringVar(&resPath, "res-path", "res://", "Godot `directory` the sheet and script sit in, as the scene references them")
	fs.BoolVar(&preview, "preview", false, "also draw the stack at each -preview-angles as a game draws it, side by side, into <out>-preview.png")
	fs.StringVar(&anglesArg, "preview-angles", "0,45,90,135,180,225,270,315", "comma-separated `degrees` -preview turns the stack to, clockwise on screen")
	fs.IntVar(&previewScale, "preview-scale", 4, "screen `pixels` per layer pixel in -preview (1-16)")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to slice instead of the scene's subject: every visible object except flat ones, such as a floor, ground, wall or backdrop, unless the scene holds nothing else")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate, stage included")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&voxScaleArg, "vox-scale", "1", "scale `N` of a .vox file: a whole number makes each voxel NxNxN pixels, 1/N (or 0.5, 0.25 ...) samples every NxNxN block's middle voxel")
	fs.StringVar(&voxOut, "vox", "", "also write the sliced voxels, one per layer pixel, as a MagicaVoxel .vox `file` of at most 255 colours")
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
			return clicore.Usagef("a .vox file slices voxel by voxel, scaled by -vox-scale; -size, -ppm, -layers and -layer-height apply to meshes")
		case isVox && (set["target"] || set["isolate"] || set["hide"]):
			return clicore.Usagef("a .vox file holds one model; -target, -isolate and -hide choose objects of a scene")
		case !isVox && set["vox-scale"]:
			return clicore.Usagef("-vox-scale scales a .vox file; a mesh's resolution is -size or -ppm")
		case set["size"] && set["ppm"]:
			return clicore.Usagef("-size and -ppm both set the scale; pass one")
		case set["layers"] && set["layer-height"]:
			return clicore.Usagef("-layers and -layer-height both set the layers; pass one")
		case !(step >= 0) || math.IsInf(step, 0):
			return clicore.Usagef("-step must be zero or more pixels, got %v", step)
		case columns < 0:
			return clicore.Usagef("-cols must be zero or more, got %d", columns)
		case previewScale < 1 || previewScale > 16:
			return clicore.Usagef("-preview-scale must be from 1 to 16, got %d", previewScale)
		}
		if err := clikit.OnlyWith(fs, preview, "-preview", "preview-angles", "preview-scale"); err != nil {
			return err
		}
		if !set["size"] {
			width = 0
		}
		voxUp, voxDown, err := parseVoxScale(voxScaleArg)
		if err != nil {
			return err
		}
		lists := map[string][]string{}
		for name, s := range map[string]string{"isolate": isolateStr, "hide": hideStr} {
			for v := range strings.SplitSeq(s, ",") {
				if v = strings.TrimSpace(v); v != "" {
					lists[name] = append(lists[name], v)
				}
			}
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
		if voxOut != "" && !strings.EqualFold(filepath.Ext(voxOut), ".vox") {
			return clicore.Usagef("-vox expects a .vox output path, got %q", voxOut)
		}
		base := strings.TrimSuffix(out, filepath.Ext(out))
		doc := SpritestackResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spritestack", Diagnostics: []diag.Diagnostic{}}, Input: in, GOARCH: runtime.GOARCH}

		var st *spritestack.Stack
		if isVox {
			data, err := os.ReadFile(in)
			if err != nil {
				return err
			}
			st, err = spritestack.FromVox(data, voxUp, voxDown)
			var ue *spritestack.UsageError
			if errors.As(err, &ue) {
				return clicore.Usagef("%s", ue.Msg)
			}
			if err != nil {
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
			b := rin.Sc.Built
			restore, err := scenecore6.ApplyVisibility(b, lists["isolate"], lists["hide"])
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			defer restore()
			sel, skipped, err := stackSubject(b, target, len(lists["isolate"]) > 0)
			if err != nil {
				return err
			}
			doc.Skipped = skipped
			st, err = spritestack.FromBuilt(b, spritestack.Options{PPM: ppm, Width: width, Layers: layers, LayerHeight: layerHeight, Select: sel})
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
		if voxOut != "" {
			vox, vrep, err := voxwrite.Encode(st.VoxGrid())
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(voxOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(voxOut, vox); err != nil {
				return err
			}
			doc.VoxFile, doc.Vox = voxOut, &vrep
		}
		doc.Source, doc.Layers, doc.LayerWidth, doc.LayerHeight = st.Source, len(st.Layers), st.W, st.H
		doc.Columns, doc.Rows = sc.Columns, sc.Rows
		doc.Voxels, doc.PixelsPerMetre, doc.SliceHeight, doc.Step = st.Voxels, sc.PixelsPerMetre, sc.SliceHeight, step
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s: %d layers of %dx%d (%d voxels, %v px/m, %v m a layer)\n", out, doc.Layers, doc.LayerWidth, doc.LayerHeight, doc.Voxels, doc.PixelsPerMetre, doc.SliceHeight)
			if len(doc.Skipped) > 0 {
				fmt.Fprintf(w, "  left out as the stage: %s\n", strings.Join(doc.Skipped, ", "))
			}
			for _, p := range []string{doc.Sidecar, doc.GodotScript, doc.GodotScene, doc.Preview, doc.VoxFile} {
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

// stackSubject picks the drawables spritestack slices: those under target, every one left after -isolate, or else every visible one except the stage (scenescatter.IsStage), whose object ids it returns sorted, unless the stage is all there is.
func stackSubject(b *scenemodel.Built, target string, isolated bool) (func(*scenemodel.Drawable) bool, []string, error) {
	if target != "" {
		root := b.Objects[target]
		if root == nil {
			return nil, nil, clicore.Usagef("-target: unknown object id %q", target)
		}
		return func(d *scenemodel.Drawable) bool { return scenecore4.IsDescendantOrSelf(d.Node, root) }, nil, nil
	}
	if isolated {
		return nil, nil, nil
	}
	stage := map[*scenemodel.Drawable]bool{}
	subject := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if scenescatter.IsStage(d) {
			stage[d] = true
		} else {
			subject = true
		}
	}
	if !subject || len(stage) == 0 {
		return nil, nil, nil
	}
	var skipped []string
	for id, n := range b.Objects {
		for d := range stage {
			if d.Node == n {
				skipped = append(skipped, id)
				break
			}
		}
	}
	slices.Sort(skipped)
	return func(d *scenemodel.Drawable) bool { return !stage[d] }, skipped, nil
}

// parseVoxScale reads -vox-scale: a whole number N is (N, 1), and 1/N or a decimal equal to it (1, N).
func parseVoxScale(s string) (up, down int, err error) {
	bad := clicore.Usagef("-vox-scale takes a whole number from 1 or one over a whole number, such as 2 or 1/2, got %q", s)
	s = strings.TrimSpace(s)
	if d, ok := strings.CutPrefix(s, "1/"); ok {
		n, err := strconv.Atoi(strings.TrimSpace(d))
		if err != nil || n < 1 {
			return 0, 0, bad
		}
		return 1, n, nil
	}
	v, perr := strconv.ParseFloat(s, 64)
	switch {
	case perr != nil || !(v > 0) || math.IsInf(v, 0):
		return 0, 0, bad
	case v >= 1:
		if n := math.Round(v); math.Abs(v-n) < 1e-9 && n <= spritestack.MaxSide {
			return int(n), 1, nil
		}
	default:
		if n := math.Round(1 / v); math.Abs(v*n-1) < 1e-6 && n <= spritestack.MaxSide {
			return 1, int(n), nil
		}
	}
	return 0, 0, bad
}
